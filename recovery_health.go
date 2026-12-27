// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"fmt"
	"math"
)

func (w *recoveryWorker) soldierAttributes(ctx context.Context, m *recoveryMember) {
	// Soldier_Unit_Attribute_Level multiplies active ailment factors and
	// mutation factors, not duration or number of applications.
	rows, err := w.db.QueryContext(ctx, `SELECT dn_constitution_factor,dn_morality_factor FROM tfix_ailment
 JOIN trel_soldier_unit_x_ailment ON id_ailment=fi_ailment WHERE fi_soldier_unit=? AND NOT db_momentarily_ineffective
 UNION ALL SELECT dn_constitution_factor,dn_morality_factor FROM tkey_mutation WHERE id_mutation=? AND id_mutation<>0`, m.id, m.mutation)
	if err == nil {
		con, mor := 1., 1.
		for rows.Next() {
			var c, v float64
			if err = rows.Scan(&c, &v); err != nil {
				break
			}
			con *= c
			mor *= v
		}
		rows.Close()
		if err == nil {
			err = rows.Err()
		}
		m.constitution = float64(float32(con * m.constitution))
		m.morality = float64(float32(mor * m.morality))
	}
	if err != nil {
		w.record(ctx, true, "mstd_soldier: Soldier_Unit_Attribute_Level", err.Error())
		m.constitution, m.morality = 0, 0
	}
	// Both sentinel joins are required even if the unit has an explicit people.
	err = w.db.QueryRowContext(ctx, `SELECT CASE WHEN fi_origin_rural_pop_group>0 AND r.fi_people>0 THEN r.fi_people
 WHEN fi_origin_urban_pop_group>0 AND p.fi_people>0 THEN p.fi_people ELSE coalesce(fi_origin_people,0) END
 FROM tkey_soldier_unit JOIN tkey_rural_pop_group r ON r.fi_estate=fi_origin_rural_pop_group
 JOIN tkey_urban_pop_group p ON p.id_urban_pop_group=fi_origin_urban_pop_group WHERE id_soldier_unit=?`, m.id).Scan(&m.people)
	if err != nil {
		w.record(ctx, true, "mstd_soldier: Soldier_Unit_Belongs_To_People", fmt.Sprintf("No data for soldier unit #%d: %v", m.id, err))
	}
}

func (s *simulation) hasSpecialAbility(ctx context.Context, m *recoveryMember, ability int, flux float64) bool {
	// Has_Special_Ability tests magicalness independently for each source.
	var active bool
	err := s.db.QueryRowContext(ctx, `SELECT
 (NOT ?2 AND (?3 OR NOT db_magical_if_by_character) AND EXISTS (
 SELECT 1 FROM trel_character_x_special_ability WHERE fi_character=?4 AND fi_special_ability=?1 AND NOT db_momentarily_ineffective))
 OR (?5>0 AND (?3 OR NOT db_magical_if_by_race) AND EXISTS (
 SELECT 1 FROM trel_race_x_special_ability WHERE fi_race=?5 AND fi_special_ability=?1))
 OR ((?3 OR NOT db_magical_if_by_mutation) AND EXISTS (
 SELECT 1 FROM trel_mutation_x_special_ability a WHERE fi_special_ability=?1 AND
 ((?2 AND ?6>0 AND a.fi_mutation=?6) OR (NOT ?2 AND a.fi_mutation IN
 (SELECT fi_mutation FROM trel_character_x_mutation WHERE fi_character=?4)))))
 FROM tfix_special_ability WHERE id_special_ability=?1`, ability, m.soldier, flux > 0, m.id, m.race, m.mutation).Scan(&active)
	if err != nil {
		s.record(ctx, true, "mstd_game_object: Has_Special_Ability", fmt.Sprintf("Special ability #%d: %v", ability, err))
	}
	return active
}

func (w *recoveryWorker) resources(ctx context.Context, m *recoveryMember, money bool) float64 {
	query := `SELECT sum(dl_amount*dn_item_condition) FROM trel_character_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_character=? AND db_edible`
	owner := m.id
	if money {
		query = `SELECT sum((dl_amount+dn_fraction)*dn_money_value) FROM trel_character_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_character=? AND db_money`
	}
	if m.soldier {
		// Unlike characters, units use only the first eligible group stack (#34).
		owner = m.group
		query = `SELECT (dl_amount+dn_fraction)*dn_item_condition FROM trel_group_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_group=? AND db_edible ORDER BY fi_item LIMIT 1`
		if money {
			query = `SELECT (dl_amount+dn_fraction)*dn_money_value FROM trel_group_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_group=? AND db_money ORDER BY fi_item LIMIT 1`
		}
	}
	var amount sql.NullFloat64
	if err := w.db.QueryRowContext(ctx, query, owner).Scan(&amount); err != nil && err != sql.ErrNoRows {
		w.record(ctx, true, "msim_day_begin: Regain_Health", err.Error())
	}
	return amount.Float64
}

// Regain_Health uses Resume Next: errors here do not cancel the range.
func (w *recoveryWorker) regainHealth(ctx context.Context, m *recoveryMember, a recoveryArea, inTown bool) {
	rate := 1.
	if !w.hasSpecialAbility(ctx, m, 9, a.flux) {
		rate = attributeEffect(m.constitution) / 40 * max(m.time, .25) * max(m.fresh, .1)
		if !m.hospital {
			rate *= .5
		}
		if m.prisoner {
			rate *= .5
		}
		if !m.poor {
			resources := w.resources(ctx, m, false)
			if resources <= float64(m.rations) && inTown {
				resources += w.resources(ctx, m, true)
			}
			m.poor = resources <= float64(m.rations)
		}
		if m.poor {
			rate *= .5
		}
		if w.hasSpecialAbility(ctx, m, 8, a.flux) {
			rate *= 5
		}
	}
	if m.magical {
		rate *= a.flux
	}
	var low, high int
	err := w.db.QueryRowContext(ctx, `SELECT fi_minimum_temperature,fi_maximum_temperature FROM tkey_people WHERE id_people=?`, m.people).Scan(&low, &high)
	if err != nil {
		w.record(ctx, true, "msim_day_begin: Regain_Health", fmt.Sprintf("People #%d: %v", m.people, err))
	} else if !(a.temperature >= low || a.temperature <= high) { // OR, not AND (#33)
		if a.temperature >= m.minimum || a.temperature <= m.maximum {
			rate *= .5
		} else {
			rate *= .25
		}
	}
	var hostility float64
	err = w.db.QueryRowContext(ctx, `SELECT dn_hostility FROM trel_race_x_terrain_type WHERE fi_race=? AND fi_terrain_type=?`, m.race, a.terrain).Scan(&hostility)
	if err != nil && err != sql.ErrNoRows {
		w.record(ctx, true, "msim_day_begin: Regain_Health", err.Error())
	}
	m.health = max(-1, min(1, m.health+rate*math.Exp2(hostility)))
}
