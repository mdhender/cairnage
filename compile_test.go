// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"os"
	"path/filepath"
	"testing"
)

const moveFixture = `
INSERT INTO tkey_Adressen(id_Adress_Nr,fi_Land,ds_Vorname,ds_Nachname) VALUES(1,NULL,'Ada','Stone'),(2,NULL,'Ben','Hill');
INSERT INTO tkey_Spielteilnehmer(id_Spielteilnehmer,fi_Adresse,fi_Kreditkartenunternehmen,ds_login_name,ds_Kodewort)
 VALUES(31,1,NULL,'pilot','Orchid'),(32,2,NULL,'second','Quartz');
INSERT INTO tkey_Mystic_Realms_position(id_position,fi_game,fi_Spielteilnehmer,fi_send_report_mode,fi_receive_move_mode,
 fi_compression_format,fi_coat_of_arms_option,db_default_order_urgency,db_active,db_next_report_on_hold)
 VALUES(11,7,31,NULL,NULL,NULL,NULL,1,0,1),(12,7,32,NULL,NULL,NULL,NULL,0,1,0);
INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost) VALUES
 ('BMYS','BMYS','begin_Mys','beginne_Mys','Get_Compiling_Player',0),('EMYS','EMYS','end_Mys','beende_Mys','',0),
 ('REST','RUHE','rest','ruhe','myr_REST',1.5),('ORSU','BEER','order_successful','Befehl_erfolgreich','myr_ORder_SUccessful',0),
 ('IF','WENN','if','wenn','If',0),('THEN','DANN','then','dann','Then',0),('SD','SD','set_date','setze_Datum','myr_Set_Date',0.1);
UPDATE tfix_order SET db_date_parameter=1,db_retry_parameter=1,db_repeat_parameter=1,db_executor_parameter=1 WHERE id_order_code='REST';
INSERT INTO tfix_order_additional_parameter(id_order_additional_parameter) VALUES('days');
INSERT INTO trel_order_x_order_parameter VALUES('REST','days',1,1);
INSERT INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(0,NULL),(6,'c');
INSERT INTO tfix_user_error_type(id_user_error_type) VALUES(0);
INSERT INTO tdta_simulation_process(id_simulation_process) VALUES(0);
INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(0);
INSERT INTO tfix_report_type(id_report_type) VALUES(0),(2);
INSERT INTO tdta_report(id_report) VALUES(0);
INSERT INTO tfix_incoming_status(id_incoming_status) VALUES(0),(1),(2),(3),(4),(5),(6);`

