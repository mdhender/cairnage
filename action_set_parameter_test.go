// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"path/filepath"
	"strconv"
	"testing"
)

// Both main templates of each pair are the same, so the random choice does
// not matter. Character 21 is male; title 7 belongs to him.
const setFixture = `
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,fi_executor_parameter_type,ds_order_description) VALUES
 ('SETC','SETC','set_character_parameter','setze_Charakterparameter','myr_SET_Character_parameter',1,1,0,0,1,7,'<#1> wanted to set some parameters'),
 ('SETG','SETG','set_group_parameter','setze_Gruppenparameter','myr_SET_Group_parameter',1,1,0,0,1,12,'<#1> wanted to set some parameters'),
 ('SETP','SETP','set_position_parameter','setze_Positionsparameter','myr_SET_Position_parameter',1,0,0,0,0,0,NULL),
 ('SETA','SETA','set_account_parameter','setze_Kontoparameter','myr_SET_Account_parameter',1,0,0,0,1,0,NULL),
 ('ADTY','APFL','assign_duty','auferlege_Pflicht','myr_Assign_DuTY',1,1,1,0,1,14,'<#1> was assigned a duty'),
 ('RDTY','EPFL','relieve_duty','entlasse_von_Pflicht','myr_Relieve_DuTY',1,1,1,0,1,14,'<#1> was being relieved of duties');
 INSERT OR IGNORE INTO tfix_report_type(id_report_type) VALUES(1),(2);
 INSERT OR IGNORE INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(6,'c'),(5,'b');
 UPDATE tkey_character SET fi_sex=2 WHERE id_character=21;
 INSERT INTO tfix_character_tactic(id_character_tactic,ds_character_tactic_name,ds_character_tactic_name_german,ds_character_tactic_description_german) VALUES
 (0,'no tactic','keine Taktik','nichts zu tun'),(3,'charge into melee','in den Kampf hineinstürmen','in den Kampf hineinzustürmen'),
 (4,'concentrate on duty','auf Pflicht konzentrieren','sich auf allgemeine Pflichten zu konzentrieren');
 INSERT INTO tfix_group_strategy VALUES(0,'no strategy','keine Strategie'),(2,'fight','kämpfen');
 INSERT INTO tkey_title(id_title,ds_full_title_name,ds_append,fi_title_holder) VALUES(0,'no title',NULL,0),(7,'Warden','of the Marches',21),(8,'King','of Nowhere',0);
 UPDATE tkey_map SET ds_map_name='Mainland',ds_map_name_german='Festland' WHERE id_map=1;
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (9834,'<#1 "She","He"> <#2 "continued","desisted from","started","stopped"> <#3>.','<#1 "Sie","Er"> <#2 "fuhr fort","unterließ","begann","hörte auf">, <#3>.'),
 (9835,'<#1 "She","He"> <#2 "continued","desisted from","started","stopped"> <#3>.','<#1 "Sie","Er"> <#2 "fuhr fort","unterließ","begann","hörte auf">, <#3>.'),
 (9836,'travelling incognito','incognito zu reisen'),(9837,'accepting items','Gegenstände anzunehmen'),
 (9848,'using combat tactic "<#1>"','als Kampftaktik "<#1>" zu verwenden'),(9849,'using "<#1>" as title','den Titel "<#1>" zu verwenden'),
 (9850,'applying <#1> % stealth','mit <#1> % Heimlichkeit zu reisen'),(9900,'not using a title','keinen Titel zu verwenden'),
 (9856,', because <#1 "the","the"> <#2> <#3 "#","named ",""><#4> <#5 "did not exist","was not carried by "><#6 "her","him","">',
  ', da <#1 "die","der","das"> <#2> <#3 "Nr. ","namens ",""><#4> nicht <#5 "existierte","von "><#6 "ihr","ihm","">'),
 (9857,', because <#1 "she could not","he could not","nobody was able to"> make sense of "<#2>"',', da <#1 "sie","er","niemand"> "<#2>" nicht verstand'),
 (9899,', because <#1 "the"> <#2> cannot be <#3 "greater","lesser"> than <#4 "the"> <#5>',', weil <#2> nicht <#3 "höher","niedriger"> als <#5> sein darf'),
 (9879,'<#1 "As before you will","You will from now on"> <#2><#3>.','<#1 "Wie bisher wirst du","Du wirst von nun an"> <#2><#3>.'),
 (9881,'<#1 "As before you will","You will from now on"> <#2><#3>.','<#1 "Wie bisher wirst du","Du wirst von nun an"> <#2><#3>.'),
 (9880,'<#1 "Your chosen"> <#2> is <#3 "as before","from now on"> <#4><#5>.','<#1 "Deine gewählte","Dein gewählter","Dein gewähltes"> <#2> ist <#3 "wie bisher","von nun an"> <#4><#5>.'),
 (9859,'<#1 "not be replaced by anybody","be replaced by player #"><#2>','<#1 "nicht mehr","von Spieler Nr. "><#2> vertreten'),
 (9864,'receive your reports in <#1 "English","German">','deine Berichte in <#1 "Englisch","Deutsch"> erhalten'),
 (9867,'default map','Standardkarte'),
 (9883,'Group #<#1> will <#2 "as in the past","from now on"> <#3><#4>.','Gruppe Nr. <#1> wird <#2 "wie gewohnt","von nun an"> <#3><#4>.'),
 (9884,'<#1 "The chosen"> <#2> for group #<#3> is <#4 "as before","from now on"> <#5><#6>.','<#1 "Die gewählte","Der gewählte"> <#2> für Gruppe Nr. <#3> ist <#4 "wie bisher","von nun an"> <#5><#6>.'),
 (9885,'<#1 "The chosen"> <#2> for group #<#3> is <#4 "as before","from now on"> <#5><#6>.','<#1 "Die gewählte","Der gewählte"> <#2> für Gruppe Nr. <#3> ist <#4 "wie bisher","von nun an"> <#5><#6>.'),
 (9886,'strategy','Strategie'),(9888,'name','Name'),(9890,'minimum size','Minimumsgröße'),(9891,'maximum size','Maximalgröße'),
 (9895,'accept characters from strangers','fremde Charaktere aufnehmen');`

