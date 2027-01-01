// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Day 13 is the 13th of Thaw 1021 in a single 30-day month.
const orderControlFixture = `
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,fi_executor_parameter_type,ds_order_description) VALUES
 ('REOR','WIBE','revoke_orders','widerrufe_Befehl','myr_REvoke_Orders',1,1,1,0,1,14,'revoking orders for <#1>'),
 ('REAO','WIAB','revoke_all_orders','widerrufe_alle_Befehle','myr_REvoke_All_Orders',1,1,1,0,0,0,NULL),
 ('SEFG','EGRU','separate_from_group','entferne_von_Gruppe','myr_SEparate_From_Group',1,1,1,0,1,12,'<#1> was leaving <#2>'),
 ('SPAC','SPAK','special_action','spezielle_Aktion','myr_SPecial_Action',1,1,1,1,1,1,'<#1> was trying to do something special'),
 ('SU','SDR','set_urgency','setze_Dringlichkeit','myr_Set_Urgency',1,0,0,0,0,0,NULL);
 UPDATE tfix_order SET fi_executor_parameter_type=18,di_execution_priority=10 WHERE id_order_code='REST';
 UPDATE tfix_order SET di_execution_priority=iif(id_order_code IN ('REOR','REAO'),1,10),db_parallel_execution=id_order_code<>'REAO' WHERE id_order_code IN ('REOR','REAO','SEFG','SPAC');
 INSERT INTO tfix_Mystic_Realms_simulation_status VALUES(2,'parallel');
 INSERT INTO tfix_order_synonym VALUES('rest_a_while','REST',0),('erfolgreich','ORSU',1);
 INSERT OR IGNORE INTO tfix_order_execution_status(id_order_execution_status) VALUES(0),(2),(3),(4),(5),(7);
 INSERT OR IGNORE INTO tfix_report_type(id_report_type) VALUES(2),(12);
 INSERT INTO tfix_creation_origin(id_creation_origin) VALUES(3);
 UPDATE tfix_month SET ds_month_name='Thaw',ds_month_name_german='Tauwetter',di_number_of_days=30;
 UPDATE tkey_Mystic_Realms_scenario SET dl_scenario_starting_day=1,dl_scenario_starting_year=1021;
 UPDATE tkey_soldier_unit SET dn_time_left=1;
 INSERT INTO tkey_mutation(id_mutation) VALUES(0);
 INSERT INTO tkey_group(id_group,fi_map) VALUES(0,1);
 INSERT INTO tkey_habitation(id_habitation,fi_map) VALUES(0,1);
 INSERT INTO tkey_building(id_building,fi_map,fi_creation_origin,fi_location_in_habitation) VALUES(0,1,NULL,NULL);
 INSERT INTO tkey_dungeon(id_dungeon,fi_map) VALUES(0,1);
 INSERT INTO tkey_dungeon_level(fi_dungeon,id_dungeon_level) VALUES(0,0);
 INSERT OR IGNORE INTO tkey_area(fi_map,id_x_coord,id_y_coord) VALUES(0,0,0),(1,3,8);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (1312,'On <#1> <#5> cancelled <#3 "the last order","the last <#4> orders"> until <#2>.','Am <#1> <#5>: <#3 "den letzten Befehl","die letzten <#4> Befehle"> bis <#2>.'),
 (1313,'On <#1> <#3> had nothing to cancel until <#2>.','Nichts bis <#2>.'),
 (1329,'On <#1> <#5> will not carry out <#3 "the upcoming order","the upcoming <#4> orders"> from <#2> onwards.','Ab <#2>: <#4>.'),
 (1330,'On <#1> <#3> had nothing to cancel from <#2>.','Nichts ab <#2>.'),
 (1335,'On <#1> <#2> cancelled all previous orders.','Alle.'),
 (1336,'On <#1> <#2> had no previous orders.','Keine.'),
 (8316,'No time for <#1>.','Keine Zeit.'),
 (8317,'On the water.','Auf dem Wasser.'),
 (8318,'Let the <#1> go.','Ließ die <#1> ziehen.'),
 (8323,'On <#1> <#2> received the order to join another group.','Am <#1> erhielt <#2> den Befehl.'),
 (2209,'Not in <#1>.','Nicht in <#1>.'),
 (1928,'<#1> cannot.','<#1> kann nicht.'),
 (525,'account <#1>; position <#2>; report <#3> in <#4>; actor <#5>; <#6> days on <#7>; request <#8>','Konto <#1>'),
 (526,'special action in report #<#1>','Spezialaktion');`