func writeMoves(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const orderDayFixture = `
	INSERT INTO tfix_Mystic_Realms_simulation_status VALUES(2,'parallel');
	INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(7);
	INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord) VALUES(1,3,8);
	INSERT INTO tkey_title(id_title) VALUES(0);
	INSERT INTO tkey_people(id_people,fi_std_elite_soldier_type) VALUES(0,1);
	INSERT INTO tfix_special_ability(id_special_ability) VALUES(8),(9);
	INSERT INTO tdta_equipment(id_equipment) VALUES(0);
	UPDATE tkey_character SET cf_physical_game=7,cf_ordering_game=7,dn_time_left=0 WHERE id_character=22;`

const restMove = `begin_Mys(7,11,pilot,31,Orchid)
rest("c#22",0.5)
end_Mys()`

func TestRunThroughOrders(t *testing.T) {
	s := restSimulation(t, orderDayFixture)
	inbox := writeMoves(t, map[string]string{"local.txt": restMove})
	if err := RunThroughOrders(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT coalesce(group_concat(ds_entry_text),'') FROM tdta_simulation_log WHERE db_error`, "")
	checkValue(t, s.db, `SELECT printf('%.6f/%g',dd_current_freshness,dn_time_left) FROM tkey_character WHERE id_character=22`, "0.984189/1")
	checkValue(t, s.db, `SELECT dm_text FROM tdta_order_to_be_executed JOIN tdta_report ON id_report=fi_execution_report WHERE fi_order_execution_status=7 AND dl_executing_game_object_id=22`, "North was resting")
	checkValue(t, s.db, `SELECT dl_current_module_date FROM tkey_Mystic_Realms_game WHERE fi_simulation_status=0 AND db_current_module_date_updated=0`, "13")
}

func TestCompileMoves(t *testing.T) {
	db := simulationDB(t, moveFixture+`
	INSERT INTO tdta_message(id_message) VALUES(1),(2),(3),(4),(5),(6),(7),(8);
	INSERT INTO tdta_incoming(fi_message,ds_move_file_name,fi_incoming_status,dt_time_received,dl_compilation_postponed_until) VALUES
	(1,'empty.txt',0,'2008-02-01',0),(2,'wrong.txt',0,'2008-02-07',0),(3,'old.txt',0,'2008-02-03',0),
	(4,'held.txt',3,'2008-02-06',14),(5,'early.txt',0,'2008-02-05',0),(6,'new.txt',0,'2008-02-04',0),
	(7,'duplicate.txt',0,'2008-02-04',0),(8,'invalid.txt',0,'2008-02-08',0);`)
	const begin = `begin_Mys(7,11,pilot,31,Orchid)`
	const move = `preamble
beginne_Mys(7,11,"Stone, Ada",31,"ORCHID")
set_date(2)
if order_successful("later") then rest("C#17",0.5)
later: ruhe(3,45,2,_
42,1) ; continued
wenn Befehl_erfolgreich(later,False) dann rest(,,,22)
if order_successful(missing) then rest("Nobody")
rest("bad",-1)
rest(Shell("never"))
rest("bad#3")
beende_Mys()
rest("after")`
	inbox := writeMoves(t, map[string]string{"empty.txt": "\t; comment\r\n", "wrong.txt": `begin_Mys(7,12,pilot,31,Orchid)`, "invalid.txt": `begin_Mys(7,11,pilot,31,wrong)`, "held.txt": begin, "early.txt": `begin_Mys(7,12,second,32,Quartz,20)`, "old.txt": begin, "new.txt": begin, "duplicate.txt": move})
	checkpoint := filepath.Join(t.TempDir(), "checkpoint")
	if err := CompileMoves(t.Context(), db, 7, inbox, checkpoint); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(fi_incoming_status,',' ORDER BY fi_message) FROM tdta_incoming`, "1,1,2,3,3,3,4,1")
	checkValue(t, db, `SELECT printf('%d/%d/%d/%d',fi_game,fi_player,dl_module_date,dl_compilation_postponed_until) FROM tdta_incoming WHERE fi_message=5`, "7/12/13/0")
	checkValue(t, db, `SELECT count(*) FROM ttmp_move_file`, "8")
	checkValue(t, db, `SELECT count(*) FROM ttmp_move_line`, "0")
	checkValue(t, db, `SELECT count(*) FROM tdta_order_to_be_executed`, "3")
	checkValue(t, db, `SELECT group_concat(printf('%d:%d/%d/%d/%d/%g',dl_compilation_report_line_number,dl_module_day,dl_retries_left,dl_repeats_left,di_first_runtime_param_index,dd_line_cost),',' ORDER BY id_order_to_be_executed)
	 FROM tdta_order_to_be_executed WHERE fi_position=11 AND fi_game=7 AND fi_order='REST' AND db_default_urgency=1 AND db_compile_on_2nd_pass=0 AND fi_order_execution_status=0`, "2:15/3/0/0/1.5,4:18/30/2/3/4.5,5:15/3/0/3/1.5")
	checkValue(t, db, `SELECT group_concat(ds_condition_line,';' ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`, "myr_ORder_SUccessful(2);myr_ORder_SUccessful(2,False)")
	checkValue(t, db, `SELECT ds_order_line FROM tdta_order_to_be_executed WHERE dl_compilation_report_line_number=5`, "myr_REST(Null,Null,Null,22)")
	checkValue(t, db, `SELECT printf('%d/%d/%d/%d/%g/%d',db_active,db_next_report_on_hold,dl_number_of_moves_sent_in,dl_last_move_game_date,dd_last_move_size,dl_last_move_syntax_errors) FROM tkey_Mystic_Realms_position WHERE id_position=11`, "1/0/1/13/8/4")
	checkValue(t, db, `SELECT db_early_move_already_confirmed FROM tkey_Mystic_Realms_position WHERE id_position=12 AND dl_number_of_moves_sent_in=0`, "1")
	checkValue(t, db, `SELECT count(*) FROM tdta_report WHERE fi_report_type=2 AND fi_player_position=11 AND dl_module_day=13 AND dm_text LIKE '%2nd pass OK%' AND dm_text LIKE '%2nd pass syntax error%' AND dm_text_german LIKE '%ruhe%' AND lower(dm_text||dm_text_german) NOT LIKE '%orchid%'`, "1")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE lower(ds_entry_text) LIKE '%orchid%'`, "0")
	checkValue(t, db, `SELECT fi_simulation_status FROM tkey_Mystic_Realms_game WHERE id_game=7 AND db_current_module_date_updated=0`, "0")
	if data, err := os.ReadFile(filepath.Join(checkpoint, "moves", "duplicate.txt")); err != nil || string(data) != move {
		t.Fatal("missing original input backup", err)
	}
	if files, err := filepath.Glob(filepath.Join(inbox, "*.txt")); err != nil || len(files) != 3 {
		t.Fatalf("held files: %v %v", files, err)
	}
}

func TestLocalMoves(t *testing.T) {
	db := simulationDB(t, moveFixture+`UPDATE tkey_Spielteilnehmer SET db_immer_Urlaubsvertretung_zulassen=1 WHERE id_Spielteilnehmer=31;
	UPDATE tkey_Mystic_Realms_position SET fi_Urlaubsvertretung=32 WHERE id_position=11;
	UPDATE tkey_Mystic_Realms_scenario SET dl_scenario_starting_year=1512,dl_scenario_starting_day=3;
	UPDATE tfix_month SET ds_month_name='Winter';`)
	inbox := t.TempDir()
	if err := CompileMoves(t.Context(), db, 7, inbox, filepath.Join(t.TempDir(), "empty")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT count(*) FROM tdta_report WHERE fi_report_type=2`, "0")
	inbox = writeMoves(t, map[string]string{"move.txt": `begin_Mys(7,11,second,32,Quartz)
rest("5-Win-13",,91,"O'Brien, Jr")
end_Mys()`})
	if err := CompileMoves(t.Context(), db, 7, inbox, filepath.Join(t.TempDir(), "local")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT ds_order_line FROM tdta_order_to_be_executed WHERE fi_position=11 AND dl_module_day=33 AND dl_repeats_left=90 AND dl_retries_left=3`, "myr_REST('5-Win-13',Null,91,'O''Brien, Jr')")
}

func TestCreditHoldAndRetry(t *testing.T) {
	db := simulationDB(t, moveFixture+`
		UPDATE tkey_Spielteilnehmer SET dc_Aktueller_Kontostand=dc_Kreditrahmen-1 WHERE id_Spielteilnehmer=31;
		INSERT INTO tkey_Mystic_Realms_game(id_game) VALUES(8);
		UPDATE tkey_Mystic_Realms_position SET fi_game=8 WHERE id_position=12;`)
	// #29: the VBA looks up the authenticated position by ID alone. #30:
	// Val("today") yields zero, which the REST syntax check allows.
	inbox := writeMoves(t, map[string]string{
		"credit.txt": "begin_Mys(7,11,pilot,31,Orchid)\nif order_successful(other) then rest(\"A\")\nend_Mys()",
		"other.txt":  "begin_Mys(7,12,second,32,Quartz)\nother: rest(\"B\",\"today\")\nend_Mys()",
	})
	if err := CompileMoves(t.Context(), db, 7, inbox, filepath.Join(t.TempDir(), "hold")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT db_low_account_warning_sent FROM tkey_Mystic_Realms_position WHERE id_position=11 AND dl_number_of_moves_sent_in=0`, "1")
	checkValue(t, db, `SELECT fi_position FROM tdta_order_to_be_executed WHERE fi_game=7`, "12")
	if _, err := db.Exec(`UPDATE tkey_Spielteilnehmer SET dc_Aktueller_Kontostand=dc_Kreditrahmen WHERE id_Spielteilnehmer=31`); err != nil {
		t.Fatal(err)
	}
	if err := CompileMoves(t.Context(), db, 7, inbox, filepath.Join(t.TempDir(), "retry")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT db_low_account_warning_sent FROM tkey_Mystic_Realms_position WHERE id_position=11 AND dl_last_move_syntax_errors=1 AND dl_number_of_moves_sent_in=1`, "0")
	checkValue(t, db, `SELECT count(*) FROM tdta_order_to_be_executed`, "1")
}
