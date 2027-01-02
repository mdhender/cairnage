package main

import (
	"encoding/csv"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mdhender/cairnage/internal/engine"
)

func TestGame10Recovery(t *testing.T) {
	db, err := engine.OpenDatabase(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := engine.CreateSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`PRAGMA defer_foreign_keys=ON;
		INSERT INTO tkey_Mystic_Realms_game(id_game,db_test_mode,dl_current_module_date) VALUES(10,1,225);
		INSERT INTO tdta_autosimulation(fi_game) VALUES(10)`); err != nil {
		t.Fatal(err)
	}
	positions := csv.NewReader(strings.NewReader(`id_position,fi_game,fi_main_character,db_active,fi_Spielteilnehmer,dm_personal_message,dl_current_turn_number
1,1,20,1,80,ignored,8
4,10,0,0,81,empty,0
5,10,100,0,82,private,19
`))
	formats := csv.NewReader(strings.NewReader(`fi_position,fi_file_format,db_get_raw_data_output,db_get_formatted_report_output
1,8,0,1
4,5,1,0
5,6,0,1
`))
	if err := loadGame10(tx, positions, formats); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`SELECT count(*) FROM tkey_Mystic_Realms_position`,
		`SELECT count(*) FROM trel_Mystic_Realms_position_x_file_format`,
		`SELECT count(*) FROM tdta_autosimulation WHERE db_send_email_if_successful=0 AND db_send_email_to_GM_when_done=0`,
		`SELECT count(*) FROM tkey_Mystic_Realms_position p
		 JOIN tkey_Spielteilnehmer ON id_Spielteilnehmer=p.fi_Spielteilnehmer
		 JOIN tkey_Adressen ON id_Adress_Nr=fi_Adresse
		 JOIN trel_Mystic_Realms_position_x_file_format ON fi_position=id_position
		 WHERE id_position=5 AND fi_main_character=100 AND db_active=0 AND fi_file_format=6
		 AND db_get_formatted_report_output=1 AND dl_current_turn_number=0 AND dl_play_start_module_date=225
		 AND dm_personal_message IS NULL AND db_free_mode=1 AND fi_send_report_mode=7 AND fi_receive_move_mode=7
		 AND id_Spielteilnehmer<>82 AND db_email_undeliverable=1 AND ds_EMail_Adresse IS NULL AND dc_Kreditrahmen=0`,
	} {
		var n int
		if err := tx.QueryRow(query).Scan(&n); err != nil || n != 1 {
			t.Fatalf("%s: got %d rows, want 1 (%v)", query, n, err)
		}
	}

	// The uncached character is two levels below the main character.
	// A third level must not propagate ownership.
	if _, err := tx.Exec(`CREATE TEMP TABLE tkey_character AS
		WITH RECURSIVE ids(i) AS (VALUES(100) UNION ALL SELECT i+1 FROM ids WHERE i<138)
		SELECT i AS id_character, 10 AS cf_ordering_game,
		 CASE WHEN i<137 THEN 5 ELSE 0 END AS cf_ordering_game_position,
		 CASE WHEN i=100 THEN 0 WHEN i>=137 THEN i-1 ELSE 100 END AS fi_controlling_character FROM ids`); err != nil {
		t.Fatal(err)
	}
	if err := verifyGame10(tx); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE tkey_character SET cf_ordering_game_position=6 WHERE id_character=101`); err != nil {
		t.Fatal(err)
	}
	if err := verifyGame10(tx); err == nil {
		t.Fatal("accepted a cached assignment to the wrong position")
	}
}
