// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const findFixture = `
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution,ds_order_description,ds_order_description_german) VALUES
 ('FIND','SUCH','find','finde','myr_FIND',1,1,1,0,1,1,'<#1> sought <#2>','<#1> suchte <#2>');
 INSERT INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(5,'b');
 INSERT INTO tkey_building(id_building,fi_habitation,fi_creation_origin,fi_location_in_habitation,ds_building_name,ds_building_name_german,dn_hiddeness)
 VALUES(7,1,NULL,NULL,'Tower','Turm',0),(8,1,NULL,NULL,'Vault','Keller',100),(9,2,NULL,NULL,'Mill','Mühle',0);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (9016,'Seeking <#2>','Suche <#2>'),(9017,'Seeking <#2>','Suche <#2>'),(9010,'Found: <#1>','Gefunden: <#1>'),(9011,'Found: <#1>','Gefunden: <#1>'),
 (9009,'Searched <#1> times','<#1> Mal gesucht'),(9005,'<#1> knows better','<#1> weiß es besser');`

func TestFindCompile(t *testing.T) {
	s := chatSimulation(t, findFixture)
	c := catalog{"FIND": {code: "FIND", name: "find", routine: "myr_FIND", executor: true, date: true, retry: true}}
	for _, tc := range []struct {
		line string
		ok   bool
	}{
		{"find(g#31,b#7,0,1,0,1)", true}, {"find(so#51,c#21)", true}, // #152
		{"find(c#21,b#7,-1)", false}, {"find(c#21,b#-1)", false}, {"find(c#21,unknown#7)", false},
	} {
		_, ok, err := s.compileLine(t.Context(), &playerMove{defaultDate: 13}, c, tc.line, nil)
		if err != nil || ok != tc.ok {
			t.Errorf("%s: accepted=%v, err=%v", tc.line, ok, err)
		}
	}
	r, err := s.executeAction(t.Context(), executionOrder{code: "FIND", position: 11, line: `myr_FIND('so#51','c#21')`})
	if err != nil || r.status != 2 || r.actor.kind != 0 {
		t.Fatalf("soldier executor: %+v %v", r, err)
	}
}

func TestFind(t *testing.T) {
	for _, tc := range []struct {
		name, setup, line string
		status            int
		seconds           int
		report            string
	}{
		{"visible", "", `myr_FIND('c#21','Tower')`, 7, 300, "Seeking Tower\nFound: no problem"},
		{"spirit searcher", `UPDATE tkey_character SET db_separated_soul=1 WHERE id_character=21;`, `myr_FIND('c#21','b#7')`, 7, 300, "Seeking Tower\nFound: no problem"},
		{"absent", "", `myr_FIND('c#21','b#9')`, 5, 86400, "Seeking Mill\nSearched the whole region"},
		{"known elsewhere", `INSERT INTO trel_character_knows_hidden_place(fi_character,fi_building) VALUES(21,9);`, `myr_FIND('c#21','b#9')`, 5, 300, "D'Arcy knows better"},
		{"other position knows", `INSERT INTO trel_character_knows_hidden_place(fi_character,fi_building) VALUES(24,9);`, `myr_FIND('c#21','b#9')`, 5, 86400, "Seeking Mill\nSearched the whole region"},
		{"missing", "", `myr_FIND('c#21','c#999')`, 2, 0, "Error\nNo target: this character"},
		{"inside", `UPDATE tkey_character SET fi_habitation=0,fi_building=7,fi_soul_in_habitation=0,fi_soul_in_building=7 WHERE id_character=24;`, `myr_FIND('c#21','c#24',0,1,1,1)`, 7, 300, "Seeking Wren\nFound: no problem"},
		{"skip buildings", `UPDATE tkey_character SET fi_habitation=0,fi_building=7,fi_soul_in_habitation=0,fi_soul_in_building=7 WHERE id_character=24;`, `myr_FIND('c#21','c#24',0,1,1,0)`, 5, 86400, "Seeking Wren\nSearched the whole region"},
		{"preparing", "", `myr_FIND('c#21','b#7',2)`, 4, 86400, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := chatSimulation(t, findFixture+tc.setup)
			r, err := s.executeAction(t.Context(), executionOrder{code: "FIND", position: 11, line: tc.line})
			if err != nil || r.status != tc.status {
				t.Fatalf("%+v %v", r, err)
			}
			var used int
			if err := s.db.QueryRow(`SELECT round((1-dn_time_left)*86400) FROM tkey_character WHERE id_character=21`).Scan(&used); err != nil || used != tc.seconds {
				t.Fatalf("used %d seconds, want %d: %v", used, tc.seconds, err)
			}
			if tc.report != "" {
				checkValue(t, s.db, chatActorReport, tc.report)
			} else if r.report != 0 || r.preparation != 1 {
				t.Fatal(r)
			}
		})
	}
}

func TestFindHidden(t *testing.T) {
	s := chatSimulation(t, findFixture+`INSERT INTO tfix_skill(id_skill,db_acquire_by_doing,db_allow_amateur_level) VALUES(40,1,1);`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "FIND", position: 11, line: `myr_FIND('c#21','b#8')`})
	if err != nil || r.status != 5 {
		t.Fatalf("%+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0")
	checkValue(t, s.db, `SELECT dd_experience_points>0 FROM trel_character_x_skill WHERE fi_character=21 AND fi_skill=40`, "1")
	checkValue(t, s.db, `SELECT count(*) FROM trel_character_knows_hidden_place`, "0")
}

func TestFindMixedGroup(t *testing.T) {
	s := chatSimulation(t, findFixture+`
 UPDATE tkey_group SET fi_map=0,fi_x_coord=0,fi_y_coord=0,fi_habitation=1 WHERE id_group=31;
 UPDATE tkey_character SET fi_habitation=0,fi_soul_in_habitation=0,fi_group=31,fi_soul_in_group=31 WHERE id_character=21;
 UPDATE tkey_soldier_unit SET dn_time_left=.5 WHERE id_soldier_unit=51;`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "FIND", position: 11, line: `myr_FIND('g#31','b#8',0)`})
	if err != nil || r.status != 5 {
		t.Fatalf("%+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_soldier_unit WHERE id_soldier_unit=51`, "0")
	checkValue(t, s.db, `SELECT count(*) FROM tkey_character WHERE id_character IN (21,22,23) AND dn_time_left=.5`, "3")
}

