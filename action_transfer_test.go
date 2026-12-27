// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Characters 21 (main), 22 and 23 of position 11 share group 31's area.
// All rolls are 0.5.
const transferFixture = `
 UPDATE tfix_month SET di_number_of_days=30,ds_month_name='Frost',ds_month_name_german='Frost';
 UPDATE tkey_Mystic_Realms_scenario SET dl_scenario_starting_day=1,dl_scenario_starting_year=500;
 INSERT INTO tfix_order(id_order_code,ds_order_name,ds_basic_routine,ds_order_description,ds_order_description_german)
 VALUES('TRIT','transfer_item','myr_TRansfer_ITem','<#1> was giving something to <#2>','<#1> <#2> etwas geben sollte');
 INSERT INTO tkey_item(id_item,ds_item_name,ds_plural_name,ds_item_name_german,ds_plural_name_german,dn_weight,dn_price,db_money,dn_money_value,db_divisible) VALUES
 (1,'shilling','shillings','Schilling','Schillinge',.01,1,1,1,1),(7,'dagger','daggers','Dolch','Dolche',1,10,0,0,0),(9,'ruby','rubies','Rubin','Rubine',.1,50,0,0,0);
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount,dn_fraction,dn_item_condition) VALUES(21,1,10,.5,1),(21,7,3,0,.8),(22,9,1,0,.5);
 UPDATE tkey_character SET dd_current_freshness=1 WHERE id_character=22;
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (8108,'<#1>: <#2> gives to <#3>.','<#1>: <#2> gibt <#3>.'),(8105,'Given: <#1>.','Gegeben: <#1>.'),(8106,'No time: <#1>.','Keine Zeit: <#1>.'),
 (8107,'Not owned: <#1>.','Nicht besessen: <#1>.'),(8103,'<#1> owns nothing.','Nichts.'),(8675,'<#1> has nothing to give.','Nichts zu geben.'),
 (8104,'No time.','Keine Zeit.'),(2204,'No target.','Kein Ziel.'),(8110,'Same: <#1>.','Gleich.'),(1935,'Not found: <#1>.','Nicht gefunden.'),
 (8185,'Unable: <#1>.','Unfähig.'),(332,'too costly for <#1>','zu teuer'),(319,'<#1> refused <#2>, <#3>.','<#1> weigerte sich.');`

const transferItemsQuery = `SELECT group_concat(fi_character||':'||fi_item||':'||printf('%g',dl_amount+dn_fraction),' ' ORDER BY fi_character,fi_item) FROM trel_character_x_item`

func transferSimulation(t *testing.T, extra string) *simulation {
	t.Helper()
	s := restSimulation(t, transferFixture+extra)
	s.random = rand.New(schedulerMidpoint{})
	return s
}

func TestActionTransferItems(t *testing.T) {
	s := transferSimulation(t, "")
	r, err := s.executeAction(t.Context(), executionOrder{code: "TRIT", position: 11, line: `myr_TRansfer_ITem('c#21','c#22',0,4,'shilling',-0.5,'Dolch')`})
	if err != nil || r.status != 7 || r.actor.id != 21 || r.report == 0 {
		t.Fatalf("result: %+v %v", r, err)
	}
	// The giver's test level is 3 × 24 × 0.25 / 10 against 7.149 (main,
	// not urgent). The follower's dislike of -2.5 skips the receiver's check.
	checkValue(t, s.db, `SELECT group_concat(fi_character||':'||fi_item||':'||printf('%g:%g',dl_amount+dn_fraction,dn_item_condition),' ' ORDER BY fi_character,fi_item) FROM trel_character_x_item`,
		"21:1:6.5:1 21:7:1:0.8 22:1:4:1 22:7:2:1 22:9:1:0.5")
	// Only the trivial find's five minutes are charged.
	checkValue(t, s.db, `SELECT printf('%.6f/%.6f',dn_time_left,.125-5./1440) FROM tkey_character WHERE id_character=21`, "0.121528/0.121528")
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=22`, "1")
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=21 AND fi_player_position=11 AND fi_report_type=4`,
		"13th of Frost 500: D'Arcy gives to North.\nGiven: 4 shillings and 2 daggers.")
	checkValue(t, s.db, `SELECT dm_text_german LIKE '%Gegeben: 4 Schillinge und 2 Dolche.' FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report), "1")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE fi_report_type<>0`, "1")
	checkValue(t, s.db, `SELECT group_concat(dn_loyalty) FROM tkey_character WHERE id_character IN (21,22)`, "3.0,3.0")
}

