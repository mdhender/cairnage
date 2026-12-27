// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A 40 km area doubles every leg of walkingFixture: from the center of
// (3,8) to its east edge takes .5 travel days at category 2, crossing
// (4,8) at category 0 takes 2 days and (5,8) is category 2 again.
const travelFixture = walkingFixture + `
 UPDATE tkey_map SET dn_area_size=40;
 INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord,fi_terrain_type,fi_region,dn_current_weather) VALUES(1,5,8,2,1,1);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (913,'<#1> does not know the way','<#1> kennt den Weg nicht'),(914,'<#1> is already there','<#1> ist schon da'),
 (9068,'<#1> cannot go <#2>','<#1> kann nicht nach <#2>'),(9073,'<#1> stopped before <#2>','<#1> hielt vor <#2>'),
 (9079,'<#1>: no direction <#2>','<#1>: keine Richtung <#2>'),
 (9080,'<#1> would not go <#2> into <#3> (<#4>)','<#1> <#2> <#3> <#5>'),(9081,'<#1> would not go <#2> into <#3> (<#4>)','<#1> <#2> <#3> <#5>');`

// travelState is position, half-axis, traverse point, move direction,
// moving flag, time left and selected speed.
const travelState = `SELECT printf('%d/%d %d %g %d %d %.6f %d',fi_body_x_coord,fi_body_y_coord,dy_half_axis,dd_traverse_point,dy_move_direction,db_currently_moving,dn_time_left,di_speed_selected)
 FROM tkey_character WHERE id_character=21 AND (fi_soul_map,fi_soul_x_coord,fi_soul_y_coord,dy_soul_half_axis,dd_soul_traverse_point,db_soul_currently_moving,di_soul_speed_selected)
 =(fi_body_map,fi_body_x_coord,fi_body_y_coord,dy_half_axis,dd_traverse_point,db_currently_moving,di_speed_selected)`

const travelRow = `SELECT coalesce(group_concat(printf('%s %d %d %d %s %s %s %d %d %d',coalesce(ds_step_directions,'-'),fi_order_to_be_executed,fi_travel_report,di_minimum_speed,
 fi_travel_mode,ds_night_travel,ds_prefer_downstream,db_enforce_travel_mode,db_use_roads,db_pay_tolls)),'none') FROM tdta_movement WHERE fi_character=21 AND fi_group=0`

const travelExplored = `SELECT group_concat(fi_area_x_coord||'/'||fi_area_y_coord||'@'||id_module_date,' ') FROM tdta_report_area_explored`

// travelDay runs one day of an order with a fresh working day and returns
// the result with the report carried over as the scheduler does.
func travelDay(t *testing.T, s *simulation, o *executionOrder) orderResult {
	t.Helper()
	if _, err := s.db.ExecContext(t.Context(), `UPDATE tkey_character SET dn_time_left=1 WHERE id_character=21`); err != nil {
		t.Fatal(err)
	}
	r, err := s.executeAction(t.Context(), *o)
	if err != nil {
		t.Fatalf("day %d: %+v: %v", s.date, r, err)
	}
	o.report = r.report
	s.date++
	return r
}

func reportText(t *testing.T, s *simulation, report int) string {
	t.Helper()
	var text string
	if err := s.db.QueryRow(`SELECT coalesce(dm_text,'') FROM tdta_report WHERE id_report=?`, report).Scan(&text); err != nil {
		t.Fatal(err)
	}
	return text
}