func TestChatConcealed(t *testing.T) {
	s := chatSimulation(t, findFixture+`
 INSERT INTO tfix_skill(id_skill,db_ignore_physical_handicap) VALUES(42,1);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dn_effective_skill_level) VALUES(24,42,100);
 UPDATE tkey_character SET dn_applying_stealth=1,dd_current_freshness=1 WHERE id_character=24;`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "CHAT", position: 11, line: `myr_CHAT('c#21',24)`})
	if err != nil || r.status != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0")
	checkValue(t, s.db, `SELECT count(*) FROM trel_report_x_character WHERE fi_character=24`, "0")
}

func TestOfflineDiscovery(t *testing.T) {
	s := restSimulation(t, offlineFixture+findFixture+examineItemFixture+`
 UPDATE tkey_building SET dn_hiddeness=0.5 WHERE id_building=7;
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5);
 UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=1,dl_move_cycle=1,dn_setup_location_knowledge_radius=0;
 UPDATE tkey_Mystic_Realms_position SET db_active=1,fi_main_character=24 WHERE id_position=12;
 UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_habitation=1,fi_soul_in_habitation=1 WHERE id_character=21;
 INSERT INTO tkey_character(id_character,ds_first_name,fi_habitation,fi_soul_in_habitation,cf_physical_game,cf_ordering_game,dn_time_left) VALUES(24,'Wren',1,1,7,7,1);`)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	inbox := writeMoves(t, map[string]string{"seek.txt": "begin_Mys(7,11,pilot,31,Orchid)\nfind(c#21,b#7,0)\nexamine_item(c#21,ruby,0)\nend_Mys()", "wait.txt": "begin_Mys(7,12,second,32,Quartz)\nend_Mys()"})
	out := filepath.Join(t.TempDir(), "out")
	if err := RunOffline(t.Context(), source, inbox, out, 7, 1); err != nil {
		t.Fatal(err)
	}
	db := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, db, `SELECT group_concat(fi_order||':'||fi_order_execution_status ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`, "FIND:7,EXAI:7")
	// CBool(Missing) fails before Save_Knowledge_Of_Location (#105).
	checkValue(t, db, `SELECT count(*) FROM trel_character_knows_hidden_place WHERE fi_building=7`, "0")
	checkValue(t, db, `PRAGMA integrity_check`, "ok")
	checkValue(t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
	for _, name := range []string{"position-11.txt", "position-12.txt"} {
		data, err := os.ReadFile(filepath.Join(out, "cycle-1/reports", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, phrase := range []string{"Seeking Tower", "Found: very easy", "A red stone."} {
			if strings.Contains(string(data), phrase) != (name == "position-11.txt") {
				t.Errorf("%s: unexpected visibility of %q:\n%s", name, phrase, data)
			}
		}
	}
}
