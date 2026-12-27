// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"path/filepath"
	"strings"
	"testing"
)

const equipFixture = `
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution)
 VALUES('EQUP','AUSR','equip','ausrüste','myr_EQUiP',1,1,1,1,1,1);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (1300,'<#1>: <#3 "travel","combat">','<#1>: <#3 "Reise","Kampf">'),(1301,'<#1>: <#3 "travel","combat">','<#1>: <#3 "Reise","Kampf">'),
 (1302,'Change <#2>','Wechsel <#2>'),(1303,'Keep <#2>','Behalte <#2>'),(1304,'Change <#2>, keep <#3>','Wechsel <#2>, behalte <#3>');
 INSERT INTO tfix_body_zone(id_body_zone) VALUES(0),(3);
 INSERT INTO tkey_item(id_item,ds_item_name,ds_item_name_german,dn_weight,db_equip,fi_body_zone,fi_continuous_effect)
 VALUES(0,'none','nichts',1,0,0,0),(7,'knife','Messer',1,0,0,0),(8,'cloak','Mantel',1,1,3,1);
 INSERT INTO tkey_item(id_item,ds_item_name,ds_item_name_german,dn_weight,fi_travel_mode,di_travel_speed,dn_carrying_capacity) VALUES(901,'horse','Pferd',400,1,4,40);
 INSERT INTO tdta_equipment(id_equipment,fi_clinch_weapon) VALUES(1,0),(2,7);
 UPDATE tkey_character SET fi_travel_equipment=1,fi_combat_equipment=2,fi_current_equipment=2,dn_agility=3,dn_quickness=3,dd_current_freshness=1,dn_time_left=1 WHERE id_character=21;`

func TestActionEquipOrders(t *testing.T) {
	s := restSimulation(t, orderDayFixture+equipFixture+`UPDATE tkey_character SET cf_physical_game=7,cf_ordering_game=7 WHERE id_character=21;`)
	inbox := writeMoves(t, map[string]string{"equip.txt": `begin_Mys(7,11,pilot,31,Orchid)
equip(c#21,0,0,0,0,0,horse)
end_Mys()`})
	if err := RunThroughOrders(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT fi_order||':'||fi_order_execution_status FROM tdta_order_to_be_executed`, "EQUP:7")
	checkValue(t, s.db, `SELECT fi_mount FROM tkey_character JOIN tdta_equipment ON id_equipment=fi_current_equipment WHERE id_character=21 AND fi_current_equipment=fi_travel_equipment`, "901")
}

func TestActionEquipTravelMount(t *testing.T) {
	s := marketSimulation(t, transportFixture+equipFixture+`
 INSERT INTO tfix_game_object(id_game_object) VALUES(13);
 UPDATE tkey_character SET fi_body_map=0,fi_soul_map=0,fi_group=31,fi_soul_in_group=31 WHERE id_character=21;
 DELETE FROM trel_character_x_item;
 INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount) VALUES(31,1,100);
 UPDATE tkey_item SET dn_price=2,dn_bulk=1,dn_pf_variable_e=0 WHERE id_item=901;
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_consumption,dd_buy_price,dd_sale_price) VALUES(900,901,4,0,2,1);
 INSERT INTO tkey_text(id_text,dm_text) VALUES(8108,'Giving'),(8105,'Given: <#1>');
 UPDATE tfix_travel_mode SET dn_overload_per_speed_penalty=4 WHERE id_travel_mode=1;
 `)
	for _, o := range []executionOrder{
		{position: 11, code: "BUY", line: `myr_BUY('g#31',2,'horse',5)`},
		{position: 11, code: "TRIT", line: `myr_TRansfer_ITem('g#31','c#21',0,2,'horse')`},
	} {
		r, err := s.executeAction(t.Context(), o)
		if err != nil || r.status != 7 {
			t.Fatalf("%s: %+v %v", o.code, r, err)
		}
	}
	checkValue(t, s.db, `SELECT dd_amount_stored FROM trel_market_x_item WHERE fi_item=901`, "2")
	checkValue(t, s.db, `SELECT count(*) FROM trel_group_x_item WHERE fi_item=901`, "0")
	checkValue(t, s.db, `SELECT printf('%g:%g',dl_amount,dn_item_condition) FROM trel_character_x_item WHERE fi_character=21 AND fi_item=901`, "2:1")
	// EXIH cannot leave the settlement (#95). Start the next day outside
	// with the purchased inventory intact.
	if _, err := s.db.Exec(`UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_body_map=1,fi_soul_map=1,dn_time_left=1 WHERE id_character=21`); err != nil {
		t.Fatal(err)
	}
	r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "EQUP", line: `myr_EQUiP('c#21',False,0,0,0,0,'Pferd')`})
	if err != nil || r.status != 7 || !strings.Contains(reportText(t, s, r.report), "horse as mount") {
		t.Fatalf("equip: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT printf('%g',dn_time_left) FROM tkey_character WHERE id_character=21 AND fi_current_equipment=1`, "1")
	r, err = s.executeAction(t.Context(), executionOrder{position: 11, code: "MOV", line: `myr_MOVe('c#21','3')`})
	if err != nil || r.status != 7 || r.actor.x != 4 {
		t.Fatalf("move: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.762159")
}

