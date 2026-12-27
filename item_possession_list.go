// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
)

// Give_Item_To and Get_Item_From through Change_Item_Amount
// (mstd_item_and_possession_list:664,560). Characters receive no condition.
func (s *simulation) changeItemAmount(ctx context.Context, owner string, id, item int, delta, condition float64) error {
	table := "trel_" + owner + "_x_item"
	where := ` WHERE fi_` + owner + `=? AND fi_item=?`
	var whole, frac, quality float64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(dl_amount,0),coalesce(dn_fraction,0),coalesce(dn_item_condition,1) FROM `+table+where, id, item).Scan(&whole, &frac, &quality)
	if errors.Is(err, sql.ErrNoRows) {
		if delta <= 0 {
			s.record(ctx, true, "mstd_item_and_possession_list: Get_Item_From", fmt.Sprintf("Item #%d not found for %s #%d", item, owner, id))
			return nil
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO `+table+`(fi_`+owner+`,fi_item,dl_amount,dn_fraction) VALUES(?,?,0,0)`, id, item); err != nil {
			return err
		}
		whole, frac, quality = 0, 0, 1
	} else if err != nil {
		return err
	}
	if owner == "group" && delta > 0 {
		quality = newItemCondition(delta, condition, whole+frac, quality)
	}
	w, f := math.Modf(delta)
	whole += w
	frac += f
	if frac >= 1 {
		whole++
		frac--
	} else if frac < 0 {
		whole--
		frac++
	}
	if whole <= -1 {
		whole, frac = 0, 0
	}
	if whole <= 0 && frac <= 0 {
		_, err = s.db.ExecContext(ctx, `DELETE FROM `+table+where, id, item)
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE `+table+` SET dl_amount=?,dn_fraction=?,dn_item_condition=?`+where, whole, frac, quality, id, item)
	return err
}
