// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
)

func init() {
	playerActions["MOV"] = playerAction{routine: "myr_MOVe", kinds: []int{restCharacter}, maxParams: 1,
		// Movement_Main consumes one compass digit per step.
		params: func(args []argument) bool {
			return len(args) == 1 && len(args[0].text) == 1 && strings.Contains("12345678", args[0].text)
		},
		run: soloAction((*simulation).moveCharacter)}
}

type soloRunner func(s *simulation, ctx context.Context, o executionOrder, r orderResult, p restMember, args []argument) (orderResult, error)

// soloAction adapts an action that supports only one character.
func soloAction(run soloRunner) func(*simulation, context.Context, executionOrder, orderResult, []restMember, []argument) (orderResult, error) {
	return func(s *simulation, ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
		if len(people) != 1 || r.actor.kind != restCharacter {
			err := s.actionFeedback(ctx, o, &r, "A single character is required.", "Ein einzelner Charakter ist erforderlich.")
			return r, err
		}
		return run(s, ctx, o, r, people[0], args)
	}
}

type walkingArea struct {
	x, y, terrain, region        int
	simple, wilderness           bool
	speed, scout, sight, weather float64
}

// myr_MOVe (morg_player_order_code:10123–10187). Preflight the entire
// center-to-center walk: a partial journey would need tdta_movement and
// resumption, not a failed order with a silently consumed first half.
func (s *simulation) moveCharacter(ctx context.Context, o executionOrder, r orderResult, p restMember, args []argument) (orderResult, error) {
	feedback := func(en, de string) (orderResult, error) {
		err := s.actionFeedback(ctx, o, &r, en, de)
		return r, err
	}
	if len(args) != 2 || len(args[1].text) != 1 || args[1].text[0] < '1' || args[1].text[0] > '8' {
		return feedback("MOV requires one direction from 1 to 8.", "MOV erfordert eine Richtung von 1 bis 8.")
	}
	dir := int(args[1].text[0] - '0')
	// Get_Neighbor_Coords (mstd_terrain_and_area:699): north is -Y.
	delta := [8][2]int{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}[dir-1]
	a := r.actor
	from := walkingArea{x: a.x, y: a.y}
	to := walkingArea{x: a.x + delta[0], y: a.y + delta[1]}
	var simple, inside bool
	var side, chaos, standard, stealth float64
	var home, season int
	walker := supplyPerson{simulation: s, id: p.id, freshness: p.fresh}
	// Restrict the shared ability/skill calculations to physical adults
	// without equipment, possessions, duties, mutations or other modes.
	err := s.db.QueryRowContext(ctx, `WITH calendar AS (SELECT sum(di_number_of_days) year FROM tfix_month WHERE id_month>0)
 SELECT c.fi_race,c.dd_current_health,c.dn_applying_stealth,r.dn_constitution,
 iif(c.fi_origin_habitation>0,-coalesce(h.fi_region,0),c.fi_origin_region),
 m.dn_area_size,pl.dn_chaos_level,?3 BETWEEN dl_min_x AND dl_max_x AND ?4 BETWEEN dl_min_y AND dl_max_y,
 coalesce(((?5+dl_scenario_starting_day-2)%year)*12/year+1,0),
 pl.db_material AND m.fi_game=?6 AND NOT (c.db_separated_soul OR c.db_soul_materializing OR c.db_imprisoned OR c.db_is_fleet OR c.db_soul_traversing_edge
 OR c.db_currently_moving OR c.db_soul_currently_moving OR c.dd_traverse_point OR c.dd_soul_traverse_point OR c.fi_current_equipment OR c.fi_travel_equipment
 OR c.fi_group OR c.fi_soul_in_group OR c.fi_building OR c.fi_soul_in_building OR c.fi_habitation OR c.fi_soul_in_habitation OR c.fi_dungeon OR c.fi_soul_in_dungeon)
 AND c.dd_body_age>=r.dn_maturity_age AND c.dd_current_soul_health>0 AND c.dn_strength>0
 AND NOT EXISTS(SELECT 1 FROM tdta_movement WHERE fi_character=?1)
 AND NOT EXISTS(SELECT 1 FROM tdta_character_duty WHERE fi_character=?1)
 AND NOT EXISTS(SELECT 1 FROM trel_character_x_mutation WHERE fi_character=?1 OR fi_possessing_character=?1)
 AND NOT EXISTS(SELECT 1 FROM trel_character_x_item WHERE fi_character=?1)
 AND NOT EXISTS(SELECT 1 FROM trel_race_travel_speed WHERE fi_race=c.fi_race AND fi_travel_mode<>1)
 FROM tkey_character c JOIN tkey_race r ON id_race=c.fi_race JOIN tkey_map m ON id_map=c.fi_body_map
 JOIN tkey_plane pl ON id_plane=m.fi_plane LEFT JOIN tkey_habitation h ON id_habitation=c.fi_origin_habitation
 CROSS JOIN calendar JOIN tkey_Mystic_Realms_scenario ON id_scenario=?2 WHERE id_character=?1`, p.id, s.scenario, to.x, to.y, s.date, s.game).
		Scan(&walker.race, &walker.health, &stealth, &standard, &home, &side, &chaos, &inside, &season, &simple)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return r, err
	}
	if !simple || side <= 0 || standard <= 0 || p.constitution <= 0 {
		return feedback("MOV only supports an unladen solo walker at an area center.", "MOV unterstützt nur unbeladene Einzelreisende in der Gebietsmitte.")
	}
	if !inside {
		return feedback("The edge of the map blocks travel.", "Der Kartenrand verhindert die Weiterreise.")
	}
	ability, err := walker.ability(ctx, 0)
	if err != nil {
		return r, err
	}
	scout := walker.skill(ctx, 37)
	for _, area := range []*walkingArea{&from, &to} {
		err = s.loadWalkingArea(ctx, area, a.worldMap, walker.race, season)
		if errors.Is(err, sql.ErrNoRows) {
			r.status = 1 // Movement_Step_Intermediate: missing area inside the map
			return feedback("Area or walking data is missing.", "Gebiets- oder Reisedaten fehlen.")
		}
		if err != nil {
			return r, err
		}
		if !area.simple {
			return feedback("MOV requires open land without roads, water or special connections.", "MOV erfordert Land ohne Straßen, Gewässer oder Sonderverbindungen.")
		}
		// Speed_Modifier_from_Guides: the lone traveler guides themself,
		// but is not on scouting duty (msim_movement:2308–2388).
		area.scout = scout - .5
		if area.wilderness {
			area.scout--
		}
		if area.region > 0 && home == area.region {
			area.scout += 2
		} else if area.region > 0 && -home == area.region {
			area.scout++
		}
		area.speed += area.scout - 2*min(1, math.Abs(stealth))
	}
	// Speed_Calculation (1886–1951): log-base-sqrt(2) modifiers.
	if ability >= .01 {
		modifier := 2 * math.Log2(ability*p.constitution/standard)
		from.speed += modifier
		to.speed += modifier
	}
	if ability < .01 || from.speed < -14 {
		r.status = 5
		if err = s.actionFeedback(ctx, o, &r, p.en+" could not move.", p.de+" konnte sich nicht bewegen."); err != nil {
			return r, err
		}
		// The failed route was calculated on ttc_temp. The original
		// combination still has its initial scouting value (1077–1194).
		s.chaos = chaos
		from.scout = 0
		err = s.walkSightings(ctx, o, &r, from, side)
		return r, err
	}
	// Switch_Area_Test_Speed checks changed terrain only, after the
	// first half-axis. A refused switch leaves the walker at that edge.
	blocked := from.terrain != to.terrain && to.speed < -12
	half := side / 2
	if dir%2 == 0 {
		half *= math.Sqrt2
	}
	days := half / (20 * math.Exp2(from.speed/2))
	if !blocked {
		days += half / (20 * math.Exp2(to.speed/2))
	}
	if days > min(1, p.time*10/8) {
		return feedback("MOV cannot yet continue a journey across days.", "MOV unterstützt noch keine mehrtägige Reise.")
	}
	axis, point := 1, 0 // Subarea_Center; Set_Subarea_Location uses its axis for direction too.
	en, de := fmt.Sprintf("%s walked to (%d,%d).", p.en, to.x, to.y), fmt.Sprintf("%s ging nach (%d,%d).", p.de, to.x, to.y)
	if blocked {
		axis, point = dir, 1
		to = from
		en, de = p.en+" reached the border but could not enter the next area.", p.de+" erreichte die Grenze, konnte aber nicht weiterreisen."
	} else {
		r.status = 7
	}
	if err = s.actionFeedback(ctx, o, &r, en, de); err != nil {
		return r, err
	}
	s.chaos = chaos
	if err = s.walkSightings(ctx, o, &r, from, side); err != nil {
		return r, err
	}
	if !blocked {
		if err = s.walkExplored(ctx, r.report, walker, to, a.worldMap); err != nil {
			return r, err
		}
		if err = s.walkSightings(ctx, o, &r, to, side); err != nil {
			return r, err
		}
	}
	// Relocate_GOB_Kernel, Set_Subarea_Location, Save_Current_Speed.
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_character SET fi_body_x_coord=?1,fi_soul_x_coord=?1,fi_body_y_coord=?2,fi_soul_y_coord=?2,fi_soul_map=fi_body_map,
 dy_half_axis=?3,dy_soul_half_axis=?3,dy_move_direction=?3,dy_soul_move_direction=?3,dd_traverse_point=?4,dd_soul_traverse_point=?4,
 db_currently_moving=0,db_soul_currently_moving=0,di_speed_selected=-10,di_soul_speed_selected=-10,dn_time_left=?5 WHERE id_character=?6`, to.x, to.y, axis, point, max(0, p.time-days*8/10), p.id)
	r.actor.x, r.actor.y = to.x, to.y
	return r, err
}

// Get_Area_Data, Set_Terrain_Speed_Bonus and Set_Travel_Mode_Data.
func (s *simulation) loadWalkingArea(ctx context.Context, a *walkingArea, world, race, season int) error {
	return s.db.QueryRowContext(ctx, `SELECT t.id_terrain_type,a.fi_region,coalesce(r.db_wilderness,0),t.dn_sight_range,a.dn_current_weather,
 t.fi_terrain_type_category=1 AND t.id_terrain_type>0 AND NOT (a.fi_coastal_form OR a.dy_roads OR a.dy_river_entries OR a.dy_river_exits OR a.dy_river_sides OR a.dy_fords OR t.db_current
 OR (t.fi_frozen_terrain_type>0 AND coalesce(z.fi_temperature,0)<=2) OR m.db_aerial OR m.db_aquatic OR m.db_etheral OR m.dn_random_speed_variation<>1)
 AND NOT EXISTS(SELECT 1 FROM trel_area_special_connection WHERE (fi_area1_map,fi_area1_x_coord,fi_area1_y_coord)=(?1,?2,?3) OR (fi_area2_map,fi_area2_x_coord,fi_area2_y_coord)=(?1,?2,?3)),
 v.di_standard_speed+coalesce(b.di_speed_bonus,0)+iif(m.db_ignore_terrain_costs,0,t.di_movement_cost)+coalesce(temp.di_movement_cost,0)
 +iif(a.dn_current_weather<m.dn_bad_weather_threshold,m.dn_bad_weather_speed_bonus,0)
 FROM tkey_area a JOIN tfix_terrain_type t ON t.id_terrain_type=a.fi_terrain_type LEFT JOIN tkey_region r ON r.id_region=a.fi_region
 JOIN trel_race_travel_speed v ON v.fi_race=?4 AND v.fi_travel_mode=1 JOIN tfix_travel_mode m ON m.id_travel_mode=v.fi_travel_mode
 LEFT JOIN trel_race_terrain_speed_bonus b ON b.fi_race=?4 AND b.fi_terrain_type=a.fi_terrain_type AND b.fi_travel_mode=1
 LEFT JOIN trel_climate_zone_x_season z ON z.fi_climate_zone=a.fi_climate_zone AND z.fi_season=?5 LEFT JOIN tfix_temperature temp ON temp.id_temperature=z.fi_temperature
 WHERE a.fi_map=?1 AND a.id_x_coord=?2 AND a.id_y_coord=?3`, world, a.x, a.y, race, season).Scan(&a.terrain, &a.region, &a.wilderness, &a.sight, &a.weather, &a.simple, &a.speed)
}
