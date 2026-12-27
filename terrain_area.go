// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
)

// gcd_NEGLIGIBLE_TRAVERSE_POINT_DISTANCE (mstd_terrain_and_area:100).
const negligibleTraversePoint = .001

// subareaLocation is the VBA Subarea_Location.
type subareaLocation struct {
	axis  int
	point float64
	edge  bool
}

// Subarea_Location_In (mstd_terrain_and_area:817) with
// b_use_character_soul. Characters and groups outside an area use the
// subarea location of their location, other objects Subarea_Center. A
// fleet is on the edge unless its area has water terrain (Is_Water_Terrain,
// mstd_terrain_and_area:178).
func (s *simulation) subareaLocationIn(ctx context.Context, g gameObject) (subareaLocation, error) {
	const proc = "mstd_terrain_and_area: Subarea_Location_In"
	seen := map[gameObject]bool{}
	for {
		switch g.kind {
		case restCharacter, restGroup:
		case gobNone:
			s.record(ctx, true, proc, "Improper game object given")
			return subareaLocation{}, nil
		default:
			return subareaLocation{axis: 1}, nil // Subarea_Center
		}
		location, err := s.locationOf(ctx, g)
		if err != nil {
			return subareaLocation{}, err
		}
		if location.kind != gobArea {
			locationCycle(seen, g)
			g = location
			continue
		}
		query := `SELECT coalesce(iif(db_separated_soul,dy_soul_half_axis,dy_half_axis),0),coalesce(iif(db_separated_soul,dd_soul_traverse_point,dd_traverse_point),0),
 coalesce(db_is_fleet,0) FROM tkey_character WHERE id_character=?`
		what := "character"
		if g.kind == restGroup {
			query = `SELECT coalesce(dy_half_axis,0),coalesce(dd_traverse_point,0),coalesce(db_is_fleet,0) FROM tkey_group WHERE id_group=?`
			what = "group"
		}
		var sal subareaLocation
		var fleet bool
		err = s.db.QueryRowContext(ctx, query, g.id).Scan(&sal.axis, &sal.point, &fleet)
		if errors.Is(err, sql.ErrNoRows) {
			s.record(ctx, true, proc, fmt.Sprintf("Unknown %s #%d given", what, g.id))
			return subareaLocation{}, nil
		}
		if err != nil || !fleet {
			return sal, err
		}
		err = s.db.QueryRowContext(ctx, `SELECT coalesce((SELECT t.fi_terrain_type_category FROM tkey_area a JOIN tfix_terrain_type t ON t.id_terrain_type=a.fi_terrain_type
 WHERE a.fi_map=? AND a.id_x_coord=? AND a.id_y_coord=?),0)=1`, location.id, location.id2, location.id3).Scan(&sal.edge) // gci_LAND_TERRAIN
		return sal, err
	}
}

// Is_Same_Subarea_Location (mstd_terrain_and_area:746) with the negligible
// distance. Invalid values warn and compare unequal; the second half-axis
// warning names the first location's axis, as written.
func (s *simulation) isSameSubareaLocation(ctx context.Context, a, b subareaLocation) bool {
	const proc = "mstd_terrain_and_area: Is_Same_Subarea_Location"
	switch {
	case a.axis < 1 || a.axis > 8, b.axis < 1 || b.axis > 8:
		s.record(ctx, true, proc, fmt.Sprintf("Invalid half axis #%d given", a.axis))
		return false
	case a.point < 0 || a.point > 1:
		s.record(ctx, true, proc, fmt.Sprintf("Invalid traverse point #%g given", a.point))
		return false
	case b.point < 0 || b.point > 1:
		s.record(ctx, true, proc, fmt.Sprintf("Invalid traverse point #%g given", b.point))
		return false
	}
	return sameSubarea(a, b)
}

// sameSubarea is the comparison of Is_Same_Subarea_Location for valid
// locations.
func sameSubarea(a, b subareaLocation) bool {
	const d = negligibleTraversePoint
	near := func(x, y float64) bool { return math.Abs(x-y) <= d }
	next := func(x, y subareaLocation) bool { return x.axis%8+1 == y.axis }
	switch {
	case !a.edge && !b.edge:
		return a.point <= d && b.point <= d || a.axis == b.axis && near(a.point, b.point)
	case a.edge && b.edge:
		return a.axis == b.axis && near(a.point, b.point) ||
			next(a, b) && a.point <= d && 1-b.point <= d || next(b, a) && b.point <= d && 1-a.point <= d
	case !b.edge:
		return a.axis == b.axis && 1-a.point <= d && 1-b.point <= d || next(a, b) && a.point <= d && 1-b.point <= d
	}
	return b.axis == a.axis && 1-b.point <= d && 1-a.point <= d || next(b, a) && b.point <= d && 1-a.point <= d
}
