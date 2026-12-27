// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"
)

type simulationDay struct {
	date, month, dayOfMonth int
	random                  *rand.Rand
	monthWarning            error
}

// prepareSimulationDay ports the database steps of Simulation_Cycle_Preparation
// (msim_main:328). The master owns the game status and supplies a fresh backup
// path on each attempt. A failed backup leaves the new day pending, not done.
func prepareSimulationDay(ctx context.Context, db *sql.DB, game int, backup string, regenerate bool) (simulationDay, error) {
	var day simulationDay
	var updated bool
	var seed int64
	err := db.QueryRowContext(ctx, `SELECT dl_current_module_date, db_current_module_date_updated,
		coalesce(dl_random_seed_used, 0) FROM tkey_Mystic_Realms_game WHERE id_game=?`, game).
		Scan(&day.date, &updated, &seed)
	if err != nil {
		return day, fmt.Errorf("read game %d: %w", game, err)
	}
	if updated || day.date <= 1 {
		if updated && day.date > 0 {
			day.date++
		} else {
			day.date = 1
		}
		_, err = db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_game SET dl_current_module_date=?,
			db_current_module_date_updated=0 WHERE id_game=?`, day.date, game)
		if err != nil {
			return day, fmt.Errorf("set pending date: %w", err)
		}
	}

	if err := copyDatabase(ctx, db, backup); err != nil {
		return day, fmt.Errorf("back up game %d: %w", game, err)
	}

	if seed == 0 || regenerate {
		// Int(Timer * 100): local wall-clock hundredths since midnight.
		now := time.Now()
		seed = int64(((now.Hour()*60+now.Minute())*60+now.Second())*100 + now.Nanosecond()/10_000_000)
		if _, err := db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_game SET dl_random_seed_used=? WHERE id_game=?`, seed, game); err != nil {
			return day, fmt.Errorf("save random seed: %w", err)
		}
	}
	// Random_Reset (mstd_math:646): repeatable per seed, independent of other runs.
	day.random = rand.New(rand.NewPCG(uint64(seed), 0))

	// Numeric Get_Month (mstd_date:159) warns and returns zero on error.
	// Day zero modulo the year belongs to the last month, not the first.
	day.monthWarning = db.QueryRowContext(ctx, `WITH calendar AS (
		SELECT id_month, di_number_of_days, sum(di_number_of_days) OVER (ORDER BY id_month) AS last_day,
		       sum(di_number_of_days) OVER () AS year_days
		FROM tfix_month WHERE id_month > 0
	)
	SELECT id_month, (?1 + s.dl_scenario_starting_day - 2) % year_days + 1 - last_day + di_number_of_days FROM calendar, tfix_database_parameters p
	JOIN tkey_Mystic_Realms_scenario s ON s.id_scenario=p.fi_scenario
	WHERE (?1 + s.dl_scenario_starting_day - 2) % year_days < last_day
	ORDER BY id_month LIMIT 1`, day.date).Scan(&day.month, &day.dayOfMonth)
	return day, nil
}

// Reserve the file ourselves so SQLite cannot create a world-readable copy.
func copyDatabase(ctx context.Context, db *sql.DB, backup string) error {
	path, err := filepath.Abs(backup)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = f.Close(); err == nil {
		_, err = db.ExecContext(ctx, `VACUUM INTO ?`, path)
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
