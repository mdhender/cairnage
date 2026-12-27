// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
)

type estateTown struct {
	id     int
	weight [4]float64
	active bool
}

// Habitation_Choice (1419). Normalize each vector independently, including
// inactive towns. The actual distance, not its reciprocal, is used (#55).
func (e *estate) estateTrade(ctx context.Context) error {
	towns, err := e.tradeRows(ctx, func(rows *sql.Rows, t *estateTown) error {
		var x, y int
		if err := rows.Scan(&t.id, &t.weight[0], &x, &y, &t.weight[2]); err != nil {
			return err
		}
		t.weight[1] = math.Hypot(float64(x-e.x), float64(y-e.y))
		if t.id == e.favorite {
			t.weight[3] = 1
		}
		return nil
	}, `SELECT id_habitation,abs(cf_inhabitants),fi_x_coord,fi_y_coord,db_harbor_open FROM tkey_habitation JOIN tkey_market ON fi_habitation=id_habitation WHERE fi_map=? AND fi_region=? ORDER BY sin(id_habitation*?),id_habitation`, e.world, e.region, e.tradeSeed())
	if err != nil || len(towns) == 0 {
		return err
	}
	var total [4]float64
	for j, t := range towns {
		var people, merchants int
		if err := e.db.QueryRowContext(ctx, tradePopulation, t.id).Scan(&people, &merchants); err != nil {
			return err
		}
		towns[j].active = people > 0
		for k, v := range t.weight {
			total[k] += v
		}
	}
	roll := e.random.Float64()
	start := 0
	for j, t := range towns {
		for k, w := range [4]float64{.4, .3, .1, .2} {
			if total[k] == 0 {
				roll -= w / float64(len(towns))
			} else {
				roll -= w * t.weight[k] / total[k]
			}
		}
		if roll < 0 {
			start = j
			break
		}
	}
	var active []int
	for j := range towns {
		if t := towns[(start+j)%len(towns)]; t.active {
			active = append(active, t.id)
		}
	}
	if len(active) == 0 {
		return nil
	}
	pos := 0
	taxes := 0.
	if err := e.estateKernel(ctx, active, &pos, true, &e.foodTax, &e.specialTax, &taxes); err != nil {
		return err
	}
	if taxes > 0 && !e.estatePay(ctx, 1, taxes, true) {
		e.money += taxes
	}
	return e.estateKernel(ctx, active, &pos, false, &e.food, &e.special, &e.money)
}

func estateRound(v float64) float64 { return math.RoundToEven(v*1e4) / 1e4 }

