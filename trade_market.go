// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
)

// Habitation_Supply_Data(False) uses goods on the market, not the supply
// saved before production. Need already includes the duration of the period.
func (s *simulation) tradeSupply(ctx context.Context, id int, days float64) (townMarket, []townItem, error) {
	m, err := s.townData(ctx, id, days, false)
	if err != nil {
		return m, nil, err
	}
	items, err := s.townItems(ctx, id)
	if err != nil {
		return m, nil, err
	}
	if len(items) > 0 && m.population > 0 {
		for c, n := range m.need {
			if n <= 0 {
				m.supply[c] = 1
				continue
			}
			for _, i := range items {
				if i.good[c] {
					m.supply[c] += i.stored * i.value[c]
				}
			}
			m.supply[c] /= n
		}
	}
	return m, items, nil
}

func (m *townMarket) tradeChange(i townItem, amount, days float64) {
	for c, need := range m.need {
		if i.good[c] && days*need != 0 {
			m.supply[c] = max(0, m.supply[c]+amount*i.value[c]/(days*need))
		}
	}
}

func (s *simulation) tradePrice(ctx context.Context, m *townMarket, i townItem, change float64) float64 {
	price := i.sellPrice(i.average(m.supply, false), m.days)
	if i.consumption <= 0 {
		m.tradeChange(i, change, 1)
	}
	if math.IsNaN(price) || math.IsInf(price, 0) {
		if i.consumption <= 0 || i.low >= i.high || i.high <= 0 {
			panic("Get_Sell_Price: invalid price curve")
		}
		s.record(ctx, true, "msim_economy: FF_Sell_Price", "Invalid price function")
		return 0
	}
	return price
}

func tradeFactor(supply, price float64) float64 {
	if price <= -1 {
		return 0
	}
	return 1 + .2*(math.Log10(price+1)+1) + math.Log10(1/max(supply, .01)+1) - .2
}

func tradeUnits(amount float64, fractional bool) float64 {
	if !fractional {
		return math.Floor(amount)
	}
	return amount
}

// Buy_Kernel (msim_economy:399), simulation branch. Only regional purchases
// pay immediately. Route purchases pay at arrival, or refund on loss.
func (s *simulation) tradeBuy(ctx context.Context, market, item int, amount, floor, ceiling, days float64, cash *float64, payNow bool) (bought, spent, condition float64, err error) {
	m, items, err := s.tradeSupply(ctx, market, days)
	if err != nil {
		return 0, 0, 1, err
	}
	index := slices.IndexFunc(items, func(i townItem) bool { return i.id == item })
	if index < 0 {
		return 0, 0, 1, sql.ErrNoRows
	}
	i := items[index]
	if i.money || i.stored == 0 {
		return 0, 0, 1, nil
	}
	var divisible bool
	var price float64
	if err := s.db.QueryRowContext(ctx, `SELECT db_divisible,dd_buy_price FROM trel_market_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_market=? AND fi_item=?`, market, item).Scan(&divisible, &price); err != nil {
		return 0, 0, 1, err
	}
	fractional := divisible || slices.Contains(i.good[:], true)
	price = max(price, floor)
	if price <= 0 {
		s.record(ctx, true, "msim_economy: Buy_Kernel", "Invalid market price")
		return 0, 0, 1, nil
	}
	limit := 100.0
	if i.price != 0 {
		limit /= i.price
	}
	transactions := math.Floor(amount/limit) + 1
	if transactions > 32767 {
		s.record(ctx, true, "msim_economy: Buy_Kernel", "Transaction count overflow")
		transactions = 0
	}
	remaining := amount
	for range int(min(transactions, math.Floor(amount)+1)) {
		if price <= 0 || price > ceiling && ceiling >= 0 {
			break
		}
		available := i.stored - i.low*i.consumption*days
		quantity := min(remaining, limit)
		if available < remaining {
			quantity = max(0, available)
		}
		cost := price * tradeUnits(quantity, fractional)
		if cost == 0 {
			break
		}
		quantity = cost / price
		exhausted := cost > *cash
		if exhausted {
			quantity = tradeUnits(*cash/price, fractional)
			cost = *cash
			if !fractional {
				cost = quantity * price
			}
		}
		*cash -= cost
		spent += cost
		remaining -= quantity
		bought += quantity
		i.stored = max(0, i.stored-quantity)
		i.sale = s.tradePrice(ctx, &m, i, -quantity)
		price = max(i.sale*tradeFactor(i.average(m.supply, false), price), floor)
		if exhausted {
			break
		}
	}
	if payNow && spent > 0 {
		if _, err := s.db.ExecContext(ctx, `UPDATE tkey_market SET dd_trade_account=dd_trade_account+? WHERE fi_habitation=?`, spent, market); err != nil {
			return bought, spent, 1, err
		}
	}
	_, err = s.db.ExecContext(ctx, `UPDATE trel_market_x_item SET dd_buy_price=?,dd_sale_price=?,dd_amount_stored=? WHERE fi_market=? AND fi_item=?`, price, i.sale, i.stored, market, item)
	return bought, spent, i.condition, err
}