func TestActionTransferRefused(t *testing.T) {
	s := transferSimulation(t, `INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(22,7,7);`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "TRIT", position: 11, line: `myr_TRansfer_ITem('c#22','c#21',0,-1,'dagger')`})
	if err != nil || r.status != 5 {
		t.Fatalf("result: %+v %v", r, err)
	}
	// Seven daggers are worth 70. The follower's dislike of -2.5 weights the
	// loss by 3/5.5 × 0.25, giving a test of 2.864 against 2.383: refused.
	checkValue(t, s.db, `SELECT dl_amount FROM trel_character_x_item WHERE fi_character=22 AND fi_item=7`, "7")
	checkValue(t, s.db, `SELECT dl_amount FROM trel_character_x_item WHERE fi_character=21 AND fi_item=7`, "3")
	// Half the excess, a tenth, and 0.8 when not urgent reduce the loyalty.
	checkValue(t, s.db, `SELECT printf('%.5f',dn_loyalty) FROM tkey_character WHERE id_character=22`, "2.97580")
	checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=22`, "0.996528")
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report),
		"13th of Frost 500: North gives to D'Arcy.\nNorth refused to transfer items with a total value of 70 shillings, too costly for he.")
}

func TestActionTransferLimits(t *testing.T) {
	tests := []struct {
		name, line, setup string
		status            int
		time              string
		items, text       string
	}{
		{"not owned", `'c#21','c#22',0,2,'ruby',1,'shilling'`, "", 6, "0.121528",
			"21:1:9.5 21:7:3 22:1:1 22:9:1", "13th of Frost 500: D'Arcy gives to North.\nGiven: 1 shilling.\nNot owned: rubies."},
		{"time for one item", `'c#21','c#22',0,1,'shilling',1,'dagger'`, "UPDATE tkey_character SET dn_time_left=.0125 WHERE id_character=21;", 7, "0.009028",
			"21:1:9.5 21:7:3 22:1:1 22:9:1", "13th of Frost 500: D'Arcy gives to North.\nGiven: 1 shilling.\nNo time: 1 dagger."},
		{"no time", `'c#21','c#22',0,1,'shilling'`, "UPDATE tkey_character SET dn_time_left=.008 WHERE id_character=21;", 5, "0.004528",
			"21:1:10.5 21:7:3 22:9:1", "13th of Frost 500: D'Arcy gives to North.\nNo time."},
		{"nothing to give", `'c#21','c#22',0,-1,'ruby'`, "", 2, "0.121528",
			"21:1:10.5 21:7:3 22:9:1", "13th of Frost 500: D'Arcy gives to North.\nD'Arcy has nothing to give."},
		{"owns nothing", `'c#23','c#22',0,1,'shilling'`, "", 5, "",
			"21:1:10.5 21:7:3 22:9:1", "13th of Frost 500: South gives to North.\nSouth owns nothing."},
		// The third slot reads the giver's third possession (#120).
		{"condition index", `'c#21','c#22',0,-1,'ruby',-1,'dagger',1,'shilling'`, "", 0, "0.121528",
			"21:1:10.5 21:7:3 22:9:1", "13th of Frost 500: D'Arcy gives to North."},
		{"empty list", `'c#21','c#22'`, "", 0, "0.121528", "21:1:10.5 21:7:3 22:9:1", ""},
		{"elsewhere", `'c#21','c#24',0,1,'shilling'`, `INSERT INTO tkey_character(id_character,ds_first_name,fi_body_map,fi_body_x_coord,fi_body_y_coord,
 fi_soul_map,fi_soul_x_coord,fi_soul_y_coord,fi_controlling_character,dd_current_freshness) VALUES(24,'Far',1,5,5,1,5,5,21,1);`, 2, "0.121528",
			"21:1:10.5 21:7:3 22:9:1", "Error\nNot found: Far."},
		{"self", `'c#21','c#21',0,1,'shilling'`, "", 2, "0.125000", "21:1:10.5 21:7:3 22:9:1", "Error\nSame: D'Arcy."},
		{"unable receiver", `'c#21','c#22',0,1,'shilling'`, "UPDATE tkey_character SET dd_current_freshness=0 WHERE id_character=22;", 2, "0.125000",
			"21:1:10.5 21:7:3 22:9:1", "Error\nUnable: North."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := transferSimulation(t, tt.setup)
			r, err := s.executeAction(t.Context(), executionOrder{code: "TRIT", position: 11, line: `myr_TRansfer_ITem(` + tt.line + `)`})
			if err != nil || r.status != tt.status {
				t.Fatalf("result: %+v %v", r, err)
			}
			checkValue(t, s.db, transferItemsQuery, tt.items)
			if tt.time != "" {
				checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, tt.time)
			}
			checkValue(t, s.db, `SELECT coalesce(max(dm_text),'') FROM tdta_report WHERE fi_report_type<>0`, tt.text)
		})
	}
}

func TestActionTransferStores(t *testing.T) {
	s := transferSimulation(t, `INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount,dn_item_condition) VALUES(31,7,1,.2);`)
	for i, line := range []string{`'c#21','g#Watch',0,-.5,'dagger'`, `'g#Watch','g#Scouts',0,1,'dagger'`, `'g#Scouts','c#22',0,-1,'dagger'`} {
		r, err := s.executeAction(t.Context(), executionOrder{code: "TRIT", position: 11, line: `myr_TRansfer_ITem(` + line + `)`})
		if err != nil || r.status != 7 {
			t.Fatalf("%s: %+v %v", line, r, err)
		}
		if i == 1 {
			checkValue(t, s.db, `SELECT printf('%g:%g',dl_amount,dn_item_condition) FROM trel_group_x_item WHERE fi_group=32`, "1:0.6")
		}
	}
	checkValue(t, s.db, `SELECT group_concat(printf('%d:%g:%g',fi_group,dl_amount,dn_item_condition)) FROM trel_group_x_item`, "31:2:0.6")
	checkValue(t, s.db, `SELECT group_concat(printf('%d:%g:%g',fi_character,dl_amount,dn_item_condition) ORDER BY fi_character) FROM trel_character_x_item WHERE fi_item=7`, "21:1:0.8,22:1:1")
	// The group caps everyone at the least time available, then the
	// subgroup pays its own five-minute search, including soldiers.
	checkValue(t, s.db, `SELECT group_concat(printf('%.6f',dn_time_left) ORDER BY id_character) FROM tkey_character`, "0.118056,0.118056,0.118056")
	checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_soldier_unit`, "0.118056")
}

