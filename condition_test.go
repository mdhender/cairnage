// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"path/filepath"
	"testing"
)

const conditionFixture = `INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost) VALUES
 ('HAST','HATZ','has_time_left','hat_Zeit_übrig','myr_HaS_Time_left',1),
 ('HASA','HATT','has_ableness','hat_Tauglichkeit','myr_HAS_Ableness',1),
 ('ISFO','ISGM','is_my_follower','ist_mein_Gefolgsmann','myr_IS_my_Follower',1),
 ('NOT','NCHT','not','nicht','Not',0),('AND','UND','and','und','And',0),
 ('OR','ODER','or','oder','Or',0),('XOR','ENOD','xor','entweder_oder','xor',0);`

func TestConditionalOrders(t *testing.T) {
	s := restSimulation(t, orderDayFixture+conditionFixture+`
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(2);
 INSERT INTO tfix_user_error_type(id_user_error_type) VALUES(1);
 UPDATE tkey_character SET dd_current_health=1,dd_current_soul_health=1;`)
	inbox := writeMoves(t, map[string]string{"orders.txt": `begin_Mys(7,11,pilot,31,Orchid)
if HASA("c#21") > .9 then rest("c#23")
nap: rest("c#21")
wenn nicht HATT("c#21") < .9 und BEER("nap") dann ruhe(,2,,"c#22")
if ORSU("nap") and (ORSU("east",$NO) xor ORSU(west)) or ISFO("east") then rest("c#23")
east: rest(2,,,"c#21")
west: rest(3,,,"c#21")
if HAST("c#21") and then rest("c#21")
if HASA("c#21",1) then rest("c#21")
if (ISFO("c#21") then rest("c#21")
if ISFO(Shell("no")) then rest("c#21")
if ISFO("bad#21") then rest("c#21")
if ORSU(east) or ORSU(missing) or HAST("c#21") then rest("c#21")
end_Mys()`})
	if err := CompileMoves(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT dl_last_move_syntax_errors FROM tkey_Mystic_Realms_position WHERE id_position=11`, "6")
	// #173: six actions, five predicate charges, one retained charge and six penalties.
	checkValue(t, s.db, `SELECT dd_last_move_size FROM tkey_Mystic_Realms_position WHERE id_position=11`, "15.6")
	checkValue(t, s.db, `SELECT ds_condition_line FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=4 AND db_compile_on_2nd_pass=0 AND dd_line_cost=3.5`, `myr_ORder_SUccessful(2) And ( myr_ORder_SUccessful(5,False) xor myr_ORder_SUccessful(6) ) Or myr_IS_my_Follower('east')`)
	if err := s.executeOrders(t.Context()); err != nil {
		t.Fatal(err)
	}
	// The first order skipped. Rest raised 21's ableness, so 22 tried
	// to rest but had no time. The skipped order used no retries.
	const states = `SELECT group_concat(fi_order_execution_status||'/'||dl_retries_left ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed WHERE id_order_to_be_executed<=3`
	checkValue(t, s.db, states, "0/3,7/3,2/1")
	var path string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&path); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := OpenDatabase(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s.db = db
	s.date++
	if _, err := s.db.Exec(`UPDATE tkey_character SET dn_time_left=1 WHERE id_character=22`); err != nil {
		t.Fatal(err)
	}
	if err := s.executeOrders(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, states, "7/3,7/3,7/1")
	checkValue(t, s.db, `PRAGMA integrity_check`, "ok")
	checkValue(t, s.db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
}

func TestConditionValues(t *testing.T) {
	s := restSimulation(t, buildingFixture+`
 UPDATE tkey_group SET fi_map=0,fi_x_coord=0,fi_y_coord=0,fi_building=7 WHERE id_group=31;
 UPDATE tkey_building SET fi_map=0,fi_x_coord=0,fi_y_coord=0,fi_habitation=5 WHERE id_building=7;
 UPDATE tkey_character SET dd_current_health=1,dd_current_soul_health=1,dd_current_freshness=1,dn_time_left=.1256,db_imprisoned=id_character=23;
 UPDATE tkey_soldier_unit SET dn_time_left=.075,dn_freshness=.25,dn_unwounded=.8;
 INSERT INTO tkey_item(id_item,ds_item_name,dn_weight) VALUES(9,'Axe',2);
 INSERT INTO trel_building_x_item(fi_building,fi_item,dl_amount,dn_fraction) VALUES(7,9,2,.3456);`)
	for line, want := range map[string]bool{
		`myr_HAS_Item('b#7','Axe') = 2.346`:              true,
		`myr_HAS_Item('c#22',9) > 0`:                     false,
		`myr_HaS_Time_left('D''Arcy') = .126`:            true,
		`myr_HaS_Time_left('g#31') < .075`:               false,
		`myr_HaS_Time_left('g#31') <= .075`:              true,
		`myr_HAS_Ableness('so#51') = .4`:                 true,
		`myr_INside_Group('c#22','g#32')`:                true,
		`myr_INside_Group('c#22','g#31')`:                false,
		`myr_INside_Group('c#23','g#32')`:                false,
		`myr_INside_Building('c#22','b#7')`:              true,
		`myr_INside_Building('c#22','b#7',False)`:        false,
		`myr_INside_Habitation('c#22','h#5')`:            true,
		`myr_INside_Habitation('c#22','h#5',Null,False)`: false,
		`myr_INside_Habitation('c#22','h#5',False,True)`: false,
		`myr_IN_Same_Area('c#21','3/8')`:                 true,
		`myr_IN_Same_Area('c#21','b#7')`:                 true,
		`myr_IN_Same_Area('c#21','c#21')`:                false,
		`myr_IN_Same_Area('c#21','c#25')`:                false,
		`myr_IS_my_Follower('c#25')`:                     false,
		`myr_HaS_Time_left('c#25')`:                      false,
		`True Or False And False xor True`:               false,
		`True Or (False And False xor True)`:             true,
		`Not myr_HaS_Time_left('c#21') >= .1`:            false,
	} {
		if got, err := s.orderCondition(t.Context(), 11, line); err != nil || got != want {
			t.Errorf("%s: got %t, %v; want %t", line, got, err, want)
		}
	}
	checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error`, "0")
	if ok, err := s.orderCondition(t.Context(), 11, `myr_INside_Building('g#31','b#7','invalid')`); err != nil || ok {
		t.Fatal(ok, err)
	}
	checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error AND ds_entry_text LIKE 'Invalid Boolean:%'`, "1")
	// #172: two equally able characters yield (1/2 + 1)/2, not 1.
	if _, err := s.db.Exec(`DELETE FROM tkey_soldier_unit`); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.orderCondition(t.Context(), 11, `myr_HAS_Ableness('g#32') = .75`); err != nil || !ok {
		t.Fatal(ok, err)
	}
}
