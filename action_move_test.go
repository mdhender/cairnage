// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

const walkingFixture = `
 UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_body_map=1,fi_body_x_coord=3,fi_body_y_coord=8,
 fi_soul_map=1,fi_soul_x_coord=3,fi_soul_y_coord=8,dd_current_freshness=1,dn_time_left=1 WHERE id_character=21;
 UPDATE tkey_race SET dn_constitution=3 WHERE id_race=1;
 INSERT INTO tkey_text(id_text) VALUES(0);
 INSERT INTO tfix_climate_zone(id_climate_zone) VALUES(2);
 INSERT INTO tfix_coastal_form(id_coastal_form) VALUES(0),(1);
 INSERT INTO tkey_region(id_region) VALUES(1);
 INSERT INTO tfix_travel_mode(id_travel_mode) VALUES(0),(1);
 INSERT INTO tkey_group(id_group,fi_map) VALUES(0,1);
 INSERT INTO tdta_order_to_be_executed(id_order_to_be_executed,fi_order) VALUES(0,'REST');
 INSERT INTO trel_race_travel_speed VALUES(1,1,2);
 INSERT INTO tfix_skill(id_skill,db_allow_amateur_level) VALUES(37,1);
 INSERT INTO tfix_terrain_type(id_terrain_type,di_movement_cost,dn_sight_range) VALUES(2,0,1),(3,-2,20);
 INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord,fi_terrain_type,fi_region,dn_current_weather) VALUES(1,3,8,2,1,1),(1,4,8,3,1,.76),(1,2,7,2,1,1);
 INSERT INTO tfix_game_object(id_game_object) VALUES(8);
 INSERT INTO tkey_dungeon(id_dungeon,fi_map,fi_x_coord,fi_y_coord,ds_dungeon_name,ds_dungeon_name_german) VALUES(42,1,4,8,'Cave','Höhle');`

func TestActionMove(t *testing.T) {
	s := restSimulation(t, walkingFixture)
	r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','3')`})
	if err != nil || r.status != 7 || r.actor.x != 4 || r.actor.y != 8 || r.report == 0 || !r.executed {
		t.Fatalf("result %+v: %v", r, err)
	}
	// Scouting .5 offsets the lone guide penalty. 10 km at category 2
	// plus 10 km at category 0 uses .75 travel days = .60 working days.
	checkValue(t, s.db, `SELECT printf('%g',dn_time_left) FROM tkey_character WHERE id_character=21 AND fi_body_map=1 AND fi_body_x_coord=4 AND fi_body_y_coord=8
 AND fi_soul_map=1 AND fi_soul_x_coord=4 AND fi_soul_y_coord=8 AND dy_move_direction=1 AND dy_soul_move_direction=1 AND dd_traverse_point=0 AND dd_soul_traverse_point=0 AND dd_current_freshness=1`, "0.4")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report_area_explored JOIN tdta_report ON id_report=fi_report WHERE fi_player_position=11 AND fi_area_x_coord=4 AND fi_area_y_coord=8 AND fi_terrain_type=3 AND dn_current_weather=.8 AND id_module_date=13`, "1")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report_area_sighting JOIN tdta_report ON id_report=fi_report JOIN trel_report_x_character USING(fi_report)
 WHERE fi_character=21 AND fi_player_position=11 AND id_game_object_sighted=42 AND dm_text LIKE '%Cave%' AND dm_text_german LIKE '%Höhle%'`, "1")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_movement`, "0")
}

func TestActionMoveDiagonal(t *testing.T) {
	s := restSimulation(t, walkingFixture)
	r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','8')`})
	if err != nil || r.status != 7 || r.actor.x != 2 || r.actor.y != 7 {
		t.Fatalf("result %+v: %v", r, err)
	}
	checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.434315")
}

func TestActionMoveSightingOmitsDistance(t *testing.T) {
	// With chaos -1 Random_Roll is .5. The source omits the ByRef distance.
	s := restSimulation(t, walkingFixture+`UPDATE tkey_plane SET dn_chaos_level=-1;
 INSERT INTO tkey_dungeon(id_dungeon,fi_map,fi_x_coord,fi_y_coord,dn_hiddeness) VALUES(43,1,3,8,0);
 UPDATE tfix_terrain_type SET dn_sight_range=2 WHERE id_terrain_type=2;`)
	// Dungeon type factor .4: .4 * pi * 4 / 20 < .5, but adding
	// the actual half-axis term (2 * .5) would reveal the dungeon.
	r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','3')`})
	if err != nil || r.status != 7 {
		t.Fatalf("result %+v: %v", r, err)
	}
	checkValue(t, s.db, `SELECT group_concat(id_game_object_sighted) FROM tdta_report_area_sighting`, "42")
}

func TestActionMoveFailures(t *testing.T) {
	for _, tc := range []struct {
		name, dir, extra string
		status           int
	}{
		{"invalid", "9", "", 2}, {"map edge", "3", `UPDATE tkey_map SET dl_max_x=3;`, 2},
		{"missing area", "1", "", 1}, {"road", "3", `UPDATE tkey_area SET dy_roads=1 WHERE id_x_coord=4;`, 2},
		{"river", "3", `UPDATE tkey_area SET dy_river_sides=1 WHERE id_x_coord=3;`, 2},
		{"group", "3", `UPDATE tkey_character SET fi_group=31,fi_soul_in_group=31,fi_body_map=0,fi_soul_map=0 WHERE id_character=21;`, 2},
		{"standstill", "3", `UPDATE tkey_character SET dd_current_freshness=0 WHERE id_character=21;`, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, walkingFixture+tc.extra)
			r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','` + tc.dir + `')`})
			if err != nil || r.status != tc.status || r.report == 0 {
				t.Fatalf("result %+v: %v", r, err)
			}
			checkValue(t, s.db, `SELECT count(*) FROM tkey_character WHERE id_character=21 AND dn_time_left=1 AND fi_body_x_coord=3 AND fi_body_y_coord=8 AND fi_soul_x_coord=3 AND fi_soul_y_coord=8 AND dd_traverse_point=0`, "1")
			checkValue(t, s.db, `SELECT (SELECT count(*) FROM tdta_report_area_sighting)+count(*) FROM tdta_report_area_explored`, "0")
		})
	}
}

func TestActionMoveRefusedSwitch(t *testing.T) {
	s := restSimulation(t, walkingFixture+`UPDATE tfix_terrain_type SET di_movement_cost=-16 WHERE id_terrain_type=3;`)
	r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','3')`})
	if err != nil || r.status != 2 || r.actor.x != 3 {
		t.Fatalf("result %+v: %v", r, err)
	}
	checkValue(t, s.db, `SELECT printf('%g',dn_time_left) FROM tkey_character WHERE id_character=21 AND fi_body_x_coord=3 AND fi_soul_x_coord=3 AND dy_half_axis=3 AND dy_soul_half_axis=3 AND dd_traverse_point=1 AND dd_soul_traverse_point=1`, "0.8")
	// Area_Report records the start area before the refused switch.
	checkValue(t, s.db, `SELECT group_concat(fi_area_x_coord) FROM tdta_report_area_explored`, "3")
}
