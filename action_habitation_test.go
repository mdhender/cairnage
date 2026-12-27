// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Group 31 (D'Arcy, position 11) holds 21; subgroup 32 holds 22, 23 and
// five soldiers. Habitation 5 sits in the group's area, map 1 (3/8).
const habitationFixture = `
 UPDATE tkey_text SET dm_text='On the <#1> there was a problem when <#2>.',dm_text_german='Am <#1> gab es folgendes Problem, als <#2>.' WHERE id_text=90;
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (1929,'<#1> cannot be a target.','<#1> ist kein Ziel.'),(2204,'No target.','Kein Ziel.'),
 (2209,'Not in <#1>.','Nicht in <#1>.'),(2210,'Nowhere.','Nirgends.'),(2211,'<#1> has no members.','<#1> hat keine Mitglieder.'),
 (2231,'Member of <#1>.','Mitglied von <#1>.'),(8190,'Imprisoned','Gefangen');
 INSERT INTO tfix_game_object(id_game_object,fi_name_gender_german,ds_game_object_name,ds_game_object_name_german,ds_input_letters)
 VALUES(13,1,'habitation','Stadt','h'),(5,3,'building','Gebäude','b');
 UPDATE tkey_map SET ds_map_name='Ostmark',ds_map_name_german='Ostmark' WHERE id_map=1;
 INSERT INTO tkey_habitation(id_habitation,fi_map,fi_x_coord,fi_y_coord,ds_habitation_name) VALUES(5,1,3,8,'Porta');`

func habitationSimulation(t *testing.T, extra string) (*simulation, string, string) {
	t.Helper()
	s := restSimulation(t, habitationFixture+extra)
	date, datum, err := s.restDate(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return s, date, datum
}

// unchanged checks every location and time field the orders could touch.
func habitationUnchanged(t *testing.T, s *simulation, groups, characters string) {
	t.Helper()
	checkValue(t, s.db, `SELECT group_concat(concat_ws('/',id_group,fi_parent_group,fi_map,fi_x_coord,fi_y_coord,fi_habitation),' ') FROM tkey_group`, groups)
	checkValue(t, s.db, `SELECT group_concat(concat_ws('/',id_character,fi_group,fi_soul_in_group,fi_habitation,fi_soul_in_habitation,fi_body_map,fi_soul_map,dn_time_left),' ') FROM tkey_character`, characters)
	checkValue(t, s.db, `SELECT count(*) FROM trel_character_x_item`, "0")
}

// Every check passes, so Check_Same_Physical_Location fails on CSng of
// the missing hiddeness and the order ends as a user error (#95).
func TestActionHabitationEnsureFailure(t *testing.T) {
	for _, tc := range []struct{ name, setup, line, en, de string }{
		{"exit group", `UPDATE tkey_group SET fi_map=0,fi_x_coord=0,fi_y_coord=0,fi_habitation=5 WHERE id_group=31;`,
			`myr_EXIt_Habitation('g#31',1,50,1,1,1)`, "a town was to be left in Porta", "in Porta eine Stadt verlassen werden sollte"},
		{"exit character", `UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_habitation=5,fi_soul_in_habitation=5 WHERE id_character=21;`,
			`myr_EXIt_Habitation('c#21')`, "a town was to be left in Porta", "in Porta eine Stadt verlassen werden sollte"},
		{"enter group", "", `myr_ENTer_Habitation('g#31','porta',1,0,10,1,10,1,1,0,1)`,
			"a town was to be entered in Ostmark (3/8)", "in Ostmark (3/8) eine Stadt betreten werden sollte"},
		{"enter character", `UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_body_map=1,fi_body_x_coord=3,fi_body_y_coord=8,fi_soul_map=1,fi_soul_x_coord=3,fi_soul_y_coord=8 WHERE id_character=21;`,
			`myr_ENTer_Habitation('c#21','h#5')`, "a town was to be entered in Ostmark (3/8)", "in Ostmark (3/8) eine Stadt betreten werden sollte"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, date, datum := habitationSimulation(t, tc.setup)
			var groups, characters string
			if err := s.db.QueryRow(`SELECT group_concat(concat_ws('/',id_group,fi_parent_group,fi_map,fi_x_coord,fi_y_coord,fi_habitation),' ') FROM tkey_group`).Scan(&groups); err != nil {
				t.Fatal(err)
			}
			if err := s.db.QueryRow(`SELECT group_concat(concat_ws('/',id_character,fi_group,fi_soul_in_group,fi_habitation,fi_soul_in_habitation,fi_body_map,fi_soul_map,dn_time_left),' ') FROM tkey_character`).Scan(&characters); err != nil {
				t.Fatal(err)
			}
			code := "EXIH"
			if strings.HasPrefix(tc.line, "myr_ENT") {
				code = "ENTH"
			}
			r, err := s.executeAction(t.Context(), executionOrder{code: code, position: 11, line: tc.line})
			if err != nil || r.status != 2 || r.userError != 0 || r.report == 0 || !r.executed || r.preparation != 0 {
				t.Fatalf("result: %+v %v", r, err)
			}
			checkValue(t, s.db, `SELECT dm_text||'|'||dm_text_german FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report),
				"On the "+date+" there was a problem when "+tc.en+".|Am "+datum+" gab es folgendes Problem, als "+tc.de+".")
			link := `SELECT fi_player_position FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=21`
			if r.actor.kind == restGroup {
				link = `SELECT fi_player_position FROM tdta_report JOIN trel_report_x_group ON fi_report=id_report WHERE fi_group=31`
			}
			checkValue(t, s.db, link, "11")
			checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE ds_procedure='mstd_character_actions_check: Check_Same_Physical_Location'`, "1")
			habitationUnchanged(t, s, groups, characters)
		})
	}
}