// The same destination by direction string, coordinates and map
// coordinates. Day 1 reaches the east edge of (3,8) after .5 days and gets
// halfway to the center of (4,8). Day 2 finishes that half (.5 days) and
// gets halfway to the east edge. Day 3 reaches the edge in .5 days and the
// center of (5,8) in another .5. Every day charges .8 working days.
func TestActionTravelAcrossDays(t *testing.T) {
	for _, tc := range []struct{ code, line string }{
		{"MOV", `myr_MOVe('c#21','33')`},
		{"MOVT", `myr_MOVe_To('c#21','5/8')`},
		{"MOVT", `myr_MOVe_To('c#21','(1/5/8)')`},
	} {
		t.Run(tc.line, func(t *testing.T) {
			s := restSimulation(t, travelFixture)
			o := executionOrder{position: 11, code: tc.code, line: tc.line}
			days := []struct {
				status       int
				state, steps string
			}{
				{4, "4/8 7 0.5 7 1 0.200000 0", "3 0 1 -10 0 Null Null 0 1 1"},
				{4, "4/8 3 0.5 3 1 0.200000 0", "3 0 1 -10 0 Null Null 0 1 1"},
				{7, "5/8 1 0 1 0 0.200000 -10", "none"},
			}
			for i, want := range days {
				r := travelDay(t, s, &o)
				if r.status != want.status || r.report != 1 || r.actor.x != []int{4, 4, 5}[i] {
					t.Fatalf("day %d: %+v", i+1, r)
				}
				checkValue(t, s.db, travelState, want.state)
				checkValue(t, s.db, travelRow, want.steps)
			}
			checkValue(t, s.db, travelExplored, "3/8@13 4/8@13 5/8@15")
			// Area_Sightings runs again on every day spent in (4,8).
			checkValue(t, s.db, `SELECT group_concat(id_module_date) FROM tdta_report_area_sighting WHERE id_game_object_sighted=42`, "13,14,15")
			text := reportText(t, s, 1)
			for _, want := range []string{"13th of 1 0: D'Arcy set out.", "stopped for the day near (4,8) and will travel on.",
				"14th of 1 0: D'Arcy traveled on.", "15th of 1 0: D'Arcy traveled on.", "D'Arcy walked to (5,8)."} {
				if !strings.Contains(text, want) {
					t.Errorf("report lacks %q:\n%s", want, text)
				}
			}
			checkValue(t, s.db, `SELECT count(*) FROM trel_report_x_character WHERE fi_report=1 AND fi_character=21`, "1")
		})
	}
}

