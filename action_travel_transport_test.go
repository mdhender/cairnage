// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

const transportFixture = walkingFixture + `
 UPDATE tfix_terrain_type SET di_movement_cost=0;
 INSERT INTO tfix_travel_mode(id_travel_mode,db_aerial,db_aquatic,db_ignore_terrain_costs) VALUES(2,1,0,1),(3,0,1,0),(4,0,1,0);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(9071,'No route','Kein Weg');`

func TestTransportPersonalMounts(t *testing.T) {
	// A 75 kg rider on one mount loses 3.5 categories to overload, so
	// walking (2) wins. With two mounts there is no overload. The mounted
	// passenger's physical scouting is zero: category 4 minus .5 for guiding.
	for _, tc := range []struct{ name, extra, want string }{
		{"one", `INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,901,1);`, "0.600000"},
		{"two", `INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,901,2);`, "0.762159"},
		{"not equipped", `INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,901,2); UPDATE tkey_character SET fi_current_equipment=0,fi_travel_equipment=0 WHERE id_character=21;`, "0.600000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, transportFixture+`
 UPDATE tfix_travel_mode SET dn_overload_per_speed_penalty=4 WHERE id_travel_mode=1;
 INSERT INTO tkey_item(id_item,dn_weight,fi_travel_mode,di_travel_speed,dn_carrying_capacity) VALUES(901,400,1,4,40);
 INSERT INTO tdta_equipment(id_equipment,fi_mount) VALUES(1,901);
 UPDATE tkey_character SET fi_current_equipment=1,fi_travel_equipment=1 WHERE id_character=21;`+tc.extra)
			o := executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','3')`}
			if r := travelDay(t, s, &o); r.status != 7 || r.actor.x != 4 {
				t.Fatalf("%+v", r)
			}
			checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, tc.want)
		})
	}
}

func TestTransportParty(t *testing.T) {
	// Shared stores do not equip the slow walker. A personal mount does.
	// Five soldiers on foot travel at 0; their mounts get a +1 type bonus.
	const soldiers = `UPDATE tkey_map SET dn_area_size=10;
 UPDATE tkey_soldier_unit SET fi_group=31,dn_freshness=1,dn_time_left=1;
 UPDATE tkey_soldier_type SET fi_mount=901,di_mounted_speed_bonus=1,di_foot_speed_bonus=-2;
 UPDATE tkey_item SET di_travel_speed=0 WHERE id_item=901;`
	for _, tc := range []struct{ name, extra, want string }{
		{"personal", `INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(22,901,1);`, "0.571189"},
		{"shared", `INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount) VALUES(31,901,2);`, "0.393569"},
		{"soldiers on foot", soldiers, "0.513750"},
		{"soldiers mounted", soldiers + `UPDATE tkey_soldier_unit SET db_travel_mounted=1;`, "0.656169"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, partyFixture+`
 INSERT INTO tkey_item(id_item,dn_weight,fi_travel_mode,di_travel_speed,dn_carrying_capacity) VALUES(901,400,1,4,100);
 INSERT INTO tdta_equipment(id_equipment,fi_mount) VALUES(1,901);
 UPDATE tkey_character SET fi_current_equipment=1,fi_travel_equipment=1 WHERE id_character=22;`+tc.extra)
			o := executionOrder{position: 11, code: "MOV", line: `myr_MOVe('g#31','3')`}
			if r := travelDay(t, s, &o); r.status != 7 || r.actor.x != 4 {
				t.Fatalf("%+v", r)
			}
			checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, tc.want)
		})
	}
}

func TestTransportGroupSail(t *testing.T) {
	// Both people become passengers. Two boats carry 150 kg using 200 kg
	// combined capacity. Half condition costs 2 categories. With no physical
	// leadership or guide skill, total speed is 4 - .5 - log10(2)/.5002
	// (each leadership skill still gets the .0001 attribute floor).
	s := restSimulation(t, partyFixture+`
 UPDATE tfix_terrain_type SET fi_terrain_type_category=2;
 INSERT INTO tfix_travel_mode(id_travel_mode,db_aquatic,dn_overload_per_speed_penalty) VALUES(3,1,2);
 INSERT INTO tkey_item(id_item,dn_weight,fi_travel_mode,di_travel_speed,dn_carrying_capacity) VALUES(901,400,3,6,100);
 INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount,dn_item_condition) VALUES(31,901,2,.5);`)
	o := executionOrder{position: 11, code: "MOV", line: `myr_MOVe('g#31','3',,3,True)`}
	if r := travelDay(t, s, &o); r.status != 7 || r.actor.x != 4 {
		t.Fatalf("%+v", r)
	}
	checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.706998")
}

