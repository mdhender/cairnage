// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// chatFixture puts D'Arcy (21, position 11) and Wren (24, main character
// of position 12) in Ashford. Both speak language 1 fluently. With
// schedulerMidpoint every Random_Select of n texts picks first+n/2.
const chatFixture = `
 INSERT INTO tkey_habitation(id_habitation,ds_habitation_name,fi_map,fi_x_coord,fi_y_coord) VALUES(1,'Ashford',1,3,8),(2,'Barrow',1,5,5);
 UPDATE tkey_Mystic_Realms_position SET fi_main_character=24 WHERE id_position=12;
 UPDATE tfix_game_object SET ds_game_object_name='character',ds_game_object_name_german='Charakter',fi_name_gender_german=2 WHERE id_game_object=6;
 INSERT INTO tfix_character_class(id_character_class,fi_profession_category) VALUES(17,1);
 UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_habitation=1,fi_soul_in_habitation=1,dn_time_left=1 WHERE id_character=21;
 INSERT INTO tkey_character(id_character,ds_first_name,fi_habitation,fi_soul_in_habitation,fi_character_class,fi_sex,dn_time_left) VALUES(24,'Wren',1,1,17,1,1);
 INSERT INTO tkey_language(id_language) VALUES(1);
 INSERT INTO trel_character_x_language(fi_character,fi_language,db_fluent) VALUES(21,1,1),(24,1,1);
 INSERT INTO tfix_order(id_order_code,ds_order_description,ds_order_description_german) VALUES('CHAT','<#1> was chatting with <#2>','<#1> plauderte mit <#2>');
` + chatTexts

// chatTexts are the Chat texts the fixtures pick with schedulerMidpoint.
const chatTexts = ` INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (1929,'No target: <#1>','Kein Ziel: <#1>'),(1935,'Not found: <#1>','Nicht gefunden: <#1>'),(8110,'Self: <#1>','Selbst: <#1>'),
 (8190,'Prison: <#1>','Kerker: <#1>'),(9007,'Searched <#1>','Durchsucht <#1>'),
 (2980,'Met <#2>','Traf <#2>'),(2676,'Gibberish','Kauderwelsch'),(2678,'Greeted: <#1>','Gegrüßt: <#1>'),(2886,'No greeting','Kein Gruß'),
 (2888,'Visitor <#1>','Besuch <#1>'),(2813,'Heard <#1>','Hörte <#1>'),(2810,'<#2> deed(s)','<#2> Tat(en)'),(2785,'Life: <#1>','Leben: <#1>'),
 (2804,'Told own life','Eigenes Leben erzählt'),(2891,'Bye','Tschüss'),(2993,'Weather','Wetter'),
 (7001,'the bridge','die Brücke'),(7002,'Hail','Heil'),(7003,'born poor','arm geboren');
`

func chatSimulation(t *testing.T, extra string) *simulation {
	t.Helper()
	s := restSimulation(t, chatFixture+extra)
	s.random = rand.New(schedulerMidpoint{})
	return s
}

const (
	chatActorReport = `SELECT dm_text FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=21 AND fi_player_position=11 AND fi_report_type=4`
	chatOtherReport = `SELECT dm_text FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=24 AND fi_player_position=0 AND fi_report_type=4 AND dl_module_day=13`
)