// A journey resumes from the database alone: the checkpoint copy taken
// after day 1 continues exactly like the original.
func TestActionTravelCheckpoint(t *testing.T) {
	s := restSimulation(t, travelFixture)
	o := executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','33')`}
	if r := travelDay(t, s, &o); r.status != 4 {
		t.Fatalf("day 1: %+v", r)
	}
	path := filepath.Join(t.TempDir(), "checkpoint.db")
	if _, err := s.db.ExecContext(t.Context(), `VACUUM INTO ?`, path); err != nil {
		t.Fatal(err)
	}
	db, err := OpenDatabase(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	resumed := &simulation{db: db, scenario: 4, game: 7, simulationDay: simulationDay{date: s.date, random: rand.New(rand.NewPCG(9, 9))}}
	for _, sim := range []*simulation{s, resumed} {
		for _, want := range []int{4, 7} {
			if r := travelDay(t, sim, &o); r.status != want {
				t.Fatalf("resumed day: %+v", r)
			}
		}
		checkValue(t, sim.db, travelState, "5/8 1 0 1 0 0.200000 -10")
		checkValue(t, sim.db, travelExplored, "3/8@13 4/8@13 5/8@15")
	}
}

const partyFixture = travelFixture + `
 INSERT INTO tkey_character(id_character,fi_body_map,fi_soul_map) VALUES(0,1,1);
 UPDATE tkey_character SET fi_group=31,fi_soul_in_group=31,fi_body_map=0,fi_soul_map=0,fi_body_x_coord=0,fi_body_y_coord=0,
 fi_soul_x_coord=0,fi_soul_y_coord=0,dd_current_freshness=1 WHERE id_character IN (21,22);
 UPDATE tkey_group SET fi_parent_group=0,fi_map=1,fi_x_coord=3,fi_y_coord=8 WHERE id_group=32;
 INSERT INTO tkey_race(id_race,dn_constitution) VALUES(2,3);
 INSERT INTO trel_race_travel_speed VALUES(2,1,1);
 UPDATE tkey_character SET fi_race=2 WHERE id_character=22;
 INSERT INTO tfix_special_ability(id_special_ability) VALUES(6);
 INSERT INTO tfix_skill(id_skill) VALUES(7),(18),(43);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dn_effective_skill_level) VALUES(21,18,1.5),(21,43,1.5);
 UPDATE tkey_map SET dn_area_size=20;
 UPDATE tfix_terrain_type SET di_movement_cost=0 WHERE id_terrain_type=3;`

// The slower member sets category 1. The leader offsets the guide penalty
// and reduces the size penalty to log10(2)/1.5, giving 26.38388 km/day.
func TestPartyTravelCheckpoint(t *testing.T) {
	for _, o := range []executionOrder{
		{position: 11, code: "MOV", line: `myr_MOVe('g#31','33')`},
		{position: 11, code: "MOVT", line: `myr_MOVe_To('g#Watch','5/8')`},
	} {
		t.Run(o.code, func(t *testing.T) {
			s := restSimulation(t, partyFixture)
			const state = `SELECT printf('%d/%d %d %.6f %d %d',fi_x_coord,fi_y_coord,dy_half_axis,dd_traverse_point,db_currently_moving,di_speed_selected) FROM tkey_group WHERE id_group=31`
			const members = `SELECT group_concat(printf('%.6f',dn_time_left) ORDER BY id_character) FROM tkey_character WHERE fi_group=31 AND fi_soul_in_group=31 AND fi_body_map=0 AND fi_soul_map=0 AND NOT db_currently_moving AND NOT db_soul_currently_moving`
			if r := travelDay(t, s, &o); r.status != 4 {
				t.Fatalf("%+v: %s", r, reportText(t, s, r.report))
			}
			checkValue(t, s.db, state, "4/8 3 0.638388 1 1")
			checkValue(t, s.db, members, "0.200000,0.200000")
			checkValue(t, s.db, `SELECT ds_step_directions FROM tdta_movement JOIN trel_report_x_group USING(fi_group) WHERE fi_travel_report=fi_report AND fi_group=31 AND fi_character=0`, "3")
			path := filepath.Join(t.TempDir(), "party.db")
			if _, err := s.db.Exec(`VACUUM INTO ?`, path); err != nil {
				t.Fatal(err)
			}
			db, err := OpenDatabase(t.Context(), path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			resumed := &simulation{db: db, scenario: 4, game: 7, simulationDay: simulationDay{date: s.date, random: rand.New(rand.NewPCG(9, 9))}}
			for _, sim := range []*simulation{s, resumed} {
				if _, err := sim.db.Exec(`UPDATE tkey_character SET dn_time_left=1 WHERE id_character=22`); err != nil {
					t.Fatal(err)
				}
				if r := travelDay(t, sim, &o); r.status != 7 || r.actor.x != 5 {
					t.Fatalf("%+v", r)
				}
				checkValue(t, sim.db, state, "5/8 1 0.000000 0 -10")
				checkValue(t, sim.db, members, "0.587138,0.587138")
				checkValue(t, sim.db, `SELECT count(*) FROM tdta_movement`, "0")
				checkValue(t, sim.db, travelExplored, "3/8@13 4/8@13 5/8@14")
			}
		})
	}
}

func TestPartyTravelSubgroup(t *testing.T) {
	// Five guards at category 0 set the pace for seven people. The unit
	// starts with .7 days; everyone spends .48625 working days once.
	s := restSimulation(t, partyFixture+`
 UPDATE tkey_map SET dn_area_size=10;
 UPDATE tkey_group SET fi_parent_group=31,fi_map=0,fi_x_coord=0,fi_y_coord=0 WHERE id_group=32;
 UPDATE tkey_character SET fi_group=32,fi_soul_in_group=32 WHERE id_character=22;
 UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_body_map=1,fi_soul_map=1 WHERE id_character=23;
 UPDATE tkey_soldier_type SET di_foot_speed_bonus=-2;
 UPDATE tkey_soldier_unit SET dn_freshness=1,dn_time_left=.7;`)
	r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "MOV", line: `myr_MOVe('g#31','3')`})
	if err != nil || r.status != 7 || r.actor.x != 4 {
		t.Fatalf("%+v: %v", r, err)
	}
	checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_soldier_unit WHERE fi_group=32`, "0.213750")
	checkValue(t, s.db, `SELECT group_concat(printf('%d:%.6f',fi_group,dn_time_left) ORDER BY id_character) FROM tkey_character WHERE id_character>0 AND fi_group=fi_soul_in_group`, "31:0.513750,32:0.513750,0:1.000000")
	checkValue(t, s.db, `SELECT count(*) FROM tkey_group WHERE id_group=32 AND fi_parent_group=31 AND fi_map=0 AND NOT db_currently_moving`, "1")
}

func TestPartyTravelLoad(t *testing.T) {
	// Two walkers share capacity 42. At twice capacity, the speed penalty
	// is 1 and encumbrance halves scouting and both leadership skills.
	// The same item in group stores contributes no weight (#129).
	for _, tc := range []struct{ name, stack, want string }{
		{"personal", `INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(22,901,1);`, "0.515830"},
		{"stores", `INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount) VALUES(31,901,1);`, "0.696785"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, partyFixture+`
 UPDATE tkey_map SET dn_area_size=10;
 UPDATE tfix_travel_mode SET dn_overload_per_speed_penalty=1 WHERE id_travel_mode=1;
 INSERT INTO tkey_item(id_item,dn_weight) VALUES(901,84);`+tc.stack)
			r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "MOV", line: `myr_MOVe('g#31','3')`})
			if err != nil || r.status != 7 {
				t.Fatalf("%+v: %v", r, err)
			}
			checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, tc.want)
		})
	}
}

func TestPartyTravelRefusal(t *testing.T) {
	for _, tc := range []struct {
		name        string
		position    int
		extra, want string
	}{
		{"wrong owner", 12, "", "0 1.000000,1.000000"},
		{"map edge", 11, `UPDATE tkey_map SET dl_max_x=3;`, "0 1.000000,1.000000"},
		{"minimum speed", 11, "", "1 0.696785,0.696785"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, partyFixture+tc.extra)
			r, err := s.executeAction(t.Context(), executionOrder{position: tc.position, code: "MOV", line: `myr_MOVe('g#31','3',3)`})
			if err != nil || r.status != 2 || r.report == 0 {
				t.Fatalf("%+v: %v", r, err)
			}
			checkValue(t, s.db, `SELECT printf('%g ',dd_traverse_point)||(SELECT group_concat(printf('%.6f',dn_time_left)) FROM tkey_character WHERE fi_group=31) FROM tkey_group WHERE id_group=31 AND fi_x_coord=3 AND NOT db_currently_moving`, tc.want)
			checkValue(t, s.db, `SELECT count(*) FROM tdta_movement`, "0")
		})
	}
}

// The road adds one category. On the first day the party covers 37.3124
// instead of 26.3839 km. Refusing tolls changes neither speed nor money.
func TestPartyRoadAcrossDays(t *testing.T) {
	for _, tc := range []struct{ name, line, first, row, time string }{
		{"default", `myr_MOVe('g#31','33')`, "5/7 0.268756 2", "- 1 1", "0.942377"},
		{"no tolls", `myr_MOVe('g#31','33',,,,,,,True,False)`, "5/7 0.268756 2", "- 1 0", "0.942377"},
		{"avoid", `myr_MOVe('g#31','33',,,,,,,False,False)`, "4/3 0.638388 1", "3 0 0", "0.587138"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, partyFixture+`
 UPDATE tkey_area SET dy_roads=iif(id_x_coord=3,4,64);
 INSERT INTO tkey_item(id_item,dn_weight,db_money,dn_money_value) VALUES(905,1,1,1);
 INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount) VALUES(31,905,12);`)
			o := executionOrder{position: 11, code: "MOV", line: tc.line}
			if r := travelDay(t, s, &o); r.status != 4 || !strings.Contains(reportText(t, s, r.report), "followed the road east") {
				t.Fatalf("%+v", r)
			}
			checkValue(t, s.db, `SELECT printf('%d/%d %.6f %d',fi_x_coord,dy_half_axis,dd_traverse_point,di_speed_selected) FROM tkey_group WHERE id_group=31`, tc.first)
			checkValue(t, s.db, `SELECT printf('%s %d %d',coalesce(ds_step_directions,'-'),db_use_roads,db_pay_tolls) FROM tdta_movement WHERE fi_group=31`, tc.row)
			if _, err := s.db.Exec(`UPDATE tkey_character SET dn_time_left=1 WHERE id_character=22`); err != nil {
				t.Fatal(err)
			}
			if r := travelDay(t, s, &o); r.status != 7 || r.actor.x != 5 {
				t.Fatalf("%+v", r)
			}
			checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=22`, tc.time)
			checkValue(t, s.db, `SELECT dl_amount FROM trel_group_x_item WHERE fi_group=31 AND fi_item=905`, "12")
		})
	}
}

