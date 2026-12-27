// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
)

type simulation struct {
	db                                           *sql.DB
	game, scenario                               int
	debug, stopOnErrors, skipGMTasks, regenerate bool
	magicFactor, fluctuation                     float32
	fluctuationSeed                              int
	chaos                                        float64
	simulationDay
}

// start implements Master_Process through preparation of the first cycle
// (msim_main:62). On success the caller must release the game, even on panic.
func (s *simulation) start(ctx context.Context, days int, backup string) (err error) {
	if days < 1 {
		return errors.New("at least one simulation day is required")
	}
	// Claim only an idle game. A failed claim must never clear another run.
	result, err := s.db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_game SET fi_simulation_status=1
		WHERE id_game=? AND fi_simulation_status=0`, s.game)
	if err != nil {
		return fmt.Errorf("claim game %d: %w", s.game, err)
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return fmt.Errorf("game %d is missing or already running", s.game)
	}
	ready := false
	defer func() {
		if !ready {
			err = errors.Join(err, s.release(ctx))
		}
	}()
	// Magic_Factor_By_Scenario reloads these values, including the lunar base.
	if err := s.db.QueryRowContext(ctx, `SELECT fi_scenario,dn_magic_factor,di_magic_fluctuation_seed,dn_magic_fluctuation_variable,
		max(dl_current_module_date,1)+db_current_module_date_updated
		FROM tfix_database_parameters JOIN tkey_Mystic_Realms_scenario ON id_scenario=fi_scenario
		CROSS JOIN tkey_Mystic_Realms_game WHERE id_game=?`, s.game).
		Scan(&s.scenario, &s.magicFactor, &s.fluctuationSeed, &s.fluctuation, &s.date); err != nil {
		return fmt.Errorf("load scenario: %w", err)
	}
	if err := s.prepareCycle(ctx, 1, backup); err != nil {
		return err
	}
	ready = true
	return nil
}

func (s *simulation) prepareCycle(ctx context.Context, cycle int, backup string) error {
	// GM_Task_Warning counts all games. The offline default is the dialog's No.
	var tasks int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM tdta_gamemaster_task WHERE db_task_completed=0`).Scan(&tasks); err != nil {
		return err
	}
	if tasks > 0 {
		if !s.skipGMTasks {
			s.date--
			s.record(ctx, true, "msim_main: Master_Process", fmt.Sprintf("Simulation cycle %d was unsuccessful", cycle))
			return fmt.Errorf("%d unfinished gamemaster tasks", tasks)
		}
		s.record(ctx, false, "msim_main: GM_Task_Warning", fmt.Sprintf("Skipping %d unfinished gamemaster tasks", tasks))
	}
	s.record(ctx, false, "msim_main: Simulation_Cycle_Main", fmt.Sprintf("Starting simulation cycle %d", cycle))
	day, err := prepareSimulationDay(ctx, s.db, s.game, backup, s.regenerate || cycle > 1)
	if err != nil {
		s.record(ctx, true, "msim_main: Simulation_Cycle_Preparation", err.Error())
		s.record(ctx, true, "msim_main: Simulation_Cycle_Main", fmt.Sprintf("Preparation of simulation cycle %d failed", cycle))
		s.date--
		s.record(ctx, true, "msim_main: Master_Process", fmt.Sprintf("Simulation cycle %d was unsuccessful", cycle))
		return err
	}
	s.simulationDay = day
	if day.monthWarning != nil {
		s.record(ctx, true, "mstd_date: Get_Month", day.monthWarning.Error())
	}
	return nil
}

func (s *simulation) release(ctx context.Context) error {
	_, err := s.db.ExecContext(context.WithoutCancel(ctx), `UPDATE tkey_Mystic_Realms_game SET fi_simulation_status=0 WHERE id_game=?`, s.game)
	return err
}

// Simulation_Warning and Simulation_Remark (mstd_error:80,208) share the
// global log cap. Stop-on-errors disables the warning handler, not remarks.
func (s *simulation) record(ctx context.Context, warning bool, procedure, text string) {
	if s.date <= 0 || warning && s.game <= 0 {
		return
	}
	if s.debug {
		log.Printf("game %d day %d %s: %s", s.game, s.date, procedure, text)
	}
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM tdta_simulation_log`).Scan(&count)
	if count > 100001 {
		return
	}
	if count >= 100000 {
		procedure = "mstd_error: Simulation_Remark"
		if warning {
			procedure = "mstd_error: Simulation_Warning"
		}
		text = "Simulation Log overflow. Maximum number of entries reached."
	}
	if err == nil {
		_, err = s.db.ExecContext(ctx, `INSERT INTO tdta_simulation_log(fi_game,dl_module_day,db_error,ds_procedure,ds_entry_text)
			VALUES(?,?,?,?,substr(?,1,255))`, s.game, s.date, warning || count >= 100000, procedure, strings.TrimSpace(text))
	}
	if err != nil && warning && s.stopOnErrors {
		panic(err)
	}
}
