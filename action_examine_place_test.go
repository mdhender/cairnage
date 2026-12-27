// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"strings"
	"testing"
)

const examinePlaceFixture = `
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,ds_order_description,ds_order_description_german) VALUES
 ('EXAB','UTGB','examine_building','untersuche_Gebäude','myr_EXAmine_Building','<#1> was examining <#2>','<#1> <#2> untersuchen sollte'),
 ('EXAH','UTST','examine_habitation','untersuche_Stadt','myr_EXAmine_Habitation','<#1> was examining <#2>','<#1> <#2> untersuchen sollte');
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(8185,'Unable','Unfähig'),(2216,'Moving','Unterwegs');
 INSERT INTO tkey_building(id_building,fi_habitation,fi_creation_origin,fi_location_in_habitation,ds_building_name,ds_building_name_german,cf_ordering_game_position)
 VALUES(7,5,NULL,NULL,'Keep','Burg',11),(8,5,NULL,NULL,'Hidden Palace','Geheimer Palast',12);
 UPDATE tkey_group SET fi_map=0,fi_x_coord=0,fi_y_coord=0,fi_habitation=5 WHERE id_group=31;`

func TestExaminePlaceCompile(t *testing.T) {
	s, _, _ := habitationSimulation(t, examinePlaceFixture)
	c := catalog{
		"EXAB": {code: "EXAB", name: "examine_building", routine: "myr_EXAmine_Building", executor: true, date: true, retry: true, repeat: true},
		"EXAH": {code: "EXAH", name: "examine_habitation", routine: "myr_EXAmine_Habitation", executor: true, date: true, retry: true, repeat: true},
	}
	for _, tc := range []struct{ line, call string }{
		{"examine_building(g#31,b#7)", "myr_EXAmine_Building('g#31','b#7')"},
		{"EXAH(c#21)", "myr_EXAmine_Habitation('c#21')"},
		{"EXAB(c#21,b#)", ""}, {"EXAH(g#31,-2)", ""}, {"EXAH(so#51,5)", ""},
	} {
		got, ok, err := s.compileLine(t.Context(), &playerMove{defaultDate: 13}, c, tc.line, nil)
		if err != nil || ok != (tc.call != "") || got.call != tc.call {
			t.Errorf("%s: %q, ok=%v, err=%v", tc.line, got.call, ok, err)
		}
	}
}

func TestExaminePlace(t *testing.T) {
	for _, tc := range []struct{ name, code, args, setup, want, warnings string }{
		{"visible building", "EXAB", "'g#31','b#keep'", "", "Watch was examining Keep in Porta.", "1"},
		{"other position", "EXAB", "'g#31',8", "", "Watch was examining this building in Porta.", "1"},
		{"no building", "EXAB", "'g#31'", "", "something in Porta.\nNo target.", "0"},
		{"unknown building", "EXAB", "'g#31',99", "", "this building in Porta.\nThis building cannot be a target.", "0"},
		{"current town", "EXAH", "'g#31'", "", "Watch was examining Porta in Porta.", "1"},
		{"town by name", "EXAH", "'c#21','Porta'", "", "was examining Porta in Porta.", "1"},
		{"unknown town", "EXAH", "'g#31','h#99'", "", "This habitation cannot be a target. Not in this habitation.", "0"},
		{"moving", "EXAH", "'g#31'", `UPDATE tkey_group SET db_currently_moving=1 WHERE id_group=31;`, "Porta.\nMoving", "0"},
		{"dead", "EXAB", "'c#21',7", `UPDATE tkey_character SET dd_current_health=0 WHERE id_character=21;`, "Porta.\nUnable\nDead", "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _, _ := habitationSimulation(t, examinePlaceFixture+tc.setup)
			o := executionOrder{position: 11, code: tc.code, line: playerActions[tc.code].routine + "(" + tc.args + ")"}
			r, err := s.executeAction(t.Context(), o)
			if err != nil || r.status != 2 || !r.executed || r.userError != 0 || r.report == 0 {
				t.Fatalf("result: %+v, %v", r, err)
			}
			var en, de string
			if err := s.db.QueryRow(`SELECT dm_text,dm_text_german FROM tdta_report WHERE id_report=? AND fi_player_position=11`, r.report).Scan(&en, &de); err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(en, tc.want) || !strings.Contains(de, "untersuchen sollte") || strings.Contains(de, "Geheimer Palast") {
				t.Fatalf("report: %q / %q", en, de)
			}
			checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE ds_procedure LIKE '%Check_Same_Physical_Location'`, tc.warnings)
			checkValue(t, s.db, `SELECT group_concat(printf('%g',dn_time_left) ORDER BY id_character) FROM tkey_character`, "0.125,1,1")
		})
	}
}

func TestExaminePlaceSavedResults(t *testing.T) {
	s, _, _ := habitationSimulation(t, examinePlaceFixture+`
 UPDATE tkey_group SET fi_habitation=0,fi_building=7 WHERE id_group=31;
 INSERT INTO tdta_order_to_be_executed(id_order_to_be_executed,fi_game,fi_position,fi_order,dl_module_day,ds_order_line,dl_retries_left)
 VALUES(1,7,11,'EXAB',13,'myr_EXAmine_Building(''g#31'')',2),(2,7,11,'EXAH',13,'myr_EXAmine_Habitation(''g#31'')',2);`)
	for _, o := range []executionOrder{
		{id: 1, code: "EXAB", position: 11, line: "myr_EXAmine_Building('g#31')"},
		{id: 2, code: "EXAH", position: 11, line: "myr_EXAmine_Habitation('g#31')"},
	} {
		r, err := s.executeAction(t.Context(), o)
		if err != nil || !r.executed || o.id == 1 && r.status != 0 {
			t.Fatalf("%s: %+v %v", o.code, r, err)
		}
		if err := s.saveOrderResult(t.Context(), o, r); err != nil {
			t.Fatal(err)
		}
	}
	checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE ds_procedure='msim_character_actions_examine: Examine_Building'`, "1")
	checkValue(t, s.db, `SELECT fi_order_execution_status||'/'||dl_retries_left FROM tdta_order_to_be_executed JOIN tdta_report ON fi_execution_report=id_report WHERE fi_order='EXAB' AND coalesce(dm_text,'')=''`, "1/2")
	checkValue(t, s.db, `SELECT fi_order_execution_status||'/'||dl_retries_left||'/'||fi_executing_game_object_type||'/'||dl_executing_game_object_id FROM tdta_order_to_be_executed JOIN tdta_report ON fi_execution_report=id_report WHERE fi_order='EXAH' AND dm_text LIKE '%Porta in Porta.'`, "2/1/12/31")
}

func TestExaminePlaceMaterialStop(t *testing.T) {
	s, _, _ := habitationSimulation(t, examinePlaceFixture+`UPDATE tkey_character SET db_illusion=1 WHERE id_character=21;`)
	defer func() {
		if got := recover(); got != "Check_Constellation_Of_Spheres: no material body" {
			t.Fatalf("Stop: %v", got)
		}
	}()
	_, _ = s.executeAction(t.Context(), executionOrder{code: "EXAH", position: 11, line: "myr_EXAmine_Habitation('c#21')"})
}