// Estate_To_Habitation_Trade_Kernel (1983): first fill town needs, then
// offer all surpluses, then relax the supply per shilling requirement.
func (e *estate) estateKernel(ctx context.Context, towns []int, pos *int, taxes bool, food, special, money *float64) error {
	target, ratio := 1., .75
	for pass := range 3 {
		if pass == 2 && target == 1 {
			ratio = 0
		}
		for range towns {
			*food, *special, *money = estateRound(*food), estateRound(*special), estateRound(*money)
			if (*food == 0 || taxes && *food < 0) && (*special <= 0 || e.specialID == 0) && (e.estateFull(target) || *money <= 0 || taxes) {
				break
			}
			m, err := e.estateMarket(ctx, towns[*pos], e.tradeSeed())
			if err != nil {
				return err
			}
			need := m.estateLevels()
			for _, sale := range []struct {
				id     int
				amount *float64
			}{{2, food}, {e.specialID, special}} {
				if sale.id <= 0 || *sale.amount <= 0 {
					continue
				}
				i, err := e.estateItem(ctx, sale.id)
				if err != nil {
					return err
				}
				floor := .2 * i.price * e.tradeVariation(.25)
				amount := *sale.amount
				if pass == 0 {
					c := i.category
					if sale.id == 2 {
						c = estateFood
					}
					if c < 0 {
						continue
					}
					amount = min(amount, (1-need.level[c])*need.need[c]*e.days)
				}
				if amount > 0 {
					sold, gain, err := m.estateSell(ctx, i, amount, floor)
					*sale.amount -= sold
					*money += gain
					if err != nil {
						e.record(ctx, true, "msim_economy: Sell_Kernel", err.Error())
					}
				}
			}
			if !taxes && (!e.estateFull(1) || *food < 0) && *money > 0 {
				order := []int{estateFood, -1, estateRaw, estateManufactured, estateLuxury, estateArms}
				if e.armsFirst {
					order = []int{estateFood, -1, estateArms, estateRaw, estateManufactured, estateLuxury}
				}
				for _, c := range order {
					if err := e.estateBuy(ctx, m, c, ratio); err != nil {
						return err
					}
				}
				if target == 1 && e.estateFull(target) && *money > 0 {
					if e.bonus == 0 {
						return errors.New("division by zero in Estate_Wants_To_Splurge")
					}
					base := 0.
					if e.maximum != 0 {
						base = e.base / e.maximum
					}
					morale := 10000.
					if e.morale > 0 {
						morale = attributeEffect(9 / e.morale)
					}
					if e.randomRoll() < .5*max(e.infrastructure-.75, 0)/e.bonus*base*morale {
						target = 1.5 * e.tradeVariation(.3)
						ratio = 1.5
					}
				}
			}
			*pos = (*pos + 1) % len(towns)
		}
	}
	return nil
}

// A negative category selects the separate food reserve routine (2188).
// It tests the current slot price but Buy_Kernel seeks the food slot (#55).
func (e *estate) estateBuy(ctx context.Context, m *estateMarket, c int, ratio float64) error {
	reserve := c < 0
	if reserve {
		c = estateFood
	}
	demand := func() float64 {
		if reserve {
			return -e.food
		}
		return estateRound((1 - e.level[c]) * e.need[c] * e.days)
	}
	if demand() <= 0 {
		return nil
	}
	count := len(m.goods)
	if count == 0 {
		return errors.New("no current market item")
	}
	pos := count - 1 - int(e.random.Float64()*float64(count))
	direction := 1
	if e.random.Float64() >= .5 {
		direction = -1
	}
	for range count {
		g := m.goods[pos]
		i := g.estateItem
		if reserve {
			i = e.items[2]
		}
		if i.category == c {
			if g.buy <= 0 {
				e.record(ctx, true, "msim_economy: Estate_To_Habitation_Buy", fmt.Sprintf("Item #%d being sold for %g in habitation #%d", g.id, g.buy, m.id))
				break
			}
			value := i.value[c]
			if value/g.buy >= ratio*e.estateVariation(.333) {
				step := .25 * e.need[c] * e.days / value
				amount := min(step, demand()/value)
				if reserve {
					amount = min(step, demand())
					pos = slices.IndexFunc(m.goods, func(g *estateGood) bool { return g.id == 2 })
					if pos < 0 {
						return nil
					}
					g = m.goods[pos]
				}
				bought, err := m.estatePurchase(ctx, g, amount, value/max(ratio, 1e-5), &e.money)
				if err != nil {
					e.record(ctx, true, "msim_economy: Buy_Kernel", err.Error())
				}
				bought *= min(1, g.condition)
				if reserve {
					e.food += bought
				} else {
					e.estateAdd(i, bought, e.days)
				}
				if demand() <= 0 {
					break
				}
			}
		}
		pos = (pos + direction + count) % count
	}
	return nil
}

type estateGood struct {
	*estateItem
	stored, buy, sale, local, condition, consumption, minimum, maximum float64
}

type estateMarket struct {
	*estateRegion
	tradeMarket
	id    int
	need  [5]float64
	goods []*estateGood
}

