// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A failed skill check on variation 1 is the only way to reach the
// second recipe with a selected variation (#138). Its inputs are absent.
const craftFixture = marketFixture + `
 UPDATE tfix_month SET di_number_of_days=30;
 UPDATE tkey_character SET dd_age=25,dd_body_age=25,fi_race=1;
 UPDATE tkey_race SET dn_intelligence=3,dn_agility=3,dn_manpower_factor=1;
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution)
 VALUES('CRIT','FEGG','craft_item','fertige_Gegenstand','myr_CRaft_Item',1,1,1,1,1,1);
 INSERT INTO tfix_skill(id_skill) VALUES(0);
 INSERT INTO tfix_advancement(id_advancement,ds_advancement_name) VALUES(0,'none'),(3,'Smelting');
 INSERT INTO tkey_item_production(fi_item,id_variation,fi_skill_restriction,dn_skill_level_restriction,dn_workdays)
 VALUES(6,1,44,2,1),(6,2,0,0,.25);
 INSERT INTO trel_material_to_make_item(fi_item,fi_variation,fi_material,dn_amount) VALUES(6,1,6,1),(6,2,5,2);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (1316,'<#2> wants <#3> <#4>.','<#2> will <#3> <#4>.'),(1317,'No recipe.','Kein Rezept.'),
 (1318,'Missing <#1>.','Fehlt.'),(1319,'Minimum <#1>.','Minimum.'),(1320,'Failed roll.','Fehlschlag.'),
 (1321,'No skill.','Ungeübt.'),(1322,'Missing inputs.','Material fehlt.'),(1323,'Too slow.','Zu langsam.'),
 (1324,'Made <#2> <#3>.','<#2> <#3> hergestellt.'),(1325,'Only <#2> <#3>.','Nur <#2> <#3>.'),
 (1326,'Failed.','Gescheitert.'),(1327,'Needs <#7>.','Braucht <#7>.'),(1328,'Critical.','Kritisch.'),
 (8185,'Unable.','Unfähig.');`

func TestActionCraft(t *testing.T) {
	for _, tc := range []struct {
		name, args, setup       string
		status                  int
		inventory, time, report string
	}{
		{"full", `1,'Salz'`, "", 7, "2:1", "0.25", "Made 1 Salt."},
		{"materials limit", `3,6`, "", 6, "0:2", "0.5", "Only 2 Salt."},
		{"time limit", `2,'Salt',.125`, "", 6, "3:0.5", "0.875", "Only 0.5 Salt."},
		{"critical", `1,'Salt',1,1`, `UPDATE trel_material_to_make_item SET fi_material=5 WHERE fi_variation=1;`, 5, "4:0", "0", "Critical."},
		{"indivisible", `1,'Salt',.1`, `UPDATE tkey_item SET db_divisible=0 WHERE id_item=6;`, 5, "4:0", "0.9", "Too slow."},
		{"zero request", `0,'Salt',1,1`, "", 7, "4:0", "0", "Made 0 Salt."},
		{"supplied but checks zero", `1,'Salt',1,2`, "", 2, "4:0", "1", "Missing inputs.\nNeeds 2 Axe.\nFailed."},
		{"unknown variation", `1,'Salt',1,9`, "", 2, "4:0", "1", "No recipe."},
		{"advancement", `1,'Salt',1,2`, `UPDATE tkey_item_production SET fi_advancement_restriction=3;`, 2, "4:0", "1", "Missing Smelting."},
		{"minimum", `1,'Salt',1,2`, `UPDATE tkey_item_production SET dn_minimum_days=2;`, 2, "4:0", "1", "Minimum 2."},
		{"skill", `1,'Salt',1,1`, `DELETE FROM trel_character_x_skill; UPDATE tfix_skill SET db_allow_amateur_level=0,db_acquire_by_doing=0;`, 2, "4:0", "1", "No skill."},
		{"unknown", `1,'missing'`, "", 2, "4:0", "1", "CRIT requires"},
		{"traveling", `1,'Salt'`, `UPDATE tkey_group SET db_currently_moving=1;`, 2, "4:0", "1", "travels"},
		{"physical skill", `1,'Salt'`, `UPDATE tfix_skill SET db_ignore_physical_handicap=0;`, 2, "4:0", "1", "encumbrance"},
		{"unable", `1,'Salt'`, `UPDATE tkey_character SET dd_current_freshness=0;`, 2, "4:0", "1", "Unable."},
		{"zero days", `1,'Salt',0`, "", 2, "4:0", "1", "Time"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, craftFixture+tc.setup)
			r, err := s.executeAction(t.Context(), executionOrder{code: "CRIT", position: 11, line: `myr_CRaft_Item('c#21',` + tc.args + `)`})
			if err != nil || r.status != tc.status {
				t.Fatalf("result: %+v %v", r, err)
			}
			var report string
			if err := s.db.QueryRowContext(t.Context(), `SELECT dm_text FROM tdta_report WHERE id_report=?`, r.report).Scan(&report); err != nil || !strings.Contains(report, tc.report) {
				t.Fatalf("report %q, want %q (%v)", report, tc.report, err)
			}
			checkValue(t, s.db, `SELECT printf('%g:%g',total(dl_amount) FILTER(WHERE fi_item=5),total(dl_amount+dn_fraction) FILTER(WHERE fi_item=6)) FROM trel_character_x_item WHERE fi_character=21`, tc.inventory)
			checkValue(t, s.db, `SELECT printf('%g',dn_time_left) FROM tkey_character WHERE id_character=21`, tc.time)
		})
	}
}

