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

// Item_Main_Supply_Category checks manufactured before luxury on ties.
const (
	estateArms = iota
	estateFood
	estateManufactured
	estateLuxury
	estateRaw
)

type estateSupply struct{ need, level [5]float64 }

type estateItem struct {
	id, category                          int
	value                                 [5]float64
	good                                  [5]bool
	agricultural, divisible, money        bool
	price, bulk, low, high, a, b, c, d, e float64
}

type estateRegion struct {
	*simulation
	region, world, season           int
	days, seasonDays, elapsed, area float64
	items                           map[int]*estateItem
	// ByRef outputs in Main_Production_and_Regional_Trade survive skipped assignments (#56).
	neutral, maximum, specialTax float64
}

type estate struct {
	*estateRegion
	id, x, y, zone, favorite, residence, specialID, people                                 int
	armsFirst, inKind, seasonal, areaFertility                                             bool
	weather, fertility, size, workable, yield, infrastructure, bonus, morale, productivity float64
	share, tax, base, specialBase, stored, specialStored, money                            float64
	food, special, foodTax                                                                 float64
	estateSupply
}

func (r *estateRegion) estateItem(ctx context.Context, id int) (*estateItem, error) {
	if i := r.items[id]; i != nil {
		return i, nil
	}
	i := &estateItem{id: id, category: -1}
	err := r.db.QueryRowContext(ctx, `SELECT dn_arms_supply_value,dn_food_supply_value,dn_manufactured_supply_value,dn_luxury_supply_value,dn_raw_material_supply_value,
 db_arms_good,db_food_good,db_manufactured_good,db_luxury_good,db_raw_material,db_agricultural_product,db_divisible,db_money,
 dn_price,dn_bulk,dn_min_price_factor,dn_max_price_factor,dn_pf_variable_a,dn_pf_variable_b,dn_pf_variable_c,dn_pf_variable_d,dn_pf_variable_e FROM tkey_item WHERE id_item=?`, id).
		Scan(&i.value[0], &i.value[1], &i.value[2], &i.value[3], &i.value[4], &i.good[0], &i.good[1], &i.good[2], &i.good[3], &i.good[4], &i.agricultural, &i.divisible, &i.money, &i.price, &i.bulk, &i.low, &i.high, &i.a, &i.b, &i.c, &i.d, &i.e)
	if err != nil {
		return nil, fmt.Errorf("item #%d: %w", id, err)
	}
	best := 0.0
	for c, v := range i.value {
		if i.good[c] && v > best {
			best = v
			i.category = c
		}
	}
	r.items[id] = i
	return i, nil
}

func (p *estateSupply) estateAdd(i *estateItem, amount, days float64) {
	for c, v := range i.value {
		if i.good[c] && days*p.need[c] != 0 {
			p.level[c] = max(0, p.level[c]+amount*v/(days*p.need[c]))
		}
	}
}

// Explicit Rnd draws, unlike Random_Roll, ignore the plane's chaos level.
func (r *estateRegion) estateVariation(v float64) float64 { return 1 - v + 2*v*r.random.Float64() }

