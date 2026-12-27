// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
)

// Item_Main_Supply_Category breaks ties in this order (msim_economy:6409).
const (
	townArms = iota
	townFood
	townManufactured
	townLuxury
	townRaw
)

type townValues [5]float64

type townMarket struct {
	id, population, residence int
	days, productivity        float64
	need, supply, tax         townValues
}

type townItem struct {
	id, category                                        int
	money, traditional                                  bool
	good                                                [5]bool
	value                                               townValues
	stored, consumption, capacity, condition, produced  float64
	oldStored, oldConsumption                           float64
	sale, price, local, low, high, minFactor, maxFactor float64
	a, b, c, d, e                                       float64
}

func townRound(n float64) float64 { return math.RoundToEven(n*1e6) / 1e6 }

// Main_Production_and_Regional_Trade, habitations part 1 (msim_economy:1666).
func (s *simulation) produceTowns(ctx context.Context, region, world, seed int, days float64) error {
	ids, err := s.tradeRows(ctx, tradeID, `SELECT id_habitation FROM tkey_habitation JOIN tkey_market ON fi_habitation=id_habitation
		WHERE fi_map=? AND fi_region=? ORDER BY sin(id_habitation*?),id_habitation`, world, region, seed)
	if err != nil {
		return err
	}
	for _, id := range ids {
		m, err := s.townData(ctx, id, days, true)
		if err != nil {
			return err
		}
		if m.population <= 0 {
			continue
		}
		if err := s.townStandard(ctx, m); err != nil {
			s.record(ctx, true, "msim_economy: Habitation_Standard_Consumption_Creation", err.Error())
		}
		for c, v := range m.supply {
			// #53: d_subtract starts at zero so Min(log term,d_subtract-1)=-1.
			if c != townFood && v > 1 {
				s.random.Float64()
				continue
			}
			m.supply[c] = max(0, v-1)
		}
		items, err := s.townItems(ctx, id)
		if err != nil {
			return err
		}
		if err := s.townConsume(ctx, &m, items); err != nil {
			s.record(ctx, true, "msim_economy: Habitation_Consumption_Update", err.Error())
			items, err = s.townItems(ctx, id)
			if err != nil {
				return err
			}
		}
		v := m.supply
		if _, err := s.db.ExecContext(ctx, `UPDATE tkey_market SET dn_arms=?,dn_food=?,dn_manufactured_goods=?,dn_luxury_goods=?,dn_raw_materials=? WHERE fi_habitation=?`, v[0], v[1], v[2], v[3], v[4], id); err != nil {
			return err
		}
		if err := s.townProduce(ctx, m, items); err != nil {
			s.record(ctx, true, "msim_economy: Habitation_Production", err.Error())
		}
	}
	return ctx.Err()
}

// Habitation_Inhabitant_Totals counts even professions without a people mapping.
// The inner joins for need, tax and productivity are identical (3793–4095).
func (s *simulation) townData(ctx context.Context, id int, days float64, stored bool) (townMarket, error) {
	m := townMarket{id: id, days: days}
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(sum(dl_number_of_individuals),0) FROM tkey_habitation
 JOIN tkey_urban_pop_group ON fi_habitation=id_habitation JOIN trel_urban_pop_subgroup ON fi_urban_pop_group=id_urban_pop_group
 JOIN tfix_profession_category ON id_profession_category=fi_profession_category WHERE id_habitation=?`, id).Scan(&m.population)
	if err != nil || m.population <= 0 {
		return m, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT (.5*dn_children+.5*(1-dn_children-dn_grown_females-dn_grown_males)+dn_grown_females+dn_grown_males)*dl_number_of_individuals,
 dn_income_factor,dn_tax_rate,dn_arms_consumption,dn_food_consumption_factor*dn_food_consumption,dn_manufactured_consumption,dn_luxury_consumption,dn_raw_material_consumption,
 dn_manpower_factor*dn_productivity_factor*dn_productivity,dn_morale,dd_infrastructure,coalesce(fi_ruler_residence,0)
 FROM tkey_habitation JOIN tkey_urban_pop_group g ON fi_habitation=id_habitation JOIN tkey_race ON id_race=g.fi_race
 JOIN trel_urban_pop_subgroup u ON fi_urban_pop_group=id_urban_pop_group JOIN tfix_profession_category ON id_profession_category=u.fi_profession_category
 JOIN trel_people_x_profession_category p ON p.fi_people=g.fi_people AND p.fi_profession_category=u.fi_profession_category
 WHERE id_habitation=? ORDER BY id_urban_pop_group,id_profession_category`, id)
	if err != nil {
		return m, err
	}
	defer rows.Close()
	var found bool
	for rows.Next() {
		var active, income, rate, work, morale, infra float64
		var n townValues
		if err := rows.Scan(&active, &income, &rate, &n[0], &n[1], &n[2], &n[3], &n[4], &work, &morale, &infra, &m.residence); err != nil {
			return m, err
		}
		found = true
		for c, v := range n {
			daily := active * v * income
			m.need[c] += daily
			m.tax[c] += daily * rate
		}
		m.productivity += active * work * math.Pow(morale/3, .25) * infra
	}
	if err := rows.Err(); err != nil {
		return m, err
	}
	if !found {
		s.record(ctx, true, "msim_economy: Habitation_Supply_Data", "rs_need is empty.")
		return m, nil
	}
	m.productivity *= days
	for c, n := range m.need {
		m.need[c] *= days
		if n != 0 {
			m.tax[c] = townRound(m.tax[c] / n)
		}
	}
	if stored {
		v := &m.supply
		err = s.db.QueryRowContext(ctx, `SELECT dn_arms,dn_food,dn_manufactured_goods,dn_luxury_goods,dn_raw_materials FROM tkey_market WHERE fi_habitation=?`, id).Scan(&v[0], &v[1], &v[2], &v[3], &v[4])
	}
	return m, err
}