func (r *estateRegion) estateMarket(ctx context.Context, id, seed int) (*estateMarket, error) {
	t, err := r.townData(ctx, id, r.days, false)
	if err != nil {
		return nil, err
	}
	market, err := r.tradeMarket(ctx, id, r.days)
	if err != nil {
		return nil, err
	}
	m := &estateMarket{estateRegion: r, tradeMarket: market, id: id, need: t.need}
	goods, err := r.tradeRows(ctx, func(rows *sql.Rows, g *estateGood) error {
		g.estateItem = &estateItem{}
		return rows.Scan(&g.id, &g.stored, &g.buy, &g.sale, &g.local, &g.condition, &g.consumption, &g.minimum, &g.maximum)
	}, `SELECT fi_item,dd_amount_stored,dd_buy_price,dd_sale_price,coalesce(dn_local_price_factor,1),dn_item_condition,dd_consumption,dd_minimum_limit,dd_maximum_limit FROM trel_market_x_item WHERE fi_market=? ORDER BY sin(fi_item*?),fi_item`, id, seed)
	if err != nil {
		return nil, err
	}
	for j := range goods {
		g := &goods[j]
		i, err := r.estateItem(ctx, g.id)
		if err != nil {
			return nil, err
		}
		g.estateItem = i
		g.consumption *= r.days
		m.goods = append(m.goods, g)
	}
	return m, nil
}

func (m *estateMarket) estateLevels() estateSupply {
	p := estateSupply{need: m.need}
	for _, g := range m.goods {
		p.estateAdd(g.estateItem, g.stored, 1)
	}
	if len(m.goods) > 0 {
		for c, n := range p.need {
			if n == 0 {
				p.level[c] = 1
			}
		}
	}
	return p
}

func (g *estateGood) estateAverage(p estateSupply) float64 {
	return (townItem{value: g.value}).average(p.level, false)
}

func (g *estateGood) estateFactor(p estateSupply, price float64) float64 {
	return tradeFactor(g.estateAverage(p), price)
}

// Consumption here already covers the whole trading period.
func (m *estateMarket) estateQuote(ctx context.Context, g *estateGood, p *estateSupply, change float64) float64 {
	town := townMarket{need: p.need, supply: p.level, days: 1}
	i := townItem{value: g.value, good: g.good, price: g.price, local: g.local, low: g.minimum, high: g.maximum, minFactor: g.low, maxFactor: g.high, stored: g.stored, consumption: g.consumption, a: g.a, b: g.b, c: g.c, d: g.d, e: g.e}
	price := m.tradePrice(ctx, &town, i, change)
	p.level = town.supply
	return price
}

func (m *estateMarket) estateSave(ctx context.Context, g *estateGood) error {
	_, err := m.db.ExecContext(ctx, `UPDATE trel_market_x_item SET dd_amount_stored=?,dd_buy_price=?,dd_sale_price=?,dn_item_condition=? WHERE fi_market=? AND fi_item=?`, g.stored, g.buy, g.sale, g.condition, m.id, g.id)
	return err
}