func TestActionTransferHostileGroup(t *testing.T) {
	// #147: the leader alone puts the receiving group's dislike over 1.
	s := transferSimulation(t, `INSERT INTO trel_character_dislike(fi_disliking_character,fi_disliked_character,dn_amount_of_dislike) VALUES(22,21,6);`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "TRIT", position: 11, line: `myr_TRansfer_ITem('c#21','g#32',0,1,'shilling')`})
	if err != nil || r.status != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT count(*) FROM trel_group_x_item`, "0")
	checkValue(t, s.db, `SELECT printf('%g:%.6f',dl_amount+dn_fraction,dn_time_left) FROM trel_character_x_item JOIN tkey_character ON id_character=fi_character WHERE fi_character=21 AND fi_item=1`, "10.5:0.121528")
}

func TestActionDestroy(t *testing.T) {
	s := transferSimulation(t, `UPDATE tkey_item SET fi_broken_item=9 WHERE id_item=7;
 UPDATE tkey_item SET db_destructible=0,db_degradable=0,dn_break_chance=0 WHERE id_item=1;
 INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount,dn_fraction) VALUES(31,7,2,.25);
 INSERT INTO tkey_text(id_text,dm_text) VALUES(8651,'<#2>:'),(8654,'Destroyed: <#2>'),(8656,'Protected: <#2>'),(8658,'Missing: <#2>');`)
	for _, tc := range []struct {
		args   string
		status int
	}{{`'c#21',1,'shilling'`, 2}, {`'c#21',1,'dagger',1,'ruby',1,'shilling'`, 6}, {`'g#31',-1,'dagger'`, 7}} {
		r, err := s.executeAction(t.Context(), executionOrder{code: "DITM", position: 11, line: `myr_Destroy_ITeM(` + tc.args + `)`})
		if err != nil || r.status != tc.status {
			t.Fatalf("%s: %+v %v", tc.args, r, err)
		}
		if r.status == 6 && !strings.Contains(reportText(t, s, r.report), "Destroyed: 1 dagger\nProtected: shillings\nMissing: rubies") {
			t.Fatal(reportText(t, s, r.report))
		}
	}
	// #146: one removed, three replacements, no time charged.
	checkValue(t, s.db, transferItemsQuery, "21:1:10.5 21:7:2 21:9:3 22:9:1")
	checkValue(t, s.db, `SELECT printf('%d:%g:%g',fi_item,dl_amount+dn_fraction,dn_item_condition) FROM trel_group_x_item`, "9:2.25:1")
	checkValue(t, s.db, `SELECT printf('%g:%g',dn_item_condition,dn_time_left) FROM trel_character_x_item JOIN tkey_character ON id_character=fi_character WHERE fi_item=7`, "0.8:0.125")
}

func TestActionTransferRejected(t *testing.T) {
	tests := []struct{ name, line string }{
		{"other position", `'c#21','c#25',0,1,'shilling'`},
		{"unknown item", `'c#21','c#22',0,1,'emerald'`},
		{"duplicate item", `'c#21','c#22',0,1,'shilling',2,'shilling'`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := transferSimulation(t, `INSERT INTO tkey_character(id_character,ds_first_name,fi_group,fi_soul_in_group) VALUES(25,'Stranger',31,31);`)
			r, err := s.executeAction(t.Context(), executionOrder{code: "TRIT", position: 11, line: `myr_TRansfer_ITem(` + tt.line + `)`})
			if err != nil || r.status != 2 {
				t.Fatalf("result: %+v %v", r, err)
			}
			checkValue(t, s.db, transferItemsQuery, "21:1:10.5 21:7:3 22:9:1")
			checkValue(t, s.db, `SELECT group_concat(dn_time_left) FROM tkey_character WHERE id_character IN (21,22)`, "0.125,1.0")
			checkValue(t, s.db, `SELECT dm_text LIKE 'TRIT %' FROM tdta_report WHERE fi_report_type<>0`, "1")
		})
	}
}

func TestActionTransferWrongOwner(t *testing.T) {
	s := transferSimulation(t, "")
	r, err := s.executeAction(t.Context(), executionOrder{code: "TRIT", position: 12, line: `myr_TRansfer_ITem('c#21','c#22',0,1,'shilling')`})
	if err != nil || r.status != 2 {
		t.Fatalf("result: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE fi_player_position=12`, "Not yours: D'Arcy")
	checkValue(t, s.db, `SELECT count(*) FROM trel_report_x_character`, "0")
	checkValue(t, s.db, transferItemsQuery, "21:1:10.5 21:7:3 22:9:1")
}

