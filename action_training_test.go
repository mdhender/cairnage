// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"path/filepath"
	"testing"
)

const trainingFixture = `
 INSERT INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(31,'sk'),(32,'la');
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5),(6);
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,di_execution_priority) VALUES
 ('TRN','TRN','train','trainiere','myr_TRaiN',1,1,1,1,18),('TEAC','LEHR','teach','lehre','myr_TEACh',1,1,1,1,7);
 INSERT INTO tfix_skill(id_skill,ds_skill_name,db_ignore_physical_handicap) VALUES(2,'adventuring',1);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dd_experience_points) VALUES(21,2,100);
 UPDATE tkey_character SET dd_current_freshness=1,dn_time_left=1 WHERE id_character=21;
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(3035,'Studying <#3>','Lernt'),(3021,'Started <#2>','Beginn'),
 (3018,'Finished <#4>: <#2>','Ende'),(3024,'Outcome: <#1>','Ergebnis'),(3025,'Outcome: <#1>','Ergebnis'),
 (3032,'Ineffective <#2>','Erfolglos'),(3009,'Not a novice','Anfänger'),(3008,'Need teacher','Lehrer'),(3020,'Too short','Zu kurz');`

const trainingQueue = `
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(7);
 INSERT INTO tdta_order_to_be_executed(id_order_to_be_executed,fi_game,fi_position,dl_module_day,fi_order,fi_order_execution_status) VALUES(1,7,11,13,'TRN',0),(2,7,12,13,'TEAC',0);`

const trainingXP = `SELECT dd_experience_points FROM trel_character_x_skill WHERE fi_character=21 AND fi_skill=2`

func TestTrainingProgress(t *testing.T) {
	for _, tc := range []struct{ name, setup, want, status string }{
		{"effective", "", "102", "4"},
		// After three full days, the fourth lesson brings the total to .1 XP.
		// The probability of stopping is (1-.1/3/.3)^2, above the fixture's .5.
		{"ineffective", `UPDATE tfix_skill SET dn_difficulty=20;`, "100.1", "5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := chatSimulation(t, trainingFixture+trainingQueue+tc.setup)
			o := executionOrder{id: 1, code: "TRN", position: 11, line: `myr_TRaiN('c#21','sk#2',Null,4)`}
			for day := range 4 {
				s.date = 13 + day
				if _, err := s.db.Exec(`UPDATE tkey_character SET dn_time_left=1 WHERE id_character=21`); err != nil {
					t.Fatal(err)
				}
				if err := s.runOrder(t.Context(), o); err != nil {
					t.Fatal(err)
				}
				checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0")
				if day < 3 {
					checkValue(t, s.db, trainingXP, "100")
					checkValue(t, s.db, `SELECT fi_order_execution_status FROM tdta_order_to_be_executed WHERE fi_order='TRN'`, "4")
				}
			}
			checkValue(t, s.db, trainingXP, tc.want)
			checkValue(t, s.db, `SELECT count(*) FROM tdta_train_results`, "0")
			checkValue(t, s.db, `SELECT fi_order_execution_status FROM tdta_order_to_be_executed WHERE fi_order='TRN'`, tc.status)
			if tc.status == "5" {
				checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE dm_text LIKE 'Ineffective adventuring%'`, "1")
				return
			}
			// #169: the last lesson already credited XP but left the order active.
			s.date++
			if _, err := s.db.Exec(`UPDATE tkey_character SET dn_time_left=1 WHERE id_character=21`); err != nil {
				t.Fatal(err)
			}
			if err := s.runOrder(t.Context(), o); err != nil {
				t.Fatal(err)
			}
			checkValue(t, s.db, trainingXP, "102")
			checkValue(t, s.db, `SELECT fi_order_execution_status FROM tdta_order_to_be_executed WHERE fi_order='TRN'`, "2")
		})
	}
}

func TestTrainingTeacher(t *testing.T) {
	for _, tc := range []struct {
		name, only, capacity, time, warnings string
		wait                                 bool
	}{
		{"teacher first", "21", "0", "1", "1", false},
		{"pupil first", "21", "0", "0", "1", true},
		{"restricted", "22", "1", "1", "0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := chatSimulation(t, trainingFixture+trainingQueue+`INSERT INTO trel_character_x_skill(fi_character,fi_skill,dd_experience_points) VALUES(24,2,900);`)
			pupil := executionOrder{id: 1, code: "TRN", position: 11, line: `myr_TRaiN(21,'adventuring','c#24',2,False,3)`}
			teacher := executionOrder{id: 2, code: "TEAC", position: 12, line: `myr_TEACh(24,'sk#2',1.5,3,1,'c#` + tc.only + `')`}
			for day := range 2 {
				s.date = 13 + day
				if _, err := s.db.Exec(`UPDATE tkey_character SET dn_time_left=1`); err != nil {
					t.Fatal(err)
				}
				orders := []executionOrder{teacher, pupil}
				if tc.wait {
					orders = []executionOrder{pupil, teacher}
				}
				for _, o := range orders {
					if err := s.runOrder(t.Context(), o); err != nil {
						t.Fatal(err)
					}
				}
				checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=24`, "0")
				checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, tc.time)
				checkValue(t, s.db, `SELECT dn_last_day_capacity FROM tdta_teach`, tc.capacity)
				checkValue(t, s.db, `SELECT dn_exp_points FROM tdta_train_results`, "0")
				if day == 0 {
					checkValue(t, s.db, treatWarnings, tc.warnings)
					checkValue(t, s.db, `SELECT fi_order_execution_status FROM tdta_order_to_be_executed WHERE fi_order='TEAC'`, "4")
				}
			}
			checkValue(t, s.db, `SELECT fi_order_execution_status FROM tdta_order_to_be_executed WHERE fi_order='TEAC'`, "7")
			if err := s.removeTraining(t.Context()); err != nil {
				t.Fatal(err)
			}
			checkValue(t, s.db, `SELECT count(*) FROM tdta_teacher_restrictions`, "0")
			checkValue(t, s.db, trainingXP, "100")
		})
	}
}

