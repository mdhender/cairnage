// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"testing"
)

const schedulerFixture = moveFixture + `
INSERT INTO tfix_Mystic_Realms_simulation_status VALUES(2,'parallel');
INSERT INTO tfix_report_type(id_report_type) VALUES(3);
UPDATE tkey_Mystic_Realms_game SET fi_simulation_status=1;
INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(3),(4),(5),(6),(7);
INSERT INTO tfix_user_error_type(id_user_error_type) VALUES(1);
INSERT INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(12,'g');
INSERT INTO tkey_group(id_group,fi_map,fi_x_coord,fi_y_coord,cf_physical_game,cf_ordering_game,cf_ordering_game_position)
 VALUES(41,1,2,3,7,7,11),(42,1,2,3,7,7,11),(43,2,2,3,7,7,11);
INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,di_execution_priority)
 VALUES('EXDU','EXDU','explore','explore',0),('EXID','EXID','exit','exit',-1);`

// 0.5 for Float64: split even-length zero-priority queues exactly in half.
type schedulerMidpoint struct{}

func (schedulerMidpoint) Uint64() uint64 { return 1 << 52 }

func TestSchedulerEligibility(t *testing.T) {
	db := simulationDB(t, schedulerFixture+`
	INSERT INTO tdta_order_to_be_executed(id_order_to_be_executed,fi_position,fi_game,dl_module_day,fi_order,fi_order_execution_status,dl_retries_left,dl_repeats_left) VALUES
	(1,11,7,13,'EXDU',3,0,0),(2,11,7,13,'EXID',3,0,0),(3,11,7,13,'REST',3,1,1),
	(4,11,7,14,'EXDU',0,0,0),(5,11,8,12,'EXDU',0,0,0),(6,11,7,12,'EXDU',1,1,1),
	(7,11,7,12,'EXDU',4,0,0),(8,11,7,13,'EXDU',2,0,1),(9,11,7,13,'EXDU',2,1,0),
	(10,11,7,13,'EXDU',5,0,1),(11,11,7,13,'EXDU',6,0,1),(12,11,7,13,'EXDU',7,1,0),
	(13,11,7,13,'REST',7,0,1),(14,11,7,13,'EXDU',0,0,0);
	UPDATE tdta_order_to_be_executed SET fi_simulation_process=99 WHERE id_order_to_be_executed=5;
	UPDATE tdta_order_to_be_executed SET ds_condition_line='myr_ORder_SUccessful(7)' WHERE id_order_to_be_executed=14;
	UPDATE tdta_order_to_be_executed SET ds_condition_line='False',fi_executing_game_object_type=12,dl_executing_game_object_id=41 WHERE id_order_to_be_executed=13;
	CREATE TABLE events(id INTEGER PRIMARY KEY,event TEXT);
	CREATE TRIGGER observe_order AFTER UPDATE OF fi_order_execution_status ON tdta_order_to_be_executed BEGIN
	 INSERT INTO events(event) VALUES(NEW.id_order_to_be_executed); END;
	CREATE TRIGGER observe_status AFTER UPDATE OF fi_simulation_status ON tkey_Mystic_Realms_game BEGIN
	 INSERT INTO events(event) VALUES('status'||NEW.fi_simulation_status); END;`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(schedulerMidpoint{})}}
	if err := s.executeOrders(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(event ORDER BY id) FROM events`, "2,7,1,status2,status1,9,10,11")
	checkValue(t, db, `SELECT fi_simulation_process FROM tdta_order_to_be_executed WHERE fi_game=8`, "0")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error AND ds_entry_text LIKE 'Unsupported order %'`, "6")
	checkValue(t, db, `SELECT count(*) FROM tdta_report WHERE fi_player_position=11 AND dm_text LIKE 'Unsupported order %'`, "6")
	checkValue(t, db, `SELECT count(*) FROM tdta_order_to_be_executed WHERE fi_order_execution_status=1`, "7")
}

func TestSchedulerRouting(t *testing.T) {
	db := simulationDB(t, schedulerFixture+`
	INSERT INTO tdta_order_to_be_executed(fi_game,fi_position,fi_order,fi_executing_game_object_type,dl_executing_game_object_id,ds_condition_line,ds_order_line,dl_retries_left) VALUES
	 (7,11,'REST',12,41,'False','myr_REST(41)',2),(7,11,'REST',12,42,'False','myr_REST(42)',2),
	 (7,11,'REST',12,43,'False','myr_REST(43)',2),(7,11,'REST',0,0,'False','myr_REST(''Unknown'')',2),
	 (7,11,'REST',12,999,'False','myr_REST(999)',2);
	UPDATE tdta_order_to_be_executed SET fi_order_execution_status=7,dl_repeats_left=2 WHERE dl_executing_game_object_id=999;
	CREATE TRIGGER only_parallel BEFORE UPDATE ON tdta_simulation_process WHEN (SELECT fi_simulation_status FROM tkey_Mystic_Realms_game WHERE id_game=7)<>2
	 BEGIN SELECT RAISE(ABORT,'wrong worker status'); END;`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(schedulerMidpoint{})}}
	if err := s.executeOrders(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(printf('%d/%d/%d',fi_simulation_process,fi_order_execution_status,dl_retries_left) ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`, "1/0/2,1/0/2,2/0/2,0/2/1,0/2/2")
	checkValue(t, db, `SELECT dl_repeats_left FROM tdta_order_to_be_executed WHERE dl_executing_game_object_id=999`, "1")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_process WHERE db_being_executed AND db_finished`, "2")
	checkValue(t, db, `SELECT fi_simulation_status FROM tkey_Mystic_Realms_game`, "1")
}

