// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func init() {
	playerActions["MOV"] = playerAction{routine: "myr_MOVe", kinds: []int{restGroup, restCharacter}, maxParams: 9,
		params: func(args []argument) bool { return walkStepsCorrect(args) && walkOptionsCorrect(args) },
		run:    (*simulation).travel}
	playerActions["MOVT"] = playerAction{routine: "myr_MOVe_To", kinds: []int{restGroup, restCharacter}, maxParams: 9,
		// GOB_by_Name's syntax check: a name, not a number below one.
		params: func(args []argument) bool {
			if optionalMissing(args, 0) || strings.TrimSpace(args[0].text) == "" {
				return false
			}
			n, err := strconv.ParseFloat(strings.TrimSpace(args[0].text), 64)
			return (err != nil || n > 0) && walkOptionsCorrect(args)
		},
		run: (*simulation).travel}
}

// Check_Parameters_Correctness with vbString: any text, but a numeric
// value must be positive. Movement_Main rejects bad digits at run time.
func walkStepsCorrect(args []argument) bool {
	if optionalMissing(args, 0) {
		return false
	}
	text := strings.TrimSpace(args[0].text)
	n, err := strconv.ParseFloat(text, 64)
	return text == "" || err != nil || n > 0
}

// Minimum speed and travel mode are positive Longs; the rest are Booleans.
func walkOptionsCorrect(args []argument) bool {
	ok := checkNumber(args, 1, true, false, false) && checkNumber(args, 2, true, false, false)
	for i := 3; i <= 8; i++ {
		ok = ok && checkBool(args, i, true)
	}
	return ok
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

// travelRecord is a tdta_movement row (Write_To_Record/Read_From_Record).
type travelRecord struct {
	id, report, minSpeed, mode int
	steps                      string
	enforce, roads, tolls      bool
	night                      *bool
	downstream, left           string
}

func travelBool(v *bool) string {
	if v == nil {
		return "Null"
	}
	if *v {
		return "True"
	}
	return "False"
}

// myr_MOVe (morg_player_order_code:10025) and myr_MOVe_To (:10274) after the
// wrapper's ownership, availability and time checks.
func (s *simulation) travel(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	feedback := func(en, de string) (orderResult, error) {
		err := s.actionFeedback(ctx, o, &r, en, de)
		return r, err
	}
	actor := r.actor
	column := "fi_character"
	var character, group int
	j := &walkJourney{simulation: s, o: o, r: &r, id: actor.id, world: actor.worldMap, area: walkingArea{x: actor.x, y: actor.y}}
	if actor.kind == restGroup {
		column, group = "fi_group", actor.id
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_group_name,''),coalesce(ds_group_name_german,ds_group_name,'') FROM tkey_group WHERE id_group=?`, group).Scan(&j.en, &j.de)
		if err != nil {
			return r, err
		}
	} else if len(people) == 1 {
		character, j.en, j.de = actor.id, people[0].en, people[0].de
	} else {
		return feedback("A single character is required.", "Ein einzelner Charakter ist erforderlich.")
	}
	// Is_GOB_Available(..., True) checks the group and its characters,
	// comparing the report ID rather than the execution status (#113).
	var stuck bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tdta_movement m JOIN tdta_order_to_be_executed o ON o.id_order_to_be_executed=m.fi_order_to_be_executed
 WHERE o.fi_execution_report=4 AND (m.`+column+`=?1 OR (?2>0 AND m.fi_character IN
 (SELECT id_character FROM tkey_character WHERE fi_soul_in_group IN (SELECT id_group FROM tkey_group WHERE id_group=?2 OR fi_parent_group=?2)))))`, actor.id, group).Scan(&stuck)
	if err != nil || stuck {
		return r, err
	}
	current := gobTimeLeft(people)
	days := current * 10 / 8 // rescale to a travel day
	rest := max(0, days-1)
	days = min(days, 1)

	rec, begin, err := s.travelRecord(ctx, column, actor.id)
	if err != nil {
		return r, err
	}
	if rec == nil {
		// Read_From_Record assigns Null fields to typed variables.
		s.record(ctx, true, "morg_player_order_code: "+playerActions[o.code].routine, "Invalid use of Null")
		_, err = s.db.ExecContext(ctx, `DELETE FROM tdta_movement WHERE `+column+`=?`, actor.id)
		r.status = 1
		return r, err
	}
	if begin {
		if err = s.restLink(ctx, o, &r, true); err != nil { // Get_Current_Orders_Report
			return r, err
		}
		if o.code == "MOVT" {
			steps, done, err := s.travelTarget(ctx, o, &r, j, args[1])
			if err != nil || done {
				return r, err
			}
			rec.steps = steps
		} else {
			rec.steps = args[1].text
		}
		rec.minSpeed = optionalLong(args, 2, -10)
		rec.mode = optionalLong(args, 3, 0)
		rec.enforce = optionalBool(args, 4, false)
		if !optionalMissing(args, 5) {
			night := optionalBool(args, 5, false)
			rec.night = &night
		}
		for i, v := range []*string{&rec.downstream, &rec.left} {
			*v = "Null"
			if !optionalMissing(args, 6+i) {
				*v = travelBool(new(optionalBool(args, 6+i, false)))
			}
		}
		rec.roads = optionalBool(args, 8, true)
		rec.tolls = optionalBool(args, 9, true)
		rec.report = r.report
	} else {
		r.report = rec.report
		if err = s.restLink(ctx, o, &r, true); err != nil { // Ensure_Correct_Action_Parameters links the report
			return r, err
		}
	}
	j.minSpeed, j.night = rec.minSpeed, rec.night
	en, de, err := j.walkTraveler(ctx, people, rec)
	if err == nil && en == "" {
		en, de, err = s.walkRoute(ctx, j, rec.steps)
	}
	if err != nil {
		return r, err
	}
	if en != "" {
		if !begin {
			// A later day cannot continue: end the journey instead of
			// leaving a record that would block the next MOV.
			if _, err = s.db.ExecContext(ctx, `DELETE FROM tdta_movement WHERE id_movement=?`, rec.id); err != nil {
				return r, err
			}
			if err = s.saveWalkSpeed(ctx, actor, false, -10); err != nil {
				return r, err
			}
		}
		return feedback(en, de)
	}
	if begin {
		err = s.db.QueryRowContext(ctx, `INSERT INTO tdta_movement(fi_character,fi_group,fi_order_to_be_executed,fi_travel_report,fi_travel_mode,ds_step_directions,di_minimum_speed,
 db_enforce_travel_mode,ds_night_travel,ds_prefer_downstream,ds_prefer_left_stream,db_use_roads,db_pay_tolls) VALUES(?,?,?,?,?,nullif(?,''),?,?,?,?,?,?,?) RETURNING id_movement`,
			character, group, o.id, rec.report, rec.mode, rec.steps, rec.minSpeed, rec.enforce, travelBool(rec.night), rec.downstream, rec.left, rec.roads, rec.tolls).Scan(&rec.id)
		if err != nil {
			return r, err
		}
	}
	j.days, j.begin, j.movement = days, begin, rec.id
	status, err := j.movementMain(ctx, rec.steps)
	if err != nil {
		return r, err
	}
	if status == 4 {
		_, err = s.db.ExecContext(ctx, `UPDATE tdta_movement SET ds_step_directions=nullif(?,'') WHERE id_movement=?`, j.left, rec.id)
	} else {
		_, err = s.db.ExecContext(ctx, `DELETE FROM tdta_movement WHERE id_movement=?`, rec.id)
	}
	if err != nil {
		return r, err
	}
	r.status = status
	r.actor.x, r.actor.y = j.area.x, j.area.y
	// Travel hours are fewer than working hours, so some time may remain.
	err = s.reduceTime(ctx, people, current-(j.days+rest)*8/10, current, status)
	return r, err
}

