// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const unavailableFixture = `
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution) VALUES
 ('ATK','ANGR','attack','greife_an','myr_ATtacK',1,1,1,1,1,1),
 ('EXDU','ERVE','explore_dungeon','erforsche_Verlies','myr_EXplore_Dungeon',1,1,1,0,1,1),
 ('STEL','STEL','steal','stehle','myr_STEaL',1,1,1,1,1,1),
 ('ESC','ENTK','escape','entkomme','myr_ESCape',1,1,1,1,1,1);
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(2),(5);
 INSERT INTO tfix_Mystic_Realms_simulation_status VALUES(2,'parallel');`

// tableDump renders every table except those the scheduler and reports own.
func tableDump(t *testing.T, db *sql.DB, skip ...string) string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), `SELECT name FROM sqlite_schema WHERE type='table' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(skip, name) {
			tables = append(tables, name)
		}
	}
	rows.Close()
	dump := ""
	for _, table := range tables {
		rows, err := db.QueryContext(t.Context(), `SELECT * FROM "`+table+`"`)
		if err != nil {
			t.Fatal(err)
		}
		columns, _ := rows.Columns()
		for rows.Next() {
			values := make([]any, len(columns))
			pointers := make([]any, len(columns))
			for i := range values {
				pointers[i] = &values[i]
			}
			if err := rows.Scan(pointers...); err != nil {
				t.Fatal(err)
			}
			dump += fmt.Sprintln(table, values)
		}
		rows.Close()
	}
	return dump
}