func TestActionTransferSpirit(t *testing.T) {
	s := transferSimulation(t, "UPDATE tkey_character SET db_illusion=1 WHERE id_character=21;")
	defer func() {
		if recover() == nil {
			t.Fatal("expected Check_Constellation_Of_Spheres to stop")
		}
	}()
	s.executeAction(t.Context(), executionOrder{code: "TRIT", position: 11, line: `myr_TRansfer_ITem('c#21','c#22',0,1,'shilling')`})
}

// TestOfflineTransfer compiles a move file, executes TRIT and ends the day.
func TestOfflineTransfer(t *testing.T) {
	s := restSimulation(t, offlineFixture+transferFixture+`
 UPDATE tfix_order SET id_order_code_german='ÜBGE',ds_order_name_german='übergebe_Gegenstand',dd_line_cost=1,
 db_date_parameter=1,db_retry_parameter=1,db_repeat_parameter=1,db_executor_parameter=1,db_parallel_execution=1 WHERE id_order_code='TRIT';
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5);
 UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=1,dl_move_cycle=1;`)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	inbox := writeMoves(t, map[string]string{"give.txt": "begin_Mys(7,11,pilot,31,Orchid)\ntransfer_item(c#21,c#22,0,4,shilling,1,dagger)\nend_Mys()"})
	out := filepath.Join(t.TempDir(), "run")
	if err := RunOffline(t.Context(), source, inbox, out, 7, 1); err != nil {
		t.Fatal(err)
	}
	db := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, db, `SELECT group_concat(fi_order||':'||fi_order_execution_status) FROM tdta_order_to_be_executed`, "TRIT:7")
	checkValue(t, db, transferItemsQuery, "21:1:6.5 21:7:2 22:1:4 22:7:1 22:9:1")
	data, err := os.ReadFile(filepath.Join(out, "cycle-1/reports/position-11.txt"))
	if err != nil || !strings.Contains(string(data), "Given: 4 shillings and 1 dagger.") {
		t.Fatalf("report: %s %v", data, err)
	}
	checkValue(t, db, `PRAGMA integrity_check`, "ok")
	checkValue(t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
}
