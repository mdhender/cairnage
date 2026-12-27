// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPrepareSimulationDay(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := OpenDatabase(ctx, filepath.Join(dir, "world.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := CreateSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	exec := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tfix_Mystic_Realms_simulation_status VALUES (1,'Running');
		INSERT INTO tkey_Mystic_Realms_game(id_game,fi_simulation_status,dl_random_seed_used) VALUES (7,1,123);
		INSERT INTO tfix_database_parameters(fi_scenario) VALUES (3);
		INSERT INTO tkey_Mystic_Realms_scenario(id_scenario,dl_scenario_starting_day) VALUES (1,1),(3,2);
		INSERT INTO tfix_month(id_month,di_number_of_days) VALUES (0,20),(9,3),(2,2)`)
	checkPending := func(conn *sql.DB, want int) int {
		t.Helper()
		var date, seed int
		if err := conn.QueryRowContext(ctx, `SELECT dl_current_module_date,dl_random_seed_used
			FROM tkey_Mystic_Realms_game WHERE id_game=7 AND db_current_module_date_updated=0
			AND fi_simulation_status=1`).Scan(&date, &seed); err != nil || date != want {
			t.Fatalf("want pending day %d, got %d (%v)", want, date, err)
		}
		return seed
	}
	prepare := func(name string, regenerate bool, date, month int) simulationDay {
		t.Helper()
		day, err := prepareSimulationDay(ctx, db, 7, filepath.Join(dir, name), regenerate)
		if err != nil || day.date != date || day.month != month || day.monthWarning != nil {
			t.Fatalf("%s: want day %d month %d, got %+v (%v)", name, date, month, day, err)
		}
		return day
	}
	first := prepare("first", false, 1, 2)
	exec(`UPDATE tkey_Mystic_Realms_game SET db_current_module_date_updated=1`)
	if _, err := prepareSimulationDay(ctx, db, 7, filepath.Join(dir, "first"), true); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected backup collision, got %v", err)
	}
	if seed := checkPending(db, 2); seed != 123 {
		t.Fatalf("reseeded before backup: %d", seed)
	}
	retry := prepare("retry", false, 2, 9)
	if first.dayOfMonth != 2 || retry.dayOfMonth != 1 {
		t.Fatalf("day of month across boundary: %d then %d", first.dayOfMonth, retry.dayOfMonth)
	}
	if first.random.Uint64() != retry.random.Uint64() {
		t.Fatal("reusing the seed did not reset the sequence")
	}
	exec(`UPDATE tkey_Mystic_Realms_game SET dl_current_module_date=4, dl_random_seed_used=-7`)
	prepare("year end", true, 4, 9)
	if seed := checkPending(db, 4); seed < 0 || seed >= 8640000 {
		t.Fatalf("expected generated seed, got %d", seed)
	}
	path := filepath.Join(dir, "year end")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("expected private backup: %v (%v)", info, err)
	}
	backup, err := OpenDatabase(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	if seed := checkPending(backup, 4); seed != -7 {
		t.Fatalf("backup has wrong seed: %d", seed)
	}
	exec(`UPDATE tkey_Mystic_Realms_game SET db_current_module_date_updated=1, dl_random_seed_used=NULL`)
	prepare("new year", false, 5, 2)
	checkPending(db, 5)
	exec(`DELETE FROM tfix_month`)
	day, err := prepareSimulationDay(ctx, db, 7, filepath.Join(dir, "missing calendar"), false)
	if err != nil || day.month != 0 || day.monthWarning == nil {
		t.Fatalf("expected handled calendar warning, got %+v (%v)", day, err)
	}
}