// #181: one order from each group compiles, then finishes unsuccessfully on
// its first attempt without time, repeats or any other change to the world.
func TestUnavailableOrders(t *testing.T) {
	s := restSimulation(t, unavailableFixture)
	inbox := writeMoves(t, map[string]string{"move.txt": `begin_Mys(7,11,pilot,31,Orchid)
attack(0,2,1,"g#31","c#23",yes)
explore_dungeon("c#21","Vault",2)
stehle("c#21","c#23",1,no,10,-1)
attack("c#21","c#23",yes,-1)
attack("x#21","c#23")
explore_dungeon("c#21","Vault",0)
steal("c#21","c#23",1,no,10,-1,"Sword")
end_Mys()`})
	if err := CompileMoves(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	// The last steal fails because its amount is checked as a name (#182).
	checkValue(t, s.db, `SELECT group_concat(ds_order_line||'/'||printf('%g',dd_line_cost)||'/'||dl_retries_left||'/'||dl_repeats_left,';' ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`,
		`myr_ATtacK(0,2,1,'g#31','c#23','yes')/2/2/1;myr_EXplore_Dungeon('c#21','Vault',2)/1/3/0;myr_STEaL('c#21','c#23',1,'no',10,-1)/1/3/0`)
	checkValue(t, s.db, `SELECT dl_last_move_syntax_errors FROM tkey_Mystic_Realms_position WHERE id_position=11`, "4")
	if _, err := s.db.ExecContext(t.Context(), `UPDATE tdta_order_to_be_executed SET dl_module_day=13`); err != nil {
		t.Fatal(err)
	}
	skip := []string{"tdta_order_to_be_executed", "tdta_report", "trel_report_x_character", "trel_report_x_group", "tdta_simulation_log", "tdta_simulation_process", "tkey_Mystic_Realms_game", "sqlite_sequence"}
	before := tableDump(t, s.db, skip...)
	for range 2 { // Nothing is due the second time.
		if err := s.executeOrders(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if after := tableDump(t, s.db, skip...); after != before {
		old, updated := strings.Split(before, "\n"), strings.Split(after, "\n")
		t.Fatalf("world changed: removed %q, added %q", slices.DeleteFunc(slices.Clone(old), func(l string) bool { return slices.Contains(updated, l) }),
			slices.DeleteFunc(updated, func(l string) bool { return slices.Contains(old, l) }))
	}
	// Only the four rejected lines log errors; execution logs none.
	checkValue(t, s.db, `SELECT coalesce(group_concat(ds_entry_text,';' ORDER BY id_simulation_log_entry),'') FROM tdta_simulation_log WHERE db_error`,
		"Position 11 line 4: syntax error;Position 11 line 5: syntax error;Position 11 line 6: syntax error;Position 11 line 7: syntax error")
	checkValue(t, s.db, `SELECT group_concat(fi_order_execution_status||'/'||dl_retries_left||'/'||dl_repeats_left||'/'||dl_executing_game_object_id,';' ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`,
		"5/2/0/31;5/3/0/21;5/3/0/21")
	checkValue(t, s.db, `SELECT dm_text||'|'||dm_text_german FROM tdta_report JOIN trel_report_x_group ON fi_report=id_report WHERE fi_group=31 AND fi_player_position=11`,
		"ATK (attack) isn't available in this round.|ANGR (greife_an) ist in dieser Runde nicht verfügbar.")
	checkValue(t, s.db, `SELECT group_concat(dm_text||'|'||dm_text_german,';' ORDER BY id_report) FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=21`,
		"EXDU (explore_dungeon) isn't available in this round.|ERVE (erforsche_Verlies) ist in dieser Runde nicht verfügbar.;STEL (steal) isn't available in this round.|STEL (stehle) ist in dieser Runde nicht verfügbar.")
}

// The shared wrapper checks still apply: an executor without time left
// fails as a user error without a report.
func TestUnavailableOrderNoTime(t *testing.T) {
	s := restSimulation(t, unavailableFixture+`UPDATE tkey_character SET dn_time_left=0 WHERE id_character=21;`)
	r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "ESC", line: `myr_ESCape('c#21')`})
	if err != nil || r.status != 2 || r.userError != 1 || r.report != 0 {
		t.Fatalf("result %+v: %v", r, err)
	}
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE id_report>0`, "0")
}

// #207: CASP and CAIS check only what their wrappers check before the
// compile Stop, then finish like the other no-ops.
func TestUnavailableMagicOrders(t *testing.T) {
	s := restSimulation(t, unavailableFixture+`
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution) VALUES
 ('CASP','ZASP','cast_spell','Zauberspruch','myr_CASt_sPell',1,1,1,1,1,1),
 ('CAIS','ZAGS','cast_item_spell','Zaubergegenstand','myr_CAst_Item_Spell',1,1,1,1,1,1);`)
	inbox := writeMoves(t, map[string]string{"move.txt": `begin_Mys(7,11,pilot,31,Orchid)
cast_spell("c#21","fire ball",0,"c#23",yes,-4)
cast_item_spell("c#21","Wand","c#23")
cast_spell("c#21","")
cast_spell("c#21")
cast_spell("c#21","fire ball",-1)
cast_item_spell("c#21",-3)
cast_item_spell("c#21","zz#5")
end_Mys()`})
	if err := CompileMoves(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	// Arguments after the compile Stop are unchecked; an empty formula passes.
	checkValue(t, s.db, `SELECT group_concat(ds_order_line||'/'||printf('%g',dd_line_cost),';' ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`,
		`myr_CASt_sPell('c#21','fire ball',0,'c#23','yes',-4)/1;myr_CAst_Item_Spell('c#21','Wand','c#23')/1;myr_CASt_sPell('c#21','')/1`)
	checkValue(t, s.db, `SELECT dl_last_move_syntax_errors FROM tkey_Mystic_Realms_position WHERE id_position=11`, "4")
	if _, err := s.db.ExecContext(t.Context(), `UPDATE tdta_order_to_be_executed SET dl_module_day=13`); err != nil {
		t.Fatal(err)
	}
	skip := []string{"tdta_order_to_be_executed", "tdta_report", "trel_report_x_character", "trel_report_x_group", "tdta_simulation_log", "tdta_simulation_process", "tkey_Mystic_Realms_game", "sqlite_sequence"}
	before := tableDump(t, s.db, skip...)
	if err := s.executeOrders(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := tableDump(t, s.db, skip...); after != before {
		t.Fatalf("world changed:\n%s\n---\n%s", before, after)
	}
	checkValue(t, s.db, `SELECT group_concat(fi_order_execution_status||'/'||dl_repeats_left,';' ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`, "5/0;5/0;5/0")
	checkValue(t, s.db, `SELECT group_concat(dm_text||'|'||dm_text_german,';' ORDER BY id_report) FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=21`,
		"CASP (cast_spell) isn't available in this round.|ZASP (Zauberspruch) ist in dieser Runde nicht verfügbar.;"+
			"CAIS (cast_item_spell) isn't available in this round.|ZAGS (Zaubergegenstand) ist in dieser Runde nicht verfügbar.;"+
			"CASP (cast_spell) isn't available in this round.|ZASP (Zauberspruch) ist in dieser Runde nicht verfügbar.")
}

// #176 to #180: the orders without wrappers compile with their catalog
// syntax, including CWAR without a catalog routine and CALL without an
// executor, then finish like the other no-ops.
func TestUnavailableOrdersWithoutWrappers(t *testing.T) {
	s := restSimulation(t, unavailableFixture+`
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution) VALUES
 ('CWAR','ESTB','create_warrant','erstelle_Steckbrief',NULL,1,1,1,0,1,1),
 ('SPSO','TESO','split_soldier_unit','teile_Soldateneinheit','myr_SPlit_SOldier_unit',1,1,1,1,1,1),
 ('TRSO','ÜBSO','transfer_soldier_unit','übergebe_Soldateneinheit','myr_TRansfer_SOldier_unit',1,1,1,0,1,1),
 ('COSO','VESO','combine_soldier_units','vereinige_Soldateneinheiten','myr_COmbine_SOldier_units',1,1,1,0,1,1),
 ('CALL','MOBI','call_to_arms','Mobilmachung','myr_CALL_to_arms',1,1,1,0,0,1);`)
	inbox := writeMoves(t, map[string]string{"move.txt": `begin_Mys(7,11,pilot,31,Orchid)
create_warrant("c#21","c#23","Rivermark",0,1,"theft",50)
split_soldier_unit("so#51",2,"g#31")
transfer_soldier_unit("so#51","Watch",yes)
combine_soldier_units("so#51","so#52")
call_to_arms("Rivermark",10)
create_warrant("c#21","c#23","Rivermark",0,1)
split_soldier_unit("so#51",0)
transfer_soldier_unit("so#51","zz#31")
call_to_arms("zz#4")
call_to_arms("Rivermark",-5)
end_Mys()`})
	if err := CompileMoves(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT group_concat(ds_order_line||'/'||printf('%g',dd_line_cost),';' ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`,
		`myr_Create_WARrant('c#21','c#23','Rivermark',0,1,'theft',50)/1;myr_SPlit_SOldier_unit('so#51',2,'g#31')/1;`+
			`myr_TRansfer_SOldier_unit('so#51','Watch','yes')/1;myr_COmbine_SOldier_units('so#51','so#52')/1;myr_CALL_to_arms('Rivermark',10)/1`)
	checkValue(t, s.db, `SELECT dl_last_move_syntax_errors FROM tkey_Mystic_Realms_position WHERE id_position=11`, "5")
	if _, err := s.db.ExecContext(t.Context(), `UPDATE tdta_order_to_be_executed SET dl_module_day=13`); err != nil {
		t.Fatal(err)
	}
	skip := []string{"tdta_order_to_be_executed", "tdta_report", "trel_report_x_character", "trel_report_x_group", "tdta_simulation_log", "tdta_simulation_process", "tkey_Mystic_Realms_game", "sqlite_sequence"}
	before := tableDump(t, s.db, skip...)
	if err := s.executeOrders(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := tableDump(t, s.db, skip...); after != before {
		t.Fatalf("world changed:\n%s\n---\n%s", before, after)
	}
	checkValue(t, s.db, `SELECT group_concat(fi_order_execution_status||'/'||dl_repeats_left,';' ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`, "5/0;5/0;5/0;5/0;5/0")
	// CALL has no executor and runs first with a positional report; soldier
	// reports go to the unit's group.
	checkValue(t, s.db, `SELECT group_concat(coalesce(c.fi_character,g.fi_group,'-')||' '||dm_text||'|'||dm_text_german,';' ORDER BY id_report) FROM tdta_report
 LEFT JOIN trel_report_x_character c ON c.fi_report=id_report LEFT JOIN trel_report_x_group g ON g.fi_report=id_report WHERE fi_player_position=11 AND dm_text LIKE '%this round.'`,
		"- CALL (call_to_arms) isn't available in this round.|MOBI (Mobilmachung) ist in dieser Runde nicht verfügbar.;"+
			"21 CWAR (create_warrant) isn't available in this round.|ESTB (erstelle_Steckbrief) ist in dieser Runde nicht verfügbar.;"+
			"32 SPSO (split_soldier_unit) isn't available in this round.|TESO (teile_Soldateneinheit) ist in dieser Runde nicht verfügbar.;"+
			"32 TRSO (transfer_soldier_unit) isn't available in this round.|ÜBSO (übergebe_Soldateneinheit) ist in dieser Runde nicht verfügbar.;"+
			"32 COSO (combine_soldier_units) isn't available in this round.|VESO (vereinige_Soldateneinheiten) ist in dieser Runde nicht verfügbar.")
}