func TestTravelCrossings(t *testing.T) {
	// A west bank triggers the speed check even on identical terrain.
	// A ford neither overrides a refusal nor is required to cross (#133).
	for _, tc := range []struct {
		name, extra, line, state string
		status                   int
	}{
		{"no ford", "", `myr_MOVe('c#21','3',4)`, "4/8 1 0 1 0 0.600000 -10", 7},
		{"ford", `UPDATE tkey_area SET dy_fords=64 WHERE id_x_coord=4;`, `myr_MOVe('c#21','3',5)`, "3/8 3 1 3 0 0.800000 -10", 2},
		{"wrong bank", `UPDATE tkey_area SET dy_river_sides=1 WHERE id_x_coord=4;`, `myr_MOVe('c#21','3',5)`, "4/8 1 0 1 0 0.600000 -10", 7},
		{"special letter", "", `myr_MOVe('c#21','p')`, "3/8 1 0 1 0 1.000000 -10", 2},
		{"unknown mode", "", `myr_MOVe('c#21','3',,99)`, "3/8 1 0 1 0 1.000000 -10", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, travelFixture+`
 UPDATE tkey_map SET dn_area_size=20;
 UPDATE tkey_area SET fi_terrain_type=2,dy_river_sides=8 WHERE id_x_coord=4;
 INSERT INTO trel_area_special_connection(fi_area1_x_coord,fi_area1_y_coord,fi_area2_x_coord,fi_area2_y_coord) VALUES(3,8,5,8);`+tc.extra)
			o := executionOrder{position: 11, code: "MOV", line: tc.line}
			if r := travelDay(t, s, &o); r.status != tc.status {
				t.Fatalf("%+v", r)
			}
			checkValue(t, s.db, travelState, tc.state)
			checkValue(t, s.db, travelRow, "none")
			checkValue(t, s.db, `SELECT dn_today_passages FROM trel_area_special_connection`, "0")
		})
	}
}

