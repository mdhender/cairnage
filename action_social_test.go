// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"path/filepath"
	"strconv"
	"testing"
)

// socialFixture adds adult races, the nine catalog rows and the check
// texts to chatFixture: D'Arcy (21, position 11, male) and Wren (24, main
// character of position 12) in Ashford. Random rolls are 0.5.
const socialFixture = `
 UPDATE tkey_race SET dn_maturity_age=15;
 UPDATE tkey_character SET fi_race=1,dd_age=30,dd_current_freshness=1,cf_name_presented=ds_first_name,cf_name_presented_german=ds_first_name;
 UPDATE tkey_character SET fi_sex=2 WHERE id_character=21;
 UPDATE tfix_month SET ds_month_name='Thaw',ds_month_name_german='Tauwetter',di_number_of_days=30;
 UPDATE tkey_Mystic_Realms_scenario SET dl_scenario_starting_day=1,dl_scenario_starting_year=1021;
 UPDATE tfix_order SET ds_order_name='chat',ds_order_name_german='plaudere' WHERE id_order_code='CHAT';
 INSERT OR IGNORE INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(5,'b'),(13,'h'),(30,'de');
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,fi_executor_parameter_type,ds_order_description) VALUES
 ('BFR','FRND','befriend','freunde_an','myr_BeFRiend',1,1,1,1,1,7,'<#1> was befriending <#2>'),
 ('BRB','BST','bribe','besteche','myr_BRiBe',1,1,1,1,1,7,'<#1> was bribing <#2>'),
 ('CLRW','FORB','claim_reward','fordere_Belohnung','myr_CLaim_ReWard',1,1,1,1,1,14,'<#1> was fetching a reward from <#2>'),
 ('CONV','ÜBZG','convince','überzeuge','myr_CONVince',1,1,1,1,1,7,'<#1> was convincing <#2>'),
 ('QUQU','AUFT','query_quest','erfrage_Auftrag','myr_QUery_QUest',1,1,1,0,1,14,'<#1> was inquiring <#2> about quests'),
 ('RVKN','ERWI','reveal_knowledge','erzähle_Wissen','myr_ReVeal_KNowledge',1,1,1,1,1,7,'<#1> was revealing knowledge to <#2>'),
 ('SEDC','VRFÜ','seduce','verführe','myr_SEDuCe',1,1,1,1,1,7,'<#1> was seducing <#2>'),
 ('SEND','SEND','send_message','sende_Nachricht','myr_SEND_message',1,1,1,0,1,7,'<#1> von sending a message'),
 ('THRT','DROH','threaten','bedrohe','myr_THReaTen',1,1,1,1,1,7,'<#1> was threatening <#2>');
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (2204,'No target.','Kein Ziel.'),(8160,'Same position: <#1>, <#2>','Gleiche Position: <#1>, <#2>'),
 (8162,'Same group: <#1>, <#2>','Gleiche Gruppe: <#1>, <#2>'),(8187,'Too young: <#1>','Zu jung: <#1>');`

func socialSimulation(t *testing.T, extra string) *simulation {
	t.Helper()
	return chatSimulation(t, socialFixture+extra)
}

