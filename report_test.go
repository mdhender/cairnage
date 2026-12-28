// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const reportFixture = `
INSERT INTO tfix_mailing_mode(id_mailing_mode) VALUES(3),(4),(6),(7);
INSERT INTO tfix_file_format(id_file_format,db_MyR_formatted_report_output_supported) VALUES(1,1);
INSERT INTO trel_Mystic_Realms_position_x_file_format VALUES(11,1,0,1),(12,1,0,1);
UPDATE tkey_Mystic_Realms_position SET db_active=1,db_next_report_on_hold=0,fi_send_report_mode=3;
UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=3;`

func TestPartyVisibility(t *testing.T) {
	s := restSimulation(t, reportFixture+equipFixture+`
 UPDATE tkey_Mystic_Realms_position SET db_show_character_data=id_position=11,
 db_show_group_data=id_position=12,db_alternative_language=id_position=12;
 UPDATE tkey_group SET cf_ordering_game_position=iif(id_group=31,11,12);
 UPDATE tkey_character SET cf_ordering_game_position=iif(id_character=21,11,12);
 UPDATE tkey_character SET db_separated_soul=1,fi_soul_in_group=32,dd_current_health=.75 WHERE id_character=21;
 UPDATE tkey_character SET fi_soul_in_group=31,db_separated_soul=1 WHERE id_character=23;
 INSERT INTO tkey_item(id_item,ds_item_name,dn_weight,db_money,dn_money_value) VALUES(1,'coin',1,1,5);
 INSERT INTO trel_character_x_item VALUES(21,1,12,.3456,.867),(22,901,2,0,1);
 INSERT INTO trel_group_x_item VALUES(31,901,1,0,1),(32,8,4,.125,.931),(32,7,1000,0,1);
 INSERT INTO tfix_skill(id_skill,ds_skill_name) VALUES(13,'Foraging'),(14,'Forgotten');
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dn_effective_skill_level,db_momentarily_forgotten)
 VALUES(21,13,2.347,0),(21,14,4,1);
 UPDATE tdta_equipment SET fi_mount=901 WHERE id_equipment=1;
 INSERT INTO trel_equipment_x_item_worn VALUES(2,8,3,2);`)
	dir := filepath.Join(t.TempDir(), "reports")
	if n, err := s.generateReports(t.Context(), dir); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	for _, tc := range []struct {
		id           string
		want, reject []string
	}{
		{"11", []string{
			"soul: group #32", "coin (money: 5 each): 12.3; condition 87%", "Foraging: 2.3",
			"travel (0): set #1; mount: #901 horse", "combat (1): set #2 (current); clinch: #7 knife", "worn zone #3: #8 cloak × 2",
		}, []string{"Forgotten", "member c#", "g#31 item", "c#22 item", "Wachen"}},
		{"12", []string{
			"leader: c#22", "g#32 member c#21 D'Arcy; health 75%", "g#32 member c#23", "g#32 so#51: 5 Wachen",
			"g#32 item #8 Mantel: 4.12; condition 93%", "g#32 item #7 Messer: 0;", // 1,000 rounds to zero (#104).
		}, []string{"Character #", "coin", "Pferd", "Foraging", "set #", "g#31 item"}},
	} {
		data, err := os.ReadFile(filepath.Join(dir, "position-"+tc.id+".txt"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range tc.want {
			if !strings.Contains(string(data), want) {
				t.Errorf("missing %q: %s", want, data)
			}
		}
		for _, reject := range tc.reject {
			if strings.Contains(string(data), reject) {
				t.Errorf("unexpected %q: %s", reject, data)
			}
		}
	}
}

func TestGenerateReportsPrivate(t *testing.T) {
	s := restSimulation(t, reportFixture+`
	UPDATE tkey_character SET cf_ordering_game_position=CASE WHEN id_character=21 THEN 11 ELSE 12 END;
	UPDATE tkey_group SET cf_ordering_game_position=11 WHERE id_group=31;
	UPDATE tkey_Mystic_Realms_position SET db_hold_report_until_move_sent_in=1 WHERE id_position=11;
	UPDATE tkey_Mystic_Realms_position SET db_alternative_language=1,db_show_compiler_report=0 WHERE id_position=12;
	INSERT INTO tfix_report_type(id_report_type,fi_output_group) VALUES(10,NULL);
	INSERT INTO tdta_report(id_report,fi_game,dl_module_day,fi_player_position,fi_report_type,dm_text,dm_text_german) VALUES
	(1,7,12,11,2,'Compiled'||char(10)||'begin_Mys(7,11,pilot,31,Orchid)',NULL),(2,7,13,11,4,'Rested',NULL),(3,7,13,0,10,'Low food',NULL),
	(4,7,13,12,10,'Hunger','Mangel'),(5,7,14,12,10,'Later',NULL),(6,8,13,11,10,'Other game',NULL),
	(7,7,13,12,2,'Hidden',NULL);
	INSERT INTO trel_report_x_character VALUES(2,22),(3,21);
	INSERT INTO trel_report_x_group VALUES(3,31);
	INSERT INTO tdta_order_to_be_executed(fi_game,fi_position,fi_execution_report,ds_presentation_line)
	 VALUES(7,11,2,'rest(21)'),(7,12,2,'Foreign line');`)
	dir := filepath.Join(t.TempDir(), "reports")
	if n, err := s.generateReports(t.Context(), dir); err != nil || n != 2 {
		t.Fatalf("first: %d, %v", n, err)
	}
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("expected private directory", err)
	}
	for _, tc := range []struct {
		id           int
		want, reject []string
	}{
		{11, []string{"Welcome", "Compiled", "begin_Mys(****)", "Rested", "rest(21)", "Low food", "Character #21 D'Arcy", "Watch", "(3,8)"}, []string{"Mangel", "North", "Orchid", "pilot"}},
		{12, []string{"Mangel", "North"}, []string{"Compiled", "Rested", "rest(21)", "Low food", "Watch", "D'Arcy", "Hidden", "Hunger"}},
	} {
		path := filepath.Join(dir, fmt.Sprintf("position-%d.txt", tc.id))
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("expected private report", err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, word := range tc.want {
			if strings.Count(string(data), word) != 1 {
				t.Errorf("%d: expected %q once", tc.id, word)
			}
		}
		for _, word := range append(tc.reject, "Later", "Other game", "Foreign line", "Orchid", "Quartz") {
			if strings.Contains(string(data), word) {
				t.Errorf("%d: unexpected %q", tc.id, word)
			}
		}
		checkValue(t, s.db, fmt.Sprintf(`SELECT dd_last_report_size*1048576= %d FROM tkey_Mystic_Realms_position WHERE id_position=%d`, len(data), tc.id), "1")
	}
	checkValue(t, s.db, `SELECT count(*) FROM tfix_report_type WHERE id_report_type=10 AND fi_output_group IS NULL`, "1")
	checkValue(t, s.db, `SELECT count(*) FROM tkey_Mystic_Realms_position WHERE dl_play_start_module_date=13 AND date(dt_play_start_real_date)=date('now','localtime') AND dt_last_report_sendout_date=date('now','localtime') AND db_next_report_on_hold=(id_position=11)`, "2")
	s.date = 16
	if _, err := s.generateReports(t.Context(), dir); err == nil {
		t.Fatal("reused report directory")
	}
	dir = filepath.Join(t.TempDir(), "next")
	if n, err := s.generateReports(t.Context(), dir); err != nil || n != 1 {
		t.Fatalf("next: %d, %v", n, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "position-12.txt"))
	if err != nil || !strings.Contains(string(data), "Later") || strings.Contains(string(data), "Mangel") || strings.Contains(string(data), "Welcome") {
		t.Fatal("incorrect next event window", err)
	}
	checkValue(t, s.db, `SELECT printf('%d/%d/%d/%d',dl_current_turn_number,dl_number_of_reports_sent_out,dl_last_report_game_date,dl_play_start_module_date) FROM tkey_Mystic_Realms_position WHERE id_position=12`, "2/2/16/13")
}

func TestWrongPositionReports(t *testing.T) {
	for _, tc := range []struct {
		language int
		refusal  string
	}{
		{0, "Order refused: you do not control this executor."},
		{1, "Befehl abgelehnt: Ihr habt hier keine Befehlsgewalt."},
	} {
		s := restSimulation(t, reportFixture+fmt.Sprintf(`
		UPDATE tkey_Mystic_Realms_position SET db_alternative_language=%d WHERE id_position=12;
		UPDATE tkey_character SET cf_name_presented='Mara the Scout',cf_name_presented_german='Mara die Späherin' WHERE id_character=21;
		UPDATE tkey_text SET dm_text='Since <#2> does not belong to your position, your order from <#1> will not be executed.',
		 dm_text_german='Da ihr nicht über <#2> gebietet, wird Euer Order vom <#1> wohl auch nicht ausgeführt werden.' WHERE id_text=68;`, tc.language))
		for _, actor := range []string{"c#21", "g#31", "so#51"} {
			o := executionOrder{position: 12, code: "REST", line: "myr_REST('" + actor + "')"}
			r, err := s.executeAction(t.Context(), o)
			if err != nil || r.status != 2 {
				t.Fatalf("%s: %+v %v", actor, r, err)
			}
		}
		dir := filepath.Join(t.TempDir(), "reports")
		if _, err := s.generateReports(t.Context(), dir); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "position-12.txt"))
		if err != nil || strings.Count(string(data), tc.refusal) != 3 {
			t.Fatalf("expected three generic refusals: %v\n%s", err, data)
		}
		for _, private := range []string{"Mara", "Scout", "Späherin", "Watch", "5 Guards", "5 Wachen"} {
			if strings.Contains(string(data), private) {
				t.Errorf("exposed %q", private)
			}
		}
		checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE fi_player_position=12 AND
		 ((dm_text LIKE '%Mara the Scout%' AND dm_text_german LIKE '%Mara die Späherin%') OR
		 (dm_text LIKE '%Watch%' AND dm_text_german LIKE '%Watch%') OR
		 (dm_text LIKE '%5 Guards%' AND dm_text_german LIKE '%5 Wachen%'))`, "3")
	}
}

