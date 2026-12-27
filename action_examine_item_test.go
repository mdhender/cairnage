// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"path/filepath"
	"strings"
	"testing"
)

const examineItemFixture = `
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution)
 VALUES('EXAI','UTGE','examine_item','untersuche_Gegenstand','myr_EXAmIne_item',1,1,1,1,1,1);
 INSERT INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(14,'i');
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(800,'A red stone.','Ein roter Stein.'),(801,'Secret inscription','Geheime Inschrift'),(8185,'Unable','Unfähig');
 INSERT INTO tkey_item(id_item,ds_item_name,ds_item_name_german,dn_weight,dn_price,fi_appearance_text,fi_appearance_picture,fi_usage_text,db_magical,dd_spell_energy,fi_activated_effect,db_other_use)
 VALUES(71,'ruby','Rubin',.2,45,800,72,801,1,3,789,1);
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount,dn_fraction) VALUES(21,71,0,.5);
 UPDATE tkey_character SET cf_physical_game=7,cf_ordering_game=7,dd_current_freshness=1,dn_time_left=1 WHERE id_character=21;`

func TestActionExamineItemOrders(t *testing.T) {
	s := restSimulation(t, orderDayFixture+examineItemFixture)
	inbox := writeMoves(t, map[string]string{"gem.txt": `begin_Mys(7,11,pilot,31,Orchid)
examine_item(c#21,ruby,0)
end_Mys()`})
	if err := RunThroughOrders(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT fi_order||':'||fi_order_execution_status FROM tdta_order_to_be_executed`, "EXAI:7")
	checkValue(t, s.db, `SELECT ds_caption||':'||ds_caption_german FROM trel_report_x_picture WHERE fi_picture=72`, "ruby:Rubin")
	checkValue(t, s.db, `SELECT instr(dm_text,'red stone')>0 AND instr(dm_text_german,'roter Stein')>0 AND instr(dm_text,'Weight')=0 FROM tdta_report JOIN trel_report_x_picture ON id_report=fi_report`, "1")
}

func TestActionExamineItem(t *testing.T) {
	for _, tc := range []struct {
		name, extra, args       string
		status                  int
		remaining, want, hidden string
	}{
		{"default detailed", "", `'i#71'`, 7, "35646", "Estimated price", "activated"},
		{"arcane lore", `INSERT INTO tfix_skill(id_skill,ds_skill_name,db_ignore_physical_handicap) VALUES(4,'Arcane lore',1);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dn_effective_skill_level) VALUES(21,4,5);
 UPDATE tkey_item SET fi_activation_skill=4;`, "71", 7, "32496", "Activation skill: Arcane lore", "789"},
		{"brief", "", `'ruby',False`, 7, "35989", "red stone", "Weight"},
		{"shared", `DELETE FROM trel_character_x_item; INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount) VALUES(31,71,1);`, "71,True", 7, "35646", "Weight: 200 g", "Magical"},
		{"other group", `DELETE FROM trel_character_x_item; INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount) VALUES(32,71,1);`, "71", 2, "36000", "Neither", "red stone"},
		{"unknown", "", "999", 2, "36000", "known item", "red stone"},
		{"too young", `UPDATE tkey_character SET dd_age=7; UPDATE tkey_race SET dn_maturity_age=15;`, "71", 2, "36000", "young", "red stone"},
		{"intelligence", `UPDATE tkey_character SET dn_intelligence=1;`, "71", 5, "36000", "intelligent", "red stone"},
		{"blind", `INSERT INTO tfix_ailment(id_ailment) VALUES(50); INSERT INTO trel_character_x_ailment(fi_character,fi_ailment) VALUES(21,50);`, "71", 5, "36000", "Blindness", "red stone"},
		{"exhausted", `UPDATE tkey_character SET dd_current_freshness=0;`, "71", 2, "36000", "Unable", "red stone"},
		// #150: charge the step that ran out of time; report only completed information.
		{"before picture", `UPDATE tkey_character SET dn_time_left=10.0/36000;`, "71,False", 6, "-1", "red stone", "Picture"},
		{"before price", `UPDATE tkey_character SET dn_time_left=54.0/36000;`, "71", 6, "-300", "Indivisible", "Estimated price"},
		{"zero spoil chance", `UPDATE tkey_item SET db_edible=1;`, "71", 0, "35669", "Edible", "Weight"},
		{"bad field", `UPDATE tkey_item SET db_equip=1,fi_body_zone=3;`, "71", 0, "35911", "Wearable", "Estimated price"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, examineItemFixture+tc.extra)
			s.chaos = -1
			r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "EXAI", line: `myr_EXAmine_Item('c#21',` + tc.args + `)`})
			if err != nil || !r.executed || r.status != tc.status {
				t.Fatalf("result: %+v %v", r, err)
			}
			report := reportText(t, s, r.report)
			if !strings.Contains(report, tc.want) || strings.Contains(report, tc.hidden) || strings.Contains(report, "Secret") || strings.Contains(report, "789") {
				t.Fatalf("unexpected report: %s", report)
			}
			checkValue(t, s.db, `SELECT printf('%.0f',dn_time_left*36000) FROM tkey_character WHERE id_character=21`, tc.remaining)
			checkValue(t, s.db, `SELECT dl_times_used FROM tkey_text WHERE id_text=801`, "0")
			if !strings.Contains(report, "Picture") {
				checkValue(t, s.db, `SELECT count(*) FROM trel_report_x_picture`, "0")
			}
			if tc.status == 0 {
				checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error AND ds_procedure='msim_character_actions_examine: Examine_Item'`, "1")
			}
		})
	}
}

func TestActionExamineItemSpiritStop(t *testing.T) {
	s := restSimulation(t, examineItemFixture+`UPDATE tkey_plane SET db_material=0;`)
	defer func() {
		if got := recover(); got != "Check_Constellation_Of_Spheres: spirit space" {
			t.Fatalf("unexpected panic: %v", got)
		}
	}()
	_, _ = s.executeAction(t.Context(), executionOrder{position: 11, code: "EXAI", line: `myr_EXAmine_Item('c#21',71)`})
}