// A route through unported terrain is refused before anyone moves; on a
// later day the journey ends instead of continuing.
func TestActionTravelBlockedRoute(t *testing.T) {
	const fixture = travelFixture + `INSERT INTO tfix_terrain_type(id_terrain_type,db_current) VALUES(16,1);`
	const current = `UPDATE tkey_area SET fi_terrain_type=16 WHERE id_x_coord=5;`
	s := restSimulation(t, fixture+current)
	o := executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','33')`}
	r := travelDay(t, s, &o)
	if r.status != 2 || r.report == 0 || !strings.Contains(reportText(t, s, r.report), "reaches (5,8)") {
		t.Fatalf("first day: %+v", r)
	}
	checkValue(t, s.db, travelState, "3/8 1 0 1 0 1.000000 -10")
	checkValue(t, s.db, travelRow, "none")

	s = restSimulation(t, fixture)
	o = executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','33')`}
	if r := travelDay(t, s, &o); r.status != 4 {
		t.Fatalf("day 1: %+v", r)
	}
	if _, err := s.db.Exec(current); err != nil {
		t.Fatal(err)
	}
	r = travelDay(t, s, &o)
	if r.status != 2 || r.report != 1 || !strings.Contains(reportText(t, s, 1), "reaches (5,8)") {
		t.Fatalf("day 2: %+v", r)
	}
	checkValue(t, s.db, travelState, "4/8 7 0.5 7 0 1.000000 -10")
	checkValue(t, s.db, travelRow, "none")
}

// Failures after the first step keep the progress and charge the time
// used: .25 days to the east edge of (3,8), leaving .75 + .25 travel days.
func TestActionTravelStopsAfterStep(t *testing.T) {
	for _, tc := range []struct {
		name, extra, text string
		status            int
	}{
		{"map edge", `UPDATE tkey_map SET dl_max_x=4;`, "D'Arcy cannot go east", 2},
		{"missing area", ``, "Area or walking data is missing.", 1},
		{"bad digit", ``, "D'Arcy: no direction x", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, strings.Replace(travelFixture, "dn_area_size=40", "dn_area_size=20", 1)+`DELETE FROM tkey_area WHERE id_x_coord=5;`+tc.extra)
			line := `myr_MOVe('c#21','33')`
			if tc.name == "bad digit" {
				line = `myr_MOVe('c#21','3x3')`
			}
			o := executionOrder{position: 11, code: "MOV", line: line}
			r := travelDay(t, s, &o)
			if r.status != tc.status || r.actor.x != 4 || !strings.Contains(reportText(t, s, r.report), tc.text) {
				t.Fatalf("%+v\n%s", r, reportText(t, s, r.report))
			}
			checkValue(t, s.db, travelState, "4/8 7 1 3 0 0.800000 -10")
			checkValue(t, s.db, travelRow, "none")
		})
	}
}

