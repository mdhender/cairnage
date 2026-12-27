// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func simulationDB(t *testing.T, extra string) *sql.DB {
	t.Helper()
	db, err := OpenDatabase(t.Context(), filepath.Join(t.TempDir(), "game.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	err = CreateSnapshot(t.Context(), db, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO tfix_Mystic_Realms_simulation_status VALUES(0,'idle'),(1,'running'),(3,'busy');
		INSERT INTO tkey_Mystic_Realms_game(id_game,dl_current_module_date,db_current_module_date_updated,dl_move_cycle) VALUES(7,12,1,3);
		INSERT INTO tfix_database_parameters(fi_scenario) VALUES(4);
		INSERT INTO tkey_Mystic_Realms_scenario(id_scenario,dn_magic_factor,di_magic_fluctuation_seed) VALUES(4,1.25,27);
		INSERT INTO tfix_month(id_month) VALUES(1);` + extra)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func checkValue(t *testing.T, db *sql.DB, query, want string) {
	t.Helper()
	var got string
	if err := db.QueryRowContext(t.Context(), query).Scan(&got); err != nil || got != want {
		t.Fatalf("%s: got %q, want %q (%v)", query, got, want, err)
	}
}

func TestSimulationEntry(t *testing.T) {
	db := simulationDB(t, `INSERT INTO tkey_Mystic_Realms_game(id_game,fi_simulation_status) VALUES(8,3);
		INSERT INTO tdta_gamemaster_task(fi_game) VALUES(8);`)
	ctx := t.Context()
	dir := t.TempDir()
	path := filepath.Join(dir, "backup.db")
	for _, tc := range []struct{ game, days int }{{7, 0}, {9, 1}, {8, 1}, {7, 1}} {
		s := simulation{db: db, game: tc.game}
		if err := s.start(ctx, tc.days, path); err == nil {
			t.Fatalf("unexpected start: %+v", tc)
		}
	}
	const state = `SELECT printf('%d/%d/%d',fi_simulation_status,dl_current_module_date,db_current_module_date_updated) FROM tkey_Mystic_Realms_game WHERE id_game=7`
	checkValue(t, db, state, "0/12/1")
	checkValue(t, db, `SELECT fi_simulation_status FROM tkey_Mystic_Realms_game WHERE id_game=8`, "3")
	s := simulation{db: db, game: 7, skipGMTasks: true}
	if err := s.start(ctx, 1, dir); err == nil {
		t.Fatal("expected backup failure")
	}
	checkValue(t, db, state, "0/13/0")
	checkValue(t, db, `SELECT group_concat(dl_module_day,',' ORDER BY id_simulation_log_entry) FROM tdta_simulation_log WHERE db_error=1`, "12,13,13,12")
	if err := s.start(ctx, 1, path); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, state, "1/13/0")
	if s.scenario != 4 || s.magicFactor != 1.25 || s.fluctuationSeed != 27 || s.fluctuation != 2 {
		t.Fatal("scenario not loaded")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.release(canceled); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, state, "0/13/0")
}