func TestActionEquipWorn(t *testing.T) {
	s := restSimulation(t, equipFixture+`
 INSERT INTO trel_equipment_x_item_worn VALUES(2,8,3,1),(1,7,0,1);`)
	s.chaos = -1 // neutral Personal_Luck
	// One extra cloak covering two body parts costs 10 seconds. Forced
	// rechecks count both cloaks; switching back removes only one (#145).
	for _, tc := range []struct{ args, want string }{
		{`0,7,8,7,8,901,'cloak','Mantel'`, "1:10"},
		{`0,'unknown'`, "1:30"},
		{`True`, "2:40"},
		{`0,7`, "1:50"},
	} {
		r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "EQUP", line: `myr_EQUiP('c#21',` + tc.args + `)`})
		if err != nil || r.status != 7 {
			t.Fatalf("%s: %+v %v", tc.args, r, err)
		}
		checkValue(t, s.db, `SELECT printf('%d:%.0f',fi_current_equipment,(1-dn_time_left)*36000) FROM tkey_character WHERE id_character=21`, tc.want)
		if tc.args != "0,7" {
			checkValue(t, s.db, `SELECT printf('%d:%d:%d:%d:%d',fi_clinch_weapon,fi_melee_weapon,fi_secondary_melee_weapon,fi_ranged_weapon,fi_mount) FROM tdta_equipment WHERE id_equipment=1`, "7:8:7:8:901")
			checkValue(t, s.db, `SELECT group_concat(printf('%d:%d:%d',fi_item,fi_body_zone,dl_amount)) FROM trel_equipment_x_item_worn WHERE fi_equipment=1`, "8:3:2")
		}
	}
	checkValue(t, s.db, `SELECT fi_mount FROM tdta_equipment WHERE id_equipment=1`, "0")
	checkValue(t, s.db, `SELECT count(*) FROM trel_equipment_x_item_worn WHERE fi_equipment=1`, "0")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_spell_in_effect`, "0") // #141
	checkValue(t, s.db, `SELECT count(*) FROM trel_character_x_item`, "0")
}

func TestActionEquipRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, extra                 string
		position, status, userError int
		want                        string
	}{
		{"wrong position", "", 12, 2, 0, "2:36000:0"},
		{"no time", `UPDATE tkey_character SET dn_time_left=0;`, 11, 2, 1, "2:0:0"},
		{"insufficient time saves the list", `UPDATE tkey_character SET dn_time_left=1./36000;`, 11, 5, 0, "2:1:1"},
		{"unassigned set #140", `UPDATE tkey_character SET fi_travel_equipment=0;`, 11, 0, 0, "2:36000:0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, equipFixture+tc.extra)
			r, err := s.executeAction(t.Context(), executionOrder{position: tc.position, code: "EQUP", line: `myr_EQUiP('c#21',False,0,0,0,0,0,8)`})
			if err != nil || r.status != tc.status || r.userError != tc.userError {
				t.Fatalf("%+v %v", r, err)
			}
			checkValue(t, s.db, `SELECT printf('%d:%.0f:%d',fi_current_equipment,dn_time_left*36000,(SELECT count(*) FROM trel_equipment_x_item_worn)) FROM tkey_character WHERE id_character=21`, tc.want)
		})
	}
}
