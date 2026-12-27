// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"fmt"
	"math"
)

type recoveryWorker struct {
	*simulation
	areas               map[recoveryLocation]recoveryArea
	season              int
	auraFactor, auraAdd float64
}

const clearRecovery = `DELETE FROM ttmp_character_day_begin; DELETE FROM ttmp_soldier_unit_day_begin;`

// recoverDay runs the master locally. Preparation uses ordering game, but the
// two range snapshots deliberately select by physical game (msim_day_begin).
func (s *simulation) recoverDay(ctx context.Context) error {
	w := recoveryWorker{simulation: s, areas: make(map[recoveryLocation]recoveryArea)}
	if err := w.prepare(ctx); err != nil {
		s.record(ctx, true, "msim_day_begin: Prepare_Parallel_Execution_Threads", err.Error())
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_game SET fi_simulation_status=3 WHERE id_game=?`, s.game); err != nil {
		return err
	}
	if err := w.execute(ctx); err != nil {
		s.record(ctx, true, "msim_day_begin: Execute_Parallel_Day_Begin_Threads", err.Error())
	}
	_, err := s.db.ExecContext(context.WithoutCancel(ctx), `UPDATE tkey_Mystic_Realms_game SET fi_simulation_status=1 WHERE id_game=?`, s.game)
	if err != nil {
		return err
	}
	return ctx.Err()
}

func (w *recoveryWorker) prepare(ctx context.Context) error {
	if _, err := w.db.ExecContext(ctx, `DELETE FROM tdta_organizational_threads WHERE fi_game=?`, w.game); err != nil {
		return err
	}
	// DAO Move 1000 from the first row, include both endpoints, then MoveNext.
	for _, source := range []string{
		`SELECT 6 AS kind,id_character AS id FROM tkey_character WHERE id_character>0 AND cf_ordering_game=?1`,
		`SELECT 25 AS kind,id_soldier_unit AS id FROM tkey_soldier_unit JOIN tkey_group ON id_group=fi_group WHERE id_soldier_unit>0 AND cf_ordering_game=?1`,
	} {
		_, err := w.db.ExecContext(ctx, `INSERT INTO tdta_organizational_threads(fi_game,fi_Mystic_Realms_simulation_status,fi_gobject_type,dl_lower_bound,dl_upper_bound)
 SELECT ?1,3,kind,min(id),max(id) FROM (SELECT *, (row_number() OVER (ORDER BY id)-1)/1001 AS batch FROM (`+source+`)) GROUP BY kind,batch`, w.game)
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *recoveryWorker) execute(ctx context.Context) error {
	if _, err := w.db.ExecContext(ctx, clearRecovery); err != nil {
		return err
	}
	w.calendar(ctx)
	const scope = ` WHERE fi_game=? AND fi_Mystic_Realms_simulation_status=3`
	const key = scope + ` AND fi_gobject_type=? AND dl_lower_bound=?`
	for {
		var kind, lo, hi int
		// A single worker, with deterministic tie-breaking per #22.
		err := w.db.QueryRowContext(ctx, `SELECT fi_gobject_type,dl_lower_bound,dl_upper_bound FROM tdta_organizational_threads`+scope+` AND db_being_executed=0 ORDER BY dl_lower_bound,fi_gobject_type LIMIT 1`, w.game).Scan(&kind, &lo, &hi)
		if err == sql.ErrNoRows {
			break
		}
		if err != nil {
			return err
		}
		if _, err = w.db.ExecContext(ctx, `UPDATE tdta_organizational_threads SET db_being_executed=1`+key, w.game, kind, lo); err != nil {
			return err
		}
		const proc = "msim_day_begin: Execute_Single_Parallel_Thread"
		switch {
		case hi < lo:
			w.record(ctx, true, proc, "Upper bound is lower than lower bound")
		case kind == 6 || kind == 25:
			name, checks := "character", "Do_Character_Checks"
			if kind == 25 {
				name, checks = "soldier", "Do_Soldier_Checks"
			}
			w.record(ctx, false, proc, fmt.Sprintf("Do %s check for range %d to %d", name, lo, hi))
			if err := w.checkRange(ctx, kind, max(1, lo), hi); err != nil {
				w.record(ctx, true, "msim_day_begin: "+checks, err.Error())
			}
		default:
			w.record(ctx, true, proc, fmt.Sprintf("Checks for gob type %d not implemented yet", kind))
		}
		if _, err = w.db.ExecContext(ctx, `UPDATE tdta_organizational_threads SET db_finished=1`+key, w.game, kind, lo); err != nil {
			return err
		}
	}
	// Separate statements: a failed soldier flush must not roll back characters.
	for _, stmt := range []string{
		`UPDATE tkey_character AS c SET dd_current_freshness=t.dd_current_freshness,dd_current_soul_health=t.dd_current_soul_health,
 dd_current_health=t.dd_current_health,dn_time_left=t.dn_time_left,fi_current_equipment=t.fi_current_equipment
 FROM ttmp_character_day_begin AS t WHERE c.id_character=t.id_character AND t.id_character>0`,
		`UPDATE tkey_soldier_unit AS u SET dn_time_left=t.dn_time_left,dn_freshness=t.dn_freshness,dn_unwounded=t.dn_unwounded
 FROM ttmp_soldier_unit_day_begin AS t WHERE u.id_soldier_unit=t.id_soldier_unit AND t.id_soldier_unit>0`, clearRecovery,
	} {
		if _, err := w.db.ExecContext(ctx, stmt); err != nil {
			w.record(ctx, true, "msim_day_begin: Flush_Local_Tables_To_Main_Tables", err.Error())
			break
		}
	}
	return nil
}

type recoveryMember struct {
	id, group, race, mutation, people, minimum, maximum, rations         int
	soldier, prisoner, hospital, poor, magical, separated, materializing bool
	constitution, morality, ambition, time, fresh, health, soul          float64
	equipment, travel                                                    int
}

func (w *recoveryWorker) checkRange(ctx context.Context, kind, lo, hi int) error {
	const characters = ` FROM tkey_character c JOIN tkey_race r ON c.fi_race=r.id_race
 WHERE id_character BETWEEN ? AND ? AND cf_physical_game=? AND dd_current_health>0 ORDER BY id_character`
	query := `SELECT u.id_soldier_unit,u.fi_group,u.dl_amount,u.dn_unwounded,u.dn_freshness,coalesce(u.dn_time_left,0),u.db_prisoners,
 u.db_illusion OR r.db_magical,t.fi_race,t.fi_mutation,r.fi_minimum_temperature,r.fi_maximum_temperature,r.dn_constitution,r.dn_morality
 FROM tkey_soldier_unit u JOIN tkey_group g ON g.id_group=u.fi_group LEFT JOIN tkey_soldier_type t ON t.id_soldier_type=u.fi_soldier_type
 LEFT JOIN tkey_race r ON r.id_race=t.fi_race WHERE id_soldier_unit BETWEEN ? AND ? AND g.cf_physical_game=?
 AND u.dl_amount>0 AND u.dn_unwounded>0 ORDER BY id_soldier_unit`
	if kind == 6 {
		// Close each snapshot before writing. Self-healing precedes the second query.
		rows, err := w.db.QueryContext(ctx, `SELECT id_character,c.dn_constitution`+characters, lo, hi, w.game)
		if err != nil {
			return err
		}
		var living []recoveryMember
		for rows.Next() {
			var m recoveryMember
			if err := rows.Scan(&m.id, &m.constitution); err != nil {
				rows.Close()
				return err
			}
			living = append(living, m)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, m := range living {
			if err := w.selfHealAilments(ctx, m.id, m.constitution); err != nil {
				w.record(ctx, true, "mstd_character: Self_Heal_Ailments", err.Error())
			}
		}
		query = `SELECT id_character,c.fi_race,c.fi_people,c.dn_constitution,c.dn_morality,db_separated_soul,db_soul_materializing,
 db_hospitalized,db_enslaved OR db_imprisoned,db_currently_moving OR fi_social_class<=1,r.db_magical,r.fi_minimum_temperature,r.fi_maximum_temperature,
 dd_current_health,dd_current_freshness,dd_current_soul_health,dn_time_left,fi_current_equipment,fi_travel_equipment` + characters
	}
	rows, err := w.db.QueryContext(ctx, query, lo, hi, w.game)
	if err != nil {
		return err
	}
	defer rows.Close()
	var members []recoveryMember
	for rows.Next() {
		m := recoveryMember{soldier: kind == 25, ambition: 3, rations: 1}
		if m.soldier {
			err = rows.Scan(&m.id, &m.group, &m.rations, &m.health, &m.fresh, &m.time, &m.prisoner, &m.magical, &m.race, &m.mutation, &m.minimum, &m.maximum, &m.constitution, &m.morality)
		} else {
			err = rows.Scan(&m.id, &m.race, &m.people, &m.constitution, &m.morality, &m.separated, &m.materializing, &m.hospital, &m.prisoner, &m.poor, &m.magical, &m.minimum, &m.maximum, &m.health, &m.fresh, &m.soul, &m.time, &m.equipment, &m.travel)
		}
		if err != nil {
			rows.Close()
			break
		}
		members = append(members, m)
	}
	for _, m := range members {
		if err := w.stage(ctx, m); err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	return rows.Err()
}

func (w *recoveryWorker) stage(ctx context.Context, m recoveryMember) error {
	loc := w.location(ctx, m)
	area, hit := w.areas[loc]
	if !hit {
		area = w.loadArea(ctx, loc)
	}
	if m.soldier && area.game != w.game {
		return nil
	}
	w.areas[loc] = area
	if m.soldier {
		w.soldierAttributes(ctx, &m)
	} else {
		m.ambition = w.traitValue(ctx, m.id, 13)
	}
	// Is_Holding_Against_Floating requires negative health; only living
	// characters reach this point. Coords_Of uses the same map for both checks.
	spirit := !m.soldier && (m.separated && !m.materializing || !m.separated && !area.material)
	old := m
	if spirit {
		m.fresh++
	} else {
		rest := m.time / 2
		if rest < 0 {
			rest /= .25
		}
		m.fresh += rest + .5*attributeEffect(m.constitution)
	}
	if m.fresh < 0 {
		m.health = max(-1, min(1, m.health+.1*m.fresh))
	}
	m.fresh = max(0, min(1, m.fresh))
	// Get_Area_Data_Cache_Index never sets its return value (#33), and
	// replaces the caller's ByRef location with the area on misses (#37).
	if m.health > 0 {
		w.regainHealth(ctx, &m, recoveryArea{}, hit && area.habitation)
	}
	gain := attributeEffect(m.ambition)
	m.time = min(m.time+gain, gain)
	changed := m.fresh != old.fresh || m.health != old.health || m.time != old.time
	if m.soldier {
		if !changed {
			return nil
		}
		_, err := w.db.ExecContext(ctx, `INSERT INTO ttmp_soldier_unit_day_begin(id_soldier_unit,dn_freshness,dn_unwounded,dn_time_left) VALUES(?,?,?,?)`, m.id, m.fresh, m.health, m.time)
		return err
	}
	if m.soul < 1 {
		if m.soul < 0 {
			m.soul /= w.auraFactor
		} else {
			m.soul *= w.auraFactor
		}
		m.soul = min(1, m.soul+w.auraAdd)
	} else if !changed && m.equipment == m.travel {
		return nil
	}
	_, err := w.db.ExecContext(ctx, `INSERT INTO ttmp_character_day_begin(id_character,dd_current_freshness,dd_current_soul_health,dd_current_health,dn_time_left,fi_current_equipment) VALUES(?,?,?,?,?,?)`, m.id, m.fresh, m.soul, m.health, m.time, m.travel)
	return err
}

func (w *recoveryWorker) calendar(ctx context.Context) {
	var start, year int
	var lunar float32
	err := w.db.QueryRowContext(ctx, `SELECT dl_scenario_starting_day,dn_days_per_lunar_cycle,(SELECT sum(di_number_of_days) FROM tfix_month WHERE id_month>0) FROM tkey_Mystic_Realms_scenario WHERE id_scenario=?`, w.scenario).Scan(&start, &lunar, &year)
	if err != nil {
		w.record(ctx, true, "mstd_date: Get_Season", err.Error())
	}
	if year > 0 {
		day := (w.date + start - 1) % year
		if day == 0 {
			day = year
		}
		w.season = (day-1)*12/year + 1
	}
	// msim_magic_generator_energy:1076–1143. Bound a non-converging
	// scenario rather than spinning forever on a short or invalid cycle.
	if lunar > 0 {
		w.auraAdd = 1 / float64(lunar) / 3
	}
	prev, factor := 1., 1.5
	for range 64 {
		aura := 0.
		for range int(math.RoundToEven(float64(lunar))) {
			aura = aura*factor + w.auraAdd
		}
		step := math.Abs(factor-prev) / 2
		if aura >= 1 {
			step = -step
		}
		prev, factor = factor, factor+step
		if math.Abs(aura-1) < .00001 {
			w.auraFactor = factor
			return
		}
	}
	w.auraFactor = 1
	w.record(ctx, true, "msim_magic_generator_energy: Aura_Regeneration", "Lunar regeneration rate did not converge")
}
