// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

const setupFixture = moveFixture + `
INSERT INTO tkey_stp_conf_game(id_game) VALUES(7);
UPDATE tkey_Mystic_Realms_game SET dy_default_map=5;
INSERT INTO tfix_download_status(id_download_status) VALUES(0),(1),(2),(3),(4);
INSERT INTO tfix_coat_of_arms_option(id_coat_of_arms_option) VALUES(1);
INSERT INTO tfix_compression_format(id_compression_format) VALUES(1);
INSERT INTO tfix_mailing_mode(id_mailing_mode) VALUES(3);
INSERT INTO tfix_file_format(id_file_format) VALUES(1);
INSERT INTO tkey_character(id_character,fi_body_map,fi_soul_map) VALUES(42,5,5);
INSERT INTO trel_remap_id_character(fi_character_setup,fi_character_original,fi_game) VALUES(90,42,7);
INSERT INTO tdta_download_account(fi_setup_account,fi_final_account,fi_download_status) VALUES(8,31,2);
INSERT INTO tkey_stp_play_position(id_position,fi_game,fi_account,fi_main_character,ds_position_name,db_free_mode)
 VALUES(20,7,8,90,'north STAR',-1);
INSERT INTO trel_stp_play_position_x_file_format VALUES(20,1,-1,0);
INSERT INTO tdta_download_Mystic_Realms_position(fi_setup_position,fi_game,fi_setup_account,fi_download_status,dl_module_date_start)
 VALUES(20,7,8,1,21);`

func TestSyncSetup(t *testing.T) {
	db := simulationDB(t, setupFixture+`
	INSERT INTO tdta_download_Mystic_Realms_position(fi_setup_position,fi_game,fi_setup_account,fi_download_status,fi_final_position)
	 VALUES(21,7,9,1,NULL),(22,7,8,1,NULL),(23,7,8,1,11),(24,8,8,1,NULL),(25,7,8,0,NULL);`)
	s := simulation{db: db, game: 7, date: 12}
	// Released positions start today, even when scheduled later (#67).
	for _, want := range []int{1, 0} {
		if got, err := s.syncSetup(t.Context()); err != nil || got != want {
			t.Fatalf("downloaded %d, want %d: %v", got, want, err)
		}
	}
	checkValue(t, db, `SELECT group_concat(fi_download_status ORDER BY fi_setup_position) FROM tdta_download_Mystic_Realms_position`, "2,3,3,4,1,0")
	checkValue(t, db, `SELECT fi_final_position FROM tdta_download_Mystic_Realms_position WHERE dt_real_date_download IS NOT NULL`, "13")
	checkValue(t, db, `SELECT printf('%d/%d/%d/%d/%s/%d/%d',fi_Spielteilnehmer,fi_main_character,dl_play_start_module_date,
		fi_default_map,ds_position_name,db_free_mode,db_show_character_data) FROM tkey_Mystic_Realms_position WHERE id_position=13`, "31/42/12/5/North Star/1/1")
	checkValue(t, db, `SELECT db_get_raw_data_output FROM trel_Mystic_Realms_position_x_file_format WHERE fi_position=13 AND fi_file_format=1`, "1")
}

func TestFinishWorldAssignsNewPosition(t *testing.T) {
	db := simulationDB(t, setupFixture+`
	INSERT INTO tkey_Mystic_Realms_module(id_module) VALUES(1);
	INSERT INTO trel_Mystic_Realms_module_in_scenario VALUES(4,1,7);
	INSERT INTO tkey_map(id_map,fi_game) VALUES(5,7);
	INSERT INTO tfix_Mystic_Realms_simulation_status VALUES(4,'checks');`)
	s := simulation{db: db, game: 7, scenario: 4, date: 12}
	if err := s.finishWorld(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT cf_ordering_game_position FROM tkey_character WHERE id_character=42 AND cf_ordering_game=7`, "13")
	checkValue(t, db, `SELECT fi_simulation_status FROM tkey_Mystic_Realms_game`, "1")
}

func TestSyncSetupNoPositions(t *testing.T) {
	db := simulationDB(t, `INSERT INTO tkey_stp_conf_game(id_game,dm_global_message) VALUES(7,'keep');
	UPDATE tkey_Mystic_Realms_game SET dl_next_entry_date_new_positions=12,dl_entry_date_auto_increment=3;`)
	s := simulation{db: db, game: 7, date: 12}
	if got, err := s.syncSetup(t.Context()); err != nil || got != 0 {
		t.Fatalf("downloaded %d, want 0: %v", got, err)
	}
	checkValue(t, db, `SELECT count(*) FROM tkey_Mystic_Realms_position`, "0")
	checkValue(t, db, `SELECT g.dl_next_entry_date_new_positions FROM tkey_Mystic_Realms_game g JOIN tkey_stp_conf_game c
		USING(id_game,dl_current_module_date,dl_next_entry_date_new_positions,dt_next_entry_real_date_new_positions)
		WHERE c.dm_global_message='keep' AND c.dl_current_module_date=12`, "15")
}

func TestSyncSetupZeroCycle(t *testing.T) {
	// The division error precedes the game record update (#75).
	db := simulationDB(t, `INSERT INTO tkey_stp_conf_game(id_game) VALUES(7);
	UPDATE tkey_Mystic_Realms_game SET dl_next_entry_date_new_positions=12,dl_entry_date_auto_increment=3,dl_simulation_cycle=0;`)
	s := simulation{db: db, game: 7, date: 12}
	if _, err := s.syncSetup(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT dl_next_entry_date_new_positions FROM tkey_Mystic_Realms_game`, "12")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error`, "1")
}

func TestSyncSetupRollback(t *testing.T) {
	for _, extra := range []string{
		`DELETE FROM tfix_file_format;`,
		`DELETE FROM tkey_Mystic_Realms_position;`, // DMax returns NULL (#71).
	} {
		db := simulationDB(t, setupFixture+extra)
		s := simulation{db: db, game: 7, date: 12}
		if got, err := s.syncSetup(t.Context()); err != nil || got != 0 {
			t.Fatalf("downloaded %d, want 0: %v", got, err)
		}
		checkValue(t, db, `SELECT count(*) FROM tkey_Mystic_Realms_position WHERE fi_main_character=42`, "0")
		checkValue(t, db, `SELECT fi_download_status FROM tdta_download_Mystic_Realms_position WHERE fi_final_position IS NULL`, "1")
		checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error`, "1")
	}
}