func TestSchedulerOrderResults(t *testing.T) {
	db := simulationDB(t, schedulerFixture+`
	INSERT INTO tdta_report(id_report) VALUES(9);
	INSERT INTO tdta_order_to_be_executed(id_order_to_be_executed,fi_game,fi_position,fi_order,dl_repeats_left,di_failures_no_time) VALUES(1,7,11,'REST',2,NULL);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13}}
	o := executionOrder{id: 1}
	for _, tc := range []struct {
		result orderResult
		want   string
	}{
		{orderResult{executed: true, status: 4, preparation: .75, actor: executor{kind: 12, id: 41}}, "4/0/2/0/0/0.75/41/0"},
		{orderResult{executed: true, status: 2, userError: 1}, "2/1/2/1/1/0/41/0"},
		{orderResult{executed: true, status: 2, userError: 1}, "2/1/2/1/2/0/41/0"},
		{orderResult{executed: true, status: 2, report: 9}, "2/0/2/0/2/0/41/9"},
		{orderResult{executed: true, status: 5, actor: executor{kind: 12, id: 99}}, "5/0/1/0/2/0/41/9"},
		{orderResult{executed: true, status: 6}, "6/0/0/0/2/0/41/9"},
		{orderResult{executed: true, status: 7}, "7/0/0/0/2/0/41/9"},
		{orderResult{executed: false, status: 7}, "1/0/0/0/2/0/41/9"},
	} {
		if err := s.saveOrderResult(t.Context(), o, tc.result); err != nil {
			t.Fatal(err)
		}
		if tc.result.report != 0 {
			o.report = tc.result.report
		}
		checkValue(t, db, `SELECT printf('%d/%d/%d/%d/%d/%g/%d/%d',fi_order_execution_status,dl_retries_left,dl_repeats_left,fi_user_error_type,di_failures_no_time,dd_no_of_preparation_days,dl_executing_game_object_id,fi_execution_report) FROM tdta_order_to_be_executed`, tc.want)
	}
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error`, "0")
}

func TestSchedulerConditions(t *testing.T) {
	db := simulationDB(t, schedulerFixture+`
	INSERT INTO tdta_order_to_be_executed(id_order_to_be_executed,fi_order_execution_status) VALUES(1,6),(2,7),(3,4);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13}}
	for line, want := range map[string]bool{
		"": true, "bad syntax": true, "myr_ORder_SUccessful(1)": true, "myr_ORder_SUccessful(1,Null)": true,
		"myr_order_successful(1,False)": false, "myr_order_successful(1,0)": false, "myr_order_successful(2,False)": true,
		"myr_order_successful(3)": false, "myr_order_successful(999)": false, "myr_order_successful('2')": false,
	} {
		if got, err := s.orderCondition(t.Context(), 11, line); err != nil || got != want {
			t.Errorf("%q got %t, %v; want %t", line, got, err, want)
		}
	}
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error`, "3")
}

func TestSchedulerLastPositionPriority(t *testing.T) {
	s := simulation{simulationDay: simulationDay{random: rand.New(schedulerMidpoint{})}}
	positions := s.actingPositions([]executionOrder{{position: 11}, {position: 11}, {position: 12, priority: 1}, {position: 12, priority: 1}})
	if positions[0].middle != 2 {
		t.Errorf("#31: first position midpoint = %d, want 2", positions[0].middle)
	}
}

func TestSchedulerWorkerFailure(t *testing.T) {
	db := simulationDB(t, schedulerFixture+`
	INSERT INTO tdta_order_to_be_executed(fi_game,fi_position,fi_order,fi_executing_game_object_type,dl_executing_game_object_id,ds_condition_line)
	 VALUES(7,11,'REST',12,41,'False');
	CREATE TRIGGER reject_finish BEFORE UPDATE OF db_finished ON tdta_simulation_process
	 BEGIN SELECT RAISE(ABORT,'cannot finish'); END;`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(schedulerMidpoint{})}}
	if err := s.executeOrders(t.Context()); err == nil {
		t.Fatal("expected failed process update")
	}
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_process WHERE db_being_executed AND NOT db_finished`, "1")
	checkValue(t, db, `SELECT fi_simulation_status FROM tkey_Mystic_Realms_game`, "1")
}

func TestSchedulerRetryReusesErrorReport(t *testing.T) {
	db := simulationDB(t, schedulerFixture+`
	INSERT INTO tfix_report_type(id_report_type) VALUES(7);
	INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(68,'Wrong position','Falsche Position');
	INSERT INTO tdta_order_to_be_executed(fi_game,fi_position,fi_order,ds_order_line,dl_retries_left)
	 VALUES(7,12,'REST','myr_REST(''g#41'')',2);`)
	s := simulation{db: db, game: 7, scenario: 4, simulationDay: simulationDay{date: 13, random: rand.New(schedulerMidpoint{})}}
	for range 3 {
		if err := s.executeOrders(t.Context()); err != nil {
			t.Fatal(err)
		}
		s.date++
	}
	checkValue(t, db, `SELECT count(*) FROM tdta_report WHERE id_report>0`, "1")
	checkValue(t, db, `SELECT dm_text FROM tdta_report JOIN tdta_order_to_be_executed ON fi_execution_report=id_report
		WHERE fi_order_execution_status=2 AND dl_retries_left=0 AND dl_executing_game_object_id=41 AND fi_player_position=12`, "Wrong position\nWrong position")
}
