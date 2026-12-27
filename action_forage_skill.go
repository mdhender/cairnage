// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"math"
)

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