// Sell_Kernel (3044): the first offer uses the listed price. Requote
// after each lot, not just once for the entire sale.
func (m *estateMarket) estateSell(ctx context.Context, i *estateItem, amount, floor float64) (sold, gain float64, err error) {
	if i.money {
		return
	}
	funds := m.account + m.tradeCredit(m.tradeMarket, m.days)
	if funds <= 0 {
		return
	}
	// MoveFirst fails on an empty dynaset before the AddNew branch.
	if len(m.goods) == 0 {
		return 0, 0, fmt.Errorf("market #%d: no current record", m.id)
	}
	p := m.estateLevels()
	var g *estateGood
	for _, slot := range m.goods {
		if slot.id == i.id {
			g = slot
			break
		}
	}
	if g == nil {
		g = &estateGood{estateItem: i, local: 1, condition: 1, minimum: .01, maximum: 10}
		g.sale = m.estateQuote(ctx, g, &p, 0)
		g.buy = g.sale * g.estateFactor(p, g.sale)
		_, err = m.db.ExecContext(ctx, `INSERT INTO trel_market_x_item(fi_market,fi_item,dd_sale_price,dd_buy_price) VALUES(?,?,?,?)`, m.id, i.id, g.sale, g.buy)
		if err != nil {
			return
		}
		m.goods = append(m.goods, g)
	}
	if i.price == 0 {
		return 0, 0, errors.New("zero standard price")
	}
	skill := .7 + .1*m.estateVariation(.15)
	price := g.sale * skill
	old := g.stored
	limit := func(n float64) float64 {
		if !i.divisible && !slices.Contains(i.good[:], true) {
			n = math.Floor(n)
		}
		return max(0, n)
	}
	stalls := 0
	for amount > 0 && price >= floor {
		if err = ctx.Err(); err != nil {
			return
		}
		lot := min(amount, 100/i.price)
		stop := false
		if lot*i.bulk > m.capacity*1000 {
			lot = limit(m.capacity * 1000 / i.bulk)
			stop = true
		}
		if lot*price > funds {
			lot = limit(funds / price)
			stop = true
		}
		if g.consumption > 0 && lot+g.stored > g.maximum*g.consumption {
			lot = limit(g.maximum*g.consumption - g.stored)
		}
		if lot <= 0 {
			stalls++
			if stalls > 4 {
				m.record(ctx, true, "msim_economy: Sell_Kernel", "Exiting infinite loop where sale could not be completed")
				break
			}
		}
		sold += lot
		gain += lot * price
		funds -= lot * price
		amount -= lot
		g.stored += lot
		m.capacity -= lot * i.bulk // The source subtracts litres from cubic metres (#55).
		price = m.estateQuote(ctx, g, &p, lot) * skill
		if stop {
			break
		}
	}
	if g.stored != old {
		g.sale = price / skill
		g.buy = g.sale * g.estateFactor(p, price)
		g.condition = newItemCondition(old, g.condition, sold, 1)
		if err = m.estateSave(ctx, g); err != nil {
			return
		}
	}
	if gain > 0 {
		m.account -= gain
		_, err = m.db.ExecContext(ctx, `UPDATE tkey_market SET dd_trade_account=? WHERE fi_habitation=?`, m.account, m.id)
	}
	return
}

// Buy_Kernel (399), simulation purchases. A shortage below the requested
// amount offers all stock above the minimum in one transaction.
func (m *estateMarket) estatePurchase(ctx context.Context, g *estateGood, amount, ceiling float64, money *float64) (float64, error) {
	if g.stored == 0 || g.money || amount <= 0 {
		return 0, nil
	}
	p := m.estateLevels()
	step := 100.
	if g.price != 0 {
		step /= g.price
	}
	if amount/step >= 32767 {
		return 0, errors.New("transaction count overflow")
	}
	count := int(min(amount/step, amount)) + 1
	bought, spent := 0., 0.
	for range count {
		if g.buy <= 0 || g.buy > ceiling {
			break
		}
		available := max(0, g.stored-g.minimum*g.consumption)
		lot := min(amount, step)
		if available < amount {
			lot = available
		}
		if lot == 0 {
			break
		}
		cost := lot * g.buy
		stop := cost > *money
		if stop {
			cost = *money
			lot = cost / g.buy
		}
		*money -= cost
		spent += cost
		bought += lot
		amount -= lot
		g.stored = max(0, g.stored-lot)
		g.sale = m.estateQuote(ctx, g, &p, -lot)
		g.buy = g.sale * g.estateFactor(p, g.buy)
		if stop {
			break
		}
	}
	if spent > 0 {
		m.account += spent
		if _, err := m.db.ExecContext(ctx, `UPDATE tkey_market SET dd_trade_account=? WHERE fi_habitation=?`, m.account, m.id); err != nil {
			return bought, err
		}
	}
	return bought, m.estateSave(ctx, g)
}
