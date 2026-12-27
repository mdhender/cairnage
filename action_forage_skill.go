// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"math"
)

// Soldier_Unit_Eff_Skill_Level (mstd_soldier:22,136,378,462). Skill uses
// the type category and ignores the computed attribute factor (#132).
func (s *simulation) soldierSkill(ctx context.Context, m restMember, world, skill int) (float64, error) {
	var level, health, intelligence, mutation float64
	var physical bool
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(u.dn_experience_level*k.dn_level_factor,0),u.dn_unwounded,
 r.dn_intelligence,coalesce(x.dn_intelligence_factor,1),
 NOT (t.db_separated_soul AND NOT u.db_soul_materializing) AND EXISTS(
 SELECT 1 FROM tkey_map JOIN tkey_plane ON id_plane=fi_plane WHERE id_map=? AND db_material)
 FROM tkey_soldier_unit u JOIN tkey_soldier_type t ON t.id_soldier_type=u.fi_soldier_type
 JOIN tkey_race r ON id_race=t.fi_race LEFT JOIN tkey_mutation x ON x.id_mutation=t.fi_mutation AND x.id_mutation<>0
 LEFT JOIN trel_soldier_type_x_skill k ON k.fi_soldier_type=t.fi_soldier_type_category AND k.fi_skill=?
 WHERE u.id_soldier_unit=?`, world, skill, m.id).Scan(&level, &health, &intelligence, &mutation, &physical)
	if err != nil || level == 0 {
		return 0, err
	}
	ability := math.Sqrt(m.fresh) * health
	if physical {
		factors, err := s.tradeRows(ctx, func(rows *sql.Rows, f *float64) error { return rows.Scan(f) }, `SELECT dn_intelligence_factor
 FROM trel_soldier_unit_x_ailment JOIN tfix_ailment ON id_ailment=fi_ailment
 WHERE fi_soldier_unit=? AND NOT db_momentarily_ineffective`, m.id)
		if err != nil {
			return 0, err
		}
		factor := 1.
		for _, v := range factors {
			factor *= v
		}
		ability *= mentalHandicap(float64(float32(intelligence*(factor*mutation))), intelligence)
	}
	return float64(float32(float64(float32(level)) * ability)), nil
}

// Current_Encumbrance_Factor with Carry_Capacity_Left over all possessions
// (mstd_character:2340, 3187). Check_Mount_Suitable assumes a character on
// land outside water, flight and combat, which is where Forage runs.
func (s *simulation) forageEncumbrance(ctx context.Context, id, equipment int) (float64, error) {
	var strength, intelligence float64
	if err := s.db.QueryRowContext(ctx, `SELECT dn_strength,dn_intelligence FROM tkey_character WHERE id_character=?`, id).Scan(&strength, &intelligence); err != nil {
		return 0, err
	}
	capacity := 7 * strength // cn_CARRY_CAPACITY_PER_STRENGTH
	control := mentalHandicap(intelligence, 3)
	weight := 0.
	// Jet orders by control/(weight+capacity); ties by item ID (#126).
	rows, err := s.db.QueryContext(ctx, `SELECT dl_amount+dn_fraction,i.fi_travel_mode,dn_weight,dn_control_needed,dn_carrying_capacity,db_divisible,db_aquatic
 FROM trel_character_x_item JOIN tkey_item i ON id_item=fi_item JOIN tfix_travel_mode ON id_travel_mode=i.fi_travel_mode
 WHERE fi_character=? AND fi_item>0 ORDER BY dn_control_needed/(dn_weight+dn_carrying_capacity),fi_item`, id)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var amount, w, need, carry float64
		var mode int
		var divisible, aquatic bool
		if err := rows.Scan(&amount, &mode, &w, &need, &carry, &divisible, &aquatic); err != nil {
			return 0, err
		}
		mount := func(n float64) {
			if aquatic {
				weight += n * w
				return
			}
			capacity += n * carry
			control -= n * need
		}
		switch {
		case mode == 0:
			weight += amount * w
			if need < 0 {
				control -= amount * need
			}
		case control >= amount*need:
			mount(amount)
		default:
			controlled := control / need
			if !divisible {
				controlled = math.Floor(controlled)
			}
			if carried := amount - controlled; carried > 0 {
				weight += carried * w
			}
			if controlled > 0 {
				mount(controlled)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var armor float64
	err = s.db.QueryRowContext(ctx, `SELECT total(dn_weight*min(c.dl_amount,w.dl_amount)) FROM tkey_item JOIN trel_equipment_x_item_worn w ON id_item=w.fi_item
 JOIN trel_character_x_item c ON c.fi_item=w.fi_item WHERE fi_armor_protection_type>0 AND fi_armor_hindrance_type>0 AND c.fi_character=? AND w.fi_equipment=?`, id, equipment).Scan(&armor)
	if err != nil {
		return 0, err
	}
	weight -= .5 * armor // gcn_WORN_ARMOR_WEIGHT_FACTOR
	return currentEncumbranceFactorCalc(capacity, weight), nil
}