func TestTrainingRefusals(t *testing.T) {
	for _, tc := range []struct{ subject, setup, reason string }{
		{"sk#2", `UPDATE trel_character_x_skill SET dd_experience_points=99;`, "Not a novice"},
		{"la#1", "", "Need teacher"},
		{"sk#2", `UPDATE tkey_character SET dn_time_left=20./1440 WHERE id_character=21;`, "Too short"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			s := chatSimulation(t, trainingFixture+trainingQueue+tc.setup)
			r, err := s.executeAction(t.Context(), executionOrder{id: 1, position: 11, code: "TRN", line: `myr_TRaiN(21,'` + tc.subject + `')`})
			if err != nil || r.status != 4 {
				t.Fatalf("training: %+v %v", r, err)
			}
			checkValue(t, s.db, `SELECT substr(dm_text,instr(dm_text,char(10))+1) FROM tdta_report WHERE id_report>0`, tc.reason)
			checkValue(t, s.db, `SELECT count(*) FROM tdta_train_results WHERE dn_exp_points=0 AND dn_time_spent=0`, "1")
		})
	}
}

func TestTrainingMaterialStop(t *testing.T) {
	s := chatSimulation(t, trainingFixture+trainingQueue+`UPDATE tkey_character SET db_illusion=1 WHERE id_character=21;`)
	if err := s.runOrder(t.Context(), executionOrder{id: 2, position: 12, code: "TEAC", line: `myr_TEACh(24,'sk#2')`}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if got := recover(); got != "Check_Constellation_Of_Spheres: no material body" {
			t.Fatalf("expected Stop (#108), got %v", got)
		}
	}()
	_, _ = s.executeAction(t.Context(), executionOrder{id: 1, position: 11, code: "TRN", line: `myr_TRaiN(21,'sk#2','c#24')`})
}

func TestOfflineTraining(t *testing.T) {
	s := restSimulation(t, offlineFixture+trainingFixture+`UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=1,dl_move_cycle=1;`)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	inbox := writeMoves(t, map[string]string{"one.txt": `begin_Mys(7,11,pilot,31,Orchid)
train("c#21","sk#2",,2)
teach("c#22","sk#2",2,3,1,"c#21")
train("c#21","bogus#2")
end_Mys()`})
	out := filepath.Join(t.TempDir(), "out")
	// Supply work leaves a time debt. Two days of study span three
	// calendar days, followed by the zero-duration execution (#169).
	if err := RunOffline(t.Context(), source, inbox, out, 7, 4); err != nil {
		t.Fatal(err)
	}
	db := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, db, `SELECT group_concat(fi_order||':'||fi_order_execution_status ORDER BY fi_order) FROM tdta_order_to_be_executed`, "TEAC:7,TRN:2")
	checkValue(t, db, `SELECT count(*) FROM trel_character_x_skill WHERE fi_character=21 AND fi_skill=2 AND dd_experience_points>100`, "1")
	checkValue(t, db, `SELECT count(*) FROM tdta_train_results`, "0")
	checkValue(t, db, `PRAGMA integrity_check`, "ok")
	checkValue(t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
}
