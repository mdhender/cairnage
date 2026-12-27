// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"testing"
)

func restSimulation(t *testing.T, extra string) *simulation {
	t.Helper()
	db := simulationDB(t, moveFixture+`
 INSERT INTO tkey_Mystic_Realms_module(id_module) VALUES(1);
 INSERT INTO trel_Mystic_Realms_module_in_scenario VALUES(4,1,7);
 UPDATE tkey_Mystic_Realms_position SET fi_main_character=21 WHERE id_position=11;
 INSERT INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(12,'g'),(25,'so');
 INSERT INTO tfix_report_type(id_report_type) VALUES(3),(4),(7);
 INSERT INTO tkey_map(id_map,fi_plane,fi_game) VALUES(1,1,7);
 INSERT INTO tkey_plane(id_plane) VALUES(1);
 INSERT INTO tkey_group(id_group,fi_map,fi_parent_group,fi_x_coord,fi_y_coord,fi_leading_character,ds_group_name)
 VALUES(31,1,0,3,8,21,'Watch'),(32,0,31,0,0,22,'Scouts');
 INSERT INTO tkey_character(id_character,fi_group,fi_soul_in_group,fi_controlling_character,ds_first_name,dd_current_freshness,dn_time_left)
 VALUES(21,31,31,0,'D''Arcy',.25,.125),(22,32,32,21,'North',0,1),(23,32,32,22,'South',.1,1);
 INSERT INTO tkey_race(id_race,dn_constitution) VALUES(1,6);
 INSERT INTO tfix_celestial_rank(id_celestial_rank) VALUES(1);
 INSERT INTO tkey_soldier_type(id_soldier_type,fi_race,ds_soldier_type_name,ds_soldier_type_name_german) VALUES(1,1,'Guards','Wachen');
 INSERT INTO tkey_soldier_unit(id_soldier_unit,fi_group,fi_soldier_type,fi_owning_character,dl_amount,dn_freshness) VALUES(51,32,1,23,5,0);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (68,'Not yours: <#2>','Falsch'),(70,'Teaching','Lehrer'),(71,'Training','Schüler'),(72,'Dungeon','Verlies'),
 (90,'Error','Fehler'),(8182,'Dead','Tot'),(8204,'Hospital','Krankenhaus'),(1927,'Time','Zeit'),(1930,'Time','Zeit'),(1931,'Time','Zeit'),
 (9213,'<#3> <#2 "was","were"> resting','<#2> <#3>'),(9214,'<#3> <#2 "was","were"> resting','<#2> <#3>'),(9215,'<#3> <#2 "was","were"> resting','<#2> <#3>');`+extra)
	return &simulation{db: db, scenario: 4, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(rand.NewPCG(1, 2))}}
}

func TestActionRest(t *testing.T) {
	s := restSimulation(t, "")
	o := executionOrder{code: "REST", position: 11, runtime: 3, line: `myr_REST(Null,0,0,'D''Arcy',0.75)`, preparation: .25}
	a, err := s.resolveExecutor(t.Context(), o)
	if err != nil || a != (executor{kind: 6, id: 21, x: 3, y: 8, worldMap: 1}) {
		t.Fatalf("routing: %+v %v", a, err)
	}
	r, err := s.executeAction(t.Context(), o)
	if err != nil || r.actor != a || r.status != 7 || r.preparation != 1 || r.report == 0 || !r.executed {
		t.Fatalf("result: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT printf('%.6f/%g',dd_current_freshness,dn_time_left) FROM tkey_character WHERE id_character=21`, "0.999250/0.125")
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=21 AND fi_report_type=4 AND fi_player_position=11 AND dl_module_day=13`, "D'Arcy was resting")
	o = executionOrder{code: "REST", position: 11, line: `myr_REST('c#21')`, report: r.report}
	if r, err = s.executeAction(t.Context(), o); err != nil || r.report != o.report || r.preparation != 1 {
		t.Fatalf("repeat: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT sum(dl_times_used) FROM tkey_text WHERE id_text BETWEEN 9213 AND 9215`, "2")
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report>0`, "D'Arcy was resting\nD'Arcy was resting")
}

func TestActionRestScheduled(t *testing.T) {
	s := restSimulation(t, `INSERT INTO tfix_Mystic_Realms_simulation_status VALUES(2,'parallel');
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(7);
 INSERT INTO tdta_order_to_be_executed(fi_game,fi_position,fi_order,dl_module_day,ds_order_line,di_first_runtime_param_index,dd_no_of_preparation_days)
 VALUES(7,11,'REST',13,'myr_REST(Null,0,0,22,.5)',3,.5);`)
	if err := s.executeOrders(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT dm_text FROM tdta_order_to_be_executed JOIN tdta_report ON fi_execution_report=id_report WHERE fi_order_execution_status=7 AND fi_executing_game_object_type=6 AND dl_executing_game_object_id=22 AND dd_no_of_preparation_days=0 AND fi_simulation_process>0`, "North was resting")
	checkValue(t, s.db, `SELECT printf('%.6f',dd_current_freshness) FROM tkey_character WHERE id_character=22`, "0.999000")
}

