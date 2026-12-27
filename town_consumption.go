// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
)

// Habitation_Standard_Consumption_Creation (4815). Weight each people's
// percentages by head count, not by productive population. See #51 for order.
func (s *simulation) townStandard(ctx context.Context, m townMarket) error {
	rows, err := s.db.QueryContext(ctx, `WITH groups AS (
 SELECT fi_people,sum(dl_number_of_individuals) AS n FROM tkey_urban_pop_group
 JOIN trel_urban_pop_subgroup ON fi_urban_pop_group=id_urban_pop_group WHERE fi_habitation=? GROUP BY fi_people)
 SELECT fi_item,dn_price,max(dn_frequency_traditional),max(
 coalesce(sum(n*dn_arms_supply_percentage)*?*db_arms_good/dn_arms_supply_value,0),
 coalesce(sum(n*dn_food_supply_percentage)*?*db_food_good/dn_food_supply_value,0),
 coalesce(sum(n*dn_manufactured_supply_percentage)*?*db_manufactured_good/dn_manufactured_supply_value,0),
 coalesce(sum(n*dn_luxury_supply_percentage)*?*db_luxury_good/dn_luxury_supply_value,0),
 coalesce(sum(n*dn_raw_materials_supply_percentage)*?*db_raw_material/dn_raw_material_supply_value,0))
 FROM groups JOIN trel_item_representation_for_standard_supply USING(fi_people) JOIN tkey_item ON id_item=fi_item
 WHERE fi_item NOT IN (SELECT fi_item FROM trel_market_x_item WHERE fi_market=?) GROUP BY fi_item ORDER BY fi_item`, m.id, m.need[0], m.need[1], m.need[2], m.need[3], m.need[4], m.id)
	if err != nil {
		return err
	}
	defer rows.Close()
	type standard struct {
		id                       int
		price, frequency, amount float64
	}
	var missing []standard
	for rows.Next() {
		var i standard
		if err := rows.Scan(&i.id, &i.price, &i.frequency, &i.amount); err != nil {
			return err
		}
		missing = append(missing, i)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, i := range missing {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO trel_market_x_item(fi_market,fi_item,dd_consumption,dd_sale_price,dd_buy_price,db_traditional) VALUES(?,?,?,?,?,?)`, m.id, i.id, i.amount/float64(m.population)/m.days, i.price, i.price, s.randomRoll() <= i.frequency); err != nil {
			return err
		}
	}
	return nil
}

func (i townItem) average(supply townValues, checkGood bool) float64 {
	var total, weighted float64
	for c, v := range i.value {
		if !checkGood || i.good[c] {
			total += v
			weighted += supply[c] * v
		}
	}
	if total == 0 || weighted == 0 {
		return 1
	}
	return weighted / total
}

func (m *townMarket) consume(i *townItem, amount float64) {
	amount = min(i.stored, amount)
	if amount <= 0 {
		return
	}
	i.stored = townRound(i.stored - amount)
	for c, v := range i.value {
		if i.good[c] && m.need[c] != 0 {
			// Supply_Level_Change multiplies the period need by days again (#52).
			m.supply[c] = max(0, m.supply[c]+amount*v/(m.days*m.need[c]))
		}
	}
}

// Habitation_Consumption_Update (4538). Keep the original snapshot through
// all passes: both goals and price limits compare with pre-consumption values.
func (s *simulation) townConsume(ctx context.Context, m *townMarket, items []townItem) error {
	seed := float64(s.tradeSeed() * (m.id%17 + 1))
	if len(items) == 0 {
		return fmt.Errorf("market of habitation #%d has no goods at all (i.e. no item slots)", m.id)
	}
	slices.SortFunc(items, func(a, b townItem) int {
		return cmp.Compare(math.Sin(float64(a.id)*seed), math.Sin(float64(b.id)*seed))
	})
	for j := range items {
		m.consume(&items[j], items[j].consumption*m.days)
	}
	for _, c := range [...]int{townFood, townManufactured, townRaw, townArms, townLuxury} {
		// #52: the deficit is sampled only once per category, not per item.
		deficit := (1 - m.supply[c]) * m.need[c]
		if deficit <= 0 {
			continue
		}
		for j := range items {
			i := &items[j]
			if i.category == c {
				m.consume(i, deficit/i.value[c])
			}
		}
	}
	low, high := .9*s.tradeVariation(.05), 1.1*s.tradeVariation(.05)
	if slices.Min(m.supply[:]) < low || slices.Max(m.supply[:]) > high {
		for j := range items {
			i := &items[j]
			weight := 3.
			if i.traditional {
				weight = 20
			}
			goal := (i.oldStored - i.stored) / (i.average(m.supply, true) * m.days)
			i.consumption = townRound((goal + i.consumption*(weight-1)) / weight * s.tradeVariation(.03))
		}
	}
	for j := range items {
		i := &items[j]
		c := i.category
		if i.consumption == 0 && s.random.Float64() < .333 && c >= 0 && m.need[c] > 0 {
			i.consumption = townRound(m.need[c] * .02 * s.tradeVariation(.03) / i.value[c])
		}
	}
	for j := range items {
		i := &items[j]
		oldLow, oldHigh := i.low, i.high
		if i.category >= 0 {
			s.townLimits(ctx, i, m.supply[i.category], m.days)
		}
		if i.stored != i.oldStored || i.consumption != i.oldConsumption || oldLow != i.low || oldHigh != i.high {
			if _, err := s.db.ExecContext(ctx, `UPDATE trel_market_x_item SET dd_amount_stored=?,dd_consumption=?,dd_minimum_limit=?,dd_maximum_limit=? WHERE fi_market=? AND fi_item=?`, i.stored, i.consumption, i.low, i.high, m.id, i.id); err != nil {
				return err
			}
		}
	}
	for j := range items {
		i := &items[j]
		if !i.traditional && townRound(i.capacity) == 0 && townRound(i.consumption) == 0 && townRound(i.stored) == 0 {
			if _, err := s.db.ExecContext(ctx, `DELETE FROM trel_market_x_item WHERE fi_market=? AND fi_item=?`, m.id, i.id); err != nil {
				return err
			}
			i.capacity = 0
		}
	}
	return nil
}

func (s *simulation) townLimits(ctx context.Context, i *townItem, supply, days float64) {
	used, goal := i.oldStored-i.stored, i.oldConsumption*days
	switch {
	case used < goal*.5*s.tradeVariation(.2) && supply < 1:
		if target := .8 * s.tradeVariation(.1); i.low < target {
			i.low = (i.low + target) / 2
			i.high = max(i.high, i.low*100)
		}
	case used > goal*2*s.tradeVariation(.2) && supply > 1:
		if target := .1 * s.tradeVariation(.1); i.low > target {
			i.low = (i.low + target) / 2
			i.high = min(i.high, i.low*1000)
		}
	default:
		// FF_Sell_Price_Inverse uses this approximation even for polynomials.
		inverse := func(factor float64) float64 {
			v := math.Pow(factor/i.d, -1/i.e)
			if i.d == 0 || i.e == 0 || math.IsInf(v, 0) || math.IsNaN(v) {
				s.record(ctx, true, "msim_economy: FF_Sell_Price_Inverse", "Invalid price function")
				return 0
			}
			return v
		}
		lo, hi := inverse(i.maxFactor), inverse(i.minFactor)
		if lo != i.low || hi != i.high {
			i.low = math.RoundToEven((9*i.low+lo)*100) / 1000
			i.high = math.RoundToEven((9*i.high+hi)*100) / 1000
		}
	}
}
