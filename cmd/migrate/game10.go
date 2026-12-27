package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"fmt"
	"os"
	"os/exec"
	"slices"
)

func recoverGame10(tx *sql.Tx, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != "12aa59a364aaf7feb7b76bfb83a426f6695ff9e009cba94605871bcf03a1eb3c" {
		return fmt.Errorf("unexpected SeaJay recovery backup")
	}
	// Never export the historical account or address tables. Only numeric
	// game fields from the position export may reach SQLite.
	export := func(table string) (*csv.Reader, error) {
		out, err := exec.Command("mdb-export", path, table).Output()
		if err != nil {
			return nil, fmt.Errorf("export %s: %w", table, err)
		}
		return csv.NewReader(bytes.NewReader(out)), nil
	}
	positions, err := export("tkey_Mystic_Realms_position")
	if err != nil {
		return err
	}
	formats, err := export("trel_Mystic_Realms_position_x_file_format")
	if err != nil {
		return err
	}
	if err := loadGame10(tx, positions, formats); err != nil {
		return err
	}
	var n, active, links int
	err = tx.QueryRow(`SELECT count(*), sum(db_active),
		(SELECT count(*) FROM trel_Mystic_Realms_position_x_file_format)
		FROM tkey_Mystic_Realms_position p JOIN tkey_character c ON c.id_character=p.fi_main_character
		WHERE p.fi_game=10 AND c.cf_ordering_game=10 AND c.cf_ordering_game_position=p.id_position`).Scan(&n, &active, &links)
	if err != nil {
		return err
	}
	if n != 11 || active != 10 || links != 21 {
		return fmt.Errorf("unexpected Game 10 recovery: %d positions, %d active, %d format links", n, active, links)
	}
	fmt.Println("Game 10: 11 synthetic accounts and addresses, 11 positions (10 active), 21 format links")
	return verifyGame10(tx)
}

func loadGame10(tx *sql.Tx, positions, formats *csv.Reader) error {
	header, err := positions.Read()
	if err != nil {
		return err
	}
	game, id := slices.Index(header, "fi_game"), slices.Index(header, "id_position")
	main, active := slices.Index(header, "fi_main_character"), slices.Index(header, "db_active")
	if min(game, id, main, active) < 0 {
		return fmt.Errorf("missing SeaJay position fields")
	}
	rows, err := positions.ReadAll()
	if err != nil {
		return err
	}
	for _, r := range rows {
		// Game 1 has incompatible ownership. Slots 4 and 8 have no character.
		if r[game] != "10" || r[main] == "0" {
			continue
		}
		// Use the position as a synthetic account/address key. Pickup (7)
		// replaces email. Start report, move and turn counters at zero.
		_, err := tx.Exec(`INSERT INTO tkey_Adressen(id_Adress_Nr,ds_Vorname,ds_Nachname,fi_Land)
			VALUES (?1,'Test','Player '||?1,NULL);
			INSERT INTO tkey_Spielteilnehmer(id_Spielteilnehmer,fi_Adresse,ds_login_name,ds_Kodewort,dc_Kreditrahmen,db_email_undeliverable)
			VALUES (?1,?1,'test'||?1,'test-'||?1,0,1);
			INSERT INTO tkey_Mystic_Realms_position(id_position,fi_game,fi_Spielteilnehmer,fi_main_character,db_active,
				ds_position_name,dl_play_start_module_date,db_free_mode,fi_send_report_mode,fi_receive_move_mode)
			SELECT ?1,10,?1,?2,?3,'Position '||?1,dl_current_module_date,1,7,7
			FROM tkey_Mystic_Realms_game WHERE id_game=10 AND db_test_mode=1 AND dl_current_module_date=225`, r[id], r[main], r[active])
		if err != nil {
			return err
		}
	}
	cols, err := formats.Read()
	if err != nil || !slices.Equal(cols, []string{"fi_position", "fi_file_format", "db_get_raw_data_output", "db_get_formatted_report_output"}) {
		return fmt.Errorf("unexpected SeaJay file format fields")
	}
	rows, err = formats.ReadAll()
	if err != nil {
		return err
	}
	for _, r := range rows {
		if _, err := tx.Exec(`INSERT INTO trel_Mystic_Realms_position_x_file_format
			SELECT id_position,?,?,? FROM tkey_Mystic_Realms_position WHERE fi_game=10 AND id_position=?`, r[1], r[2], r[3], r[0]); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE tkey_Mystic_Realms_game SET ds_gamemaster_email=NULL, ds_gamemaster_SMS_email=NULL WHERE id_game=10;
		UPDATE tdta_autosimulation SET db_receive_email_at_start=0, db_send_email_if_successful=0,
		 db_send_SMS_to_GM_when_done=0, db_send_email_to_GM_when_done=0 WHERE fi_game=10`); err != nil {
		return err
	}
	return nil
}

// msim_day_end.Store_Game_Position_Belonging_To: seed main characters,
// then propagate control twice. Compare without rewriting the world cache.
func verifyGame10(tx *sql.Tx) error {
	var matched, missing, extra, expectedExtra int
	err := tx.QueryRow(`WITH owners AS (
		SELECT c.cf_ordering_game AS game,c.cf_ordering_game_position AS cached,
		 coalesce(grand.id_position,parent.id_position,self.id_position,0) AS recovered
		FROM tkey_character c
		LEFT JOIN tkey_character p ON p.id_character=c.fi_controlling_character AND p.id_character>0
		LEFT JOIN tkey_Mystic_Realms_position self ON self.fi_main_character=c.id_character
		LEFT JOIN tkey_Mystic_Realms_position parent ON parent.fi_main_character=p.id_character
		LEFT JOIN tkey_Mystic_Realms_position grand ON grand.fi_main_character=p.fi_controlling_character
		WHERE c.id_character>0)
		SELECT count(*) FILTER(WHERE game=10 AND cached>0 AND cached=recovered),
		 count(*) FILTER(WHERE game=10 AND cached>0 AND cached<>recovered),
		 count(*) FILTER(WHERE recovered>0 AND (game IS NOT 10 OR cached IS NOT recovered)),
		 count(*) FILTER(WHERE game=10 AND cached=0 AND recovered=5) FROM owners`).Scan(&matched, &missing, &extra, &expectedExtra)
	if err != nil {
		return err
	}
	if matched != 37 || missing != 0 || extra != 1 || expectedExtra != 1 {
		return fmt.Errorf("Game 10 ownership: %d matched, %d missing or changed, %d additional", matched, missing, extra)
	}
	fmt.Println("Game 10 ownership: 37 cached assignments confirmed, 1 additional (cache unchanged)")
	return nil
}
