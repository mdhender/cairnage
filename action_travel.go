// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"unicode/utf8"
)

// Get_Neighbor_Coords (mstd_terrain_and_area:699): north is -Y.
var walkDelta = [8][2]int{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}

var walkDirections = [8][2]string{{"north", "Norden"}, {"north-east", "Nordosten"}, {"east", "Osten"}, {"south-east", "Südosten"},
	{"south", "Süden"}, {"south-west", "Südwesten"}, {"west", "Westen"}, {"north-west", "Nordwesten"}}

// cd_ZERO_VALUE_FOR_LOG: sqrt(2)^(100*-14).
var walkZero = math.Pow(math.Sqrt2, -1400)

type walkingArea struct {
	roads, entries, exits, sides, fords, coast int
	onRoad, water, frozen, landing, navigable  bool
	waterway                                   int
	cost, temperature                          float64
	x, y, terrain, region                      int
	simple, wilderness                         bool
	scout, sight, weather                      float64
	en, de, enIn, deIn                         string
}

// An edge follows the perimeter rather than a radius from the center.
type travelSAL struct {
	axis int
	tp   float64
	edge bool
}

// walkSpeed is the result of Speed_Calculation. guided reports whether the
// chosen period ran Transportation_Effect and Speed_Modifier_from_Guides.
type walkSpeed struct {
	chart              float64
	total, scout, enc  float64
	standstill, flying bool
	guided             bool
}

// walkJourney holds Total_Travel_Combination for a character or group.
type walkJourney struct {
	*simulation
	transport                               *travelTransport
	mode                                    int
	enforce, useRoads, fleet                bool
	preferLeft                              string
	party                                   *walkingParty
	o                                       executionOrder
	r                                       *orderResult
	id, world, race, home, season, minSpeed int
	minX, maxX, minY, maxY, movement        int
	en, de                                  string
	night                                   *bool
	nocturnal, physScout, physChart, begin  bool
	stealth, conRel, ableness, hindrance    float64
	strength, duty, side                    float64
	planeChaos, scoutLevel, chartLevel      float64
	area                                    walkingArea
	sal                                     travelSAL
	days                                    float64
	left                                    string
	// ttc_main state that persists within one Movement_Main call.
	scout, enc, total, chart float64
	standstill, flying       bool
	terrain, result          int
	recalc, described        bool
	lastX, lastY             int
}

func sqrtNonNegative(v float64) float64 { return math.Sqrt(max(v, 0)) }
func pow(x, y float64) float64          { return math.Pow(x, y) }
func roundEven(v float64, places int) float64 {
	scale := math.Pow(10, float64(places))
	return math.RoundToEven(v*scale) / scale
}
func walkLog(v float64) float64 { return 2 * math.Log2(v) } // LogX with base sqrt(2)

func (j *walkJourney) inside(x, y int) bool {
	return x >= j.minX && x <= j.maxX && y >= j.minY && y <= j.maxY
}

func (j *walkJourney) text(ctx context.Context, id int, en, de []any) error {
	return j.orderText(ctx, j.o, j.r, id, en, de)
}

func (j *walkJourney) say(ctx context.Context, en, de string) error {
	return j.actionFeedback(ctx, j.o, j.r, en, de)
}

