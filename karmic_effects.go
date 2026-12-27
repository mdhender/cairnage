// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"errors"
	"fmt"
	"math"
)

// Karmic_Indicator (mstd_karmic_effects:42). The procedure has no error
// handler: for an unknown character it warns and then reads the empty
// recordset, which raises "No current record." in the caller.
func (s *simulation) karmicIndicator(ctx context.Context, id, sign int) (float64, error) {
	const proc = "mstd_karmic_effect: Karmic_Indicator"
	if id <= 0 {
		s.record(ctx, true, proc, fmt.Sprintf("Invalid character #%d given", id))
		return 0, nil
	}
	if sign <= 0 {
		s.record(ctx, true, proc, fmt.Sprintf("Invalid karmic sign #%d given", sign))
		return 0, nil
	}
	var has, known, exists bool
	var number, first, second, will float64
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_character_x_karmic_sign WHERE fi_character=?1 AND fi_karmic_sign=?2 AND NOT db_momentarily_ineffective),
 k.id_karmic_sign IS NOT NULL,c.id_character IS NOT NULL,coalesce(c.cf_numerological_number,0),coalesce(k.di_numerological_number,0),coalesce(k.di_numerological_number2,0),
 coalesce(c.dn_willpower,3) FROM (SELECT 1) LEFT JOIN tkey_character c ON c.id_character=?1 LEFT JOIN tfix_karmic_sign k ON k.id_karmic_sign=?2`, id, sign).
		Scan(&has, &known, &exists, &number, &first, &second, &will)
	if err != nil {
		return 0, err
	}
	k := 0.
	if has {
		k = 1
	}
	if !known {
		s.record(ctx, true, "mstd_karmic_effects: Karmic_Indicator", fmt.Sprintf("Unknown karmic sign #%d given", sign))
		return k, nil
	}
	if !exists {
		s.record(ctx, true, proc, fmt.Sprintf("Unknown character #%d given", id))
		return 0, errors.New("Karmic_Indicator: No current record.")
	}
	if number != 0 && (number == first || number == second) {
		k += .25 // cd_NUMEROLOGICAL_BONUS_TO_KARMIC_SIGN
	}
	return k * math.Sqrt(attributeEffect(will)), nil
}