func controlSimulation(t *testing.T, extra string) *simulation {
	t.Helper()
	return restSimulation(t, orderControlFixture+extra)
}

// Accepted and rejected syntax for the order-control orders, set_urgency and
// the catalog's synonyms.
func TestOrderControlCompile(t *testing.T) {
	s := controlSimulation(t, "")
	inbox := writeMoves(t, map[string]string{"move.txt": `begin_Mys(7,11,pilot,31,Orchid)
revoke_orders("c#21")
set_urgency(0)
widerrufe_Befehl(0,1,"c#21","12-Thaw-1021","1.Thaw.1021",yes)
revoke_orders("c#21",12)
revoke_orders("c#21",list(1,2))
revoke_all_orders()
revoke_all_orders(,,"soon")
setze_Dringlichkeit("True")
set_urgency(yes)
set_urgency()
separate_from_group("g#32")
separate_from_group("g#32",,1)
separate_from_group("g#32","x#31")
special_action("c#21")
special_action("c#21","")
spezielle_Aktion(0,0,2,"c#21","Raise a shrine, then pray")
rest_a_while("c#21")
if erfolgreich(1) then rest("c#22")
list(1,2)
end_Mys()`})
	if err := CompileMoves(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT group_concat(dl_compilation_report_line_number||':'||ds_order_line||'/'||db_default_urgency||'/'||di_first_runtime_param_index||'/'||printf('%g',dd_line_cost),';' ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`,
		`1:myr_REvoke_Orders('c#21')/1/0/1;`+
			`3:myr_REvoke_Orders(0,1,'c#21','12-Thaw-1021','1.Thaw.1021','yes')/0/2/1;`+
			`6:myr_REvoke_All_Orders()/0/2/1;`+
			`11:myr_SEparate_From_Group('g#32')/1/0/1;`+
			`15:myr_SPecial_Action('c#21','')/1/0/1;`+
			`16:myr_SPecial_Action(0,0,2,'c#21','Raise a shrine, then pray')/1/3/3;`+
			`17:myr_REST('c#21')/1/0/1.5;`+
			`18:myr_REST('c#22')/1/0/1.5`)
	checkValue(t, s.db, `SELECT ds_condition_line FROM tdta_order_to_be_executed WHERE dl_compilation_report_line_number=18`, "myr_ORder_SUccessful(1)")
	// Lines 4, 5, 7, 9, 10, 12, 13, 14 and 19 fail at 0.1 lines each; both set_urgency lines cost a line.
	checkValue(t, s.db, `SELECT dl_last_move_syntax_errors||'/'||printf('%g',dd_last_move_size) FROM tkey_Mystic_Realms_position WHERE id_position=11`, "9/13.9")
	checkValue(t, s.db, `SELECT instr(dm_text,'2 set_urgency OK result=NO')>0 AND instr(dm_text,'8 set_urgency OK result=YES')>0 AND instr(dm_text_german,'8 setze_Dringlichkeit OK Ergebnis=JA')>0 FROM tdta_report WHERE fi_report_type=2`, "1")
}

func controlQueue(t *testing.T, s *simulation, rows string) {
	t.Helper()
	if _, err := s.db.ExecContext(t.Context(), `INSERT INTO tdta_order_to_be_executed(id_order_to_be_executed,fi_game,fi_position,fi_order,dl_module_day,
 fi_order_execution_status,dl_repeats_left,ds_order_line,di_first_runtime_param_index,fi_executing_game_object_type,dl_executing_game_object_id,
 fi_simulation_process,fi_execution_report) VALUES`+rows); err != nil {
		t.Fatal(err)
	}
}

func controlStatuses(t *testing.T, s *simulation, want string) {
	t.Helper()
	checkValue(t, s.db, `SELECT group_concat(id_order_to_be_executed||':'||fi_order_execution_status,',' ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`, want)
}

// #183: revoking one character's orders also cancels the other queued
// orders of the position in range. The wrapper skips the time check.
func TestRevokeOrders(t *testing.T) {
	s := controlSimulation(t, `UPDATE tkey_character SET dn_time_left=0 WHERE id_character=21;`)
	controlQueue(t, s, `(1,7,11,'REST',12,0,0,'myr_REST(''c#22'')',0,0,0,0,0),(2,7,11,'REST',20,0,0,'myr_REST(''c#21'')',0,0,0,0,0),
 (3,7,11,'REST',11,7,0,'myr_REST(''c#21'')',0,6,21,0,0),(4,7,11,'SEFG',12,0,0,'myr_SEparate_From_Group(''g#32'')',0,0,0,0,0),(5,7,12,'REST',12,0,0,'myr_REST(''c#23'')',0,0,0,0,0)`)
	r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "REOR", line: `myr_REvoke_ORders('c#21')`})
	if err != nil || r.status != 7 || r.report == 0 {
		t.Fatalf("result %+v: %v", r, err)
	}
	controlStatuses(t, s, "1:3,2:0,3:7,4:0,5:0")
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report), "On 13th of Thaw 1021 D'Arcy cancelled the last order until 12th of Thaw 1021.")
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0")
	// Someone else's executor is refused like any other order.
	if r, err = s.executeAction(t.Context(), executionOrder{position: 12, code: "REOR", line: `myr_REvoke_ORders('c#21')`}); err != nil || r.status != 2 {
		t.Fatalf("foreign %+v: %v", r, err)
	}
	controlStatuses(t, s, "1:3,2:0,3:7,4:0,5:0")
}

// #184: the member pass revokes the members' orders from the until date
// onwards. REST's executor type also counts as a group order.
func TestRevokeOrdersGroupMembers(t *testing.T) {
	s := controlSimulation(t, "")
	controlQueue(t, s, `(1,7,11,'REST',12,0,0,'myr_REST(''c#22'')',0,0,0,0,0),(2,7,11,'REST',20,0,0,'myr_REST(''c#21'')',0,0,0,0,0),
 (3,7,11,'REST',11,0,0,'myr_REST(''c#21'')',0,0,0,0,0),(4,7,11,'SEFG',12,0,0,'myr_SEparate_From_Group(''g#32'')',0,0,0,0,0)`)
	r, err := s.executeAction(t.Context(), executionOrder{position: 11, code: "REOR", line: `myr_REvoke_ORders('g#31',Null,Null,True)`})
	if err != nil || r.status != 7 {
		t.Fatalf("result %+v: %v", r, err)
	}
	controlStatuses(t, s, "1:3,2:3,3:3,4:3")
	checkValue(t, s.db, `SELECT substr(dm_text,instr(dm_text,char(10))+1) FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report),
		"On 13th of Thaw 1021 D'Arcy will not carry out the upcoming order from 12th of Thaw 1021 onwards.")
}

// #185: REAO revokes every earlier order, finished or not, and counts it.
// Its own line has no executor and goes through the scheduler directly.
func TestRevokeAllOrders(t *testing.T) {
	for _, tc := range []struct {
		line, statuses, text string
	}{
		{`myr_REvoke_All_Orders()`, "1:3,2:7,3:0,4:3", "On 13th of Thaw 1021 D'Arcy cancelled the last two orders until 12th of Thaw 1021."},
		{`myr_REvoke_All_Orders(Null,Null,Null,Null,False)`, "1:7,2:7,3:0,4:3", "On 13th of Thaw 1021 D'Arcy cancelled the last order until 12th of Thaw 1021."},
	} {
		s := controlSimulation(t, "")
		controlQueue(t, s, `(1,7,11,'REST',11,7,0,'myr_REST(''c#21'')',0,6,21,0,0),(2,7,11,'REAO',13,0,0,'`+strings.ReplaceAll(tc.line, "'", "''")+`',2,0,0,0,0),
 (3,7,11,'REST',20,0,0,'myr_REST(''c#22'')',0,0,0,0,0),(4,7,11,'REST',12,0,0,'myr_REST(''c#21'')',0,0,0,0,0)`)
		if err := s.runOrder(t.Context(), executionOrder{id: 2, position: 11, runtime: 2, code: "REAO", line: tc.line}); err != nil {
			t.Fatal(err)
		}
		controlStatuses(t, s, tc.statuses)
		checkValue(t, s.db, `SELECT dm_text FROM tdta_report JOIN tdta_order_to_be_executed ON fi_execution_report=id_report
 WHERE id_order_to_be_executed=2 AND fi_report_type=2 AND fi_player_position=11 AND db_non_proportional_font=0`, tc.text)
	}
}

// Requery_Orders_To_Be_Executed drops an order revoked earlier in the day.
func TestRevokedOrderSkipsRestOfDay(t *testing.T) {
	s := controlSimulation(t, "")
	controlQueue(t, s, `(1,7,11,'REOR',13,0,0,'myr_REvoke_Orders(''c#21'',''13-Thaw-1021'')',0,0,0,0,0),(2,7,11,'REST',13,0,0,'myr_REST(''c#22'')',0,0,0,0,0)`)
	if err := s.executeOrders(t.Context()); err != nil {
		t.Fatal(err)
	}
	controlStatuses(t, s, "1:7,2:3")
	checkValue(t, s.db, `SELECT dd_current_freshness FROM tkey_character WHERE id_character=22`, "0")
}

// Separate_Group keeps the parent's subarea location and direction. Its
// texts don't match the outcome (#187).
func TestSeparateGroup(t *testing.T) {
	const parents = `UPDATE tkey_group SET dy_half_axis=3,dy_move_direction=7,dd_traverse_point=.5 WHERE id_group=31;
 INSERT INTO tkey_group(id_group,fi_map,fi_x_coord,fi_y_coord,fi_leading_character,ds_group_name) VALUES(40,1,3,8,21,'Other');`
	for _, tc := range []struct {
		name, line, extra, group, time, text string
		status                               int
	}{
		{"success", `myr_SEparate_From_Group('g#32')`, "", "0/1/3/8/3/7/0.5", "0.8833",
			"On the water.\nLet the <#1> go.", 7},
		// #186: without a third parameter the parent isn't checked.
		{"unchecked parent", `myr_SEparate_From_Group('g#32','g#40')`, "", "0/1/3/8/3/7/0.5", "0.8833", "On the water.\nLet the <#1> go.", 7},
		// Text 8323 has no second insertion, leaving a double space.
		{"wrong parent", `myr_SEparate_From_Group('g#32','g#40',True)`, "", "31/0/0/0/1/1/0.0", "1",
			"On group named 'Scouts'  received the order to join another group.", 2},
		{"no time", `myr_SEparate_From_Group('g#32')`, `UPDATE tkey_character SET dn_time_left=.1 WHERE id_character=22;`, "31/0/0/0/1/1/0.0", "0",
			"On the water.\nNo time for group named 'Scouts'.", 5},
		{"not a subgroup", `myr_SEparate_From_Group('g#40')`, "", "31/0/0/0/1/1/0.0", "1",
			"On the 13th of Thaw 1021 there was a problem when Other was leaving something in  (3/8).\nNot in  (3/8).", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := controlSimulation(t, parents+tc.extra+`INSERT INTO tkey_text(id_text,dm_text) VALUES(8601,'x');
 UPDATE tkey_text SET dm_text='On the <#1> there was a problem when <#2>.' WHERE id_text=90;`)
			s.random = rand.New(groupRandom(0))
			r := groupRun(t, s, 11, "SEFG", tc.line)
			if r.status != tc.status {
				t.Fatalf("result %+v", r)
			}
			checkValue(t, s.db, `SELECT fi_parent_group||'/'||fi_map||'/'||fi_x_coord||'/'||fi_y_coord||'/'||dy_half_axis||'/'||dy_move_direction||'/'||dd_traverse_point FROM tkey_group WHERE id_group=32`, tc.group)
			checkValue(t, s.db, `SELECT printf('%.4g',dn_time_left) FROM tkey_character WHERE id_character=22`, tc.time)
			checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report), tc.text)
		})
	}
}