// Main_Production_and_Regional_Trade, estate pass (msim_economy:1695–1850).
func (s *simulation) produceEstates(ctx context.Context, region, world int, wilderness bool, days float64) error {
	r := &estateRegion{simulation: s, region: region, world: world, days: days, items: make(map[int]*estateItem)}
	rows, err := s.db.QueryContext(ctx, `SELECT e.id_estate,e.fi_x_coord,e.fi_y_coord,e.fi_favorite_trading_habitation,e.fi_ruler_residence,e.fi_special_produce,e.db_arms_trade_priority,
 e.dn_size,e.dn_infrastructure,e.dn_special_produce_percentage,coalesce(e.dd_food_base,0),e.dd_special_produce_base,e.dd_food_storage,e.dd_special_produce_storage,e.dd_trade_account,
 a.fi_climate_zone,coalesce(a.dn_fertility,1),CASE WHEN t.db_use_weather_factor THEN a.dn_harvest_weather ELSE 1 END,
 coalesce(t.db_use_seasonal_productivity,0),coalesce(t.db_use_fertility_as_area_factor,0),coalesce(t.dn_hectars_workable,0),coalesce(t.dn_yield_per_hectar,1)
 FROM tkey_estate e JOIN tkey_area a ON a.fi_map=e.fi_map AND a.id_x_coord=e.fi_x_coord AND a.id_y_coord=e.fi_y_coord
 LEFT JOIN tfix_tillage_type t ON t.id_tillage_type=e.fi_tillage_type WHERE e.fi_map=? AND a.fi_region=? ORDER BY sin(e.id_estate*?),e.id_estate`, world, region, r.tradeSeed())
	if err != nil {
		return err
	}
	defer rows.Close()
	var estates []*estate
	for rows.Next() {
		e := &estate{estateRegion: r}
		if err := rows.Scan(&e.id, &e.x, &e.y, &e.favorite, &e.residence, &e.specialID, &e.armsFirst, &e.size, &e.infrastructure, &e.share, &e.base, &e.specialBase, &e.stored, &e.specialStored, &e.money, &e.zone, &e.fertility, &e.weather, &e.seasonal, &e.areaFertility, &e.workable, &e.yield); err != nil {
			return err
		}
		estates = append(estates, e)
	}
	if rows.Err() != nil || len(estates) == 0 {
		return rows.Err()
	}
	var year, start int
	err = s.db.QueryRowContext(ctx, `SELECT coalesce((SELECT sum(di_number_of_days) FROM tfix_month WHERE id_month>0),0),coalesce((SELECT dl_scenario_starting_day FROM tkey_Mystic_Realms_scenario WHERE id_scenario=?),1),coalesce((SELECT dn_area_size*dn_area_size*100 FROM tkey_map WHERE id_map=?),0)`, s.scenario, world).Scan(&year, &start, &r.area)
	if err != nil {
		return err
	}
	if year > 0 {
		day := (s.date + start - 1) % year
		if day == 0 {
			day = year
		}
		r.seasonDays = float64(year) / 12
		r.season = (day-1)*12/year + 1
		r.elapsed = float64(day) - float64(r.season-1)*r.seasonDays
	}
	for _, e := range estates {
		if err := e.estateProduce(ctx, wilderness); err != nil {
			return fmt.Errorf("estate #%d: %w", e.id, err)
		}
	}
	return nil
}

// Estate_Supply_Data and Estate_Productivity. Missing productivity joins must
// not remove mouths from consumption. Children and elderly both count half.
func (e *estate) estatePopulation(ctx context.Context) error {
	err := e.db.QueryRowContext(ctx, `SELECT fi_people,dn_morale,min(1,max(0,dn_tax_rate)),db_pay_with_produce FROM tkey_rural_pop_group WHERE fi_estate=?`, e.id).Scan(&e.people, &e.morale, &e.tax, &e.inKind)
	if err != nil {
		return err
	}
	var productivity sql.NullFloat64
	var groups int
	err = e.db.QueryRowContext(ctx, `WITH population AS (SELECT .5*(1+g.dn_grown_females+g.dn_grown_males)*u.dl_number_of_individuals AS workers,
 p.*,CASE WHEN g.fi_race>0 THEN coalesce(r.dn_food_consumption_factor,1) ELSE 1 END AS raceFood,r.dn_manpower_factor,m.dn_productivity_factor
 FROM tkey_rural_pop_group g JOIN trel_rural_pop_subgroup u USING(fi_estate) JOIN tfix_social_class c ON c.id_social_class=u.fi_social_class
 JOIN tfix_profession_category p ON p.id_profession_category=c.fi_standard_rural_profession LEFT JOIN tkey_race r ON r.id_race=g.fi_race
 LEFT JOIN trel_people_x_profession_category m ON m.fi_people=g.fi_people AND m.fi_profession_category=p.id_profession_category WHERE g.fi_estate=?)
 SELECT total(workers*dn_arms_consumption),total(workers*dn_food_consumption*raceFood),total(workers*dn_manufactured_consumption),total(workers*dn_luxury_consumption),total(workers*dn_raw_material_consumption),sum(workers*dn_manpower_factor*dn_productivity_factor*dn_productivity),count(*) FROM population`, e.id).
		Scan(&e.need[0], &e.need[1], &e.need[2], &e.need[3], &e.need[4], &productivity, &groups)
	if err != nil {
		return err
	}
	if !productivity.Valid {
		e.record(ctx, true, "msim_economy: Estate_Productivity", fmt.Sprintf("Recordset for estate #%d is empty. Productivity set to 0", e.id))
	}
	if groups == 0 {
		e.record(ctx, true, "msim_economy: Estate_Supply_Data", "rs_need is empty.")
		return nil
	}
	err = e.db.QueryRowContext(ctx, `SELECT dn_arms,dn_food,dn_manufactured_goods,dn_luxury_goods,dn_raw_materials FROM tkey_estate WHERE id_estate=?`, e.id).Scan(&e.level[0], &e.level[1], &e.level[2], &e.level[3], &e.level[4])
	if err != nil {
		return err
	}
	e.productivity = productivity.Float64 * e.infrastructure * math.Pow(e.morale/3, .125)
	if e.level[estateFood] < .9 {
		e.productivity *= e.level[estateFood]
	}
	if materials := .6*e.level[estateRaw] + .4*e.level[estateManufactured]; materials < .8 {
		e.productivity *= math.Sqrt(materials)
	}
	for c, l := range e.level {
		if c == estateFood || l <= 1 {
			e.level[c] = max(0, l-1)
		} else {
			// Market_Supply_Reduction draws a variation but subtracts zero (#53).
			e.random.Float64()
		}
	}
	return nil
}