// Look up the actor's journey. A nil record with begin=false means the
// row exists but cannot be read.
func (s *simulation) travelRecord(ctx context.Context, column string, id int) (*travelRecord, bool, error) {
	var rec travelRecord
	var report, minSpeed, mode sql.NullInt64
	var enforce, roads, tolls sql.NullBool
	var steps, night, down, left sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id_movement,fi_travel_report,di_minimum_speed,fi_travel_mode,db_enforce_travel_mode,db_use_roads,db_pay_tolls,
 ds_step_directions,ds_night_travel,ds_prefer_downstream,ds_prefer_left_stream FROM tdta_movement WHERE `+column+`=?`, id).
		Scan(&rec.id, &report, &minSpeed, &mode, &enforce, &roads, &tolls, &steps, &night, &down, &left)
	if errors.Is(err, sql.ErrNoRows) {
		return &rec, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !report.Valid || !minSpeed.Valid || !mode.Valid || !enforce.Valid || !roads.Valid || !tolls.Valid || !night.Valid || !down.Valid || !left.Valid {
		return nil, false, nil
	}
	rec.report, rec.minSpeed, rec.mode = int(report.Int64), int(minSpeed.Int64), int(mode.Int64)
	rec.enforce, rec.roads, rec.tolls, rec.steps = enforce.Bool, roads.Bool, tolls.Bool, steps.String
	rec.downstream, rec.left = down.String, left.String
	if !strings.EqualFold(night.String, "Null") {
		v := strings.EqualFold(night.String, "True") || night.String == "-1"
		rec.night = &v
	}
	return &rec, false, nil
}

// Load_Travel_Data: the map and travel options apply to the entire party.
func (j *walkJourney) walkTraveler(ctx context.Context, people []restMember, rec *travelRecord) (string, string, error) {
	if rec.mode != 0 && rec.mode != 1 {
		return "MOVT and MOV support only walking (travel mode 1).", "MOV und MOVT unterstützen nur das Gehen (Fortbewegungsart 1).", nil
	}
	if rec.night != nil && !*rec.night {
		// Speed_Calculation exits the period loop before the day period
		// and then uses the stale speed copied from the previous
		// calculation (#114). That state is not modeled.
		return "Refusing night travel is not yet supported.", "Der Verzicht auf Nachtreisen wird noch nicht unterstützt.", nil
	}
	err := j.db.QueryRowContext(ctx, `WITH calendar AS (SELECT sum(di_number_of_days) year FROM tfix_month WHERE id_month>0)
 SELECT m.dn_area_size,pl.dn_chaos_level,coalesce(((?1+dl_scenario_starting_day-2)%year)*12/year+1,0),
 coalesce((SELECT dn_overload_per_speed_penalty FROM tfix_travel_mode WHERE id_travel_mode=1),0),m.dl_min_x,m.dl_max_x,m.dl_min_y,m.dl_max_y
 FROM tkey_map m JOIN tkey_plane pl ON id_plane=m.fi_plane CROSS JOIN calendar JOIN tkey_Mystic_Realms_scenario ON id_scenario=?2
 WHERE id_map=?3 AND m.fi_game=?4 AND pl.db_material AND m.dn_area_size>0`, j.date, j.scenario, j.world, j.game).
		Scan(&j.side, &j.planeChaos, &j.season, &j.overload, &j.minX, &j.maxX, &j.minY, &j.maxY)
	if errors.Is(err, sql.ErrNoRows) {
		return "Walking requires an area on the material plane.", "Gehen erfordert ein Gebiet der materiellen Ebene.", nil
	}
	if err != nil {
		return "", "", err
	}
	var en, de string
	if j.r.actor.kind == restGroup {
		err = j.db.QueryRowContext(ctx, `SELECT dy_half_axis,dd_traverse_point FROM tkey_group WHERE id_group=? AND fi_map=?
 AND NOT (fi_parent_group OR fi_building OR fi_habitation OR fi_dungeon OR fi_dungeon_level OR db_is_fleet) AND dy_half_axis BETWEEN 1 AND 8 AND dd_traverse_point BETWEEN 0 AND 1`, j.id, j.world).Scan(&j.sal.axis, &j.sal.tp)
		if errors.Is(err, sql.ErrNoRows) || err == nil && len(people) == 0 {
			return "Only nonempty groups standing directly in an area can walk.", "Nur nichtleere Gruppen direkt in einem Gebiet können gehen.", nil
		}
		if err != nil {
			return "", "", err
		}
		en, de, err = j.loadParty(ctx, people)
	} else {
		en, de, err = j.loadWalker(ctx, people[0])
	}
	if err != nil || en != "" {
		return en, de, err
	}
	err = j.loadWalkingArea(ctx, &j.area)
	if errors.Is(err, sql.ErrNoRows) {
		return "Area or walking data is missing.", "Gebiets- oder Reisedaten fehlen.", nil
	}
	return "", "", err
}

func (j *walkJourney) loadWalker(ctx context.Context, p restMember) (string, string, error) {
	s := j.simulation
	unsupported := "Solo walking requires a single character directly in an area on the material plane, wearing travel equipment, without mounts, scouting or charting utensils, mutations, other travel modes or night vision for night travel."
	unsupportedDe := "Alleinreisen erfordern einen einzelnen Charakter direkt in einem Gebiet der materiellen Ebene, in Reiseausrüstung, ohne Reittiere, Späh- oder Kartenwerkzeuge, Mutationen, andere Fortbewegungsarten oder Nachtsicht bei Nachtreisen."
	var simple, blocked bool
	var standard, constitution float64
	var axis, equipment int
	var phys37, phys7 bool
	err := s.db.QueryRowContext(ctx, `SELECT c.fi_race,coalesce(r.db_nocturnal,0),coalesce(c.dn_applying_stealth,0),coalesce(r.dn_constitution,3),c.dn_constitution,
 coalesce(c.fi_current_equipment,0),coalesce(c.dn_strength,0),
 iif(c.fi_origin_habitation>0,-coalesce(h.fi_region,0),c.fi_origin_region),coalesce(c.dy_half_axis,1),coalesce(c.dd_traverse_point,0),
 coalesce((SELECT di_speed_bonus FROM tdta_character_duty JOIN tfix_duty_type ON id_duty_type=fi_duty_type WHERE fi_character=?1),0),
 coalesce((SELECT NOT db_ignore_physical_handicap FROM tfix_skill WHERE id_skill=37),1),coalesce((SELECT NOT db_ignore_physical_handicap FROM tfix_skill WHERE id_skill=7),1),
 c.fi_body_map=?3 AND NOT (c.db_separated_soul OR c.db_soul_materializing OR c.db_is_fleet OR c.db_soul_traversing_edge
 OR c.fi_group OR c.fi_soul_in_group OR c.fi_building OR c.fi_soul_in_building OR c.fi_habitation OR c.fi_soul_in_habitation OR c.fi_dungeon OR c.fi_soul_in_dungeon)
 AND coalesce(c.fi_current_equipment,0)=coalesce(c.fi_travel_equipment,0) AND c.dn_strength>0 AND c.dn_constitution>0 AND coalesce(r.dn_constitution,3)>0
 AND c.dd_traverse_point BETWEEN 0 AND 1 AND c.dy_half_axis BETWEEN 1 AND 8 AND c.dd_current_soul_health>0
 AND NOT EXISTS(SELECT 1 FROM trel_character_x_mutation WHERE fi_character=?1 OR fi_possessing_character=?1)
 AND NOT EXISTS(SELECT 1 FROM trel_character_x_item x JOIN tkey_item i ON id_item=fi_item WHERE fi_character=?1 AND i.fi_travel_mode>0)
 AND NOT EXISTS(SELECT 1 FROM trel_skill_utensil u JOIN trel_character_x_item x ON x.fi_item=u.fi_item WHERE x.fi_character=?1 AND u.fi_skill IN (7,37) AND u.fi_location_restriction IN (0,4))
 AND NOT EXISTS(SELECT 1 FROM trel_race_travel_speed WHERE fi_race=c.fi_race AND fi_travel_mode<>1)
 AND NOT (?2 AND EXISTS(SELECT 1 FROM trel_character_x_special_ability WHERE fi_character=?1 AND fi_special_ability=6)),
 c.db_imprisoned OR c.db_hospitalized OR c.db_enslaved OR c.dd_current_health<=0
 FROM tkey_character c JOIN tkey_race r ON id_race=c.fi_race LEFT JOIN tkey_habitation h ON id_habitation=c.fi_origin_habitation
 WHERE id_character=?1`, p.id, j.night != nil, j.world).
		Scan(&j.race, &j.nocturnal, &j.stealth, &standard, &constitution, &equipment, &j.strength,
			&j.home, &axis, &j.sal.tp, &j.duty, &phys37, &phys7, &simple, &blocked)
	if errors.Is(err, sql.ErrNoRows) {
		return unsupported, unsupportedDe, nil
	}
	if err != nil {
		return "", "", err
	}
	if blocked {
		return p.en + " cannot travel while imprisoned, hospitalized, enslaved or dead.", p.de + " kann gefangen, im Hospital, versklavt oder tot nicht reisen.", nil
	}
	if !simple {
		return unsupported, unsupportedDe, nil
	}
	j.sal.axis = axis
	j.conRel = constitution / standard
	// Make_Travel_Character keeps the default b_ignore_physical_immaturity.
	// The traveler is on the material plane, so not inside spirit space.
	if j.ableness, err = s.currentAbleness(ctx, p.id, true, true, false); err != nil {
		return "", "", err
	}
	if j.hindrance, err = s.currentHindranceFactor(ctx, p.id, equipment); err != nil {
		return "", "", err
	}
	if j.carried, _, err = s.walkCarried(ctx, p.id); err != nil {
		return "", "", err
	}
	j.scoutLevel, err = s.walkSkill(ctx, p.id, 37)
	if err == nil {
		j.chartLevel, err = s.walkSkill(ctx, p.id, 7)
	}
	j.physScout, j.physChart = phys37, phys7
	return "", "", err
}

// walkRoute checks every area the remaining steps would traverse, up to the
// map edge, a missing area or an invalid step, which the journey reports.
func (s *simulation) walkRoute(ctx context.Context, j *walkJourney, steps string) (string, string, error) {
	area := j.area
	for i := 0; ; i++ {
		if !area.simple {
			return fmt.Sprintf("The route reaches (%d,%d), which has roads, rivers, coasts, currents, frozen water or special connections that MOV and MOVT cannot yet traverse.", area.x, area.y),
				fmt.Sprintf("Die Route erreicht (%d,%d) mit Straßen, Flüssen, Küsten, Strömungen, Eis oder Sonderverbindungen, die MOV und MOVT noch nicht durchqueren können.", area.x, area.y), nil
		}
		if i >= len(steps) || steps[i] < '1' || steps[i] > '8' {
			return "", "", nil
		}
		d := walkDelta[steps[i]-'1']
		next := walkingArea{x: area.x + d[0], y: area.y + d[1]}
		if !j.inside(next.x, next.y) {
			return "", "", nil
		}
		err := j.loadWalkingArea(ctx, &next)
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", nil
		}
		if err != nil {
			return "", "", err
		}
		area = next
	}
}

// Character_transport_weight and Character_Self_Carry_Weight_Reduction
// (msim_movement:3281,3313). Only walkers get the worn armor reduction.
// The sum ignores item amounts (#116).
func (s *simulation) walkCarried(ctx context.Context, character int) (walking, passenger float64, err error) {
	var reduction float64
	err = s.db.QueryRowContext(ctx, `SELECT coalesce((SELECT sum(i.dn_weight) FROM trel_character_x_item x JOIN tkey_item i ON id_item=fi_item WHERE x.fi_character=?1 AND i.fi_travel_mode=0),0),
 .5*coalesce((SELECT sum(i.dn_weight*min(w.dl_amount,x.dl_amount)) FROM tkey_character c JOIN trel_equipment_x_item_worn w ON w.fi_equipment=c.fi_travel_equipment
 JOIN trel_character_x_item x ON x.fi_character=c.id_character AND x.fi_item=w.fi_item JOIN tkey_item i ON id_item=w.fi_item
 WHERE c.id_character=?1 AND i.fi_armor_protection_type>0 AND i.fi_armor_hindrance_type>0),0)`, character).Scan(&passenger, &reduction)
	return passenger - reduction, passenger, err
}

// Skill_Level and Skill_Utensil_Factor. The traveler owns no scouting or
// charting utensil, so no break test runs.
func (s *simulation) walkSkill(ctx context.Context, character, skill int) (float64, error) {
	level, err := s.skillLevel(ctx, character, skill)
	if err != nil {
		return 0, err
	}
	utensils, _, err := s.skillUtensilFactor(ctx, character, skill)
	return level * utensils, err
}

// Get_Area_Data, Set_Terrain_Speed_Bonus and Set_Travel_Mode_Data.
func (j *walkJourney) loadWalkingArea(ctx context.Context, a *walkingArea) error {
	races := []int{j.race}
	if j.party != nil {
		races = j.party.races
		a.speeds = make(map[int]float64, len(races))
	}
	for _, race := range races {
		err := j.db.QueryRowContext(ctx, `SELECT t.id_terrain_type,a.fi_region,coalesce(r.db_wilderness,0),t.dn_sight_range,a.dn_current_weather,
 coalesce(t.ds_terrain_type_name,''),coalesce(t.ds_terrain_type_name_german,t.ds_terrain_type_name,''),coalesce(t.ds_going_in_name,t.ds_terrain_type_name,''),coalesce(t.ds_going_in_name_german,t.ds_terrain_type_name_german,''),
 t.fi_terrain_type_category=1 AND t.id_terrain_type>0 AND NOT (a.fi_coastal_form OR a.dy_roads OR a.dy_river_entries OR a.dy_river_exits OR a.dy_river_sides OR a.dy_fords OR t.db_current
 OR (t.fi_frozen_terrain_type>0 AND coalesce(z.fi_temperature,0)<=2) OR m.db_aerial OR m.db_aquatic OR m.db_etheral OR m.dn_random_speed_variation<>1)
 AND NOT EXISTS(SELECT 1 FROM trel_area_special_connection WHERE (fi_area1_map,fi_area1_x_coord,fi_area1_y_coord)=(?1,?2,?3) OR (fi_area2_map,fi_area2_x_coord,fi_area2_y_coord)=(?1,?2,?3)),
 v.di_standard_speed+coalesce(b.di_speed_bonus,0)+iif(m.db_ignore_terrain_costs,0,t.di_movement_cost)+coalesce(temp.di_movement_cost,0)
 +iif(a.dn_current_weather<m.dn_bad_weather_threshold,m.dn_bad_weather_speed_bonus,0)
 FROM tkey_area a JOIN tfix_terrain_type t ON t.id_terrain_type=a.fi_terrain_type LEFT JOIN tkey_region r ON r.id_region=a.fi_region
 JOIN trel_race_travel_speed v ON v.fi_race=?4 AND v.fi_travel_mode=1 JOIN tfix_travel_mode m ON m.id_travel_mode=v.fi_travel_mode
 LEFT JOIN trel_race_terrain_speed_bonus b ON b.fi_race=?4 AND b.fi_terrain_type=a.fi_terrain_type AND b.fi_travel_mode=1
 LEFT JOIN trel_climate_zone_x_season z ON z.fi_climate_zone=a.fi_climate_zone AND z.fi_season=?5 LEFT JOIN tfix_temperature temp ON temp.id_temperature=z.fi_temperature
 WHERE a.fi_map=?1 AND a.id_x_coord=?2 AND a.id_y_coord=?3`, j.world, a.x, a.y, race, j.season).
			Scan(&a.terrain, &a.region, &a.wilderness, &a.sight, &a.weather, &a.en, &a.de, &a.enIn, &a.deIn, &a.simple, &a.speed)
		if err != nil {
			return err
		}
		if j.party != nil {
			a.speeds[race] = a.speed
		}
	}
	return nil
}
