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

type coin struct {
	item                   int
	value, whole, fraction float64
	divisible, held        bool
}

func moneyRound(n float64) float64 { return math.RoundToEven(n*100) / 100 }

func moneyOwner(kind int) string {
	switch kind {
	case 5:
		return "building"
	case 6:
		return "character"
	case 12:
		return "group"
	}
	return ""
}

// Read a snapshot before modifying any possessions. For credits include
// denominations the recipient does not yet hold. Break ties by item (#58).
func (s *simulation) coins(ctx context.Context, owner string, id int, credit bool) ([]coin, error) {
	filter := "fi_item IS NOT NULL"
	if credit {
		filter = "id_item>0"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id_item,dn_money_value,db_divisible,fi_item IS NOT NULL,
	 coalesce(dl_amount,0),coalesce(dn_fraction,0) FROM tkey_item LEFT JOIN trel_`+owner+`_x_item
	 ON fi_item=id_item AND fi_`+owner+`=? WHERE db_money AND `+filter+` ORDER BY dn_money_value DESC,id_item`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []coin
	for rows.Next() {
		var c coin
		if err := rows.Scan(&c.item, &c.value, &c.divisible, &c.held, &c.whole, &c.fraction); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// Change_Item_Amount normalizes existing stacks. AddNew instead rounds the
// fraction separately and leaves any constraint failure to the database.
func (s *simulation) changeCoin(ctx context.Context, owner string, id int, c *coin, delta float64) error {
	table := "trel_" + owner + "_x_item"
	where := " WHERE fi_" + owner + "=? AND fi_item=?"
	whole, frac := math.Modf(delta)
	if !c.held {
		c.whole, c.fraction = whole, moneyRound(frac)
		_, err := s.db.ExecContext(ctx, `INSERT INTO `+table+`(fi_`+owner+`,fi_item,dl_amount,dn_fraction) VALUES(?,?,?,?)`, id, c.item, c.whole, c.fraction)
		return err
	}
	c.whole += whole
	c.fraction += frac
	if c.fraction >= 1 {
		c.whole++
		c.fraction--
	} else if c.fraction < 0 {
		c.whole--
		c.fraction++
	}
	if c.whole < 0 || c.whole == 0 && c.fraction == 0 {
		c.whole, c.fraction = 0, 0
		_, err := s.db.ExecContext(ctx, `DELETE FROM `+table+where, id, c.item)
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE `+table+` SET dl_amount=?,dn_fraction=?`+where, c.whole, c.fraction, id, c.item)
	return err
}

// Give_Money_To (msim_economy:1260), default denomination selection.
func (s *simulation) giveMoney(ctx context.Context, kind, id int, amount float64) (bool, error) {
	owner := moneyOwner(kind)
	const proc = "msim_economy: Give_Money_To"
	if owner == "" || id <= 0 || amount <= 0 {
		s.record(ctx, true, proc, "Invalid recipient or amount")
		return false, nil
	}
	list, err := s.coins(ctx, owner, id, true)
	if err != nil {
		return false, err
	}
	for i := range list {
		c := &list[i]
		if c.value <= 0 {
			return false, fmt.Errorf("invalid value of money item %d", c.item)
		}
		n := math.Floor(amount / c.value)
		if c.divisible {
			n = amount / c.value
			if c.held {
				n = moneyRound(n)
			}
			amount = 0
		} else {
			amount -= n * c.value
		}
		if c.held || c.divisible || n > 0 {
			if err := s.changeCoin(ctx, owner, id, c, n); err != nil {
				return false, err
			}
		}
		if moneyRound(amount) <= 0 {
			return true, nil
		}
	}
	s.record(ctx, true, proc, fmt.Sprintf("Could not give remaining money of %g", amount))
	return false, nil
}