func (e *estate) estateAdvancements(ctx context.Context) error {
	rows, err := e.db.QueryContext(ctx, `SELECT dn_agricultural_workarea_factor,dn_agricultural_yield_factor,dn_rural_infrastructure_max_bonus FROM tfix_advancement WHERE id_advancement IN (
 SELECT fi_advancement FROM trel_advancement_x_civilization WHERE db_necessary AND fi_civilization=coalesce((SELECT fi_civilization FROM tkey_people WHERE id_people=?1),0)
 UNION SELECT fi_advancement FROM trel_people_x_advancement WHERE fi_people=?1 UNION SELECT fi_advancement FROM trel_region_x_advancement WHERE fi_region=?2) ORDER BY id_advancement`, e.people, e.region)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var work, yield, bonus float64
		if err := rows.Scan(&work, &yield, &bonus); err != nil {
			return err
		}
		e.workable *= work
		e.yield *= yield
		e.bonus += bonus
	}
	return rows.Err()
}

type estateClimate struct {
	growth   [13]float64
	end      int
	shortage bool
}

func (e *estate) estateHarvest(ctx context.Context, food *estateItem) (estateClimate, error) {
	var climate estateClimate
	rows, err := e.db.QueryContext(ctx, `SELECT fi_season,coalesce(dn_growth_factor,1) FROM trel_climate_zone_x_season WHERE fi_climate_zone=? ORDER BY fi_season`, e.zone)
	if err != nil {
		return climate, err
	}
	defer rows.Close()
	sum, count, season, previous := 0., 0., 1., 1.
	for rows.Next() {
		var n int
		var growth float64
		if err := rows.Scan(&n, &growth); err != nil {
			return climate, err
		}
		sum += growth
		count++
		if e.seasonal && n == e.season {
			season = growth
		}
		if n > 0 && n <= 12 {
			climate.growth[n] = growth
			climate.shortage = climate.shortage || growth < 1
			if climate.end == 0 && previous < 1 && growth >= 1 {
				climate.end = n - 1
			}
			previous = growth
		}
	}
	if err := rows.Err(); err != nil {
		return climate, err
	}
	harvests := 1.
	if e.seasonal && count > 0 {
		harvests = max(1, sum/count)
	}
	area := e.area * e.size
	if e.areaFertility {
		area *= math.Sqrt(e.fertility)
	}
	ground := min(area, e.productivity*(1-e.share)*e.workable/math.Sqrt(harvests))
	if e.weather*season == 0 || food.value[estateFood] == 0 {
		e.record(ctx, true, "msim_economy: Estate_Food_Production", "Division by zero")
		return climate, nil
	}
	e.maximum = ground * e.yield * math.Sqrt(e.fertility)
	e.neutral = min(e.base, e.maximum) / food.value[estateFood]
	e.food = e.weather * season * e.neutral * e.days
	return climate, nil
}

// Estate_Food_Reserve_Needed: project the rest of this season and all
// subsequent seasons through the first shortage end, wrapping the year.
func (e *estate) estateReserve(c estateClimate) float64 {
	if !c.shortage || e.season == 0 {
		return 0
	}
	end := c.end
	if end < e.season {
		end += 12
	}
	deficit := 0.
	days := e.seasonDays - e.elapsed
	for n := e.season; n <= end; n++ {
		deficit += days * (e.need[estateFood] - e.neutral*c.growth[(n-1)%12+1])
		days = e.seasonDays
	}
	return max(0, deficit)
}

