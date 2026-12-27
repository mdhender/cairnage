// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"math"
)

// Pay_Taxes (6457) and Give_Item_To (mstd_item_and_possession_list:664).
// Cash taxes first check for a residence, then transfer actual proceeds.
func (e *estate) estatePay(ctx context.Context, item int, amount float64, give bool) bool {
	if amount == 0 {
		return true
	}
	if e.residence <= 0 {
		return false
	}
	if !give {
		return true
	}
	return e.giveResidenceItem(ctx, e.residence, item, amount)
}

func (s *simulation) giveResidenceItem(ctx context.Context, residence, item int, amount float64) bool {
	var old, condition float64
	err := s.db.QueryRowContext(ctx, `SELECT dl_amount+dn_fraction,dn_item_condition FROM trel_building_x_item WHERE fi_building=? AND fi_item=?`, residence, item).Scan(&old, &condition)
	if errors.Is(err, sql.ErrNoRows) {
		whole, part := math.Modf(amount)
		_, err = s.db.ExecContext(ctx, `INSERT INTO trel_building_x_item(fi_building,fi_item,dl_amount,dn_fraction,dn_item_condition) VALUES(?,?,?,?,1)`, residence, item, int(whole), part)
	} else if err == nil {
		whole, part := math.Modf(old + amount)
		_, err = s.db.ExecContext(ctx, `UPDATE trel_building_x_item SET dl_amount=?,dn_fraction=?,dn_item_condition=? WHERE fi_building=? AND fi_item=?`, int(whole), part, newItemCondition(old, condition, amount, 1), residence, item)
	}
	if err != nil {
		s.record(ctx, true, "mstd_item_and_possession_list: Give_Item_To", err.Error())
	}
	return err == nil
}

type estatePossession struct {
	item                 int
	amount               float64
	divisible, protected bool
}

// Ruling_Residence_Consumption (6493). Under_Siege returns False in
// msim_military:47. Item ID breaks unspecified possession ties (#55).
func (e *estate) estateResidence(ctx context.Context) error {
	goods, err := e.tradeRows(ctx, func(rows *sql.Rows, g *estatePossession) error {
		return rows.Scan(&g.item, &g.amount, &g.divisible, &g.protected)
	},
		`SELECT fi_item,dl_amount+dn_fraction,db_divisible,(db_magical OR fi_module_importance<>0 OR fi_scenario_importance<>0)
 FROM trel_building_x_item JOIN tkey_building ON id_building=fi_building JOIN tkey_item ON id_item=fi_item
 WHERE fi_building=?1 AND coalesce(cf_ordering_game_position,0)=0 AND ((?2>0 AND fi_item=?2) OR db_arms_good OR db_food_good OR db_manufactured_good OR db_raw_material OR db_luxury_good) ORDER BY fi_item`, e.residence, e.specialID)
	if err != nil {
		return err
	}
	var consume, purchases []estatePossession
	for _, g := range goods {
		if g.item == 1 {
			purchases, g.amount, err = e.estateShop(ctx, g.amount/2)
			if err != nil {
				return err
			}
		} else {
			roll := e.random.Float64()
			if g.protected || !g.divisible && roll >= 1./30 {
				continue
			}
			g.amount /= 2
			if !g.divisible {
				whole, part := math.Modf(g.amount)
				g.amount = whole
				if e.randomRoll() < part {
					g.amount++
				}
			}
		}
		if g.amount > 0 {
			consume = append(consume, g)
		}
	}
	// Both possession lists are taken away, including goods just bought (#55).
	for _, g := range append(consume, purchases...) {
		var amount float64
		err = e.db.QueryRowContext(ctx, `SELECT dl_amount+dn_fraction FROM trel_building_x_item WHERE fi_building=? AND fi_item=?`, e.residence, g.item).Scan(&amount)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if amount <= g.amount {
			_, err = e.db.ExecContext(ctx, `DELETE FROM trel_building_x_item WHERE fi_building=? AND fi_item=?`, e.residence, g.item)
		} else {
			whole, part := math.Modf(amount - g.amount)
			_, err = e.db.ExecContext(ctx, `UPDATE trel_building_x_item SET dl_amount=?,dn_fraction=? WHERE fi_building=? AND fi_item=?`, int(whole), part, e.residence, g.item)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (e *estate) estateShop(ctx context.Context, budget float64) ([]estatePossession, float64, error) {
	type offer struct {
		market, item             int
		arms, stored, buy, price float64
	}
	offers, err := e.tradeRows(ctx, func(rows *sql.Rows, g *offer) error {
		return rows.Scan(&g.market, &g.item, &g.arms, &g.stored, &g.buy, &g.price)
	},
		`SELECT fi_market,fi_item,dn_arms_supply_value,dd_amount_stored,dd_buy_price,dn_price FROM trel_market_x_item JOIN tkey_market ON fi_habitation=fi_market JOIN tkey_habitation ON id_habitation=fi_market JOIN tkey_item ON id_item=fi_item WHERE fi_region=? AND (dn_arms_supply_value>0 OR dn_luxury_supply_value>0) ORDER BY sin(fi_item*fi_market*?),fi_market,fi_item`, e.region, e.tradeSeed())
	if err != nil {
		return nil, 0, err
	}
	var purchases []estatePossession
	total := 0.
	for _, g := range offers {
		if total >= budget {
			break
		}
		roll := e.random.Float64()
		if e.armsFirst && g.arms <= 0 && roll >= .2 || g.buy <= 0 || g.stored <= 0 {
			continue
		}
		cash := budget / 5
		bought, spent, _, err := e.tradeBuy(ctx, g.market, g.item, min(g.stored, cash/g.buy), 0, g.price*2*e.tradeVariation(.333), e.days, &cash, true)
		if err != nil {
			e.record(ctx, true, "msim_economy: Buy_Kernel", err.Error())
		}
		total += spent
		if bought > 0 {
			purchases = append(purchases, estatePossession{item: g.item, amount: bought})
		}
	}
	return purchases, total, nil
}