// Minimum speed 3 refuses category 0 (0 < 3 - 2) at the area switch with
// the "minimum speed" variant of texts 9080/9081.
func TestActionTravelMinimumSpeed(t *testing.T) {
	s := restSimulation(t, strings.Replace(travelFixture, "dn_area_size=40", "dn_area_size=20", 1))
	o := executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','3',3)`}
	r := travelDay(t, s, &o)
	text := reportText(t, s, r.report)
	if r.status != 2 || !strings.Contains(text, "D'Arcy would not go east into  (2)") || !strings.Contains(text, "stopped before 4/8") {
		t.Fatalf("%+v\n%s", r, text)
	}
	checkValue(t, s.db, travelState, "3/8 3 1 3 0 0.800000 -10")
	checkValue(t, s.db, travelRow, "none")
}

func TestActionTravelWrongOwner(t *testing.T) {
	s := restSimulation(t, travelFixture)
	for _, o := range []executionOrder{{position: 12, code: "MOV", line: `myr_MOVe('c#21','33')`}, {position: 12, code: "MOVT", line: `myr_MOVe_To('c#21','5/8')`}} {
		r, err := s.executeAction(t.Context(), o)
		if err != nil || r.status != 2 || !strings.Contains(reportText(t, s, r.report), "Not yours: D'Arcy") {
			t.Fatalf("%s: %+v %v", o.line, r, err)
		}
	}
	checkValue(t, s.db, travelState, "3/8 1 0 1 0 1.000000 -10")
	checkValue(t, s.db, travelRow, "none")
}

func TestActionTravelTargets(t *testing.T) {
	for _, tc := range []struct {
		target, text string
		status       int
	}{
		{"3/8", "D'Arcy is already there", 7},
		{"g#31", "D'Arcy is already there", 7},
		{"c#22", "D'Arcy is already there", 7},
		{"2/5/8", "The  does not know the way", 2},
		{"x#5", "MOVT supports coordinates", 2},
	} {
		t.Run(tc.target, func(t *testing.T) {
			s := restSimulation(t, travelFixture+`INSERT INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(99,'x');`)
			o := executionOrder{position: 11, code: "MOVT", line: `myr_MOVe_To('c#21','` + tc.target + `')`}
			r := travelDay(t, s, &o)
			if r.status != tc.status || !strings.Contains(reportText(t, s, r.report), tc.text) {
				t.Fatalf("%+v\n%s", r, reportText(t, s, r.report))
			}
			// Myr_MOVe_To charges d_current_day - d_days: nothing.
			checkValue(t, s.db, travelState, "3/8 1 0 1 0 1.000000 -10")
			checkValue(t, s.db, travelRow, "none")
		})
	}
}

// Worn armor with hindrance .5 costs 2 categories and halves physical
// scouting: (3,8) is category -.25 and (4,8) -2.25. The 2 kg armor counts
// half. Center to edge takes .5*2^.125 = .545254 days; the remaining
// .454746 cover .417004 of the 1.090508 days to the center of (4,8).
func TestActionTravelEquipped(t *testing.T) {
	s := restSimulation(t, walkingFixture+`
 INSERT INTO tfix_armor_type(id_armor_type,dn_hindrance_factor) VALUES(1,.5);
 INSERT INTO tfix_body_zone(id_body_zone,dn_hindrance_weighting) VALUES(1,1);
 INSERT INTO tkey_item(id_item,dn_weight,db_equip,fi_body_zone,fi_armor_protection_type,fi_armor_hindrance_type) VALUES(900,2,1,1,1,1);
 INSERT INTO tdta_equipment(id_equipment) VALUES(1);
 INSERT INTO trel_equipment_x_item_worn(fi_equipment,fi_item,fi_body_zone,dl_amount) VALUES(1,900,1,1);
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,900,1);
 UPDATE tkey_character SET fi_travel_equipment=1,fi_current_equipment=1 WHERE id_character=21;`)
	o := executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','3')`}
	if r := travelDay(t, s, &o); r.status != 4 {
		t.Fatalf("%+v", r)
	}
	checkValue(t, s.db, `SELECT printf('%d/%d %d %.6f %d %.6f',fi_body_x_coord,fi_body_y_coord,dy_half_axis,dd_traverse_point,di_speed_selected,dn_time_left) FROM tkey_character WHERE id_character=21`,
		"4/8 7 0.582996 -2 0.200000")
}

// 42 kg on strength 3 (capacity 21) is a relative overload of 2: the
// penalty .5 per unit and encumbrance .5 on scouting give categories 1.25
// and -.75, so .5*2^-.625 + .5*2^.375 = .972630 travel days.
func TestActionTravelOverload(t *testing.T) {
	s := restSimulation(t, walkingFixture+`
 UPDATE tfix_travel_mode SET dn_overload_per_speed_penalty=.5 WHERE id_travel_mode=1;
 INSERT INTO tkey_item(id_item,dn_weight) VALUES(901,42);
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,901,1);`)
	o := executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','3')`}
	if r := travelDay(t, s, &o); r.status != 7 {
		t.Fatalf("%+v", r)
	}
	checkValue(t, s.db, travelState, "4/8 1 0 1 0 0.221896 -10")
}