func TestTransportRiverEdge(t *testing.T) {
	// From the northeast corner to the east exit, take 10 km of frozen
	// river at category 6, then 10 km on land at category 2. Without a
	// landing the walker must go via the center instead.
	for _, tc := range []struct{ landing, left string }{{"1", "0.750000"}, {"0", "0.317157"}} {
		s := restSimulation(t, transportFixture+`
 UPDATE tkey_plane SET dn_chaos_level=-1;
 INSERT INTO tfix_skill(id_skill) VALUES(7);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dn_effective_skill_level) VALUES(21,7,6);
 INSERT INTO tfix_terrain_type(id_terrain_type) VALUES(10);
 INSERT INTO trel_race_terrain_speed_bonus(fi_race,fi_travel_mode,fi_terrain_type,di_speed_bonus) VALUES(1,1,10,4);
 UPDATE tkey_character SET dy_move_direction=2,dy_soul_move_direction=2,dy_half_axis=2,dy_soul_half_axis=2,dd_traverse_point=1,dd_soul_traverse_point=1 WHERE id_character=21;
 UPDATE tkey_area SET dy_river_sides=2,dy_fords=4,dy_roads=64,db_landing_possible=`+tc.landing+` WHERE id_x_coord=3;`)
		o := executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','3')`}
		if r := travelDay(t, s, &o); r.status != 7 || r.actor.x != 4 {
			t.Fatalf("%+v", r)
		}
		checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, tc.left)
		checkValue(t, s.db, `SELECT printf('%d %d %d %d',dy_river_sides,dy_fords,dy_roads,db_landing_possible) FROM tdta_report_area_explored WHERE fi_area_x_coord=3`, "2 4 64 "+tc.landing)
	}
}

func TestTransportModes(t *testing.T) {
	const water = `UPDATE tfix_terrain_type SET fi_terrain_type_category=2;`
	for _, tc := range []struct{ name, extra, args, want string }{
		{"fastest on land", "", "", "0.800000"},
		{"flight ignores road and terrain", `UPDATE tkey_area SET dy_roads=68; UPDATE tfix_terrain_type SET di_movement_cost=-2;`, ",,2,True", "0.800000"},
		{"bad weather changes fastest", `UPDATE tfix_travel_mode SET dn_bad_weather_threshold=.8,dn_bad_weather_speed_bonus=-4 WHERE id_travel_mode=2;`, "", "0.700000"},
		{"prefer walk", "", ",,1", "0.600000"},
		{"prefer swim on land", "", ",,4", "0.800000"},
		{"enforce swim on land", "", ",,4,True", ""},
		{"fastest on water", water, "", "0.900000"},
		{"prefer flight on water", water, ",,2", "0.800000"},
		{"enforce missing sail", water, ",,3,True", ""},
		{"solo zero capacity", `INSERT INTO tkey_item(id_item,dn_weight,fi_travel_mode) VALUES(901,400,1); INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,901,1);`, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, transportFixture+`INSERT INTO trel_race_travel_speed VALUES(1,2,4),(1,4,6);`+tc.extra)
			o := executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','3'` + tc.args + `)`}
			r := travelDay(t, s, &o)
			if tc.want == "" {
				// Movement_Main: no completed step, with time remaining.
				if r.status != 5 {
					t.Fatalf("%+v", r)
				}
				checkValue(t, s.db, `SELECT fi_body_x_coord FROM tkey_character WHERE id_character=21`, "3")
				return
			}
			if r.status != 7 || r.actor.x != 4 {
				t.Fatalf("%+v", r)
			}
			checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, tc.want)
		})
	}
}