// Sell_Kernel (3044). A missing item is added before checking the sale
// price. Its market recordset is a read-only snapshot (#47).
func (s *simulation) tradeSell(ctx context.Context, market int, origin townItem, amount, minimum, days float64, missing bool) (sold, earned float64, err error) {
	target, err := s.tradeMarket(ctx, market, days)
	if err != nil || !missing && target.people <= 0 || origin.money {
		return 0, 0, err
	}
	money := target.account + s.tradeCredit(target, days)
	if money <= 0 {
		return 0, 0, nil
	}
	m, items, err := s.tradeSupply(ctx, market, days)
	if err != nil {
		return 0, 0, err
	}
	i := origin
	if missing {
		if len(items) == 0 {
			return 0, 0, fmt.Errorf("market #%d: no current record", market)
		}
		i.stored, i.consumption, i.condition, i.local, i.low, i.high = 0, 0, 1, 1, .01, 10
		i.sale = s.tradePrice(ctx, &m, i, 0)
		buy := i.sale * tradeFactor(i.average(m.supply, false), i.sale)
		if _, err := s.db.ExecContext(ctx, `INSERT INTO trel_market_x_item(fi_market,fi_item,dd_buy_price,dd_sale_price) VALUES(?,?,?,?)`, market, i.id, buy, i.sale); err != nil {
			return 0, 0, err
		}
	} else {
		index := slices.IndexFunc(items, func(x townItem) bool { return x.id == origin.id })
		if index < 0 {
			return 0, 0, sql.ErrNoRows
		}
		i = items[index]
	}
	if i.price == 0 {
		return 0, 0, fmt.Errorf("item #%d: zero standard price", i.id)
	}
	var bulk float64
	if err := s.db.QueryRowContext(ctx, `SELECT dn_bulk FROM tkey_item WHERE id_item=?`, i.id).Scan(&bulk); err != nil {
		return 0, 0, err
	}
	// All regional sellers passed Item_Main_Supply_Category, hence can
	// sell fractions even if the item isn't divisible for players.
	skill := .7 + .2*(.85+.3*s.random.Float64())
	price := i.sale * skill
	old := i.stored
	stalls := 0
	for amount > 0 && price >= minimum {
		if err := ctx.Err(); err != nil {
			return sold, earned, err
		}
		quantity := min(amount, 100/i.price)
		stop := false
		if quantity*bulk > target.capacity*1000 {
			quantity = max(0, target.capacity*1000/bulk)
			stop = true
		}
		if quantity*price > money {
			quantity = max(0, money/price)
			stop = true
		}
		if i.consumption > 0 {
			quantity = min(quantity, max(0, i.high*i.consumption*days-i.stored))
		}
		if quantity <= 0 {
			stalls++
			if stalls > 4 {
				s.record(ctx, true, "msim_economy: Sell_Kernel", "Exiting infinite loop where sale could not be completed")
				break
			}
		}
		amount = max(0, amount-quantity)
		earned += quantity * price
		money -= quantity * price
		sold += quantity
		i.stored += quantity
		target.capacity -= quantity * bulk // litres deducted from cubic metres (#55)
		price = s.tradePrice(ctx, &m, i, quantity) * skill
		if stop {
			break
		}
	}
	if i.stored != old {
		buy := price * tradeFactor(i.average(m.supply, false), price) / skill
		condition := newItemCondition(old, i.condition, sold, origin.condition)
		if _, err := s.db.ExecContext(ctx, `UPDATE trel_market_x_item SET dd_buy_price=?,dd_sale_price=?,dn_item_condition=?,dd_amount_stored=? WHERE fi_market=? AND fi_item=?`, buy, price/skill, condition, i.stored, market, i.id); err != nil {
			return sold, earned, err
		}
	}
	if earned > 0 {
		if missing {
			return sold, earned, fmt.Errorf("market #%d: cannot edit snapshot", market)
		}
		_, err = s.db.ExecContext(ctx, `UPDATE tkey_market SET dd_trade_account=dd_trade_account-? WHERE fi_habitation=?`, earned, market)
	}
	return sold, earned, err
}
