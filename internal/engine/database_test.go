// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package engine_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mdhender/cairnage/internal/engine"
)

func TestGameSchema(t *testing.T) {
	ctx := t.Context()
	db, err := engine.OpenDatabase(ctx, filepath.Join(t.TempDir(), "world #1.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := engine.CreateSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	exec := func(stmt string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	reject := func(stmt, reason string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, stmt); err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("%s: expected %q, got %v", stmt, reason, err)
		}
	}
	check := func(query, want string) {
		t.Helper()
		var got string
		if err := db.QueryRowContext(ctx, query).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: want %q, got %q (%v)", query, want, got, err)
		}
	}

	// Hold the creation connection while exercising a second connection.
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	reject(`INSERT INTO tdta_attachment(fi_message) VALUES (9)`, "FOREIGN KEY")
	exec(`INSERT INTO tdta_message(id_message) VALUES (9);
		INSERT INTO tdta_attachment(fi_message) VALUES (9)`)
	exec(`INSERT INTO tfix_Mystic_Realms_simulation_status VALUES (4, 'Busy');
		INSERT INTO tkey_Mystic_Realms_game(id_game,fi_simulation_status) VALUES (7,4);
		UPDATE tfix_Mystic_Realms_simulation_status SET id_simulation_status=5`)
	check(`SELECT fi_simulation_status FROM tkey_Mystic_Realms_game WHERE id_game=7`, "5")
	check(`SELECT dc_move_line_cost FROM tkey_Mystic_Realms_game`, "300") // 0.03 in ten-thousandths
	reject(`UPDATE tkey_Mystic_Realms_game SET dc_move_line_cost=0.03`, "INT")
	reject(`UPDATE tkey_Mystic_Realms_game SET dl_move_cycle=0`, "CHECK")
	reject(`UPDATE tkey_Mystic_Realms_game SET db_test_mode=2`, "CHECK")
	reject(`UPDATE tfix_Mystic_Realms_simulation_status SET id_simulation_status=32768`, "CHECK")
	exec(`INSERT INTO ttmp_move_line(dm_line) VALUES ('TEST'),('WAIT')`)
	check(`SELECT dm_line FROM ttmp_move_line WHERE id_line=2`, "WAIT")
	const log = `INSERT INTO tdta_Mystic_Realms_game_move_log(fi_game,dl_game_date,dl_moves_sent_out) VALUES `
	exec(log + `(7,11,3),(7,12,4),(8,11,1)`)
	reject(log+`(7,11,5)`, "UNIQUE")
	reject(log+`(7,13,NULL)`, "NOT NULL")
	exec(`INSERT INTO tdta_move_news(dt_date,di_game_number,dl_game_date,dl_moves_sent_out)
		SELECT dt_date,fi_game,dl_game_date,dl_moves_sent_out FROM tdta_Mystic_Realms_game_move_log`)
	check(`SELECT dl_moves_sent_out FROM tdta_move_news WHERE di_game_number=7 AND dl_game_date=12`, "4")
	reject(`INSERT INTO tdta_download_account(fi_setup_account) VALUES (8)`, "FOREIGN KEY")
	exec(`INSERT INTO tfix_download_status DEFAULT VALUES;
		INSERT INTO tdta_download_account(fi_setup_account) VALUES (8);
		INSERT INTO tkey_picture_source(id_picture_source) VALUES (1);
		INSERT INTO tkey_picture(id_picture,do_bmp_picture) VALUES (9,x'0042FF');
		INSERT INTO tfix_stp_conf_building_type(fi_game,id_building_type,do_picture)
		SELECT 7,12,do_bmp_picture FROM tkey_picture WHERE id_picture=9`)
	check(`SELECT hex(do_picture) FROM tfix_stp_conf_building_type WHERE fi_game=7 AND id_building_type=12`, "0042FF")

	// Build the minimum lookup rows for a queued order. Process 0 is a
	// real reference in Execute_Orders_Main, not a synonym for NULL.
	exec(`INSERT INTO tfix_order_type DEFAULT VALUES;
		INSERT INTO tfix_order_additional_parameter_type DEFAULT VALUES;
		INSERT INTO tfix_order(id_order_code) VALUES ('TEST');
		INSERT INTO tfix_order_execution_status DEFAULT VALUES;
		INSERT INTO tfix_report_type_output_group DEFAULT VALUES;
		INSERT INTO tfix_report_type DEFAULT VALUES;
		INSERT INTO tdta_report(id_report) VALUES (6);
		INSERT INTO tdta_simulation_process(id_simulation_process) VALUES (3)`)
	reject(`INSERT INTO tfix_order(id_order_code) VALUES ('OTHER')`, "UNIQUE") // duplicate NULL names
	reject(`UPDATE tdta_simulation_process SET db_finished=1`, "CHECK")
	const order = `INSERT INTO tdta_order_to_be_executed(id_order_to_be_executed,fi_game,fi_execution_report,
		fi_order,fi_user_error_type,fi_executing_game_object_type,fi_simulation_process) VALUES `
	reject(order+`(21,7,6,'TEST',NULL,NULL,0)`, "44447")
	exec(order + `(21,7,6,'TEST',NULL,NULL,3),(22,7,6,'TEST',NULL,NULL,3)`)
	exec(`INSERT INTO tdta_train(fi_character,fi_order_to_be_executed) VALUES (31,21),(32,22)`)
	const reset = `UPDATE tdta_order_to_be_executed SET fi_simulation_process=0`
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=21`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, reset); err == nil || !strings.Contains(err.Error(), "44446") {
		t.Fatalf("expected process reset to roll back the transaction, got %v", err)
	}
	tx.Rollback() // SQLite already rolled back; release the connection.
	check(`SELECT count(*) FROM tdta_train`, "2")
	reject(`DELETE FROM tdta_simulation_process WHERE id_simulation_process=3`, "44445")
	exec(`UPDATE tdta_simulation_process SET id_simulation_process=8`)
	check(`SELECT count(*) FROM tdta_order_to_be_executed WHERE fi_simulation_process=8`, "2")
	exec(`INSERT INTO tdta_simulation_process(id_simulation_process) VALUES (0)`)
	exec(reset)
	exec(`DELETE FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=21`)
	check(`SELECT group_concat(fi_character) FROM tdta_train`, "32")
	check(`PRAGMA integrity_check`, "ok")
	check(`SELECT count(*) FROM pragma_foreign_key_check`, "0")
}

func TestHistoricalSnapshot(t *testing.T) {
	ctx := t.Context()
	db, err := engine.OpenDatabase(ctx, filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// A failed load must roll back its rows and the schema.
	loadErr := errors.New("load failed")
	if err := engine.CreateSnapshot(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO tdta_message(id_message) VALUES (7)`); err != nil {
			return err
		}
		return loadErr
	}); !errors.Is(err, loadErr) {
		t.Fatalf("expected the load error, got %v", err)
	}
	var objects int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_schema`).Scan(&objects); err != nil || objects != 0 {
		t.Fatalf("failed load left %d schema objects (%v)", objects, err)
	}
	// A missing parent must fail at commit and leave the file reusable.
	if err := engine.CreateSnapshot(ctx, db, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO tdta_attachment(fi_message) VALUES (7)`)
		return err
	}); err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") {
		t.Fatalf("expected missing message to abort snapshot: %v", err)
	}
	if err := engine.CreateSnapshot(ctx, db, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO tdta_attachment(fi_message) VALUES (7);
			INSERT INTO tdta_message(id_message) VALUES (7);
			INSERT INTO tkey_region(id_region,fi_current_ruler,db_wilderness) VALUES (42,0,0)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE tkey_region SET ds_region_name='Old' WHERE id_region=42`); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO tkey_region(id_region,fi_current_ruler,db_wilderness) VALUES (43,0,0)`,
		`UPDATE tkey_region SET fi_current_ruler=0 WHERE id_region=42`,
	} {
		if _, err := db.Exec(stmt); err == nil || !strings.Contains(err.Error(), "CK tkey_region") {
			t.Fatalf("%s: expected region check, got %v", stmt, err)
		}
	}
}

func TestSchemaCreationConflict(t *testing.T) {
	db, err := engine.OpenDatabase(t.Context(), filepath.Join(t.TempDir(), "existing.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE ttmp_move_line(original TEXT)`); err != nil {
		t.Fatal(err)
	}
	if err := engine.CreateSchema(t.Context(), db); err == nil {
		t.Fatal("expected a table conflict")
	}
	var name string
	if err := db.QueryRow(`SELECT group_concat(name) FROM sqlite_schema`).Scan(&name); err != nil || name != "ttmp_move_line" {
		t.Fatalf("partial schema after conflict: %s (%v)", name, err)
	}
}