func TestActionChatDeeds(t *testing.T) {
	s := chatSimulation(t, `INSERT INTO tkey_deed(id_deed,fi_quest_text) VALUES(5,7001);
 INSERT INTO trel_character_rewarding_deed(fi_character,fi_deed) VALUES(24,5);`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "CHAT", position: 11, line: `myr_CHAT('c#21','Wren')`})
	if err != nil || r.status != 7 || r.preparation != 1 || r.report == 0 {
		t.Fatalf("chat: %+v %v", r, err)
	}
	// Five minutes for the trivial find and two seconds for each of the
	// ten characters of "the bridge": 320 seconds.
	checkValue(t, s.db, `SELECT printf('%.7f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.9962963")
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=24`, "1")
	checkValue(t, s.db, chatActorReport, "Met Wren\nNo greeting\nHeard the bridge\nBye")
	checkValue(t, s.db, chatOtherReport, "Visitor D'Arcy\nNo greeting\none deed(s)\nBye")
	checkValue(t, s.db, `SELECT dm_text_german FROM tdta_report WHERE id_report>0 AND fi_player_position=0`, "Besuch D'Arcy\nKein Gruß\nein Tat(en)\nTschüss")
	// Wren's report has position 0 and is linked to her; report distribution
	// delivers it to position 12. Nothing is learned or forgotten.
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE id_report>0 AND fi_player_position=12`, "0")
	checkValue(t, s.db, `SELECT count(*) FROM trel_report_x_character`, "2")
	checkValue(t, s.db, `SELECT count(*) FROM trel_character_rewarding_deed WHERE fi_character=24 AND fi_deed=5`, "1")
}

func TestActionChatNothingSpecial(t *testing.T) {
	s := chatSimulation(t, `UPDATE tkey_character SET fi_greeting_text=7002 WHERE id_character=24;`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "CHAT", position: 11, line: `myr_CHAT('c#21',24)`})
	if err != nil || r.status != 6 {
		t.Fatalf("chat: %+v %v", r, err)
	}
	checkValue(t, s.db, chatActorReport, "Met Wren\nGreeted: Hail\nWeather\nBye")
	checkValue(t, s.db, chatOtherReport, "Visitor D'Arcy\nNo greeting\nWeather\nBye")
	checkValue(t, s.db, `SELECT printf('%.7f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.9965278")
}

func TestActionChatBackground(t *testing.T) {
	// Luck is the bare roll (.5). Charisma 6 gives Unopposed_Skill_Test_Prob
	// .5+atan(tan(1.4π))/π = .9, so Wren may tell her own life; the first
	// Rnd (.5) is <= 1/(1+1 deed), so she does that before the deed.
	s := chatSimulation(t, `UPDATE tkey_character SET fi_background_text=7003 WHERE id_character=24;
 INSERT INTO tfix_character_trait(id_character_trait,dn_basic_variation,dn_extreme_variation) VALUES(8,3,4);
 INSERT INTO trel_character_x_character_trait(fi_character,fi_character_trait) VALUES(24,8);
 INSERT INTO tkey_deed(id_deed,fi_quest_text) VALUES(5,7001);
 INSERT INTO trel_character_rewarding_deed(fi_character,fi_deed) VALUES(24,5);`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "CHAT", position: 11, line: `myr_CHAT('c#21',24)`})
	if err != nil || r.status != 7 {
		t.Fatalf("chat: %+v %v", r, err)
	}
	checkValue(t, s.db, chatActorReport, "Met Wren\nNo greeting\nLife: born poor\nHeard the bridge\nBye")
	checkValue(t, s.db, chatOtherReport, "Visitor D'Arcy\nNo greeting\nTold own life\none deed(s)\nBye")
	// 300 s for the find, 22 s for the longer "arm geboren" (Maximum of both
	// languages) and 20 s for "the bridge".
	checkValue(t, s.db, `SELECT printf('%.8f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.99604167")
}

func TestActionChatNotUnderstood(t *testing.T) {
	s := chatSimulation(t, `DELETE FROM trel_character_x_language WHERE fi_character=24;`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "CHAT", position: 11, line: `myr_CHAT('c#21',24)`})
	if err != nil || r.status != 5 {
		t.Fatalf("chat: %+v %v", r, err)
	}
	checkValue(t, s.db, chatActorReport, "Met Wren\nGibberish")
	// The other report exists but stays empty.
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE id_report>0 AND fi_player_position=0 AND dm_text IS NULL`, "1")
	checkValue(t, s.db, `SELECT printf('%.7f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.9965278")
}

func TestActionChatPreparation(t *testing.T) {
	s := chatSimulation(t, `UPDATE tkey_character SET dn_time_left=.5 WHERE id_character=21;`)
	o := executionOrder{code: "CHAT", position: 11, line: `myr_CHAT('c#21',24,.75)`}
	r, err := s.executeAction(t.Context(), o)
	if err != nil || r.status != 4 || r.preparation != .5 || r.report != 0 {
		t.Fatalf("preparation: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE id_report>0`, "0")
	if _, err := s.db.ExecContext(t.Context(), `UPDATE tkey_character SET dn_time_left=.5 WHERE id_character=21`); err != nil {
		t.Fatal(err)
	}
	o.preparation = r.preparation
	if r, err = s.executeAction(t.Context(), o); err != nil || r.status != 6 || r.preparation != 1 {
		t.Fatalf("completion: %+v %v", r, err)
	}
	// d_time - d_days = .5 - (1 - 5/1440) < 0: Reduce_GOBs_Time_Left charges nothing.
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0.5")
	checkValue(t, s.db, chatActorReport, "Met Wren\nNo greeting\nWeather\nBye")
}

