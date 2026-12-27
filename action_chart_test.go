// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"path/filepath"
	"testing"
)

const chartFixture = `
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,ds_order_description,ds_order_description_german)
 VALUES('CHRT','KART','chart','kartografiere','myr_CHaRT',1,1,1,1,'<#1> was charting','<#1> kartografierte');
 INSERT INTO trel_order_x_order_parameter VALUES('CHRT','days',1,1);
 UPDATE tkey_text SET dm_text='Error: <#2>',dm_text_german='Fehler: <#2>' WHERE id_text=90;
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(2210,'Missing location.','Ort fehlt.');`

func TestChartCompile(t *testing.T) {
	s := restSimulation(t, chartFixture)
	inbox := writeMoves(t, map[string]string{"chart.txt": `begin_Mys(7,11,pilot,31,Orchid)
chart("c#21")
chart("g#31",0,13,5,8,10,12,-1)
chart("c#21",,8)
chart("c#21",-1)
chart("so#51",1)
chart("g#31",1,8,,13)
end_Mys()`})
	if err := CompileMoves(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT group_concat(ds_order_line,';' ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed WHERE fi_order='CHRT'`,
		`myr_CHaRT('c#21');myr_CHaRT('g#31',0,13,5,8,10,12,-1);myr_CHaRT('c#21',Null,8)`)
}

// #151: even a character directly in an area sees neither the obvious
// dungeon nor the hidden one. Only the private error survives a restart.
func TestChartEmptyLocation(t *testing.T) {
	s := restSimulation(t, chartFixture+walkingFixture+`
 UPDATE tkey_dungeon SET fi_x_coord=3,dn_hiddeness=0;
 INSERT INTO tkey_dungeon(id_dungeon,fi_map,fi_x_coord,fi_y_coord,ds_dungeon_name,dn_hiddeness) VALUES(43,1,3,8,'Vault',10);
 UPDATE tkey_character SET cf_name_presented='Scout',cf_name_presented_german='Späher' WHERE id_character=21;`)
	r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "CHRT", line: `myr_CHaRT('c#21',1,8)`})
	if err != nil || !r.executed || r.status != 2 || r.userError != 0 || r.report == 0 || r.preparation != 1 {
		t.Fatalf("result %+v: %v", r, err)
	}
	var path string
	if err := s.db.QueryRowContext(t.Context(), `SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&path); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := OpenDatabase(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	checkValue(t, db, `SELECT dm_text||'|'||dm_text_german FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=21 AND fi_player_position=11`,
		"Error: Scout was charting\nMissing location.|Fehler: Späher kartografierte\nOrt fehlt.")
	checkValue(t, db, `SELECT count(*) FROM tdta_report WHERE fi_player_position=12`, "0")
	checkValue(t, db, `SELECT count(*) FROM tkey_character WHERE id_character=21 AND dn_time_left=1 AND fi_body_x_coord=3 AND fi_body_y_coord=8`, "1")
	checkValue(t, db, `SELECT count(*)+(SELECT count(*) FROM tdta_report_area_sighting)+(SELECT count(*) FROM trel_character_knows_hidden_place) FROM tdta_report_area_explored`, "0")
}

func TestChartGroupPreparation(t *testing.T) {
	s := restSimulation(t, chartFixture)
	o := executionOrder{position: 11, code: "CHRT", line: `myr_CHaRT('g#31')`}
	r, err := s.executeAction(t.Context(), o)
	if err != nil || r.status != 4 || r.preparation != .125 || r.report != 0 {
		t.Fatalf("preparation %+v: %v", r, err)
	}
	checkValue(t, s.db, `SELECT group_concat(printf('%g',dn_time_left) ORDER BY id_character) FROM tkey_character`, "0,0.125,0.125")
	checkValue(t, s.db, `SELECT printf('%g',dn_time_left) FROM tkey_soldier_unit`, "0.125")
	if _, err := s.db.ExecContext(t.Context(), `UPDATE tkey_character SET dn_time_left=.875; UPDATE tkey_soldier_unit SET dn_time_left=1`); err != nil {
		t.Fatal(err)
	}
	o.preparation = r.preparation
	r, err = s.executeAction(t.Context(), o)
	if err != nil || r.status != 2 || r.preparation != 1 || r.report == 0 {
		t.Fatalf("completion %+v: %v", r, err)
	}
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report JOIN trel_report_x_group ON fi_report=id_report WHERE fi_group=31 AND fi_player_position=11`, "Error: Watch was charting\nMissing location.")
	checkValue(t, s.db, `SELECT count(*) FROM tkey_character WHERE dn_time_left=.875`, "3")
	checkValue(t, s.db, `SELECT count(*) FROM tkey_soldier_unit WHERE dn_time_left=1`, "1")
}