func (e *estate) estateSpecial(ctx context.Context, i, food *estateItem) {
	numerator, denominator := e.share*e.productivity*.55, i.price
	if i.agricultural {
		total := 0.
		for _, v := range i.value {
			total += v
		}
		numerator = e.food * food.value[estateFood] * e.share
		denominator = total * (1 - e.share)
	}
	if denominator == 0 {
		e.record(ctx, true, "msim_economy: Estate_Special_Production", "Division by zero")
	} else {
		e.special = min(e.specialBase, numerator/denominator) * e.estateVariation(.15) * e.days
	}
	if e.tax > 0 && e.special > 0 && e.estatePay(ctx, i.id, e.special*e.tax, e.inKind) {
		if !e.inKind {
			e.specialTax = e.special * e.tax
		}
		e.special *= 1 - e.tax
	}
	e.special += max(0, e.specialStored)
	if c := i.category; c >= 0 && e.special > 0 && e.level[c] < 1 {
		used := min(e.special, (1-e.level[c])*e.need[c]/i.value[c])
		e.special -= used
		e.estateAdd(i, used, e.days)
	}
}

func (e *estate) estateNeedsTrade() bool {
	for _, c := range []int{estateFood, estateRaw, estateManufactured, estateArms, estateLuxury} {
		if e.level[c] < [5]float64{.5, .9, .8, .5, .8}[c]*e.estateVariation(.1) {
			return true
		}
	}
	return false
}

func (e *estate) estateProduce(ctx context.Context, wilderness bool) error {
	if err := e.estatePopulation(ctx); errors.Is(err, sql.ErrNoRows) {
		e.record(ctx, true, "msim_economy: Main_Production_and_Regional_Trade", fmt.Sprintf("Estate #%d has no population!", e.id))
		return nil
	} else if err != nil {
		return err
	}
	if err := e.estateAdvancements(ctx); err != nil {
		return err
	}
	food, err := e.estateItem(ctx, 2)
	if err != nil {
		return err
	}
	climate, err := e.estateHarvest(ctx, food)
	if err != nil {
		return err
	}
	if e.tax > 0 && e.estatePay(ctx, 2, e.food*e.tax, e.inKind) {
		if !e.inKind {
			e.foodTax = e.food * e.tax
		}
		e.food *= 1 - e.tax
		e.neutral *= 1 - e.tax
	}
	e.food += max(0, e.stored)
	e.estateAdd(food, e.food, e.days)
	if e.specialID > 0 {
		i, err := e.estateItem(ctx, e.specialID)
		if err != nil {
			return err
		}
		e.estateSpecial(ctx, i, food)
	} else {
		e.specialTax = 0
	}
	reserve := 0.
	if !wilderness {
		e.food = 0
		if e.level[estateFood] > 1 {
			if food.value[estateFood] == 0 {
				return errors.New("zero food supply value")
			}
			e.food = e.days * (e.level[estateFood] - 1) * e.need[estateFood] / food.value[estateFood]
			e.level[estateFood] = 1
		}
		reserve = e.estateReserve(climate)
		e.food -= reserve
		if e.estateNeedsTrade() || e.foodTax > 0 || e.specialTax > 0 {
			if err := e.estateTrade(ctx); err != nil {
				e.record(ctx, true, "msim_economy: Estate_To_Habitation_Trade", err.Error())
			}
		}
	}
	if e.foodTax > 0 && !e.estatePay(ctx, 2, e.foodTax, true) {
		e.food += e.foodTax
	}
	if e.food < 0 {
		reserve += e.food
	} else if e.food > 0 {
		if e.days*e.need[estateFood] == 0 {
			return errors.New("zero food need")
		}
		e.level[estateFood] += e.food * food.value[estateFood] / (e.days * e.need[estateFood])
	}
	if e.specialTax > 0 {
		if e.estatePay(ctx, e.specialID, e.specialTax, true) {
			e.specialTax = 0
		} else {
			e.special += e.specialTax
		}
	}
	// Only positive remainders overwrite storage (#56).
	if e.special <= 0 {
		e.special = e.specialStored
	}
	_, err = e.db.ExecContext(ctx, `UPDATE tkey_estate SET dd_trade_account=?,dd_special_produce_storage=?,dd_food_storage=? WHERE id_estate=? AND (dd_trade_account<>? OR dd_special_produce_storage<>? OR dd_food_storage<>?)`, e.money, e.special, reserve, e.id, e.money, e.special, reserve)
	if err != nil {
		return err
	}
	_, err = e.db.ExecContext(ctx, `UPDATE tkey_estate SET dn_arms=?,dn_food=?,dn_manufactured_goods=?,dn_luxury_goods=?,dn_raw_materials=? WHERE id_estate=?`, e.level[0], e.level[1], e.level[2], e.level[3], e.level[4], e.id)
	if err != nil || e.residence <= 0 {
		return err
	}
	return e.estateResidence(ctx)
}

func (p *estateSupply) estateFull(target float64) bool { return slices.Min(p.level[:]) >= target }