func TestActionChatFailures(t *testing.T) {
	for _, tc := range []struct {
		name, setup, line, report string
		left                      string
	}{
		{"absent", `UPDATE tkey_character SET fi_habitation=2,fi_soul_in_habitation=2 WHERE id_character=24;`, `myr_CHAT('c#21',24)`,
			"Searched the whole region\nD'Arcy was chatting with this character in Ashford.\nNot found: this character", "0"},
		{"missing", "", `myr_CHAT('c#21',99)`, "D'Arcy was chatting with this character in Ashford.\nNo target: this character", "1"},
		{"self", "", `myr_CHAT('c#21',21)`, "D'Arcy was chatting with D'Arcy in Ashford.\nSelf: D'Arcy", "1"},
		{"dead", `UPDATE tkey_character SET dd_current_health=0 WHERE id_character=24;`, `myr_CHAT('c#21',24)`,
			"D'Arcy was chatting with this character in Ashford.\nDead", "1"},
		{"imprisoned", `UPDATE tkey_character SET db_imprisoned=1 WHERE id_character=21;`, `myr_CHAT('c#21',24)`,
			"D'Arcy was chatting with this character in Ashford.\nPrison: D'Arcy\nD'Arcy was chatting with this character in Ashford.\nNot found: this character", "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := chatSimulation(t, `UPDATE tkey_text SET dm_text='<#2>.' WHERE id_text=90;
 UPDATE tkey_character SET dd_current_health=1 WHERE id_character IN (21,24) AND dd_current_health IS NULL;`+tc.setup)
			r, err := s.executeAction(t.Context(), executionOrder{code: "CHAT", position: 11, line: tc.line})
			if err != nil || r.status != 2 || r.report == 0 {
				t.Fatalf("chat: %+v %v", r, err)
			}
			checkValue(t, s.db, chatActorReport, tc.report)
			checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE id_report>0 AND fi_player_position<>11`, "0")
			checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, tc.left)
		})
	}
}

func TestActionChatUnsupported(t *testing.T) {
	for _, tc := range []struct{ name, setup, line, want string }{
		{"hidden", `UPDATE tkey_character SET dn_applying_stealth=1 WHERE id_character=24;`, `myr_CHAT('c#21',24)`, "CHAT cannot search for a target who may be hidden yet."},
		{"keywords", "", `myr_CHAT('c#21',24,1,0,0,'gold')`, "CHAT does not support keywords yet."},
		{"trusted", `UPDATE tkey_Mystic_Realms_position SET fi_main_character=21 WHERE id_position=12;
 UPDATE tkey_character SET fi_controlling_character=21 WHERE id_character=24;`, `myr_CHAT('c#21',24)`, "CHAT with characters of the same position or an information alliance is not supported yet."},
		{"rumors", `INSERT INTO trel_character_x_rumor(fi_character,fi_rumor,fi_secrecy_level) VALUES(24,1,0);`, `myr_CHAT('c#21',24)`, "CHAT with a target who can tell rumors is not supported yet."},
		{"locals", "", `myr_CHAT('c#21',0)`, "CHAT requires a known target character; talking to locals is not supported yet."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := chatSimulation(t, tc.setup)
			r, err := s.executeAction(t.Context(), executionOrder{code: "CHAT", position: 11, line: tc.line})
			// Like MOV, unported branches stay user errors with feedback.
			if err != nil || r.status != 2 {
				t.Fatalf("chat: %+v %v", r, err)
			}
			checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report>0 AND fi_player_position=11`, tc.want)
			checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE id_report>0 AND fi_player_position<>11`, "0")
			checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "1")
		})
	}
}