func TestGenerateReportsGates(t *testing.T) {
	s := restSimulation(t, reportFixture+`
	UPDATE tkey_Mystic_Realms_position SET db_active=0 WHERE id_position=11;
	UPDATE tkey_Mystic_Realms_position SET db_next_report_on_hold=1 WHERE id_position=12;`)
	run := func(sql string, want int) {
		t.Helper()
		if _, err := s.db.ExecContext(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
		if n, err := s.generateReports(t.Context(), filepath.Join(t.TempDir(), "reports")); err != nil || n != want {
			t.Fatalf("got %d, %v; want %d", n, err, want)
		}
	}
	run(`SELECT 1`, 0)
	run(`UPDATE tkey_Mystic_Realms_position SET db_active=1,db_next_report_on_hold=0;
	UPDATE tkey_Mystic_Realms_position SET fi_Urlaubsvertretung=31 WHERE id_position=12;
	UPDATE tkey_Spielteilnehmer SET dc_Aktueller_Kontostand=-300001 WHERE id_Spielteilnehmer=31;
	UPDATE tkey_Spielteilnehmer SET dt_Urlaubsbeginn=date('now','localtime'),dt_Urlaubsende=date('now','localtime') WHERE id_Spielteilnehmer=32`, 1)
	checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE ds_entry_text LIKE '%active holiday substitute%'`, "1")
	checkValue(t, s.db, `SELECT db_low_account_warning_sent FROM tkey_Mystic_Realms_position WHERE id_position=11`, "1")
	s.date = 16
	run(`UPDATE tkey_Spielteilnehmer SET dc_Aktueller_Kontostand=dc_Kreditrahmen,dt_Urlaubsende=NULL;
	DELETE FROM trel_Mystic_Realms_position_x_file_format WHERE fi_position=11;
	UPDATE tkey_Mystic_Realms_position SET dl_number_of_moves_sent_in=1,dl_last_move_game_date=15 WHERE id_position=12`, 0)
	checkValue(t, s.db, `SELECT printf('%d/%d/%d',dl_current_turn_number,dl_number_of_reports_sent_out,db_low_account_warning_sent) FROM tkey_Mystic_Realms_position WHERE id_position=11`, "1/0/0")
	s.date = 17
	run(`UPDATE tkey_Mystic_Realms_position SET fi_send_report_mode=6 WHERE id_position=11`, 1)
	checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE ds_entry_text LIKE '%active holiday substitute%'`, "1")
	s.date = 20
	run(`UPDATE tkey_Mystic_Realms_game SET dl_move_cycle=4;
	UPDATE tkey_Mystic_Realms_position SET fi_send_report_mode=4,dl_last_move_game_date=20`, 2)
	checkValue(t, s.db, `SELECT group_concat(dl_current_turn_number ORDER BY id_position) FROM tkey_Mystic_Realms_position`, "3,3")
}

func TestGenerateReportsRejectedUpdate(t *testing.T) {
	s := restSimulation(t, reportFixture+`
	CREATE TRIGGER reject_report BEFORE UPDATE OF dl_number_of_reports_sent_out ON tkey_Mystic_Realms_position
	WHEN NEW.id_position=11 BEGIN SELECT RAISE(ABORT,'reject first report'); END;`)
	dir := filepath.Join(t.TempDir(), "reports")
	if n, err := s.generateReports(t.Context(), dir); err != nil || n != 1 {
		t.Fatalf("got %d, %v; expected later position to succeed", n, err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != "position-12.txt" {
		t.Fatal("expected only the successful file", err)
	}
	checkValue(t, s.db, `SELECT printf('%d/%d/%d',dl_current_turn_number,dl_number_of_reports_sent_out,dl_last_report_game_date) FROM tkey_Mystic_Realms_position WHERE id_position=11`, "1/0/0")
}