func TestActionRestGroup(t *testing.T) {
	s := restSimulation(t, `UPDATE tkey_character SET db_hospitalized=id_character=22,db_enslaved=id_character=23,dd_current_health=0;`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "REST", position: 11, line: `myr_REST('g#Watch',.5)`})
	if err != nil || r.status != 7 || r.actor.kind != 12 {
		t.Fatalf("group: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT group_concat(printf('%.4f',dd_current_freshness) ORDER BY id_character) FROM tkey_character`, "0.9763,0.0000,0.1000")
	checkValue(t, s.db, `SELECT printf('%.5f',dn_freshness) FROM tkey_soldier_unit`, "0.99900")
	checkValue(t, s.db, `SELECT dm_text_german FROM tdta_report JOIN trel_report_x_group ON fi_report=id_report WHERE fi_group=31 AND fi_report_type=7`, "6 D'Arcy, 5 Wachen")
	r, err = s.executeAction(t.Context(), executionOrder{code: "REST", position: 11, line: `myr_REST('so#51',.5)`})
	if err != nil || r.status != 7 || r.actor.kind != 25 || r.actor.x != 3 {
		t.Fatalf("soldier: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report JOIN trel_report_x_group ON fi_report=id_report WHERE fi_group=32`, "5 Guards were resting")
	checkValue(t, s.db, `SELECT printf('%.6f',dn_freshness) FROM tkey_soldier_unit`, "0.999999")
}

func TestActionRestErrors(t *testing.T) {
	s := restSimulation(t, `UPDATE tkey_character SET dn_time_left=0,db_enslaved=1 WHERE id_character=23;
 UPDATE tkey_character SET db_hospitalized=1 WHERE id_character=22;`)
	for _, tc := range []struct {
		position   int
		line, text string
	}{
		{11, `myr_REST('g#31')`, ""},
		{12, `myr_REST('c#21')`, "Not yours: D'Arcy"},
		{11, `myr_REST('c#22')`, "Error\nHospital"},
		{11, `myr_REST('c#21',0)`, "Error\nTime"},
		{12, `myr_REST('so#51')`, "Not yours: 5 Guards"},
	} {
		r, err := s.executeAction(t.Context(), executionOrder{code: "REST", position: tc.position, line: tc.line})
		if err != nil || r.status != 2 || !r.executed {
			t.Fatalf("%s: %+v %v", tc.line, r, err)
		}
		if tc.text == "" {
			if r.userError != 1 || r.report != 0 {
				t.Fatalf("no time: %+v", r)
			}
			continue
		}
		checkValue(t, s.db, `SELECT dm_text FROM tdta_report ORDER BY id_report DESC LIMIT 1`, tc.text)
	}
	checkValue(t, s.db, `SELECT count(*) FROM trel_report_x_character WHERE fi_report=1`, "0")
	// Unlink_Report does not forward soldier units to their group (#42).
	checkValue(t, s.db, `SELECT fi_group FROM trel_report_x_group`, "32")
	checkValue(t, s.db, `SELECT dd_current_freshness FROM tkey_character WHERE id_character=21`, "0.25")
}

func TestActionRestAvailability(t *testing.T) {
	s := restSimulation(t, `INSERT INTO tdta_order_to_be_executed(id_order_to_be_executed,fi_order_execution_status,dl_retries_left) VALUES(1,2,1),(2,2,0);
 INSERT INTO tdta_train(fi_character,fi_order_to_be_executed) VALUES(21,1),(22,2);
 INSERT INTO tdta_dungeon_adventure(fi_group,dl_module_date_begin) VALUES(31,1);`)
	for _, tc := range []struct{ line, want string }{{`myr_REST('c#21')`, "Training"}, {`myr_REST('c#22')`, "Dungeon"}, {`myr_REST('so#51')`, "Dungeon"}} {
		r, err := s.executeAction(t.Context(), executionOrder{code: "REST", position: 11, line: tc.line})
		if err != nil || r.status != 2 || r.userError != 0 || r.report == 0 || r.preparation != 0 {
			t.Fatalf("%s: %+v %v", tc.line, r, err)
		}
		checkValue(t, s.db, `SELECT dm_text FROM tdta_report ORDER BY id_report DESC LIMIT 1`, tc.want)
	}
}

func TestActionRestStops(t *testing.T) {
	const unavailable = "Is_GOB_Available: teacher or individual dungeon adventurer"
	for _, tc := range []struct{ name, setup, want string }{
		{"enslaved", `UPDATE tkey_character SET db_enslaved=1;`, "Rest: empty name list"},
		{"spirit", `UPDATE tkey_plane SET db_material=0;`, "Check_Constellation_Of_Spheres: spirit space"},
		{"dungeon", `INSERT INTO tdta_dungeon_adventure(fi_character,dl_module_date_begin) VALUES(21,1);`, unavailable},
		{"teacher", `INSERT INTO tdta_order_to_be_executed(id_order_to_be_executed,fi_order_execution_status) VALUES(1,4);INSERT INTO tdta_teach(fi_teacher,fi_order_to_be_executed) VALUES(21,1);`, unavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restSimulation(t, tc.setup)
			defer func() {
				if got := recover(); got != tc.want {
					t.Errorf("got %v, want Stop: %s", got, tc.want)
				}
			}()
			_, err := s.executeAction(t.Context(), executionOrder{code: "REST", position: 11, line: `myr_REST('c#21')`})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