// Movement_Main (msim_movement:551) for travel on foot.
func (j *walkJourney) movementMain(ctx context.Context, steps string) (int, error) {
	j.simulation.chaos = j.planeChaos // Set_Chaos_Level
	j.recalc, j.left = true, steps
	date, datum, err := j.restDate(ctx)
	if err != nil {
		return 1, err
	}
	// Introductory_Text: journeys and later days start differently.
	if j.begin {
		err = j.say(ctx, fmt.Sprintf("%s: %s set out.", date, j.en), fmt.Sprintf("%s: %s brach auf.", datum, j.de))
	} else {
		err = j.say(ctx, fmt.Sprintf("%s: %s traveled on.", date, j.en), fmt.Sprintf("%s: %s reiste weiter.", datum, j.de))
	}
	if err != nil {
		return 1, err
	}
	status := 0
	for {
		next, size := utf8.DecodeRuneInString(j.left)
		var done bool
		switch {
		case size == 0:
			done, err = j.moveToSubarea(ctx, walkNode(0))
		case next >= '1' && next <= '8':
			done, err = j.stepIntermediate(ctx, int(next-'0'))
		default:
			j.result = 2
			err = j.text(ctx, 9079, []any{j.en, string(next)}, []any{j.de, string(next)})
		}
		if err != nil {
			return 1, err
		}
		status = j.result
		if status == 1 || status == 2 {
			break
		}
		switch {
		case done && size == 0:
			status = 7
		case done:
			j.left = j.left[size:]
		case j.days <= 0:
			status = 4
		case len(j.left) < len(steps):
			status = 6
		default:
			status = 5
		}
		if status >= 4 {
			break
		}
	}
	switch status {
	case 7:
		verb, verbDE := "walked", "ging"
		if j.flying {
			verb, verbDE = "flew", "flog"
		} else if j.area.water || len(j.transport.members) > len(j.transport.people.members) {
			verb, verbDE = "traveled", "reiste"
		}
		err = j.say(ctx, fmt.Sprintf("%s %s to (%d,%d).", j.en, verb, j.area.x, j.area.y), fmt.Sprintf("%s %s nach (%d,%d).", j.de, verbDE, j.area.x, j.area.y))
	case 4:
		err = j.say(ctx, fmt.Sprintf("%s stopped for the day near (%d,%d) and will travel on.", j.en, j.area.x, j.area.y),
			fmt.Sprintf("%s rastete für heute bei (%d,%d) und wird weiterreisen.", j.de, j.area.x, j.area.y))
	case 5, 6:
		err = j.say(ctx, fmt.Sprintf("%s stopped at (%d,%d).", j.en, j.area.x, j.area.y), fmt.Sprintf("%s hielt bei (%d,%d) an.", j.de, j.area.x, j.area.y))
	}
	if err != nil {
		return 1, err
	}
	// Save_Current_Speed (msim_movement:5502). Integer assignment rounds.
	moving, speed := status == 4 && !j.standstill && j.movement > 0, -10.
	if moving {
		speed = math.RoundToEven(j.total)
	}
	return status, j.saveWalkSpeed(ctx, j.r.actor, moving, speed)
}

func (s *simulation) saveWalkSpeed(ctx context.Context, actor executor, moving bool, speed float64) error {
	query := `UPDATE tkey_character SET db_currently_moving=?1,di_speed_selected=?2,db_soul_currently_moving=?1,di_soul_speed_selected=?2 WHERE id_character=?3`
	if actor.kind == restGroup {
		query = `UPDATE tkey_group SET db_currently_moving=?1,di_speed_selected=?2 WHERE id_group=?3`
	}
	_, err := s.db.ExecContext(ctx, query, moving, speed, actor.id)
	return err
}

// Movement_Step_Intermediate (msim_movement:863). Special passages have
// no implementation in the original, even at map boundaries (#133).
func (j *walkJourney) stepIntermediate(ctx context.Context, dir int) (bool, error) {
	d := walkDelta[dir-1]
	next := walkingArea{x: j.area.x + d[0], y: j.area.y + d[1]}
	if !j.inside(next.x, next.y) {
		j.result = 2
		name := walkDirections[dir-1]
		if err := j.text(ctx, 9068, []any{j.en, name[0]}, []any{j.de, name[1]}); err != nil {
			return false, err
		}
		column := map[int]string{8: "northern", 1: "northern", 2: "northern", 3: "eastern", 4: "southern", 5: "southern", 6: "southern", 7: "western"}[dir]
		var id int
		err := j.db.QueryRowContext(ctx, `SELECT coalesce(fi_`+column+`_boundary_text,0) FROM tkey_map WHERE id_map=?`, j.world).Scan(&id)
		if err != nil {
			return false, err
		}
		return false, j.text(ctx, id, nil, nil)
	}
	err := j.loadWalkingArea(ctx, &next)
	if errors.Is(err, sql.ErrNoRows) {
		j.record(ctx, true, "msim_movement: Movement_Step_Intermediate", fmt.Sprintf("Nonexistant area within map boundaries found while going %s from area %d/%d/%d", walkDirections[dir-1][0], j.world, j.area.x, j.area.y))
		j.result = 1
		return false, j.say(ctx, "Area or walking data is missing.", "Gebiets- oder Reisedaten fehlen.")
	}
	if err != nil {
		return false, err
	}
	if ok, err := j.moveToSubarea(ctx, j.passage(dir)); err != nil || !ok {
		return false, err
	}
	return j.switchArea(ctx, dir, next)
}

