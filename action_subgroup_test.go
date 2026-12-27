// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const subgroupTexts = `INSERT INTO tkey_text(id_text,dm_text) VALUES
 (8319,'Already attached'),(8320,'Joining <#2>'),(8321,'Out of time'),(8322,'Joined the company'),
 (8694,'Disbanded <#2>'),(8695,'Disbanded <#2>'),(8696,'Stores remain'),(8697,'People remain');`

func TestSwitchGroup(t *testing.T) {
	s := groupSimulation(t, subgroupTexts)
	// #164: even a distant foreign parent is accepted. The child keeps
	// its own leader, members, and right to issue the next order.
	for _, tc := range []struct{ position, status int }{{12, 2}, {11, 7}, {11, 2}} {
		r := groupRun(t, s, tc.position, "SWPG", `myr_SWitch_Parent_Group('g#34','Far')`)
		if r.status != tc.status {
			t.Fatalf("switch: %+v", r)
		}
	}
	checkValue(t, s.db, `SELECT fi_leading_character FROM tkey_group WHERE id_group=34 AND fi_parent_group=35 AND fi_habitation=0`, "22")
	checkValue(t, s.db, `SELECT printf('%.7f',dn_time_left) FROM tkey_character WHERE id_character=26 AND fi_group=34 AND fi_soul_in_group=34`, "0.9833333")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE fi_player_position=11 AND dm_text='Already attached'`, "1")
	if r := groupRun(t, s, 11, "DGRP", `myr_DiSsolve_GRoup(34)`); r.status != 5 || r.actor.x != 5 || r.actor.y != 5 {
		t.Fatalf("occupied subgroup: %+v", r)
	}
}

func TestSwitchGroupTime(t *testing.T) {
	for _, tc := range []struct {
		time, left, unitLeft string
		status               int
	}{{"1.0/60", "0", "1", 5}, {"0.25", "14", "15", 7}} {
		s := groupSimulation(t, subgroupTexts+`UPDATE tkey_character SET dn_time_left=`+tc.time+` WHERE id_character=21;
 UPDATE tkey_soldier_unit SET dn_time_left=1;
 INSERT INTO tkey_mutation(id_mutation) VALUES(0);`)
		r := groupRun(t, s, 11, "SWPG", `myr_SWitch_Parent_Group(31,34)`)
		if r.status != tc.status {
			t.Fatalf("time %s: %+v", tc.time, r)
		}
		// One direct member sets the cost. The five soldiers under Scouts
		// are charged too, capped at the original minimum remaining time.
		checkValue(t, s.db, `SELECT printf('%.0f',dn_time_left*60) FROM tkey_character WHERE id_character=21`, tc.left)
		checkValue(t, s.db, `SELECT printf('%.0f',dn_time_left*60) FROM tkey_soldier_unit WHERE id_soldier_unit=51`, tc.unitLeft)
	}
}

func TestDissolveGroup(t *testing.T) {
	s := groupSimulation(t, subgroupTexts+`INSERT INTO tkey_item(id_item,dn_weight) VALUES(1,1);
 INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount) VALUES(33,1,1);
 UPDATE tkey_group SET fi_parent_group=33,fi_habitation=0 WHERE id_group=35;`)
	for _, tc := range []struct{ position, status int }{{11, 2}, {12, 5}} {
		if r := groupRun(t, s, tc.position, "DGRP", `myr_DiSsolve_GRoup(33)`); r.status != tc.status {
			t.Fatalf("dissolve: %+v", r)
		}
	}
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE dm_text='Stores remain' AND fi_player_position=12`, "1")
	if _, err := s.db.Exec(`DELETE FROM trel_group_x_item WHERE fi_group=33`); err != nil {
		t.Fatal(err)
	}
	if r := groupRun(t, s, 12, "DGRP", `myr_DiSsolve_GRoup(33)`); r.status != 7 {
		t.Fatalf("empty: %+v", r)
	}
	checkValue(t, s.db, `SELECT count(*) FROM tkey_group WHERE id_group IN (33,35)`, "0")
}

func TestDissolveGroupDependentUnits(t *testing.T) {
	s := groupSimulation(t, subgroupTexts+`UPDATE tkey_soldier_unit SET fi_group=35,dn_time_left=1;
 UPDATE tkey_group SET fi_parent_group=33,fi_habitation=0 WHERE id_group=35;`)
	if r := groupRun(t, s, 12, "DGRP", `myr_DiSsolve_GRoup(33)`); r.status != 5 {
		t.Fatalf("soldiers in a direct subgroup: %+v", r)
	}
	// The legacy person list only goes one level deep. Do not fall
	// through to recursive unit deletion on an unsupported tree (#166).
	if _, err := s.db.Exec(`INSERT INTO tkey_group(id_group,fi_parent_group,fi_leading_character) VALUES(36,35,25);
 UPDATE tkey_soldier_unit SET fi_group=36;`); err != nil {
		t.Fatal(err)
	}
	if r := groupRun(t, s, 12, "DGRP", `myr_DiSsolve_GRoup(33)`); r.status != 2 {
		t.Fatalf("soldiers two levels down: %+v", r)
	}
	checkValue(t, s.db, `SELECT count(*) FROM tkey_group WHERE id_group IN (33,35,36)`, "3")
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_soldier_unit WHERE fi_group=36`, "1")
}

