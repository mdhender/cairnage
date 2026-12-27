// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"strings"
	"testing"
)

// D'Arcy starts at the center of the Keep's area. Ownership is live:
// the Keep belongs to a follower, even without the position cache.
const buildingFixture = habitationFixture + groupFixture + `
 UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_body_map=1,fi_body_x_coord=3,fi_body_y_coord=8,
 fi_soul_map=1,fi_soul_x_coord=3,fi_soul_y_coord=8,dn_time_left=1 WHERE id_character=21;
 INSERT INTO tfix_building_type(id_building_type,db_public,db_lodging) VALUES(1,0,0),(2,1,1);
 INSERT INTO tkey_building(id_building,fi_map,fi_x_coord,fi_y_coord,fi_building_type,fi_personal_possession,ds_building_name,ds_building_name_german,fi_creation_origin,fi_location_in_habitation)
 VALUES(7,1,3,8,1,22,'Keep','Burg',NULL,NULL),(8,1,3,8,2,0,'Inn','Gasthaus',NULL,NULL);
 INSERT INTO tkey_mutation(id_mutation,db_anchors_soul_to_current_location,ds_mutation_name) VALUES(0,0,''),(1,1,'Rooted');
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (54,'Bound: <#2>','Gebunden'),(55,'Bound: <#2>','Gebunden'),(8199,'Enslaved','Versklavt'),
 (8700,'Entering <#3>','Betrete <#3>'),(8704,'Wrong town','Falsche Stadt'),(8705,'Far','Fern'),(8706,'Too late','Zu spät'),
 (8707,'Inside','Drin'),(8708,'Lodging','Unterkunft'),(8709,'Private','Privat'),(8721,'Leaving','Verlasse'),(8734,'Visit over','Besuch beendet'),
 (8722,'Leaving <#3>','Verlasse <#3>'),(8723,'Missing','Fehlt'),(8724,'Outside','Draußen'),(8725,'Wrong','Falsch'),
 (8726,'In <#2>','In <#2>'),(8727,'Other','Anders'),(8728,'No building','Kein Gebäude'),(8729,'Not inside','Nicht drin'),(8730,'Late','Spät');`

func TestActionBuildingCompile(t *testing.T) {
	s := restSimulation(t, buildingFixture)
	c := catalog{
		"ENTB": {code: "ENTB", name: "enter_building", routine: "myr_ENTer_Building", executor: true, date: true, retry: true, repeat: true},
		"EXIB": {code: "EXIB", name: "exit_building", routine: "myr_EXIt_Building", executor: true, date: true, retry: true, repeat: true},
	}
	for _, tc := range []struct{ line, call string }{
		{"ENTB(c#21,b#7,1)", "myr_ENTer_Building('c#21','b#7',1)"},
		{"EXIB(g#31)", "myr_EXIt_Building('g#31')"},
		{"ENTB(so#51,7)", ""}, {"ENTB(c#21,b#,1)", ""}, {"EXIB(c#21,-1)", ""},
		{"EXIB(c#21,-1,0)", "myr_EXIt_Building('c#21',-1,0)"}, // #155
	} {
		got, ok, err := s.compileLine(t.Context(), &playerMove{defaultDate: 13}, c, tc.line, nil)
		if err != nil || ok != (tc.call != "") || got.call != tc.call {
			t.Errorf("%s: %q, ok=%v, err=%v", tc.line, got.call, ok, err)
		}
	}
}

func runBuildingOrder(t *testing.T, s *simulation, code, args string, status int) {
	t.Helper()
	r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: code, line: playerActions[code].routine + "(" + args + ")"})
	if err != nil || r.status != status || !r.executed || r.report == 0 {
		t.Fatalf("%s(%s): %+v, %v", code, args, r, err)
	}
}