func TestActionChatWrongOwner(t *testing.T) {
	s := chatSimulation(t, "")
	r, err := s.executeAction(t.Context(), executionOrder{code: "CHAT", position: 12, line: `myr_CHAT('c#21',24)`})
	if err != nil || r.status != 2 {
		t.Fatalf("chat: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report>0 AND fi_player_position=12`, "Not yours: D'Arcy")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE id_report>0 AND fi_player_position<>12`, "0")
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "1")
}

func TestActionChatStops(t *testing.T) {
	for _, tc := range []struct{ name, setup, want string }{
		{"spirit", `UPDATE tkey_plane SET db_material=0;`, "Check_Constellation_Of_Spheres: spirit space"},
		{"illusion", `UPDATE tkey_character SET db_illusion=1 WHERE id_character=24;`, "Check_Constellation_Of_Spheres: no material body"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := chatSimulation(t, tc.setup)
			defer func() {
				if got := recover(); got != tc.want {
					t.Errorf("got %v, want Stop: %s", got, tc.want)
				}
			}()
			_, _ = s.executeAction(t.Context(), executionOrder{code: "CHAT", position: 11, line: `myr_CHAT('c#21',24)`})
		})
	}
}

func TestActionChatNullProfession(t *testing.T) {
	// rs!fi_profession_category is Null: Chat_Err leaves with the user error
	// after the other character's report was created and linked.
	s := chatSimulation(t, `UPDATE tfix_character_class SET fi_profession_category=NULL WHERE id_character_class=17;`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "CHAT", position: 11, line: `myr_CHAT('c#21',24)`})
	if err != nil || r.status != 2 {
		t.Fatalf("chat: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=24 AND fi_player_position=0 AND dm_text IS NULL`, "1")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE id_report>0 AND fi_player_position=11 AND dm_text IS NULL`, "1")
	// Chat's d_days is untouched past the find: 5 minutes are charged.
	checkValue(t, s.db, `SELECT printf('%.7f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.9965278")
}

func TestOfflineChat(t *testing.T) {
	s := restSimulation(t, offlineFixture+chatTexts+`
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution,ds_order_description,ds_order_description_german) VALUES
 ('CHAT','PLAU','chat','plaudern','myr_CHAT',1,1,1,0,1,1,'<#1> was chatting with <#2>','<#1> plauderte mit <#2>');
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5),(6);
 UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=1,dl_move_cycle=1,dd_syntax_error_line_size=.1,dn_setup_location_knowledge_radius=0;
 UPDATE tkey_Mystic_Realms_position SET db_active=1,fi_main_character=24 WHERE id_position=12;
 INSERT INTO tfix_character_class(id_character_class,fi_profession_category) VALUES(17,1);
 UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_habitation=2,fi_soul_in_habitation=2,cf_physical_game=7,cf_ordering_game=7,dn_time_left=1 WHERE id_character=21;
 INSERT INTO tkey_character(id_character,ds_first_name,fi_habitation,fi_soul_in_habitation,fi_character_class,fi_sex,cf_physical_game,cf_ordering_game,dn_time_left)
 VALUES(24,'Wren',2,2,17,1,7,7,1);
 INSERT INTO tkey_language(id_language) VALUES(1);
 INSERT INTO trel_character_x_language(fi_character,fi_language,db_fluent) VALUES(21,1,1),(24,1,1);`)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	inbox := writeMoves(t, map[string]string{
		"talk.txt": "begin_Mys(7,11,pilot,31,Orchid)\nchat(c#21,Wren)\nend_Mys()",
		"wait.txt": "begin_Mys(7,12,second,32,Quartz)\nend_Mys()",
	})
	out := filepath.Join(t.TempDir(), "out")
	if err := RunOffline(t.Context(), source, inbox, out, 7, 1); err != nil {
		t.Fatal(err)
	}
	db := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, db, `SELECT group_concat(fi_order||':'||fi_order_execution_status) FROM tdta_order_to_be_executed`, "CHAT:6")
	data, err := os.ReadFile(filepath.Join(out, "cycle-1/reports/position-11.txt"))
	if err != nil {
		t.Fatal(err)
	}
	talk := string(data)
	if data, err = os.ReadFile(filepath.Join(out, "cycle-1/reports/position-12.txt")); err != nil {
		t.Fatal(err)
	}
	// The target's report (position 0, linked to Wren) reaches Wren's
	// player; the speaker never sees it. The seeded Rnd picks the texts.
	if wait := string(data); !strings.Contains(talk, "Met Wren") || strings.Contains(talk, "Visitor") ||
		!strings.Contains(wait, "Visitor D'Arcy") || strings.Contains(wait, "Met Wren") {
		t.Fatalf("reports:\n%s\n%s", talk, wait)
	}
}
