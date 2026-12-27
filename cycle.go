// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
)

// RunOffline simulates consecutive days on a private copy of source in a
// new directory. An empty inbox path means no orders. Inputs are never
// consumed in place. Retry a failed cycle with its before.db and moves/
// in a new output directory, not with the partially advanced world.db.
func RunOffline(ctx context.Context, source, inbox, out string, game, days int) (err error) {
	if days < 1 || game < 1 || source == "" || out == "" {
		return errors.New("provide a source database, new output directory, positive game ID and at least one day")
	}
	abs, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(abs), RawQuery: "mode=ro"}
	input, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer input.Close()
	if err := os.Mkdir(out, 0700); err != nil {
		return err
	}
	world := filepath.Join(out, "world.db")
	if err := copyDatabase(ctx, input, world); err != nil {
		return fmt.Errorf("copy source: %w", err)
	}
	moves := filepath.Join(out, "inbox")
	if inbox == "" {
		err = os.Mkdir(moves, 0700)
	} else {
		_, err = copyMoves(inbox, moves)
	}
	if err != nil {
		return fmt.Errorf("copy moves: %w", err)
	}
	db, err := OpenDatabase(ctx, world)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	s := simulation{db: db, game: game}
	for cycle := 1; cycle <= days; cycle++ {
		dir := filepath.Join(out, fmt.Sprintf("cycle-%d", cycle))
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
		before := filepath.Join(dir, "before.db")
		if cycle == 1 {
			if err := s.start(ctx, days, before); err != nil {
				return err
			}
			defer func() { err = errors.Join(err, s.release(ctx)) }()
		} else {
			s.date++
			if err := s.prepareCycle(ctx, cycle, before); err != nil {
				return fmt.Errorf("prepare cycle %d: %w", cycle, err)
			}
		}
		if err := s.readyCheckpoint(ctx, before); err != nil {
			return fmt.Errorf("prepare replay for cycle %d: %w", cycle, err)
		}
		if err := s.runStages(ctx, moves, dir, throughPayments); err != nil {
			return fmt.Errorf("cycle %d day %d: %w", cycle, s.date, err)
		}
		if err := s.finishWorld(ctx); err != nil {
			s.record(ctx, true, "msim_day_end: End_of_Simulation_Day_Checks", err.Error())
		}
		if err := s.completeDay(ctx, dir); err != nil {
			s.date--
			s.record(ctx, true, "msim_main: Master_Process", fmt.Sprintf("Simulation cycle %d was unsuccessful", cycle))
			return fmt.Errorf("cycle %d: %w", cycle, err)
		}
	}
	s.record(ctx, false, "msim_main: Master_Process", fmt.Sprintf("Simulation cycle %d finished successfully", days))
	return nil
}

// Only the working database owns the claim. The February backup precedes
// reseeding, so save the actual seed in the offline replay copy as well.
func (s *simulation) readyCheckpoint(ctx context.Context, path string) error {
	var seed int64
	if err := s.db.QueryRowContext(ctx, `SELECT dl_random_seed_used FROM tkey_Mystic_Realms_game WHERE id_game=?`, s.game).Scan(&seed); err != nil {
		return err
	}
	db, err := OpenDatabase(ctx, path)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_game SET fi_simulation_status=0,dl_random_seed_used=? WHERE id_game=?`, seed, s.game)
	return errors.Join(err, db.Close())
}

// Simulation_Cycle_Main and Log_Move (msim_main:291,740). Only report
// generation and marking completion are fatal at this point.
func (s *simulation) completeDay(ctx context.Context, dir string) error {
	n, err := s.generateReports(ctx, filepath.Join(dir, "reports"))
	if err != nil {
		s.record(ctx, true, "msim_main: Simulation_Cycle_Main", "Generation of player reports failed: "+err.Error())
		return fmt.Errorf("generate reports for day %d: %w", s.date, err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO tdta_Mystic_Realms_game_move_log(fi_game,dl_game_date,dl_moves_sent_out,dt_date)
	 VALUES(?,?,?,CURRENT_TIMESTAMP) ON CONFLICT(fi_game,dl_game_date) DO UPDATE SET dl_moves_sent_out=excluded.dl_moves_sent_out,dt_date=excluded.dt_date`, s.game, s.date, n); err != nil {
		s.record(ctx, true, "msim_main: Log_Move", err.Error())
	}
	var day int
	if err := s.db.QueryRowContext(ctx, `UPDATE tkey_Mystic_Realms_game SET db_current_module_date_updated=1
	 WHERE id_game=? AND dl_current_module_date=? AND db_current_module_date_updated=0 RETURNING dl_current_module_date`, s.game, s.date).Scan(&day); err != nil {
		return fmt.Errorf("mark day %d complete: %w", s.date, err)
	}
	after := filepath.Join(dir, "after.db")
	err = copyDatabase(ctx, s.db, after)
	if err == nil {
		err = s.readyCheckpoint(ctx, after)
	}
	if err != nil {
		s.record(ctx, true, "msim_main: Master_Process", "Post-day backup failed: "+err.Error())
	}
	return ctx.Err()
}