func TestActionBuildingRoundTrip(t *testing.T) {
	for _, tc := range []struct{ name, setup, entered, left, searches string }{
		{"area", "", "7/7/1435", "1/3/8/0/1425", "0"},
		{"town", `UPDATE tkey_character SET fi_body_map=0,fi_soul_map=0,fi_habitation=5,fi_soul_in_habitation=5 WHERE id_character=21;
 UPDATE tkey_building SET fi_map=0,fi_habitation=5,cf_ordering_game_position=11 WHERE id_building=7;`, "7/7/1430", "0/0/0/5/1420", "1"},
		{"off center", `UPDATE tkey_character SET dd_traverse_point=.5,dd_soul_traverse_point=.5 WHERE id_character=21;
 UPDATE tkey_building SET cf_ordering_game_position=11;`, "7/7/1430", "1/3/8/0/1420", "1"},
		{"separated", `UPDATE tkey_character SET db_separated_soul=1,db_soul_materializing=1,fi_body_x_coord=4 WHERE id_character=21;`, "0/7/1435", "1/4/8/0/1425", "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, buildingFixture+tc.setup)
			s.random = rand.New(schedulerMidpoint{})
			runBuildingOrder(t, s, "ENTB", "'c#21','Keep'", 7)
			checkValue(t, s.db, `SELECT printf('%d/%d/%.0f',fi_building,fi_soul_in_building,1440*dn_time_left) FROM tkey_character WHERE id_character=21`, tc.entered)
			checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE ds_procedure='msim_find: Find_Main'`, tc.searches)
			checkValue(t, s.db, `SELECT dm_text_german FROM tdta_report WHERE id_report>0`, "Betrete Burg\nDrin")
			runBuildingOrder(t, s, "EXIB", "'c#21'", 7)
			checkValue(t, s.db, `SELECT printf('%d/%d/%d/%d/%.0f',fi_body_map,fi_body_x_coord,fi_body_y_coord,fi_habitation,1440*dn_time_left) FROM tkey_character WHERE id_character=21 AND fi_soul_in_building=0 AND dd_soul_traverse_point=0`, tc.left)
		})
	}
}

func TestActionBuildingAccess(t *testing.T) {
	const inside = `UPDATE tkey_character SET fi_body_map=0,fi_soul_map=0,fi_building=7,fi_soul_in_building=7 WHERE id_character=21;`
	const anchored = `INSERT INTO trel_character_x_mutation(fi_character,fi_mutation) VALUES(21,1);`
	for _, tc := range []struct {
		name, setup, code, args, state, text string
		status                               int
	}{
		{"private", `UPDATE tkey_building SET fi_personal_possession=0;`, "ENTB", "'c#21',7", "0/1435", "Private", 2},
		{"title", `INSERT INTO tkey_title(id_title,fi_title_holder) VALUES(9,23);
 UPDATE tkey_building SET fi_personal_possession=0,fi_titular_possession=9 WHERE id_building=7;`, "ENTB", "'c#21',7", "7/1435", "Inside", 7},
		{"estate ruler", `INSERT INTO tkey_title(id_title,fi_title_holder) VALUES(9,23);
 INSERT INTO tkey_estate(id_estate,fi_map,fi_x_coord,fi_y_coord,fi_current_ruler) VALUES(3,1,3,8,9);
 UPDATE tkey_building SET fi_personal_possession=0,fi_map=0,fi_estate=3 WHERE id_building=7;`, "ENTB", "'c#21',7", "7/1435", "Inside", 7},
		{"military ally", `INSERT INTO tkey_alliance(id_alliance,db_military_cooperation) VALUES(3,1);
 UPDATE tkey_character SET fi_secondary_political_affiliation=3 WHERE id_character=21;
 UPDATE tkey_character SET fi_primary_political_affiliation=3,fi_controlling_character=0 WHERE id_character=22;`, "ENTB", "'c#21','b#7'", "7/1435", "Inside", 7},
		{"inn", "", "ENTB", "'c#21',8", "8/1435", "Lodging", 7},
		{"public visit", `UPDATE tfix_building_type SET db_lodging=0; UPDATE tkey_building SET dn_condition=0;`, "ENTB", "'c#21',8", "0/1435", "Visit over", 5},
		{"missing", "", "ENTB", "'c#21',123", "0/1440", "cannot be a target", 2},
		{"wrong area", `UPDATE tkey_building SET fi_x_coord=4;`, "ENTB", "'c#21',7", "0/1440", "Far", 2},
		{"little time", `UPDATE tkey_character SET dn_time_left=1./1440;`, "ENTB", "'c#21',7", "0/1", "Too late", 4},
		{"anchored", anchored, "ENTB", "'c#21',7", "0/1435", "Bound: Rooted", 2},
		{"anchored exit", inside + anchored, "EXIB", "'c#21',7", "7/1430", "Bound: Rooted", 1},
		{"outside", "", "EXIB", "'c#21'", "0/1440", "Not inside", 2},
		{"wrong building", inside, "EXIB", "'c#21',8", "7/1440", "Wrong", 2},
		{"missing exit", inside, "EXIB", "'c#21',123", "7/1440", "Missing", 2},
		{"late exit", inside + `UPDATE tkey_character SET dn_time_left=6./1440;`, "EXIB", "'c#21'", "7/6", "Late", 4},
		{"estate exit", inside + `INSERT INTO tkey_estate(id_estate,fi_map,fi_x_coord,fi_y_coord) VALUES(3,1,3,8); UPDATE tkey_building SET fi_map=0,fi_estate=3;`, "EXIB", "'c#21'", "7/1430", "Leaving", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, buildingFixture+tc.setup)
			s.random = rand.New(schedulerMidpoint{})
			runBuildingOrder(t, s, tc.code, tc.args, tc.status)
			checkValue(t, s.db, `SELECT printf('%d/%.0f',fi_building,dn_time_left*1440) FROM tkey_character WHERE id_character=21`, tc.state)
			var text string
			if err := s.db.QueryRow(`SELECT dm_text FROM tdta_report WHERE id_report>0`).Scan(&text); err != nil || !strings.Contains(text, tc.text) {
				t.Fatalf("report: %q, %v", text, err)
			}
		})
	}
}

func TestActionBuildingGroup(t *testing.T) {
	s := restSimulation(t, buildingFixture+`UPDATE tkey_character SET fi_body_map=0,fi_soul_map=0,fi_group=31,fi_soul_in_group=31 WHERE id_character=21;`)
	s.random = rand.New(schedulerMidpoint{})
	runBuildingOrder(t, s, "ENTB", "'g#31',7", 2) // #40
	checkValue(t, s.db, `SELECT dm_text LIKE '%Enslaved' FROM tdta_report WHERE id_report>0`, "1")
	if _, err := s.db.Exec(`UPDATE tkey_group SET fi_map=0,fi_x_coord=0,fi_y_coord=0,fi_building=7 WHERE id_group=31;`); err != nil {
		t.Fatal(err)
	}
	runBuildingOrder(t, s, "EXIB", "'c#21'", 2)
	runBuildingOrder(t, s, "EXIB", "'g#31',7", 7)
	checkValue(t, s.db, `SELECT printf('%d/%d/%d/%d',fi_map,fi_x_coord,fi_y_coord,fi_building) FROM tkey_group WHERE id_group=31`, "1/3/8/0")
	checkValue(t, s.db, `SELECT count(*) FROM tkey_character WHERE round(dn_time_left*1440)=1430 AND fi_group IN (31,32)`, "3")
	checkValue(t, s.db, `SELECT printf('%.0f',dn_time_left*1440) FROM tkey_soldier_unit WHERE id_soldier_unit=51 AND fi_group=32`, "1430")
}

func TestActionBuildingSubgroup(t *testing.T) {
	// No direct characters: #40 no longer rejects the parent. A blocked
	// subgroup member then triggers the duplicate group-zero failure (#158).
	s := restSimulation(t, buildingFixture+`UPDATE tkey_group SET dn_max_leave_behind=.5 WHERE id_group=31;
 INSERT INTO trel_character_x_mutation(fi_character,fi_mutation) VALUES(22,1);`)
	s.random = rand.New(schedulerMidpoint{})
	runBuildingOrder(t, s, "ENTB", "'g#31',7", 2)
	checkValue(t, s.db, `SELECT fi_map FROM tkey_group WHERE id_group=31`, "1")
	checkValue(t, s.db, `SELECT dm_text LIKE '%Bound: Rooted' FROM tdta_report WHERE id_report>0`, "1")
	if _, err := s.db.Exec(`DELETE FROM trel_character_x_mutation WHERE fi_character=22`); err != nil {
		t.Fatal(err)
	}
	runBuildingOrder(t, s, "ENTB", "'g#31',7", 7)
	checkValue(t, s.db, `SELECT fi_building FROM tkey_group WHERE id_group=31 AND fi_map=0`, "7")
	checkValue(t, s.db, `SELECT fi_parent_group FROM tkey_group WHERE id_group=32`, "31")
}

func TestActionBuildingSpiritStop(t *testing.T) {
	s := restSimulation(t, buildingFixture+`UPDATE tkey_plane SET db_material=0;`)
	defer func() {
		if got := recover(); got != "Check_Constellation_Of_Spheres: spirit space" {
			t.Fatalf("unexpected stop: %v", got)
		}
	}()
	runBuildingOrder(t, s, "ENTB", "'c#21',7", 2)
}