func TestActionCraftGroup(t *testing.T) {
	s := restSimulation(t, craftFixture+`INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount,dn_item_condition) VALUES(31,5,3,.7);`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "CRIT", position: 11, line: `myr_CRaft_Item('g#Watch',1,'Salt')`})
	if err != nil || r.status != 7 {
		t.Fatalf("result: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT group_concat(printf('%d:%g:%g',fi_item,dl_amount,dn_item_condition),' ' ORDER BY fi_item) FROM trel_group_x_item WHERE fi_group=31`, "5:1:0.7 6:1:1")
	checkValue(t, s.db, `SELECT dl_amount FROM trel_character_x_item WHERE fi_character=21 AND fi_item=5`, "4")
}

func TestActionCraftIllusion(t *testing.T) {
	s := restSimulation(t, craftFixture+`UPDATE tkey_character SET db_illusion=1;`)
	defer func() {
		if recover() != "Check_Constellation_Of_Spheres: no material body" {
			t.Fatal("expected material body Stop (#123)")
		}
	}()
	s.executeAction(t.Context(), executionOrder{code: "CRIT", position: 11, line: `myr_CRaft_Item('c#21',1,'Salt')`})
}

func TestOfflineCraft(t *testing.T) {
	s := restSimulation(t, offlineFixture+craftFixture+`
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5);
 UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=1,dl_move_cycle=1;`)
	var source string
	if err := s.db.QueryRowContext(t.Context(), `SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	inbox := writeMoves(t, map[string]string{"craft.txt": "begin_Mys(7,11,pilot,31,Orchid)\ncraft_item(c#21,1,Salt)\nend_Mys()"})
	out := filepath.Join(t.TempDir(), "run")
	if err := RunOffline(t.Context(), source, inbox, out, 7, 1); err != nil {
		t.Fatal(err)
	}
	db := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, db, `SELECT group_concat(fi_order||':'||fi_order_execution_status) FROM tdta_order_to_be_executed`, "CRIT:7")
	checkValue(t, db, `SELECT dl_amount FROM trel_character_x_item WHERE fi_character=21 AND fi_item=6`, "1")
	data, err := os.ReadFile(filepath.Join(out, "cycle-1/reports/position-11.txt"))
	if err != nil || !strings.Contains(string(data), "Made 1 Salt.") {
		t.Fatalf("report: %s %v", data, err)
	}
	checkValue(t, db, `PRAGMA integrity_check`, "ok")
	checkValue(t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
}