// Get_Money_From (msim_economy:1005). Count all fractions before taking
// anything, but spend fractions only for divisible items.
func (s *simulation) getMoney(ctx context.Context, kind, id int, amount float64) (bool, error) {
	owner := moneyOwner(kind)
	const proc = "msim_economy: Get_Money_From"
	if id <= 0 || owner == "" && kind != 13 || amount < 0 {
		s.record(ctx, true, proc, "Invalid payer or amount")
		return false, nil
	}
	if amount == 0 {
		return false, nil
	}
	if kind == 13 {
		return s.getHabitationMoney(ctx, id, amount)
	}
	list, err := s.coins(ctx, owner, id, false)
	if err != nil {
		return false, err
	}
	var total float64
	for i := len(list) - 1; i >= 0; i-- {
		c := list[i]
		total += (c.whole + c.fraction) * c.value
	}
	if total < amount {
		return false, nil
	}
	left := amount
	var smallest *coin
	for i := range list {
		c := &list[i]
		available := c.whole * c.value
		if c.divisible {
			available = (c.whole + c.fraction) * c.value
		}
		var take float64
		switch {
		case left >= available:
			// VBA deletes this stack outright. Subtracting a combined
			// floating-point quantity could leave a fractional residue.
			take = c.whole
			c.fraction = 0
			left -= available
		case c.divisible:
			take = moneyRound(left / c.value)
			left = 0
		default:
			take = math.Floor(left / c.value)
			left -= take * c.value
			smallest = c
		}
		if err := s.changeCoin(ctx, owner, id, c, -take); err != nil {
			return false, err
		}
		if left == 0 {
			return true, nil
		}
	}
	if moneyRound(left) <= 0 {
		return true, nil
	}
	if smallest == nil {
		s.record(ctx, true, proc, "There was an amount of money left to get but no more recordset. Remaining amount set to 0.")
		return true, nil
	}
	// Break one of the smallest remaining coins into shillings, then
	// withdraw the remainder from that newly added stack.
	if smallest.whole == 1 {
		smallest.fraction = 0
	}
	if err := s.changeCoin(ctx, owner, id, smallest, -1); err != nil {
		return false, err
	}
	shilling := coin{item: 1}
	if err := s.db.QueryRowContext(ctx, `SELECT dn_money_value FROM tkey_item WHERE id_item=1`).Scan(&shilling.value); err != nil {
		return false, err
	}
	if shilling.value <= 0 {
		return false, errors.New("invalid shilling value")
	}
	if err := s.changeCoin(ctx, owner, id, &shilling, smallest.value/shilling.value); err != nil {
		return false, err
	}
	shilling.held = true
	if err := s.changeCoin(ctx, owner, id, &shilling, moneyRound(-left/shilling.value)); err != nil {
		return false, err
	}
	return true, nil
}

func (s *simulation) getHabitationMoney(ctx context.Context, id int, amount float64) (bool, error) {
	var building, ruler int
	var residence, personal float64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_ruler_residence,0),coalesce(fi_title_holder,0),
	 coalesce((SELECT sum((dl_amount+dn_fraction)*dn_money_value) FROM trel_building_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_building=fi_ruler_residence AND fi_building<>0 AND db_money),0),
	 coalesce((SELECT sum((dl_amount+dn_fraction)*dn_money_value) FROM trel_character_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_character=fi_title_holder AND fi_character<>0 AND db_money),0)
	 FROM tkey_habitation LEFT JOIN tkey_title ON id_title=fi_current_ruler AND id_title<>0 WHERE id_habitation=?`, id).Scan(&building, &ruler, &residence, &personal)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if residence >= amount {
		return s.getMoney(ctx, 5, building, amount)
	}
	if personal >= amount {
		return s.getMoney(ctx, 6, ruler, amount)
	}
	if residence+personal < amount {
		return false, nil
	}
	if _, err := s.getMoney(ctx, 5, building, residence); err != nil {
		return false, err
	}
	return s.getMoney(ctx, 6, ruler, amount-residence)
}