func TestActionTravelUnsupported(t *testing.T) {
	for _, tc := range []struct{ line, extra, text string }{
		{`myr_MOVe('c#21','3',,,,False)`, ``, "Refusing night travel"},
		{`myr_MOVe('c#21','3')`, `UPDATE tkey_character SET db_hospitalized=1 WHERE id_character=21;`, "cannot travel while"},
	} {
		s := restSimulation(t, travelFixture+tc.extra)
		o := executionOrder{position: 11, code: "MOV", line: tc.line}
		r := travelDay(t, s, &o)
		if r.status != 2 || !strings.Contains(reportText(t, s, r.report), tc.text) {
			t.Fatalf("%s: %+v\n%s", tc.line, r, reportText(t, s, r.report))
		}
		checkValue(t, s.db, `SELECT count(*) FROM tdta_movement`, "0")
	}
}

// Read_From_Record assigns Null fields to typed variables: a system error
// that deletes the record.
func TestActionTravelUnreadableRecord(t *testing.T) {
	s := restSimulation(t, travelFixture+`INSERT INTO tdta_movement(fi_character) VALUES(21);`)
	r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','3')`})
	if err != nil || r.status != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT count(*) FROM tdta_movement`, "0")
	checkValue(t, s.db, `SELECT ds_entry_text FROM tdta_simulation_log WHERE db_error AND ds_procedure='morg_player_order_code: myr_MOVe'`, "Invalid use of Null")
	checkValue(t, s.db, travelState, "3/8 1 0 1 0 1.000000 -10")
}

// Check_If_GOB_Doing_Movement compares the order's report ID with status 4
// (#113): a journey whose report is #4 can never continue.
func TestActionTravelReportFour(t *testing.T) {
	s := restSimulation(t, travelFixture+`
 INSERT INTO tdta_report(id_report) VALUES(4);
 UPDATE tdta_order_to_be_executed SET fi_execution_report=4 WHERE id_order_to_be_executed=0;
 INSERT INTO tdta_movement(fi_character,fi_order_to_be_executed,fi_travel_report,ds_step_directions,ds_night_travel,ds_prefer_downstream,ds_prefer_left_stream)
 VALUES(21,0,4,'3','Null','Null','Null');`)
	r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','3')`, report: 4})
	if err != nil || r.status != 2 || r.userError != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	checkValue(t, s.db, travelState, "3/8 1 0 1 0 1.000000 -10")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_movement`, "1")
	checkValue(t, s.db, `SELECT coalesce(dm_text,'') FROM tdta_report WHERE id_report=4`, "")
}

// Compile through execution over two simulated days. In 30 km areas at
// category 0 (race speed 1, scouting .5 minus 1.5 in the wilderness) the
// walk from the center of (3,8) to the center of (4,8) takes 1.5 travel
// days: day 13 ends a third of the way from the west edge of (4,8) to its
// center, day 14 needs .5 more days and leaves .6 working days.
func TestOfflineTravelDays(t *testing.T) {
	s := restSimulation(t, offlineFixture+`
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution) VALUES
 ('MOV','BEW','move','bewege','myr_MOVe',1,1,1,0,1,1),('MOVT','BEWZ','move_to','bewege_zu','myr_MOVe_To',1,1,1,0,1,1);
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5);
 UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=1,dl_move_cycle=1,dn_setup_location_knowledge_radius=0;
 UPDATE tkey_Mystic_Realms_position SET db_active=1,fi_main_character=24 WHERE id_position=12;
 INSERT INTO tkey_character(id_character,ds_first_name,fi_body_map,fi_body_x_coord,fi_body_y_coord,fi_soul_map,fi_soul_x_coord,fi_soul_y_coord,
 cf_physical_game,cf_ordering_game,dn_constitution,fi_controlling_character) VALUES(24,'Scout',1,3,8,1,3,8,7,7,6,0),(25,'Walker',1,3,8,1,3,8,7,7,6,24);
 UPDATE tkey_race SET dn_food_consumption_factor=0;
 INSERT INTO tfix_terrain_type(id_terrain_type,ds_terrain_type_name,dn_sight_range) VALUES(1,'Meadow',30);
 UPDATE tkey_area SET fi_terrain_type=1,dn_current_weather=1;
 UPDATE tkey_map SET dn_area_size=30;
 INSERT INTO tfix_skill(id_skill,db_allow_amateur_level) VALUES(37,1);
 INSERT INTO tfix_travel_mode(id_travel_mode) VALUES(0),(1);
 INSERT INTO tkey_group(id_group,fi_map) VALUES(0,1);
 INSERT INTO trel_race_travel_speed VALUES(1,1,1);`)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	inbox := writeMoves(t, map[string]string{"walk.txt": "begin_Mys(7,12,second,32,Quartz)\nmove(c#24,\"3\")\nmove_to(c#25,\"4/8\")\nend_Mys()"})
	out := filepath.Join(t.TempDir(), "run")
	if err := RunOffline(t.Context(), source, inbox, out, 7, 2); err != nil {
		t.Fatal(err)
	}
	const state = `SELECT group_concat(printf('%d/%d %d %.6f %d %.6f',fi_body_x_coord,fi_body_y_coord,dy_half_axis,dd_traverse_point,db_currently_moving,dn_time_left),'|')
 FROM tkey_character WHERE id_character IN (24,25)`
	const orders = `SELECT group_concat(fi_order||':'||fi_order_execution_status,' ') FROM tdta_order_to_be_executed WHERE fi_position=12`
	const journeys = `SELECT coalesce(group_concat(fi_character||':'||coalesce(ds_step_directions,'-')||':'||(fi_order_to_be_executed=(SELECT id_order_to_be_executed
 FROM tdta_order_to_be_executed o WHERE o.fi_order=iif(fi_character=24,'MOV','MOVT'))),' '),'none') FROM tdta_movement`
	first := reopenCycle(t, filepath.Join(out, "cycle-1/after.db"))
	checkValue(t, first, state, "4/8 7 0.666667 1 0.200000|4/8 7 0.666667 1 0.200000")
	checkValue(t, first, orders, "MOV:4 MOVT:4")
	checkValue(t, first, journeys, "24:-:1 25:-:1")
	// The journey survives the day end and the next day's preparation.
	checkpoint := filepath.Join(out, "cycle-2/before.db")
	second := reopenCycle(t, checkpoint)
	checkValue(t, second, journeys, "24:-:1 25:-:1")
	checkValue(t, second, `SELECT group_concat(db_currently_moving) FROM tkey_character WHERE id_character IN (24,25)`, "1,1")
	world := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, world, state, "4/8 1 0.000000 0 0.600000|4/8 1 0.000000 0 0.600000")
	checkValue(t, world, orders, "MOV:7 MOVT:7")
	checkValue(t, world, journeys, "none")
	checkValue(t, world, `PRAGMA integrity_check`, "ok")
	checkValue(t, world, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
	data, err := os.ReadFile(filepath.Join(out, "cycle-1/reports/position-12.txt"))
	if err != nil || !strings.Contains(string(data), "Scout set out.") || !strings.Contains(string(data), "Walker stopped for the day near (4,8)") {
		t.Fatalf("cycle 1 report: %v\n%s", err, data)
	}
	// The continuation goes into the day-13 report, which Fill_Report_GOB_
	// Event_Table no longer selects on day 14 (#118).
	checkValue(t, world, `SELECT count(*) FROM tdta_report JOIN tdta_order_to_be_executed ON fi_execution_report=id_report
 WHERE tdta_report.dl_module_day=13 AND dm_text LIKE '%14th of 1 0: % traveled on.%walked to (4,8).'`, "2")
	if data, err = os.ReadFile(filepath.Join(out, "cycle-2/reports/position-12.txt")); err != nil || strings.Contains(string(data), "walked to") {
		t.Fatalf("cycle 2 report: %v\n%s", err, data)
	}
	// Restarting from the day-14 checkpoint without new moves finishes the
	// same journeys.
	again := filepath.Join(t.TempDir(), "again")
	if err := RunOffline(t.Context(), checkpoint, t.TempDir(), again, 7, 1); err != nil {
		t.Fatal(err)
	}
	resumed := reopenCycle(t, filepath.Join(again, "world.db"))
	checkValue(t, resumed, state, "4/8 1 0.000000 0 0.600000|4/8 1 0.000000 0 0.600000")
	checkValue(t, resumed, orders, "MOV:7 MOVT:7")
}