func socialRun(t *testing.T, s *simulation, code, line string) orderResult {
	t.Helper()
	r, err := s.executeAction(t.Context(), executionOrder{code: code, position: 11, line: line})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSocialCompile(t *testing.T) {
	s := socialSimulation(t, "")
	inbox := writeMoves(t, map[string]string{"move.txt": `begin_Mys(7,11,pilot,31,Orchid)
befriend("c#21","Wren",1,True,5)
convince("c#21","Wren",0)
seduce("c#21","Wren",1,True,0,False)
bribe("c#21","Wren",-1)
threaten("c#21","Wren",1,True,-1)
reveal_knowledge("c#21","North",1,True,"bridge","king")
query_quest("c#21","zz#24")
claim_reward("c#21","Wren",0,"North",True)
send_message("c#21","Wren")
send_message("c#21","b#Mill","Hello","c#21")
end_Mys()`})
	if err := CompileMoves(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT group_concat(dl_compilation_report_line_number||':'||ds_order_line,';' ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`,
		`1:myr_BeFRiend('c#21','Wren',1,True,5);`+
			`3:myr_SEDuCe('c#21','Wren',1,True,0,False);`+
			`5:myr_THReaTen('c#21','Wren',1,True,-1);`+
			`6:myr_ReVeal_KNowledge('c#21','North',1,True,'bridge','king');`+
			`8:myr_CLaim_ReWard('c#21','Wren',0,'North',True);`+
			`10:myr_SEND_message('c#21','b#Mill','Hello','c#21')`)
}

// Every target check passes, so each order stops at the find routine
// (#95): user error, the leading sentence only and no time used.
func TestSocialOrdersStopAtFind(t *testing.T) {
	for code, line := range map[string]string{
		"BFR":  `myr_BeFRiend('c#21','Wren',.5)`,
		"CONV": `myr_CONVince('c#21','Wren',.5)`,
		"SEDC": `myr_SEDuCe('c#21','Wren',.5,True,0,False)`,
		"BRB":  `myr_BRiBe('c#21','Wren',.5)`,
		"THRT": `myr_THReaTen('c#21','Wren',.5,True)`,
		"RVKN": `myr_ReVeal_KNowledge('c#21','c#22',.5,True,'bridge')`,
		"QUQU": `myr_QUery_QUest('c#21','Wren')`,
		"CLRW": `myr_CLaim_ReWard('c#21','Wren',0,0,False)`,
	} {
		t.Run(code, func(t *testing.T) {
			s := socialSimulation(t, "")
			r := socialRun(t, s, code, line)
			if r.status != 2 || !r.executed || r.actor.id != 21 {
				t.Fatalf("result %+v", r)
			}
			setReport(t, s, r, "Error", "Fehler")
			setWarnings(t, s, "mstd_character_actions_check: Check_Same_Physical_Location", "1")
			checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "1")
		})
	}
}

// The checks before the search report every failure after the leading
// sentence, and the search isn't reached.
func TestSocialOrderChecks(t *testing.T) {
	for _, tc := range []struct{ name, code, line, extra, want string }{
		// North (22) follows D'Arcy, and both groups have Watch as parent.
		{"own follower", "BRB", `myr_BRiBe('c#21','c#22',.5)`, `UPDATE tkey_character SET fi_group=31,fi_soul_in_group=31,fi_habitation=0,fi_soul_in_habitation=0 WHERE id_character=21;`,
			"Error\nSame position: D'Arcy, North\nSame group: D'Arcy, North"},
		{"self", "THRT", `myr_THReaTen('c#21','c#21',.5)`, "", "Error\nSelf: D'Arcy\nSame position: D'Arcy, D'Arcy"},
		{"missing", "CONV", `myr_CONVince('c#21','c#99',.5)`, "", "Error\nNo target: this character"},
		{"too young", "SEDC", `myr_SEDuCe('c#21','Wren',.5)`, `UPDATE tkey_character SET dd_age=5 WHERE id_character=24;`, "Error\nToo young: this character"},
		{"no target", "QUQU", `myr_QUery_QUest('c#21','')`, "", "Error\nNo target."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := socialSimulation(t, tc.extra)
			r := socialRun(t, s, tc.code, tc.line)
			if r.status != 2 {
				t.Fatalf("result %+v", r)
			}
			setReport(t, s, r, tc.want, "")
			setWarnings(t, s, "mstd_character_actions_check: Check_Same_Physical_Location", "0")
		})
	}
}

// Preparation that isn't over uses the whole day, as HIRE does.
func TestSocialOrderPreparation(t *testing.T) {
	s := socialSimulation(t, "")
	r := socialRun(t, s, "BFR", `myr_BeFRiend('c#21','Wren',2)`)
	if r.status != 4 || r.preparation != 1 {
		t.Fatalf("result %+v", r)
	}
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0")
}

// RVKN refuses a target of another position with text 69, which the
// catalog lacks (#205), and unlinks the executor.
func TestRevealKnowledgeOtherPosition(t *testing.T) {
	s := socialSimulation(t, "")
	r := socialRun(t, s, "RVKN", `myr_ReVeal_KNowledge('c#21','Wren',.5)`)
	if r.status != 2 || r.report == 0 {
		t.Fatalf("result %+v", r)
	}
	setWarnings(t, s, "mstd_string_and_text: Get_Text", "1")
	checkValue(t, s.db, `SELECT count(*) FROM trel_report_x_character WHERE fi_report=`+strconv.Itoa(r.report), "0")
}

// CLRW reads past the end of its parameters unless a character to deliver
// is given (#204).
func TestClaimRewardOutOfRange(t *testing.T) {
	s := socialSimulation(t, "")
	r := socialRun(t, s, "CLRW", `myr_CLaim_ReWard('c#21','Wren',0)`)
	if r.executed || r.report != 0 {
		t.Fatalf("result %+v", r)
	}
	setWarnings(t, s, "morg_player_order_code: myr_CLaim_ReWard", "1")
}

// Both sphere failures reach a Stop in Check_Constellation_Of_Spheres.
func TestSocialOrderSpherePanics(t *testing.T) {
	for _, tc := range []struct{ name, code, line, extra, want string }{
		{"illusion", "BRB", `myr_BRiBe('c#21','Wren',.5)`, `UPDATE tkey_character SET db_illusion=1 WHERE id_character=21;`, "Check_Constellation_Of_Spheres: no material body"},
		{"spirit", "SEND", `myr_SEND_message('c#21','Wren','Hi')`, `UPDATE tkey_character SET db_separated_soul=1 WHERE id_character=21;`, "Check_Constellation_Of_Spheres: spirit space"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := socialSimulation(t, tc.extra)
			defer func() {
				if got := recover(); got != tc.want {
					t.Fatalf("expected Stop, got %v", got)
				}
			}()
			socialRun(t, s, tc.code, tc.line)
		})
	}
}

// sendFixture gives D'Arcy ten shillings and a high heraldry skill. Areas
// are 10 km across and Barrow has no ruler.
const sendFixture = `
 INSERT INTO tfix_skill(id_skill,db_ignore_physical_handicap) VALUES(70,1);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dn_effective_skill_level) VALUES(21,70,20);
 INSERT INTO tkey_item(id_item,dn_weight,db_money,dn_money_value,db_divisible) VALUES(1,1,1,1,1);
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,1,10);
 UPDATE tkey_map SET dn_area_size=10 WHERE id_map=1;
 UPDATE tkey_habitation SET fi_current_ruler=0 WHERE id_habitation=2;
 INSERT INTO tkey_region(id_region,db_wilderness) VALUES(1,1);
 INSERT OR IGNORE INTO tkey_area(fi_map,id_x_coord,id_y_coord) VALUES(1,3,8);
 UPDATE tkey_area SET fi_region=1 WHERE fi_map=1 AND id_x_coord=3 AND id_y_coord=8;
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (8298,'On <#1> <#2> wrote to <#3>.','Am <#1> schrieb <#2> an <#3>.'),
 (8287,'<#1> wrote ''<#3>''<#4> and paid <#5>; <#2> hoped.','<#1> schrieb ''<#3>''<#4> und zahlte <#5>; <#2> hoffte.'),
 (8277,'On <#1> <#2> read ''<#5>''<#4> (<#6>, <#7>).','Am <#1> las <#2> ''<#5>''<#4> (<#6>, <#7>).'),
 (8286,'<#1> wrote ''<#5>''<#6>; <#4> paid <#2> to <#3>.','<#1> schrieb ''<#5>''<#6>; <#4> zahlte <#2>.'),
 (8275,'No time for <#2>.','Keine Zeit für <#2>.'),(8276,'On <#1> <#2> found no one for <#3>.','Niemand für <#3>.'),
 (8294,'<#1> was broke.','<#1> war pleite.');`

// SEND from Ashford to Wren: the writing time is charged, the messenger's
// pay is taken, and the letter arrives a day later because the distance
// pairs both x coordinates (#200).
func TestSendMessage(t *testing.T) {
	s := socialSimulation(t, sendFixture)
	r := socialRun(t, s, "SEND", `myr_SEND_message('c#21','Wren','Meet me','c#21')`)
	if r.status != 7 {
		t.Fatalf("result %+v", r)
	}
	setReport(t, s, r, "On 13th of Thaw 1021 D'Arcy wrote to Wren.\nD'Arcy wrote 'Meet me' Then, the message was sealed with the seal of D'Arcy. And paid 1 1/2 shillings; he hoped.",
		"Am 13. Tauwetter 1021 schrieb D'Arcy an Wren.\nD'Arcy schrieb 'Meet me' Dann wurde die Nachricht mit dem Siegel von D'Arcy verschlossen. Und zahlte 1 1/2 Schillinge; er hoffte.")
	checkValue(t, s.db, `SELECT printf('%g/%g',dn_time_left,(SELECT dl_amount+dn_fraction FROM trel_character_x_item WHERE fi_character=21)) FROM tkey_character WHERE id_character=21`, "0.98/8.46")
	checkValue(t, s.db, `SELECT printf('%g',dl_module_day)||'/'||fi_player_position||'/'||dm_text||'/'||dm_text_german FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=24`,
		"14/0/On 14th of Thaw 1021 Wren read 'Meet me' The message bore the seal of D'Arcy. (Uncle, her)./Am 14. Tauwetter 1021 las Wren 'Meet me' Die Nachricht trug außerdem das Siegel von D'Arcy. (Onkel, ihrem).")
}

func TestSendMessageFailures(t *testing.T) {
	for _, tc := range []struct{ name, line, extra, want, time string }{
		{"no owner", `myr_SEND_message('c#21','h#Barrow','Hi')`, "", "On 13th of Thaw 1021 D'Arcy found no one for Barrow.", "1"},
		{"group", `myr_SEND_message('c#21','g#Watch','Hi')`, "", "Error\nNo target: Watch", "1"},
		{"broke", `myr_SEND_message('c#21','Wren','Hi')`, `DELETE FROM trel_character_x_item;`, "On 13th of Thaw 1021 D'Arcy wrote to Wren.\nD'Arcy was broke.", "0.98"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := socialSimulation(t, sendFixture+tc.extra)
			r := socialRun(t, s, "SEND", tc.line)
			if r.status != 2 {
				t.Fatalf("result %+v", r)
			}
			setReport(t, s, r, tc.want, "")
			checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, tc.time)
		})
	}
}

// Too little time to write ends unsuccessfully. Text 8275 names a second
// value that Send_Message doesn't pass (#202).
func TestSendMessageNoTime(t *testing.T) {
	s := socialSimulation(t, sendFixture+`UPDATE tkey_character SET dn_time_left=.01 WHERE id_character=21;`)
	r := socialRun(t, s, "SEND", `myr_SEND_message('c#21','Wren','Hi')`)
	if r.status != 5 {
		t.Fatalf("result %+v", r)
	}
	setReport(t, s, r, "On 13th of Thaw 1021 D'Arcy wrote to Wren.\nNo time for .", "")
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0.01")
}

// In the wilderness a skilled messenger finds a courier. A recipient
// without a position gets nothing.
func TestSendMessageWilderness(t *testing.T) {
	s := socialSimulation(t, sendFixture+`
 UPDATE tkey_character SET fi_habitation=0,fi_soul_in_habitation=0,fi_body_map=1,fi_body_x_coord=3,fi_body_y_coord=8,fi_soul_map=1,fi_soul_x_coord=3,fi_soul_y_coord=8 WHERE id_character=21;
 UPDATE tkey_Mystic_Realms_position SET fi_main_character=0 WHERE id_position=12;`)
	r := socialRun(t, s, "SEND", `myr_SEND_message('c#21','Wren','Hi')`)
	if r.status != 7 {
		t.Fatalf("result %+v", r)
	}
	setReport(t, s, r, "On 13th of Thaw 1021 D'Arcy wrote to Wren.\nD'Arcy wrote 'Hi'; he paid 1 1/2 shillings to him.", "")
	checkValue(t, s.db, `SELECT count(*) FROM trel_report_x_character WHERE fi_character=24`, "0")
}