func setSimulation(t *testing.T, extra string) *simulation {
	t.Helper()
	return restSimulation(t, setFixture+extra)
}

// setRun executes one order line through the scheduler's dispatch.
func setRun(t *testing.T, s *simulation, code, line string, runtime int) orderResult {
	t.Helper()
	o := executionOrder{code: code, position: 11, runtime: runtime, line: line}
	var r orderResult
	var err error
	if playerActions[code].kinds == nil {
		r, err = playerActions[code].run(s, t.Context(), o, orderResult{report: o.report, executed: true}, nil, o.arguments())
	} else {
		r, err = s.executeAction(t.Context(), o)
	}
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func setReport(t *testing.T, s *simulation, r orderResult, want, german string) {
	t.Helper()
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report), want)
	if german != "" {
		checkValue(t, s.db, `SELECT dm_text_german FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report), german)
	}
}

func setWarnings(t *testing.T, s *simulation, procedure, want string) {
	t.Helper()
	checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE ds_procedure='`+procedure+`'`, want)
}

func TestSetParameterCompile(t *testing.T) {
	s := setSimulation(t, "")
	inbox := writeMoves(t, map[string]string{"move.txt": `begin_Mys(7,11,pilot,31,Orchid)
set_character_parameter("c#21",12,True,14,0.5)
set_character_parameter("c#21")
set_character_parameter("c#21",12)
set_character_parameter("c#21",0,yes)
set_character_parameter("c#21",-3,yes)
set_group_parameter("g#Watch",9,50,11,"Night Watch")
set_position_parameter(6,1)
set_position_parameter(6)
set_account_parameter(11,4,"Main Street")
set_account_parameter(0,4,"x")
assign_duty("c#21","g#32","to guard",no)
assign_duty("c#21")
assign_duty("c#21","zz#32","to guard")
relieve_duty("c#21","to guard")
relieve_duty("c#21")
relieve_duty("c#21","to guard","to scout")
end_Mys()`})
	if err := CompileMoves(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT group_concat(dl_compilation_report_line_number||':'||ds_order_line,';' ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`,
		`1:myr_SET_Character_parameter('c#21',12,True,14,0.5);`+
			`2:myr_SET_Character_parameter('c#21');`+
			`6:myr_SET_Group_parameter('g#Watch',9,50,11,'Night Watch');`+
			`7:myr_SET_Position_parameter(6,1);`+
			`9:myr_SET_Account_parameter(11,4,'Main Street');`+
			`11:myr_Assign_DuTY('c#21','g#32','to guard','no');`+
			`12:myr_Assign_DuTY('c#21');`+
			`14:myr_Relieve_DuTY('c#21','to guard');`+
			`15:myr_Relieve_DuTY('c#21')`)
}

// SETC writes each valid pair, clamps stealth and matches a tactic by
// name. No time is used.
func TestSetCharacterParameter(t *testing.T) {
	s := setSimulation(t, "")
	r := setRun(t, s, "SETC", `myr_SET_Character_parameter(Null,'c#21',12,True,14,2,16,'charge',15,'Warden')`, 1)
	if r.status != 7 || r.actor.id != 21 || !r.executed {
		t.Fatalf("result %+v", r)
	}
	checkValue(t, s.db, `SELECT db_traveling_incognito||'/'||dn_applying_stealth||'/'||fi_combat_tactic||'/'||fi_title_of_choice||'/'||dn_time_left FROM tkey_character WHERE id_character=21`, "1/1.0/3/7/0.125")
	setReport(t, s, r, `He started travelling incognito. He started applying 100 % stealth. He started using combat tactic "charge into melee". He started using "Warden" as title.`,
		`Er begann, incognito zu reisen. Er begann, mit 100 % Heimlichkeit zu reisen. Er begann, als Kampftaktik "in den Kampf hineinstürmen" zu verwenden. Er begann, den Titel "Warden" zu verwenden.`)
	checkValue(t, s.db, `SELECT count(*) FROM tkey_character JOIN trel_report_x_character ON fi_character=id_character WHERE id_character=21`, "1")
	setWarnings(t, s, "morg_player_order_execution: Reduce_GOBs_Time_Left", "1")
}

// A failed value keeps the stored one. A failed Boolean reports the
// opposite of its stored state (#191); an unheld title names the title.
func TestSetCharacterParameterFailures(t *testing.T) {
	s := setSimulation(t, `UPDATE tkey_character SET db_traveling_incognito=1 WHERE id_character=21;`)
	r := setRun(t, s, "SETC", `myr_SET_Character_parameter(Null,'c#21',13,1,12,'maybe',15,'King',15,99)`, 1)
	if r.status != 6 {
		t.Fatalf("result %+v", r)
	}
	checkValue(t, s.db, `SELECT db_allow_item_transfer||'/'||db_traveling_incognito||'/'||fi_title_of_choice FROM tkey_character WHERE id_character=21`, "1/1/0")
	setReport(t, s, r, `He started accepting items. He desisted from travelling incognito, because he could not make sense of "maybe". `+
		`He continued not using a title, because the title of choice 'King' was not carried by him. He continued not using a title, because the title of choice #99 did not exist.`, "")
}

// The German description is matched, but the second check cannot pass, so
// the value turns into the ID it found (#192).
func TestSetCharacterParameterTacticFallback(t *testing.T) {
	s := setSimulation(t, "")
	r := setRun(t, s, "SETC", `myr_SET_Character_parameter(Null,'c#21',16,'sich')`, 1)
	if r.status != 5 {
		t.Fatalf("result %+v", r)
	}
	setReport(t, s, r, `He continued using combat tactic "no tactic" , because the combat_tactic named '4' did not exist.`, "")
}

// Choosing no title (title 0, without an append) and an unknown field both
// end in Set_Character_Parameter's handler without a text (#193).
func TestSetCharacterParameterAborts(t *testing.T) {
	for _, tc := range []struct{ name, line, warning string }{
		{"no title", `myr_SET_Character_parameter(Null,'c#21',12,1,15,0)`, "Invalid use of Null"},
		{"unknown field", `myr_SET_Character_parameter(Null,'c#21',12,1,99,1)`, "Syntax error in query expression"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := setSimulation(t, "")
			r := setRun(t, s, "SETC", tc.line, 1)
			if r.status != 0 || !r.executed {
				t.Fatalf("result %+v", r)
			}
			checkValue(t, s.db, `SELECT coalesce(dm_text,'') FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report), "")
			checkValue(t, s.db, `SELECT ds_entry_text FROM tdta_simulation_log WHERE ds_procedure='msim_set_parameter: Set_Character_Parameter'`, tc.warning)
			// The first pair was already written.
			checkValue(t, s.db, `SELECT db_traveling_incognito FROM tkey_character WHERE id_character=21`, "1")
		})
	}
}

func TestSetCharacterParameterRejected(t *testing.T) {
	// A dead character fails Ensure_Correct_Action_Parameters.
	s := setSimulation(t, `UPDATE tkey_character SET dd_current_health=0 WHERE id_character=21;`)
	r := setRun(t, s, "SETC", `myr_SET_Character_parameter(Null,'c#21',12,1)`, 1)
	if r.status != 2 {
		t.Fatalf("dead %+v", r)
	}
	setReport(t, s, r, "Error\nDead", "")
	checkValue(t, s.db, `SELECT db_traveling_incognito FROM tkey_character WHERE id_character=21`, "0")
	// No pairs: ReDim v_parameters(0 To -1) fails in the wrapper.
	s = setSimulation(t, "")
	if r = setRun(t, s, "SETC", `myr_SET_Character_parameter(Null,'c#21')`, 1); r.executed {
		t.Fatalf("empty %+v", r)
	}
	// An incomplete pair from an imported queue.
	if r = setRun(t, s, "SETC", `myr_SET_Character_parameter(Null,'c#21',12)`, 1); r.status != 2 {
		t.Fatalf("odd %+v", r)
	}
	setReport(t, s, r, "Wrong number or arguments given.", "Falsche Anzahl von Parametern gegeben.")
}

// SETG checks the sizes against each other, taking the other size from
// the same order when it sets it.
func TestSetGroupParameter(t *testing.T) {
	s := setSimulation(t, "")
	r := setRun(t, s, "SETG", `myr_SET_Group_parameter(Null,'g#Watch',9,50,8,10,11,'Night Watch',1,'fight',5,0)`, 1)
	if r.status != 7 || r.actor.id != 31 {
		t.Fatalf("result %+v", r)
	}
	checkValue(t, s.db, `SELECT dl_maximum_size||'/'||dl_minimum_size||'/'||ds_group_name||'/'||fi_strategy||'/'||db_allow_character_transfer FROM tkey_group WHERE id_group=31`, "50/10/Night Watch/2/0")
	setReport(t, s, r, `The chosen maximum size for group #31 is from now on 50. The chosen minimum size for group #31 is from now on 10. `+
		`The chosen name for group #31 is from now on Night Watch. The chosen strategy for group #31 is from now on fight. Group #31 will from now on accept characters from strangers.`, "")
}

// A stored maximum below the new minimum fails with text 9899. Quoted
// sizes are strings, which compare as text, so '5' fails against '40'. The
// failed minimum takes the stored 0 back into the parameters, and the
// maximum then passes, because a number is below any string.
func TestSetGroupParameterSizes(t *testing.T) {
	s := setSimulation(t, `UPDATE tkey_group SET dl_maximum_size=20 WHERE id_group=31;`)
	r := setRun(t, s, "SETG", `myr_SET_Group_parameter(Null,'g#Watch',8,30)`, 1)
	if r.status != 5 {
		t.Fatalf("stored %+v", r)
	}
	setReport(t, s, r, `The chosen minimum size for group #31 is as before 0, because the minimum size cannot be greater than the maximum size.`, "")
	o := executionOrder{code: "SETG", position: 11, runtime: 1, line: `myr_SET_Group_parameter(Null,'g#Watch',8,'5',9,'40')`, report: r.report}
	if r, err := s.executeAction(t.Context(), o); err != nil || r.status != 6 {
		t.Fatalf("strings %+v: %v", r, err)
	}
	checkValue(t, s.db, `SELECT dl_minimum_size||'/'||dl_maximum_size FROM tkey_group WHERE id_group=31`, "0/40")
	checkValue(t, s.db, `SELECT instr(dm_text,'greater than the maximum size. The chosen maximum size for group #31 is from now on 40.')>0 FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report), "1")
}

// SETP writes to a positional report. The holiday replacement is checked
// against maps (#194), and the foreign key to accounts then rejects it.
func TestSetPositionParameter(t *testing.T) {
	s := setSimulation(t, "")
	r := setRun(t, s, "SETP", `myr_SET_Position_parameter(6,1,9,'Main',1,1)`, 0)
	if r.status != 7 || r.actor.kind != 0 {
		t.Fatalf("result %+v", r)
	}
	checkValue(t, s.db, `SELECT db_alternative_language||'/'||fi_default_map||'/'||coalesce(fi_Urlaubsvertretung,'null') FROM tkey_Mystic_Realms_position WHERE id_position=11`, "1/1/null")
	checkValue(t, s.db, `SELECT fi_report_type||'/'||fi_player_position FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report), "3/11")
	setReport(t, s, r, `You will from now on receive your reports in German. Your chosen default map is from now on Mainland. You will from now on be replaced by player #1.`,
		`Du wirst von nun an deine Berichte in Deutsch erhalten. Deine gewählte Standardkarte ist von nun an Festland. Du wirst von nun an von Spieler Nr. 1 vertreten.`)
	setWarnings(t, s, "msim_set_parameter: Set_Parameter_RS_Update", "1")
	// An account that is not a map fails the check.
	r = setRun(t, s, "SETP", `myr_SET_Position_parameter(1,5)`, 0)
	if r.status != 5 {
		t.Fatalf("holiday %+v", r)
	}
	if r = setRun(t, s, "SETP", `myr_SET_Position_parameter()`, 0); r.executed {
		t.Fatalf("empty %+v", r)
	}
}

// SETA refuses another position's number. For its own position every
// order ends in the handler without a text or a change (#195).
func TestSetAccountParameter(t *testing.T) {
	s := setSimulation(t, `
 INSERT INTO tfix_Laender(id_land,ds_land_name,ds_land_name_german,ds_date_format) VALUES(1,'Testland','Testland','dd\.mm\.yyyy');
 INSERT INTO tkey_Adressen(id_Adress_Nr,ds_Strasse,fi_Land) VALUES(901,'Old Road',1);
 INSERT INTO tfix_Kreditkartenfirma(id_Kreditkartenfirma) VALUES(0);
 INSERT INTO tkey_Spielteilnehmer(id_Spielteilnehmer,fi_Adresse,ds_Kodewort) VALUES(901,901,'test');
 UPDATE tkey_Mystic_Realms_position SET fi_Spielteilnehmer=901 WHERE id_position=11;`)
	r := setRun(t, s, "SETA", `myr_SET_Account_parameter(12,4,'New Road')`, 0)
	if r.status != 2 {
		t.Fatalf("foreign %+v", r)
	}
	checkValue(t, s.db, `SELECT fi_report_type||'/'||dm_text FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report), "1/Not yours: ")
	for _, tc := range []struct{ name, line, warning string }{
		{"valid", `myr_SET_Account_parameter(11,4,'New Road')`, "Item not found in this collection."},
		{"unknown country", `myr_SET_Account_parameter(11,8,'Atlantis')`, "Update or CancelUpdate without AddNew or Edit."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.db.ExecContext(t.Context(), `DELETE FROM tdta_simulation_log`)
			r := setRun(t, s, "SETA", tc.line, 0)
			if r.status != 0 || !r.executed {
				t.Fatalf("result %+v", r)
			}
			checkValue(t, s.db, `SELECT ds_entry_text FROM tdta_simulation_log WHERE ds_procedure='msim_set_parameter: Set_Account_Parameter'`, tc.warning)
			checkValue(t, s.db, `SELECT coalesce(dm_text,'') FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report), "")
			checkValue(t, s.db, `SELECT ds_Strasse||'/'||fi_Land FROM tkey_Adressen WHERE id_Adress_Nr=901`, "Old Road/1")
		})
	}
}
