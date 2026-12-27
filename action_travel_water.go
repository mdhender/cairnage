// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
)

// River_Structure_into_Single_Byte (mstd_terrain_and_area:588). Each
// side spans three nodes. Entries and exits add only the corner node.
func (a walkingArea) riverForm() int {
	form := 0
	for i, mask := range [...]int{131, 14, 56, 224} {
		if a.sides&(1<<i) != 0 {
			form |= mask
		}
		if (a.entries|a.exits)&(3<<(2*i)) != 0 {
			form |= 2 << (2 * i)
		}
	}
	return form
}

func (a walkingArea) waterForm() int { return a.coast | a.riverForm() }

// Connected_Water_Edge checks the perimeter in both directions.
func connectedWater(form, from, to int) bool {
	for _, step := range []int{1, 7} {
		for i := from; form&(1<<(i-1)) != 0; i = (i-1+step)%8 + 1 {
			if i == to {
				return true
			}
		}
	}
	return false
}

// Movement_Step_Intermediate (:886–976) requires *both* entry and exit
// on an arm. If both qualify, downstream cannot break the tie.
func (j *walkJourney) passage(dir int) travelSAL {
	a := j.area
	form := a.waterForm()
	target := travelSAL{dir, 1, form&(1<<(dir-1)) != 0}
	fromEdge := j.fleet && j.sal.edge
	if !target.edge || dir%2 == 0 || !(j.transport.modes[j.mode].aquatic || fromEdge) {
		return target
	}
	available := func(node int) bool {
		return a.entries&a.exits&(1<<(node-1)) != 0 && (!fromEdge || connectedWater(form, j.sal.axis, node))
	}
	left := (dir+6)%8 + 1
	if available(left) && (!available(dir) || strings.EqualFold(j.preferLeft, "True") || j.preferLeft == "-1" || strings.EqualFold(j.preferLeft, "Null") && j.random.Float64() < .5) {
		target.axis = left
	}
	return target
}

// Edge_Terrain_Type (mstd_terrain_and_area:1032) searches connected
// coastline clockwise, up to four areas away. Missing water defaults to lake.
func (j *walkJourney) coastalTerrain(ctx context.Context, x, y, dir, depth int) (int, error) {
	var terrain, coast int
	var water bool
	err := j.db.QueryRowContext(ctx, `SELECT a.fi_terrain_type,a.fi_coastal_form,t.fi_terrain_type_category<>1
 FROM tkey_area a JOIN tfix_terrain_type t ON t.id_terrain_type=a.fi_terrain_type
 WHERE a.fi_map=? AND a.id_x_coord=? AND a.id_y_coord=?`, j.world, x, y).Scan(&terrain, &coast, &water)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil || water {
		return terrain, err
	}
	if depth == 0 {
		return 0, nil
	}
	for i := range 8 {
		n := (dir-1+i)%8 + 1
		if !connectedWater(coast, dir, n) {
			continue
		}
		d := walkDelta[n-1]
		id, err := j.coastalTerrain(ctx, x+d[0], y+d[1], (n+3)%8+1, depth-1)
		if err != nil || id != 0 {
			return id, err
		}
	}
	return 0, nil
}

type waterEdge struct {
	area   walkingArea
	speed  float64
	flying bool
}

func (j *walkJourney) edgeArea(ctx context.Context, a walkingArea, dir int, coast, freezeCoast bool) (walkingArea, error) {
	id := 13 // lake
	if coast {
		terrain, err := j.coastalTerrain(ctx, a.x, a.y, dir, 4)
		if err != nil {
			return walkingArea{}, err
		}
		if terrain != 0 {
			id = terrain
		}
		if freezeCoast && a.frozen {
			err = j.db.QueryRowContext(ctx, `SELECT coalesce(nullif(fi_frozen_terrain_type,0),id_terrain_type) FROM tfix_terrain_type WHERE id_terrain_type=?`, id).Scan(&id)
			if err != nil {
				return walkingArea{}, err
			}
		}
	} else if a.frozen {
		id = 10 // ice waste
	}
	// An edge changes the terrain bonuses but retains the area's costs.
	a.terrain = id
	switch {
	case coast:
		a.waterway = 1
	case a.navigable:
		a.waterway = 2
	default:
		a.waterway = 3
	}
	err := j.db.QueryRowContext(ctx, `SELECT fi_terrain_type_category<>1 FROM tfix_terrain_type WHERE id_terrain_type=?`, id).Scan(&a.water)
	return a, err
}

// Move_to_Subarea (:1092–1133). Each main edge supplies two half-edges.
func (j *walkJourney) waterEdges(ctx context.Context) ([8]waterEdge, error) {
	var edges [8]waterEdge
	a := j.area
	form := a.waterForm()
	if form == 0 {
		return edges, nil
	}
	for i := 0; i < 8; i += 2 {
		if form&(1<<i) == 0 {
			continue
		}
		edge, err := j.edgeArea(ctx, a, i+1, a.coast&(1<<i) != 0, true)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return edges, err
		}
		sp := j.speed(edge)
		if sp.standstill {
			continue
		}
		for _, k := range []int{i, (i + 7) % 8} {
			if form&(1<<k) != 0 && form&(1<<((k+1)%8)) != 0 {
				edges[k] = waterEdge{edge, math.Pow(math.Sqrt2, sp.total), sp.flying}
			}
		}
	}
	return edges, nil
}

// Switch_Area_Test_Speed (:2533). Try the center first, then the coast
// and finally the river. The source never consults the ford mask (#133).
func (j *walkJourney) canEnter(ctx context.Context, a walkingArea, node int) (bool, error) {
	fastEnough := func(area walkingArea) bool {
		sp := j.speed(area)
		return !sp.standstill && sp.total >= float64(j.minSpeed-2)
	}
	if fastEnough(a) {
		return true, nil
	}
	for i, form := range []int{a.coast, a.riverForm()} {
		if form&(1<<(node-1)) == 0 {
			continue
		}
		edge, err := j.edgeArea(ctx, a, node, i == 0, false)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return false, err
		}
		if fastEnough(edge) {
			return true, nil
		}
	}
	return false, nil
}
