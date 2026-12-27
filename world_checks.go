// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"fmt"
	"math"
)

// msim_day_end:284. Prepare all three kinds, even though the soldier
// dispatch is commented out. DAO Move 1000 includes both endpoints.
func (s *simulation) worldChecks(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM tdta_organizational_threads WHERE fi_game=?`, s.game)
	for _, source := range []string{
		`SELECT 6 AS kind,id_character AS id FROM tkey_character WHERE id_character>0 AND cf_ordering_game=?1`,
		`SELECT 25 AS kind,id_soldier_unit AS id FROM tkey_soldier_unit JOIN tkey_group ON id_group=fi_group WHERE id_soldier_unit>0 AND cf_ordering_game=?1`,
		`SELECT 13 AS kind,id_habitation AS id FROM tkey_habitation JOIN tkey_map ON id_map=fi_map WHERE id_habitation>0 AND fi_game=?1`,
	} {
		if err != nil {
			break
		}
		_, err = s.db.ExecContext(ctx, `INSERT INTO tdta_organizational_threads(fi_game,fi_Mystic_Realms_simulation_status,fi_gobject_type,dl_lower_bound,dl_upper_bound)
 SELECT ?1,4,kind,min(id),max(id) FROM (SELECT *, (row_number() OVER (ORDER BY id)-1)/1001 AS batch FROM (`+source+`)) GROUP BY kind,batch`, s.game)
	}
	if err != nil {
		s.record(ctx, true, "msim_day_begin: Prepare_Parallel_Execution_Threads", err.Error())
	}
	const status = `UPDATE tkey_Mystic_Realms_game SET fi_simulation_status=? WHERE id_game=?`
	if _, err := s.db.ExecContext(ctx, status, 4, s.game); err != nil {
		return err
	}
	if err := s.executeWorldChecks(ctx); err != nil {
		s.record(ctx, true, "msim_day_end: Execute_Parallel_Day_End_Threads", err.Error())
	}
	if _, err := s.db.ExecContext(context.WithoutCancel(ctx), status, 1, s.game); err != nil {
		return err
	}
	return ctx.Err()
}

func (s *simulation) clearWorldChecks(ctx context.Context) {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM ttmp_soldier_unit_day_end; DELETE FROM ttmp_character_day_end`); err != nil {
		s.record(ctx, true, "msim_day_end: Clear_Local_Tables", err.Error())
	}
}

func (s *simulation) executeWorldChecks(ctx context.Context) error {
	s.clearWorldChecks(ctx)
	const scope = ` WHERE fi_game=? AND fi_Mystic_Realms_simulation_status=4`
	const key = scope + ` AND fi_gobject_type=? AND dl_lower_bound=?`
	// One local worker, with deterministic ties (#22).
	threads, err := s.tradeRows(ctx, func(r *sql.Rows, t *[3]int) error { return r.Scan(&t[0], &t[1], &t[2]) }, `SELECT fi_gobject_type,dl_lower_bound,dl_upper_bound FROM tdta_organizational_threads`+scope+` AND NOT db_being_executed ORDER BY dl_lower_bound,fi_gobject_type`, s.game)
	if err != nil {
		return err
	}
	for _, t := range threads {
		kind, lo, hi := t[0], t[1], t[2]
		if _, err := s.db.ExecContext(ctx, `UPDATE tdta_organizational_threads SET db_being_executed=1`+key, s.game, kind, lo); err != nil {
			return err
		}
		const proc = "msim_day_end: Execute_Single_Parallel_Thread"
		switch {
		case hi < lo:
			s.record(ctx, true, proc, "Wrong algorithm creating threads of day end: upper bound is lower then lower bound")
		case kind == 6:
			s.record(ctx, false, proc, fmt.Sprintf("Doing character checks for range %d to %d", lo, hi))
			if err := s.worldCharacters(ctx, lo, hi); err != nil {
				s.record(ctx, true, "msim_day_begin: Do_Character_Checks", err.Error())
			}
		case kind == 13:
			s.record(ctx, false, proc, fmt.Sprintf("Doing habitation checks for range %d to %d", lo, hi))
			if err := s.worldHabitations(ctx, lo, hi); err != nil {
				s.record(ctx, true, "msim_day_end: Do_Habitation_Checks", err.Error())
			}
		case kind != 25:
			s.record(ctx, true, proc, fmt.Sprintf("Checks for gob type %d not implemented yet", kind))
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE tdta_organizational_threads SET db_finished=1`+key, s.game, kind, lo); err != nil {
			return err
		}
	}
	// A failed flush leaves scratch in place and does not undo earlier writes.
	for _, stmt := range []string{
		`UPDATE tkey_character AS c SET dd_current_freshness=t.dd_current_freshness,dd_current_health=t.dd_current_health,
 dn_class_level=t.dn_class_level,cf_name_presented=t.cf_name_presented,cf_name_presented_german=t.cf_name_presented_german,
 dd_age=t.dd_age,cf_wealth=t.cf_wealth FROM ttmp_character_day_end t WHERE c.id_character=t.id_character AND t.id_character>0`,
		`UPDATE tkey_soldier_unit AS u SET dn_freshness=t.dn_freshness,dn_unwounded=t.dn_unwounded FROM ttmp_soldier_unit_day_end t WHERE u.id_soldier_unit=t.id_soldier_unit AND t.id_soldier_unit>0`,
	} {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			s.record(ctx, true, "msim_day_begin: Flush_Local_Tables_To_Main_Tables", err.Error())
			return nil
		}
	}
	s.clearWorldChecks(ctx)
	return nil
}

func (s *simulation) worldHabitations(ctx context.Context, lo, hi int) error {
	ids, err := s.tradeRows(ctx, tradeID, `SELECT id_habitation FROM tkey_habitation JOIN tkey_map ON fi_map=id_map WHERE fi_game=? AND id_habitation BETWEEN ? AND ? ORDER BY id_habitation`, s.game, lo, hi)
	if err != nil {
		return err
	}
	for _, id := range ids {
		var count int64
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(sum(dl_number_of_individuals),0) FROM tkey_urban_pop_group JOIN trel_urban_pop_subgroup ON fi_urban_pop_group=id_urban_pop_group WHERE fi_habitation=?`, id).Scan(&count)
		if count > math.MaxInt32 || count < math.MinInt32 {
			err = fmt.Errorf("inhabitant count overflow for habitation #%d", id)
		}
		if err != nil {
			s.record(ctx, true, "msim_day_end: Habitation_Checks_Corrective_And_Program_Error_Checks", err.Error())
			continue
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE tkey_habitation SET cf_inhabitants=? WHERE id_habitation=? AND cf_inhabitants<>?`, count, id, count); err != nil {
			return err
		}
	}
	return nil
}