func TestOfflineSubgroups(t *testing.T) {
	s := restSimulation(t, offlineFixture+subgroupTexts+`
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,db_date_parameter,db_retry_parameter,db_executor_parameter) VALUES
 ('SWPG','WEOB','switch_parent_group','wechsle_Obergruppe','myr_SWitch_Parent_Group',1,1,1),
 ('DGRP','LGRP','dissolve_group','löse_Gruppe_auf','myr_DiSsolve_GRoup',1,1,1);
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5),(6);
 UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=1,dl_move_cycle=1,dn_setup_location_knowledge_radius=0;
 UPDATE tkey_Mystic_Realms_position SET db_active=1,fi_main_character=23 WHERE id_position=12;
 INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord) VALUES(0,0,0);
 INSERT INTO tkey_habitation(id_habitation,fi_map) VALUES(0,1);
 INSERT INTO tkey_building(id_building,fi_map,fi_creation_origin,fi_location_in_habitation) VALUES(0,1,NULL,NULL);
 INSERT INTO tkey_dungeon(id_dungeon,fi_map) VALUES(0,1);
 INSERT INTO tkey_dungeon_level(fi_dungeon,id_dungeon_level) VALUES(0,0);
 INSERT INTO tkey_group(id_group,fi_map,fi_x_coord,fi_y_coord,fi_leading_character,ds_group_name,ds_group_name_german) VALUES
 (0,1,0,0,0,NULL,NULL),(33,1,3,8,23,'Old','Alt'),(34,1,3,8,21,'Lights','Lichter');
 UPDATE tkey_character SET fi_group=34,fi_soul_in_group=34 WHERE id_character=22;`)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	inbox := writeMoves(t, map[string]string{
		"one.txt": "begin_Mys(7,11,pilot,31,Orchid)\nswitch_parent_group(g#34,g#31)\nend_Mys()",
		"two.txt": "begin_Mys(7,12,second,32,Quartz)\ndissolve_group(g#33)\ndissolve_group(g#34)\nend_Mys()",
	})
	out := filepath.Join(t.TempDir(), "out")
	if err := RunOffline(t.Context(), source, inbox, out, 7, 1); err != nil {
		t.Fatal(err)
	}
	db := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, db, `SELECT group_concat(fi_order||':'||fi_order_execution_status ORDER BY fi_order,fi_order_execution_status) FROM tdta_order_to_be_executed`, "DGRP:2,DGRP:7,SWPG:7")
	checkValue(t, db, `SELECT fi_parent_group FROM tkey_group WHERE id_group=34 AND NOT EXISTS(SELECT 1 FROM tkey_group WHERE id_group=33)`, "31")
	checkValue(t, db, `PRAGMA integrity_check`, "ok")
	checkValue(t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
	for _, name := range []string{"position-11.txt", "position-12.txt"} {
		data, err := os.ReadFile(filepath.Join(out, "cycle-1/reports", name))
		if err != nil || strings.Contains(string(data), "Joined the company") != (name == "position-11.txt") || strings.Contains(string(data), "Disbanded") != (name == "position-12.txt") {
			t.Fatalf("%s: %s (%v)", name, data, err)
		}
	}
}