func (s *simulation) townItems(ctx context.Context, id int) ([]townItem, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT fi_item,db_money,db_traditional,db_arms_good,db_food_good,db_manufactured_good,db_luxury_good,db_raw_material,
 dn_arms_supply_value,dn_food_supply_value,dn_manufactured_supply_value,dn_luxury_supply_value,dn_raw_material_supply_value,
 dd_amount_stored,dd_consumption,dd_production_capacity,dn_item_condition,dd_sale_price,dn_price,coalesce(dn_local_price_factor,1),
 coalesce(dd_minimum_limit,.1),coalesce(dd_maximum_limit,10),dn_min_price_factor,dn_max_price_factor,
 dn_pf_variable_a,dn_pf_variable_b,dn_pf_variable_c,dn_pf_variable_d,dn_pf_variable_e
 FROM trel_market_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_market=? ORDER BY fi_item`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []townItem
	for rows.Next() {
		var i townItem
		g, v := &i.good, &i.value
		if err := rows.Scan(&i.id, &i.money, &i.traditional, &g[0], &g[1], &g[2], &g[3], &g[4], &v[0], &v[1], &v[2], &v[3], &v[4], &i.stored, &i.consumption, &i.capacity, &i.condition, &i.sale, &i.price, &i.local, &i.low, &i.high, &i.minFactor, &i.maxFactor, &i.a, &i.b, &i.c, &i.d, &i.e); err != nil {
			return nil, err
		}
		i.oldStored, i.oldConsumption = i.stored, i.consumption
		i.category = -1
		var best float64
		for c, val := range v {
			if g[c] && val > best {
				best, i.category = val, c
			}
		}
		items = append(items, i)
	}
	return items, rows.Err()
}

// Habitation_Production (4910). Under_Siege and Under_Blockade are both
// empty functions returning False in msim_military:47–55.
func (s *simulation) townProduce(ctx context.Context, m townMarket, items []townItem) error {
	seed := float64(s.tradeSeed())
	key := func(i townItem) float64 { return math.Sin(float64(m.id) / 100 * (float64(i.id) / 100) * seed) }
	slices.SortFunc(items, func(a, b townItem) int { return cmp.Compare(key(a), key(b)) })
	if len(items) == 0 {
		return errors.New("no current market item")
	}
	work := m.productivity
	if m.supply[townFood] < .9 {
		work *= m.supply[townFood]
	}
	if materials := .6*m.supply[townRaw] + .4*m.supply[townManufactured]; materials < .8 {
		work *= math.Sqrt(materials)
	}
	var total, taxes float64
	for _, n := range m.need {
		total += n
	}
	for proportional := true; work > 0; proportional = false {
		if err := ctx.Err(); err != nil {
			return err
		}
		full := true
		order := [...]int{townFood, townManufactured, townRaw, townArms, townLuxury}
		for k := range order {
			if k == 3 && s.random.Float64() < .5 {
				order[3], order[4] = townLuxury, townArms
			}
			if work <= 0 {
				continue
			}
			c := order[k]
			budget := work
			if proportional {
				if total == 0 {
					return errors.New("division by zero in category need")
				}
				budget *= m.need[c] / total
				if m.supply[c] != 0 {
					budget = min(work, budget/m.supply[c])
				}
			}
			left := budget
			for j := range items {
				if left <= 0 {
					break
				}
				i := &items[j]
				if i.category != c || i.capacity <= 0 {
					continue
				}
				if i.price <= 0 {
					s.record(ctx, true, "msim_economy: Habitation_Production_For_Category", fmt.Sprintf("Item #%d has no price! Therefore nothing was produced of this item.", i.id))
					continue
				}
				const value = .5 * 1.2
				gross := left * value * min(1, .5+s.random.Float64()) / i.price
				// #50: tax before the capacity cap, even on a saturated item.
				taxes += gross * m.tax[c] * i.sale
				amount := gross * (1 - m.tax[c])
				if available := i.capacity*m.days - i.produced; amount >= available {
					amount = available
				} else {
					full = false
				}
				if amount > 0 {
					i.condition = newItemCondition(i.stored, i.condition, amount, 1)
					i.stored += amount * (.9 + .2*s.random.Float64()) // Rnd, not Random_Roll
				}
				left -= amount * i.price / value
				i.produced += amount
			}
			work -= budget - max(0, left)
		}
		work = townRound(work)
		if full {
			break
		}
	}
	for _, i := range items {
		if i.capacity > 0 {
			if _, err := s.db.ExecContext(ctx, `UPDATE trel_market_x_item SET dd_amount_stored=?,dn_item_condition=? WHERE fi_market=? AND fi_item=?`, townRound(i.stored), i.condition, m.id, i.id); err != nil {
				return err
			}
		}
	}
	if taxes > 0 {
		return s.townTaxes(ctx, m, taxes)
	}
	return nil
}

// Pay_Taxes (6457) gives shillings to the ruler's building. Give_Item_To
// (mstd_item_and_possession_list:664) merges condition and carries fractions.
func (s *simulation) townTaxes(ctx context.Context, m townMarket, amount float64) error {
	if m.residence > 0 && s.giveResidenceItem(ctx, m.residence, 1, amount) {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE tkey_market SET dd_trade_account=dd_trade_account+? WHERE fi_habitation=?`, amount, m.id)
	return err
}