// The first attempt files a task; the order waits until the gamemaster
// completes it, then takes the rest of the day. The bill is never written
// (#189), and the task names position #1 (#188).
func TestSpecialAction(t *testing.T) {
	s := controlSimulation(t, `UPDATE tkey_Spielteilnehmer SET db_Testspieler=0 WHERE id_Spielteilnehmer=31;
 UPDATE tkey_character SET ds_family_name='Vale' WHERE id_character=21;`)
	o := executionOrder{id: 1, position: 11, code: "SPAC", line: `myr_SPecial_Action('c#21','Raise a shrine')`}
	controlQueue(t, s, `(1,7,11,'SPAC',13,0,0,'myr_SPecial_Action(''c#21'',''Raise a shrine'')',0,0,0,0,0)`)
	if err := s.runOrder(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	var report int
	if err := s.db.QueryRow(`SELECT fi_execution_report FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=1 AND fi_order_execution_status=4`).Scan(&report); err != nil {
		t.Fatal(err)
	}
	tasks, err := OpenGamemasterTasks(t.Context(), s.db, 7)
	if err != nil || len(tasks) != 1 || tasks[0].Position != 11 || tasks[0].Day != 13 || tasks[0].Report != report ||
		tasks[0].Text != "Account Ada Stone (#31); position  (#1); report #"+strconv.Itoa(report)+" in ENGLISH; actor D'Arcy Vale (character #21); 0.13 days on 13-Thaw-1021; request Raise a shrine" {
		t.Fatalf("tasks %+v: %v", tasks, err)
	}
	o.report, o.status = report, 4
	if err := s.runOrder(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT fi_order_execution_status||'/'||(SELECT count(*) FROM tdta_gamemaster_task) FROM tdta_order_to_be_executed`, "4/1")
	for _, bad := range []struct {
		status  int
		minutes float64
		en, de  string
	}{{4, 10, "", ""}, {7, -1, "", ""}} {
		if err := CompleteGamemasterTask(t.Context(), s.db, 7, tasks[0].ID, bad.status, bad.minutes, bad.en, bad.de); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	if err := CompleteGamemasterTask(t.Context(), s.db, 7, tasks[0].ID, 7, 10, "", "Der Schrein steht."); err != nil {
		t.Fatal(err)
	}
	if err := CompleteGamemasterTask(t.Context(), s.db, 7, tasks[0].ID, 7, 10, "", ""); err == nil {
		t.Fatal("completed twice")
	}
	checkValue(t, s.db, `SELECT fi_report_type||'/'||printf('%g',dl_module_day)||'/'||dm_text||'/'||dm_text_german FROM tdta_report WHERE fi_player_position=11 AND fi_report_type=12`, "12/13/Der Schrein steht./Der Schrein steht.")
	if err := s.runOrder(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT fi_order_execution_status FROM tdta_order_to_be_executed`, "7")
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0")
	checkValue(t, s.db, `SELECT group_concat(db_error||':'||ds_entry_text,';' ORDER BY id_simulation_log_entry) FROM tdta_simulation_log WHERE ds_procedure LIKE 'morg_player_accounting:%'`,
		"1:Object variable or With block variable not set;0:Player account #31 was not billed with -2.5.")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_Kontobewegungsarchiv`, "0")
}

// Ensure_Correct_Action_Parameters refuses groups and hospitalized
// characters without filing a task.
func TestSpecialActionRefused(t *testing.T) {
	s := controlSimulation(t, `UPDATE tkey_character SET db_hospitalized=1 WHERE id_character=21;`)
	for _, tc := range []struct{ line, text string }{
		{`myr_SPecial_Action('c#21','x')`, "Error\nHospital"},
		{`myr_SPecial_Action('g#31','x')`, "Error\nWatch cannot."},
	} {
		r := groupRun(t, s, 11, "SPAC", tc.line)
		if r.status != 2 {
			t.Fatalf("%s: %+v", tc.line, r)
		}
		checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report), tc.text)
	}
	checkValue(t, s.db, `SELECT count(*) FROM tdta_gamemaster_task`, "0")
}