// Copy Speed_Calculation's result into ttc_main.
func (j *walkJourney) apply(sp walkSpeed) {
	j.total, j.standstill, j.flying = sp.total, sp.standstill, sp.flying
	if sp.guided {
		j.scout, j.enc, j.chart = sp.scout, sp.enc, sp.chart
	}
}

// Move_to_Subarea (msim_movement:1042).
func (j *walkJourney) moveToSubarea(ctx context.Context, target travelSAL) (bool, error) {
	// The route uses the speed of the previous area if the terrain is the
	// same; Move_to_Subarea_Execute always recalculates it.
	sp := walkSpeed{total: j.total, standstill: j.standstill, flying: j.flying}
	if j.recalc || j.terrain != j.area.terrain {
		sp = j.speed(j.area)
	}
	if j.terrain == 0 {
		j.terrain = j.area.terrain
	}
	standard := 0.
	if !sp.standstill {
		standard = math.Pow(math.Sqrt2, sp.total)
	}
	edges, err := j.waterEdges(ctx)
	if err != nil {
		return false, err
	}
	if !j.area.landing && !sp.flying {
		canFly := false
		for _, edge := range edges {
			canFly = canFly || edge.flying
		}
		if !canFly && j.sal.edge != target.edge {
			for _, mode := range j.transport.modes {
				if mode.aerial && !mode.etheral {
					trial := *j
					trial.mode, trial.enforce = mode.id, true
					if !trial.speed(j.area).standstill {
						canFly = true
						break
					}
				}
			}
		}
		if !canFly {
			if j.sal.edge {
				standard = 0
			} else {
				clear(edges[:])
			}
		}
	}
	var ok bool
	if walkSame(j.sal, target) {
		ok = true
		j.sal = target // Not written to the database.
		err = j.areaReport(ctx)
	} else if route, blocked := walkDijkstra(j.sal, target, standard, edges); blocked {
		err = j.text(ctx, 9071, []any{j.en}, []any{j.de})
	} else {
		ok, err = j.execute(ctx, target, route, edges)
	}
	if err != nil {
		return false, err
	}
	// Area_Sightings receives no distance (#83).
	a := j.area
	a.scout = j.scout
	if err = j.walkSightings(ctx, j.o, j.r, a, j.side); err != nil {
		return false, err
	}
	j.recalc = false
	return ok, nil
}

// Move_to_Subarea_Execute (msim_movement:1472).
func (j *walkJourney) execute(ctx context.Context, target travelSAL, route []int, edges [8]waterEdge) (bool, error) {
	previous, reported, road := 0, false, false
	for i := range route {
		start, end := j.sal, target
		if i > 0 {
			start = walkNode(route[i-1])
		}
		if i < len(route)-1 {
			end = walkNode(route[i])
		}
		reached, partial := false, false
		var at travelSAL
		if walkSame(start, end) {
			reached = true
		} else {
			axis := commonAxis(start, end)
			a := j.area
			if axis.edge {
				a = edges[axis.axis-1].area
			}
			// The source caches road use along with speed until terrain changes.
			if previous == 0 || previous != a.terrain {
				previous = a.terrain
				road = !axis.edge && a.roads&(1<<(axis.axis-1)) != 0
				a.onRoad = road && j.useRoads
				j.apply(j.speed(a))
				j.terrain = a.terrain
			}
			if !reported {
				if err := j.areaReport(ctx); err != nil {
					return false, err
				}
				reported = true
			}
			if j.standstill {
				if err := j.text(ctx, 9072, []any{j.en}, []any{j.de}); err != nil {
					return false, err
				}
			} else {
				if road {
					dir := axis.axis
					if start.tp > end.tp {
						dir = (dir+3)%8 + 1
					}
					name := walkDirections[dir-1]
					if err := j.say(ctx, j.en+" followed the road "+name[0]+".", j.de+" folgte der Straße nach "+name[1]+"."); err != nil {
						return false, err
					}
				}
				days := walkDistance(start, end) * j.side / (math.Pow(math.Sqrt2, j.total) * 20)
				if days <= j.days {
					reached = true
					j.days -= days
				} else {
					at = walkReached(start, end, j.days/days)
					j.days = 0
					partial = true
				}
			}
		}
		if reached || partial {
			// A completed segment displaces to the final target at once (#119).
			if reached {
				at = target
			}
			if err := j.locate(ctx, at); err != nil {
				return false, err
			}
		}
		if !reached {
			return false, nil
		}
	}
	return true, nil
}

