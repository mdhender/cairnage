// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
	"math"
)

// Characters_Estimated_Wealth (msim_day_end:916). Use the ownership
// indexes to find candidates, then keep all five inner joins, including
// zero-ID placeholders. A building matching several routes counts once.
func (s *simulation) characterWealth(ctx context.Context, id int) (float64, error) {
	const item = `(dl_amount+dn_fraction)*dn_item_condition*CASE WHEN db_money THEN dn_money_value ELSE dn_price END`
	var wealth float64
	err := s.db.QueryRowContext(ctx, `WITH titles AS (SELECT id_title FROM tkey_title WHERE fi_title_holder=?1),
 owned AS (SELECT id_building FROM tkey_building WHERE fi_personal_possession=?1 OR fi_titular_possession IN titles
 OR fi_habitation IN (SELECT id_habitation FROM tkey_habitation WHERE fi_current_ruler IN titles)
 OR fi_estate IN (SELECT id_estate FROM tkey_estate WHERE fi_current_ruler IN titles))
 SELECT (SELECT total(`+item+`) FROM trel_character_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_character=?1)
 + (SELECT total(`+item+`) FROM tkey_group JOIN trel_group_x_item ON id_group=fi_group JOIN tkey_item ON id_item=fi_item WHERE fi_leading_character=?1)
 + total((coalesce(bt.dd_standard_price,0)*b.dn_condition +
 (SELECT total(`+item+`) FROM trel_building_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_building=b.id_building))
 * CASE WHEN b.fi_personal_possession<>?1 AND t.fi_title_holder<>?1 THEN .25 ELSE 1 END)
 FROM tkey_building b JOIN tkey_title t ON t.id_title=b.fi_titular_possession
 JOIN tkey_habitation h ON h.id_habitation=b.fi_habitation JOIN tkey_estate e ON e.id_estate=b.fi_estate
 JOIN tkey_title ht ON ht.id_title=h.fi_current_ruler JOIN tkey_title et ON et.id_title=e.fi_current_ruler
 LEFT JOIN tfix_building_type bt ON bt.id_building_type=b.fi_building_type WHERE b.id_building IN owned`, id).Scan(&wealth)
	if err != nil {
		return 0, err
	}
	for _, kind := range []string{"estate", "habitation"} {
		ids, err := s.tradeRows(ctx, tradeID, `SELECT id_`+kind+` FROM tkey_`+kind+` JOIN tkey_title ON id_title=fi_current_ruler WHERE fi_title_holder=? ORDER BY 1`, id)
		if err != nil {
			return 0, err
		}
		for _, owner := range ids {
			value, err := s.worldProductivity(ctx, kind, owner)
			if err != nil {
				proc := "msim_economy: Estate_Productivity"
				if kind == "habitation" {
					proc = "msim_economy: Habitation_Productivity"
				} // #74
				s.record(ctx, true, proc, err.Error())
				continue
			}
			wealth += math.Round(value/10) * 10
		}
	}
	return math.Round(wealth*10) / 10, nil
}

// One day's production, valued at 2 per estate worker or 5 per town
// worker. Unlike running production, valuation never depletes supplies.
func (s *simulation) worldProductivity(ctx context.Context, kind string, id int) (float64, error) {
	const workers = `.5*(1+g.dn_grown_females+g.dn_grown_males)*u.dl_number_of_individuals*dn_manpower_factor*dn_productivity_factor*dn_productivity`
	query := `SELECT 2*dn_infrastructure*(` + workers + `),g.dn_morale,dn_food,dn_raw_materials,dn_manufactured_goods
 FROM tkey_estate JOIN tkey_rural_pop_group g ON g.fi_estate=id_estate JOIN trel_rural_pop_subgroup u USING(fi_estate)
 JOIN tfix_social_class ON id_social_class=u.fi_social_class JOIN tfix_profession_category ON id_profession_category=fi_standard_rural_profession
 JOIN tkey_race ON id_race=g.fi_race JOIN trel_people_x_profession_category p ON p.fi_people=g.fi_people AND p.fi_profession_category=id_profession_category
 WHERE id_estate=?`
	exponent := .125
	if kind == "habitation" {
		exponent = .25
		query = `SELECT 5*dd_infrastructure*(` + workers + `),g.dn_morale,coalesce(m.dn_food,1),coalesce(m.dn_raw_materials,1),coalesce(m.dn_manufactured_goods,1)
 FROM tkey_habitation JOIN tkey_urban_pop_group g ON g.fi_habitation=id_habitation JOIN trel_urban_pop_subgroup u ON u.fi_urban_pop_group=id_urban_pop_group
 JOIN tfix_profession_category ON id_profession_category=u.fi_profession_category JOIN tkey_race ON id_race=g.fi_race
 JOIN trel_people_x_profession_category p ON p.fi_people=g.fi_people AND p.fi_profession_category=id_profession_category
 LEFT JOIN tkey_market m ON m.fi_habitation=id_habitation WHERE id_habitation=?`
	}
	rows, err := s.db.QueryContext(ctx, query, id)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var value, food, raw, goods float64
	found := false
	for rows.Next() {
		var amount, morale float64
		if err := rows.Scan(&amount, &morale, &food, &raw, &goods); err != nil {
			return 0, err
		}
		found = true
		value += amount * math.Pow(morale/3, exponent)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if !found && kind == "estate" {
		return 0, fmt.Errorf("Recordset for estate #%d is empty. Productivity set to 0", id)
	}
	if food < .9 {
		value *= food
	}
	if materials := .6*raw + .4*goods; materials < .8 {
		value *= math.Sqrt(materials)
	}
	return value, nil
}