func TestActionHabitationRejections(t *testing.T) {
	const lead = "On the %s there was a problem when "
	for _, tc := range []struct {
		name, setup, line string
		position          int
		want              string
	}{
		// Location checks: Location_Of is a group, an area or a town.
		{"exit from group", "", `myr_EXIt_Habitation('c#21')`, 11, lead + "a town was to be left.\nMember of Watch."},
		{"exit from map", `UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_body_map=1,fi_body_x_coord=3,fi_body_y_coord=8,fi_soul_map=1,fi_soul_x_coord=3,fi_soul_y_coord=8 WHERE id_character=21;`,
			`myr_EXIt_Habitation('c#21')`, 11, lead + "a town was to be left in Ostmark (3/8).\nNot in Ostmark (3/8)."},
		{"enter from town", `UPDATE tkey_group SET fi_map=0,fi_habitation=5 WHERE id_group=31;`,
			`myr_ENTer_Habitation('g#31','Porta')`, 11, lead + "a town was to be entered in Porta.\nNot in Porta."},
		// Subgroup 32's location is its parent group, which it owns.
		{"enter subgroup", "", `myr_ENTer_Habitation('g#32','Porta')`, 11, lead + "a town was to be entered.\nMember of Watch."},
		{"other owner's building", `INSERT INTO tkey_building(id_building,fi_habitation,fi_creation_origin,fi_location_in_habitation,ds_building_name,cf_ordering_game_position) VALUES(7,5,NULL,NULL,'Keep',12);
 UPDATE tkey_group SET fi_map=0,fi_building=7 WHERE id_group=31;`, `myr_EXIt_Habitation('g#31')`, 11,
			lead + "a town was to be left in this building.\nNot in this building."},
		// Target checks are combined with location errors into one text.
		{"no target", `UPDATE tkey_group SET fi_map=0,fi_habitation=5 WHERE id_group=31;`, `myr_ENTer_Habitation('g#31')`, 11,
			lead + "a town was to be entered in Porta.\nNo target. Not in Porta."},
		{"missing town", "", `myr_ENTer_Habitation('g#31',99)`, 11, lead + "a town was to be entered in Ostmark (3/8).\nThis habitation cannot be a target."},
		{"wrong target type", "", `myr_ENTer_Habitation('g#31','g#32')`, 11, lead + "a town was to be entered in Ostmark (3/8).\nScouts cannot be a target."},
		// Status: imprisoned, hospitalized, then dead; the last one wins.
		{"dead prisoner", `UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_habitation=5,fi_soul_in_habitation=5,dd_current_health=0,db_imprisoned=1 WHERE id_character=21;`,
			`myr_EXIt_Habitation('c#21')`, 11, lead + "a town was to be left in Porta.\nDead"},
		{"prisoner", `UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_habitation=5,fi_soul_in_habitation=5,db_imprisoned=1 WHERE id_character=21;`,
			`myr_EXIt_Habitation('c#21')`, 11, lead + "a town was to be left in Porta.\nImprisoned"},
		{"empty group", `INSERT INTO tkey_group(id_group,fi_habitation,fi_leading_character,ds_group_name) VALUES(33,5,21,'Ghosts');`,
			`myr_EXIt_Habitation('g#33')`, 11, lead + "a town was to be left in Porta.\nGhosts has no members."},
		{"wrong owner", `UPDATE tkey_group SET fi_map=0,fi_habitation=5 WHERE id_group=31;`, `myr_EXIt_Habitation('g#31')`, 12, "Not yours: Watch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, date, _ := habitationSimulation(t, tc.setup)
			code := "EXIH"
			if strings.HasPrefix(tc.line, "myr_ENT") {
				code = "ENTH"
			}
			r, err := s.executeAction(t.Context(), executionOrder{code: code, position: tc.position, line: tc.line})
			if err != nil || r.status != 2 || r.userError != 0 || r.report == 0 {
				t.Fatalf("result: %+v %v", r, err)
			}
			checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report), strings.Replace(tc.want, "%s", date, 1))
			// Only a passing check reaches the faulty find routine.
			checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE ds_procedure LIKE '%Check_Same_Physical_Location'`, "0")
			checkValue(t, s.db, `SELECT group_concat(printf('%g',dn_time_left)) FROM tkey_character`, "0.125,1,1")
		})
	}
}

func TestActionHabitationSyntax(t *testing.T) {
	enter, exit := playerActions["ENTH"].params, playerActions["EXIH"].params
	for _, tc := range []struct {
		args []argument
		want bool
	}{
		{nil, true}, {[]argument{{text: "Porta"}}, true}, {[]argument{{text: "0"}}, true}, {[]argument{{text: "h#5"}}, true},
		{[]argument{{text: "-3"}}, false}, {[]argument{{text: "h#"}}, false}, {[]argument{{text: "h#-1"}}, false},
		{make([]argument, 11), false},
	} {
		if got := enter(tc.args); got != tc.want {
			t.Errorf("ENTH %v: got %v", tc.args, got)
		}
	}
	if !exit(make([]argument, 5)) || exit(make([]argument, 6)) {
		t.Error("EXIH accepts at most five options")
	}
}

// Compile a move file, schedule the order and write the private report.
func TestOfflineExitHabitation(t *testing.T) {
	s := restSimulation(t, offlineFixture+`
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution) VALUES
 ('EXIH','VERS','exit_habitation','verlasse_stadt','myr_EXIt_Habitation',1,1,1,1,1,1);
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5);
 UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=1,dl_move_cycle=1,dd_syntax_error_line_size=.1,dn_setup_location_knowledge_radius=0;
 UPDATE tkey_text SET dm_text='On the <#1> there was a problem when <#2>.' WHERE id_text=90;
 UPDATE tkey_group SET fi_map=0,fi_x_coord=0,fi_y_coord=0,fi_habitation=3,cf_physical_game=7,cf_ordering_game=7 WHERE id_group=31;`)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	inbox := writeMoves(t, map[string]string{"exit.txt": "begin_Mys(7,11,pilot,31,Orchid)\nexit_habitation(g#31)\nend_Mys()"})
	out := filepath.Join(t.TempDir(), "first")
	if err := RunOffline(t.Context(), source, inbox, out, 7, 1); err != nil {
		t.Fatal(err)
	}
	db := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, db, `SELECT fi_order_execution_status||'/'||fi_executing_game_object_type||'/'||dl_executing_game_object_id FROM tdta_order_to_be_executed WHERE fi_order='EXIH'`, "2/12/31")
	checkValue(t, db, `SELECT fi_habitation||'/'||fi_map FROM tkey_group WHERE id_group=31`, "3/0")
	data, err := os.ReadFile(filepath.Join(out, "cycle-1/reports/position-11.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "there was a problem when a town was to be left in Secret.") {
		t.Fatalf("report: %s", data)
	}
}
