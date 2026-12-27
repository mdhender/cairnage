// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"path/filepath"
	"testing"
)

const treatFixture = `
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,ds_order_description,ds_order_description_german)
 VALUES('TRWO','BEWU','treat_wounds','behandle_Wunden','myr_TReat_WOunds',1,1,1,1,'<#1> was treating <#2>','<#1> sollte <#2> behandeln');
 INSERT INTO tfix_order_additional_parameter(id_order_additional_parameter) VALUES('target character or group');
 INSERT INTO trel_order_x_order_parameter VALUES('TRWO','target character or group',1,0),('TRWO','days',2,1);
 UPDATE tkey_text SET dm_text='Error: <#2>' WHERE id_text=90;
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(2212,'Empty','Leer'),(2204,'Missing','Fehlt');
 UPDATE tkey_character SET dn_time_left=.125 WHERE id_character=21;
 UPDATE tkey_character SET dd_current_health=.4,dd_current_freshness=.3 WHERE id_character IN (22,24);
 INSERT INTO tfix_skill(id_skill) VALUES(15);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dn_effective_skill_level,dd_experience_points) VALUES(21,15,10,100);`

func TestTreatWoundsCompile(t *testing.T) {
	s := restSimulation(t, treatFixture)
	inbox := writeMoves(t, map[string]string{"treat.txt": `begin_Mys(7,11,pilot,31,Orchid)
treat_wounds("c#21","c#24",0.5)
treat_wounds("c#21","g#31")
treat_wounds("c#21","so#51",0)
treat_wounds("c#21","c#24",-1)
treat_wounds("c#21","bogus#24")
treat_wounds("g#31","c#24")
treat_wounds("c#21")
end_Mys()`})
	if err := CompileMoves(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT group_concat(ds_order_line,';' ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed WHERE fi_order='TRWO'`,
		`myr_TReat_WOunds('c#21','c#24',0.5);myr_TReat_WOunds('c#21','g#31');myr_TReat_WOunds('c#21','so#51',0)`)
}

const treatWarnings = `SELECT count(*) FROM tdta_simulation_log WHERE ds_procedure='mstd_character_actions_check: Check_Same_Physical_Location' AND ds_entry_text='Type mismatch'`

// #168: inspect the action immediately, before day-end recovery can mask
// the lack of healing. Even a skilled healer with a nearby patient fails.
func TestTreatWoundsBeforeRecovery(t *testing.T) {
	for _, tc := range []struct {
		line, target string
		prepared     float64
	}{
		{`myr_TReat_WOunds('c#21','c#24',0.5)`, "this character", .75},
		{`myr_TReat_WOunds('c#21','g#31')`, "Watch", 1.25},
	} {
		t.Run(tc.target, func(t *testing.T) {
			s := chatSimulation(t, treatFixture)
			r, err := s.executeAction(t.Context(), executionOrder{code: "TRWO", position: 11, line: tc.line, preparation: .25})
			if err != nil || !r.executed || r.status != 2 || r.userError != 0 || r.preparation != tc.prepared || r.report == 0 {
				t.Fatalf("treatment: %+v %v", r, err)
			}
			checkValue(t, s.db, chatActorReport, "Error: D'Arcy was treating "+tc.target+" in Ashford")
			checkValue(t, s.db, treatWarnings, "1")
			checkValue(t, s.db, `SELECT count(*) FROM trel_report_x_character`, "1")
			checkValue(t, s.db, `SELECT count(*) FROM tkey_character WHERE id_character IN (22,24) AND dd_current_health=.4 AND dd_current_freshness=.3 AND dn_time_left=1`, "2")
			checkValue(t, s.db, `SELECT count(*) FROM tkey_character WHERE id_character=21 AND dn_time_left=.125 AND dd_current_freshness=.25`, "1")
			checkValue(t, s.db, `SELECT dd_experience_points FROM trel_character_x_skill WHERE fi_character=21 AND fi_skill=15`, "100")
		})
	}
}

func TestTreatWoundsRefusals(t *testing.T) {
	for _, tc := range []struct{ args, extra, reason string }{
		{"21", "", "Self: D'Arcy"},
		{"24,0", "", "Time"},
		{"24", `UPDATE tkey_character SET dd_current_health=0 WHERE id_character=24;`, "Dead"},
		{"24", `UPDATE tkey_character SET db_imprisoned=1 WHERE id_character=21;`, "Prison: D'Arcy"},
		{"'g#33'", `INSERT INTO tkey_group(id_group,fi_map) VALUES(33,1);`, "Empty"},
		{"'so#51'", `UPDATE tfix_game_object SET ds_game_object_name='unit' WHERE id_game_object=25;`, "No target: this unit"},
		{"99", "", "No target: this character"},
		{"0", "", "Missing"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			s := chatSimulation(t, treatFixture+tc.extra)
			r, err := s.executeAction(t.Context(), executionOrder{code: "TRWO", position: 11, line: `myr_TReat_WOunds(21,` + tc.args + `)`})
			if err != nil || r.status != 2 || r.report == 0 {
				t.Fatalf("refusal: %+v %v", r, err)
			}
			checkValue(t, s.db, `SELECT substr(dm_text,instr(dm_text,char(10))+1) FROM tdta_report WHERE id_report>0`, tc.reason)
			checkValue(t, s.db, treatWarnings, "0")
			checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0.125")
		})
	}
}

func TestTreatWoundsMaterialStop(t *testing.T) {
	s := chatSimulation(t, treatFixture+`UPDATE tkey_character SET db_illusion=1 WHERE id_character=21;`)
	defer func() {
		if got := recover(); got != "Check_Constellation_Of_Spheres: no material body" {
			t.Fatalf("expected material check Stop (#123), got %v", got)
		}
	}()
	_, _ = s.executeAction(t.Context(), executionOrder{code: "TRWO", position: 11, line: `myr_TReat_WOunds(21,24)`})
}
