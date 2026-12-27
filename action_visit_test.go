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

const visitOrders = `
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution,ds_order_description) VALUES
 ('ENTB','BEGE','enter_building','betrete_Gebäude','myr_ENTer_Building',1,1,1,0,1,1,'enter <#2>'),
 ('EXIB','VEGE','exit_building','verlasse_Gebäude','myr_EXIt_Building',1,1,1,0,1,1,'leave <#2>'),
 ('VBUI','BSGE','visit_building','besuche_Gebäude','myr_Visit_BUIlding',1,1,1,1,1,1,'visit <#2>'),
 ('VTAV','BSTA','visit_taverns','besuche_Tavernen','myr_Visit_TAVerns',1,1,1,1,1,1,'visit taverns');`

func TestPublicVisit(t *testing.T) {
	for _, tc := range []struct {
		name, setup, code, minutes, phrase string
		status                             int
	}{
		{"direct search fails", ``, "VBUI", "1440", "visit this building", 2},
		{"half day affordable", ``, "ENTB", "715", "The bell rings", 7},
		{"unstable", `UPDATE tkey_building SET dn_condition=.1;`, "ENTB", "1435", "unstable", 5},
		{"oversize stack", `UPDATE tkey_item SET dn_length=1.6;`, "ENTB", "1435", "too large", 5},
		{"underground restriction", `UPDATE tkey_race SET db_go_underground=0;`, "ENTB", "1435", "nobody", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, buildingFixture+visitOrders+`
    INSERT INTO tfix_building_type(id_building_type,db_public,ds_type_name) VALUES(20,1,'Clock');
    UPDATE tkey_building SET fi_building_type=20,dn_condition=1,dn_entry_fee=3,db_inhabitated=1 WHERE id_building=8;
    UPDATE tkey_character SET fi_race=1 WHERE id_character=21;
    INSERT INTO tkey_item(id_item,dn_weight,dn_price,dn_length,db_money,dn_money_value,db_divisible) VALUES(1,1,1,0,1,1,1);
    INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,1,2);
    INSERT INTO tkey_text(id_text,dm_text) VALUES(2950,'The bell rings'),(2922,'unstable'),(2923,'unstable'),(2930,'too large'),(2931,'too large'),(2934,'nobody'),(2935,'nobody');`+tc.setup)
			s.random = rand.New(schedulerMidpoint{})
			runBuildingOrder(t, s, tc.code, `'c#21','b#8'`, tc.status)
			checkValue(t, s.db, `SELECT printf('%.0f',1440*dn_time_left) FROM tkey_character WHERE id_character=21 AND fi_body_map=1 AND fi_building=0 AND fi_soul_in_building=0`, tc.minutes)
			checkValue(t, s.db, `SELECT dl_amount FROM trel_character_x_item WHERE fi_character=21`, "2") // #159
			var text string
			if err := s.db.QueryRow(`SELECT dm_text FROM tdta_report WHERE id_report>0`).Scan(&text); err != nil || !strings.Contains(text, tc.phrase) {
				t.Fatalf("report %q: %v", text, err)
			}
		})
	}
}

func TestOfflineVisits(t *testing.T) {
	// Separate prepared starts. Neither character changes settlement.
	s := restSimulation(t, offlineFixture+visitOrders+`
 INSERT INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(5,'b');
 INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord) VALUES(0,0,0);
 INSERT INTO tkey_habitation(id_habitation,fi_map) VALUES(0,1);
 INSERT INTO tkey_group(id_group,fi_map) VALUES(0,1);
 INSERT INTO tkey_building(id_building,fi_map,fi_creation_origin,fi_location_in_habitation) VALUES(0,1,NULL,NULL);
 INSERT INTO tkey_dungeon(id_dungeon,fi_map) VALUES(0,1);
 INSERT INTO tkey_dungeon_level(fi_dungeon,id_dungeon_level) VALUES(0,0);
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5),(6);
 UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=1,dl_move_cycle=1,dn_setup_location_knowledge_radius=0;
 UPDATE tkey_Mystic_Realms_position SET db_active=1,fi_main_character=24 WHERE id_position=12;
 UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_body_map=1,fi_body_x_coord=3,fi_body_y_coord=8,fi_soul_map=1,fi_soul_x_coord=3,fi_soul_y_coord=8 WHERE id_character=21;
 INSERT INTO tkey_character(id_character,ds_first_name,fi_habitation,fi_soul_in_habitation,cf_physical_game,cf_ordering_game,dn_time_left,fi_race,dd_age,dd_body_age,dd_current_freshness) VALUES(24,'Wren',1,1,7,7,1,1,25,25,1);
 INSERT INTO tfix_building_type(id_building_type,db_public,db_lodging) VALUES(1,1,1);
 INSERT INTO tkey_building(id_building,fi_building_type,fi_map,fi_x_coord,fi_y_coord,ds_building_name,fi_creation_origin,fi_location_in_habitation) VALUES(7,1,1,3,8,'Keep',NULL,NULL);
 INSERT INTO tkey_text(id_text,dm_text) VALUES(8707,'Inside the keep'),(8724,'Back outside'),(651,'Tavern payment: <#2>');
 UPDATE tkey_habitation SET cf_inhabitants=500 WHERE id_habitation=1;
 INSERT INTO tkey_market(fi_habitation) VALUES(1);
 INSERT INTO tfix_skill(id_skill,db_allow_amateur_level,db_acquire_by_doing,dn_difficulty) VALUES(2,1,1,1);
 INSERT INTO tkey_item(id_item,dn_weight,dn_price,db_money,dn_money_value,db_divisible) VALUES(1,1,1,1,1,1);
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(24,1,20);`)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	inbox := writeMoves(t, map[string]string{"outside.txt": "begin_Mys(7,11,pilot,31,Orchid)\nenter_building(c#21,b#7)\nexit_building(c#21)\nvisit_building(c#21,b#7)\nend_Mys()", "town.txt": "begin_Mys(7,12,second,32,Quartz)\nvisit_taverns(c#24,,0.25,1,0)\nend_Mys()"})
	out := filepath.Join(t.TempDir(), "out")
	if err := RunOffline(t.Context(), source, inbox, out, 7, 1); err != nil {
		t.Fatal(err)
	}
	db := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, db, `SELECT group_concat(fi_order||':'||fi_order_execution_status ORDER BY fi_order) FROM tdta_order_to_be_executed`, "ENTB:7,EXIB:7,VBUI:2,VTAV:7")
	checkValue(t, db, `SELECT count(*) FROM tkey_character WHERE (id_character=21 AND fi_body_map=1 AND fi_building=0) OR (id_character=24 AND fi_habitation=1 AND fi_building=0)`, "2")
	checkValue(t, db, `SELECT dl_amount+dn_fraction<20 FROM trel_character_x_item WHERE fi_character=24 AND fi_item=1`, "1")
	checkValue(t, db, `PRAGMA integrity_check`, "ok")
	checkValue(t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
	for _, name := range []string{"position-11.txt", "position-12.txt"} {
		data, err := os.ReadFile(filepath.Join(out, "cycle-1/reports", name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "Inside the keep") != (name == "position-11.txt") || strings.Contains(string(data), "Tavern payment") != (name == "position-12.txt") {
			t.Errorf("%s: %s", name, data)
		}
	}
}