// Set_Subarea_Location with the half-axis as move direction.
func (j *walkJourney) locate(ctx context.Context, at travelSAL) error {
	j.sal = at
	if j.party != nil {
		_, err := j.db.ExecContext(ctx, `UPDATE tkey_group SET dy_move_direction=?1,dy_half_axis=?1,dd_traverse_point=?2,db_is_fleet=?4 WHERE id_group=?3`, at.axis, at.tp, j.id, at.edge)
		return err
	}
	_, err := j.db.ExecContext(ctx, `UPDATE tkey_character SET dy_move_direction=?1,dy_half_axis=?1,dd_traverse_point=?2,db_is_fleet=?4,
 dy_soul_move_direction=?1,dy_soul_half_axis=?1,dd_soul_traverse_point=?2,db_soul_traversing_edge=?4 WHERE id_character=?3`, at.axis, at.tp, j.id, at.edge)
	return err
}

// Area_Report (msim_movement:5483): describe and record a newly entered area.
func (j *walkJourney) areaReport(ctx context.Context) error {
	if j.described && j.lastX == j.area.x && j.lastY == j.area.y {
		return nil
	}
	err := j.say(ctx, fmt.Sprintf("%s traveled through %s at (%d,%d).", j.en, j.area.en, j.area.x, j.area.y),
		fmt.Sprintf("%s reiste durch %s bei (%d,%d).", j.de, j.area.de, j.area.x, j.area.y))
	if err == nil {
		err = j.traversed(ctx)
	}
	j.described, j.lastX, j.lastY = true, j.area.x, j.area.y
	return err
}

// Record_Area_Traversed with the encumbrance last stored in ttc_main, which
// is zero before the first speed calculation of the day.
func (j *walkJourney) traversed(ctx context.Context) error {
	if j.party != nil {
		return j.walkExplored(ctx, j.r.report, j.chart, j.area, j.world)
	}
	chart := j.ableness * j.chartLevel
	if j.physChart {
		chart *= j.enc * j.hindrance
	}
	return j.walkExplored(ctx, j.r.report, chart, j.area, j.world)
}

// Switch_Area (msim_movement:2452) and Switch_Area_Test_Speed (:2533).
func (j *walkJourney) switchArea(ctx context.Context, dir int, next walkingArea) (bool, error) {
	opposite := (dir+3)%8 + 1
	if next.terrain != j.area.terrain || next.waterForm()&(1<<(opposite-1)) != 0 {
		ok, err := j.canEnter(ctx, next, opposite)
		if err != nil {
			return false, err
		}
		if !ok {
			j.result = 2
			level := 1
			if j.minSpeed > -10 {
				level = 2
			}
			name := walkDirections[dir-1]
			id := 9080 + int(j.random.Float64()*2)
			err := j.text(ctx, id, []any{j.en, name[0], next.enIn, level}, []any{j.de, name[1], next.deIn, "", level})
			if err == nil {
				coords := fmt.Sprintf("%d/%d", next.x, next.y)
				err = j.text(ctx, 9073, []any{j.en, coords}, []any{j.de, coords, ""})
			}
			return false, err
		}
	}
	// Relocate_GObject_with_Text and Relocate_GOB_Kernel. The kernel also
	// zeroes the building, dungeon, group and habitation fields; walkTraveler
	// only admits travelers whose fields are already zero.
	query := `UPDATE tkey_character SET fi_body_map=?1,fi_body_x_coord=?2,fi_body_y_coord=?3,fi_soul_map=?1,fi_soul_x_coord=?2,fi_soul_y_coord=?3,
 dy_move_direction=?4,dy_soul_move_direction=?4,dy_half_axis=?5,dy_soul_half_axis=?5,dd_traverse_point=1,dd_soul_traverse_point=1,db_is_fleet=?7,db_soul_traversing_edge=?7
 WHERE id_character=?6`
	if j.party != nil {
		// Only the parent changes area. Bodies, souls and units retain their containers.
		query = `UPDATE tkey_group SET fi_map=?1,fi_x_coord=?2,fi_y_coord=?3,dy_move_direction=?4,dy_half_axis=?5,dd_traverse_point=1,db_is_fleet=?7 WHERE id_group=?6`
	}
	_, err := j.db.ExecContext(ctx, query, j.world, next.x, next.y, dir, opposite, j.id, j.fleet)
	if err != nil {
		return false, err
	}
	j.sal, j.area = travelSAL{opposite, 1, j.fleet}, next
	return true, j.traversed(ctx)
}
