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

func (p *supplyPerson) balance(ctx context.Context, kind, id int) float64 {
	if id <= 0 {
		return 0
	}
	owner := moneyOwner(kind)
	var total float64
	err := p.db.QueryRowContext(ctx, `SELECT total((dl_amount+dn_fraction)*dn_money_value) FROM trel_`+owner+`_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_`+owner+`=? AND db_money`, id).Scan(&total)
	p.warn(ctx, "Money_Owned_By", err)
	return total
}

// Report_Round with 1.2 digits rounds to steps of half a leading digit.
func mealPrice(price float64) float64 {
	if price <= 0 {
		return 0
	}
	step := math.Pow(10, math.Floor(math.Log10(price))) / 2
	return math.Round(price/step) * step
}

func (p *supplyPerson) tavern(ctx context.Context, need float64) (float64, error) {
	town := p.loc.town
	level, population := 1., 0
	large := false
	if town > 0 {
		// Under_Siege returns False (msim_military:47, #60).
		err := p.db.QueryRowContext(ctx, `SELECT coalesce(sum(dl_number_of_individuals),0),coalesce((SELECT dn_food FROM tkey_market WHERE fi_habitation=?1),.25) FROM tkey_urban_pop_group JOIN trel_urban_pop_subgroup ON fi_urban_pop_group=id_urban_pop_group JOIN tfix_profession_category ON id_profession_category=fi_profession_category WHERE fi_habitation=?1`, town).Scan(&population, &level)
		if err != nil {
			return need, err
		}
		large = float64(population) > 500*p.vary(.1)
	}
	rows, err := p.db.QueryContext(ctx, `SELECT id_building,coalesce(dn_entry_fee,0),dl_maximum_visitors FROM tkey_building JOIN tfix_building_type ON id_building_type=fi_building_type WHERE db_working AND db_public AND db_serve_food AND ((?1>0 AND fi_habitation=?1) OR (?1=0 AND fi_map=?2 AND fi_x_coord=?3 AND fi_y_coord=?4)) ORDER BY dn_reputation DESC,id_building`, town, p.loc.world, p.loc.x, p.loc.y)
	if err != nil {
		return need, err
	}
	defer rows.Close()
	type tavern struct {
		id            int
		fee, capacity float64
	}
	var inns []tavern
	for rows.Next() {
		var t tavern
		if err := rows.Scan(&t.id, &t.fee, &t.capacity); err != nil {
			return need, err
		}
		inns = append(inns, t)
	}
	if err := rows.Err(); err != nil {
		return need, err
	}
	if len(inns) == 0 && !large || town > 0 && level <= .2*p.vary(.5) {
		return need, nil
	}
	kind, id := restCharacter, p.id
	if p.soldier {
		kind, id = restGroup, p.group
	}
	balance := p.balance(ctx, kind, id)
	price := mealPrice(2 * need * p.price / level)
	var chosen tavern
	var stock foodStack
	if len(inns) > 0 {
		// Bell_Rnd(.25) and Random_Recordmove, then forward only.
		offset := 1 - math.Pow((p.random.Float64()+p.random.Float64())/2, math.Log2(1/.75))
		for _, inn := range inns[min(len(inns)-1, int(offset*float64(len(inns)))):] {
			if town == 0 {
				// Find_Main's nonzero status codes all pass the VBA If (#63).
				if p.days > 0 {
					p.days -= 5. / 1440
				}
				items, err := p.food(ctx, foodStore{"building", inn.id}, 2)
				if err != nil {
					return need, err
				}
				if len(items) == 0 || items[0].amount*items[0].condition <= 0 {
					continue
				}
				stock = items[0]
			}
			cost := price + float64(p.count)*inn.fee
			if float64(p.count) <= inn.capacity*p.vary(.1) && balance >= cost {
				chosen = inn
				price = cost
				break
			}
		}
	}
	if chosen.id == 0 && (!large || float64(p.count) > 50*p.vary(.2)) || balance < price {
		return need, nil
	}
	if ok, err := p.getMoney(ctx, kind, id, price); err != nil || !ok {
		return need, err
	}
	profit := 0.
	if chosen.id != 0 {
		profit = price
		if town > 0 {
			profit = chosen.fee + (price-chosen.fee)/2
		}
		if _, err := p.giveMoney(ctx, 5, chosen.id, profit); err != nil {
			return need, err
		}
	}
	p.note(ctx, fmt.Sprintf("Tavern meal for %g.", price), fmt.Sprintf("Mahlzeit für %g.", price))
	if town == 0 {
		served := min(need, stock.amount*stock.condition)
		return need - served, p.takeFood(ctx, foodStore{"building", chosen.id}, stock, served)
	}
	if _, err := p.db.ExecContext(ctx, `UPDATE tkey_market SET dd_trade_account=dd_trade_account+? WHERE fi_habitation=?`, price-profit, town); err != nil {
		return need, err
	}
	if population == 0 {
		return need, errors.New("division by zero adjusting tavern food supply")
	}
	if _, err := p.db.ExecContext(ctx, `UPDATE tkey_market SET dn_food=? WHERE fi_habitation=?`, level-need/float64(population), town); err != nil {
		return need, err
	}
	return 0, nil
}

func (p *supplyPerson) marketFood(ctx context.Context, want float64) (bool, error) {
	days := p.days
	if days <= 0 && days > -10./24 {
		days += 10. / 24
	}
	if days <= 0 {
		return false, nil
	}
	own := p.balance(ctx, restCharacter, p.id)
	loan := min(max(0, want*p.price-own), p.balance(ctx, restGroup, p.physicalGroup))
	if own+loan <= 0 {
		return false, nil
	}
	if loan > 0 {
		if _, err := p.getMoney(ctx, restGroup, p.physicalGroup, loan); err != nil {
			return false, err
		}
		if _, err := p.giveMoney(ctx, restCharacter, p.id, loan); err != nil {
			return false, err
		}
	}
	bought, err := p.buyFood(ctx, want, days)
	if loan > 0 {
		refund := min(loan, p.balance(ctx, restCharacter, p.id))
		if refund > 0 {
			_, debit := p.getMoney(ctx, restCharacter, p.id, refund)
			_, credit := p.giveMoney(ctx, restGroup, p.physicalGroup, refund)
			err = errors.Join(err, debit, credit)
		}
	}
	return bought, err
}

// Buy / Buy_Kernel for a single food slot, without a maximum price.
func (p *supplyPerson) buyFood(ctx context.Context, want, days float64) (bool, error) {
	skill := p.skill(ctx, 44)
	duration := 1. / 30 / max(1, skill)
	if days < duration {
		return false, nil
	}
	town := p.loc.town
	var period float64
	if err := p.db.QueryRowContext(ctx, `SELECT coalesce(dl_production_cycle,1) FROM tkey_Mystic_Realms_game WHERE id_game=?`, p.game).Scan(&period); err != nil {
		return false, err
	}
	m, items, err := p.tradeSupply(ctx, town, period)
	if err != nil || len(items) == 0 {
		return false, err
	}
	var food townItem
	for _, i := range items {
		if i.id == 2 {
			food = i
			break
		}
	}
	var price float64
	var divisible bool
	err = p.db.QueryRowContext(ctx, `SELECT dd_buy_price,db_divisible FROM trel_market_x_item JOIN tkey_item ON id_item=fi_item JOIN tkey_market ON fi_habitation=fi_market WHERE fi_market=? AND fi_item=2`, town).Scan(&price, &divisible)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	funds := p.balance(ctx, restCharacter, p.id)
	if p.loc.building > 0 && m.population > 0 {
		// Buy sends a carrier from buildings. Theft loses the advance before
		// any food is purchased and leaves the tavern fallback available.
		advance := min(funds, want*price)
		if advance > 45*p.vary(.25) {
			var criminals float64
			err := p.db.QueryRowContext(ctx, `SELECT total(dl_number_of_individuals) FROM tkey_urban_pop_group JOIN trel_urban_pop_subgroup ON id_urban_pop_group=fi_urban_pop_group WHERE fi_habitation=? AND fi_profession_category=4`, town).Scan(&criminals)
			if err != nil {
				return false, err
			}
			if p.random.Float64() < advance/45*criminals/float64(m.population) {
				_, err := p.getMoney(ctx, restCharacter, p.id, advance)
				p.note(ctx, "The carrier kept the money.", "Der Bote behielt das Geld.")
				return false, err
			}
		}
	}
	spent, amount := 0., 0.
	if food.stored > 0 && !food.money && price > 0 && funds > 0 {
		factor := .7 + .1*skill*p.vary(.15)
		price /= factor
		limit := 100.
		if p.price > 0 {
			limit /= p.price
		}
		for range int(min(want/limit, want)) + 1 {
			if price <= 0 || funds <= spent || amount >= want {
				break
			}
			n := min(want-amount, limit)
			if food.stored < want-amount {
				n = food.stored
			}
			n = min(n, (funds-spent)/price)
			if !divisible {
				n = math.Floor(n)
			}
			if n <= 0 {
				break
			}
			spent = min(funds, spent+n*price)
			amount += n
			food.stored -= n
			food.sale = p.tradePrice(ctx, &m, food, -n)
			price = food.sale * tradeFactor(food.average(m.supply, false), price) / factor
		}
		if spent > 0 {
			if _, err := p.db.ExecContext(ctx, `UPDATE tkey_market SET dd_trade_account=dd_trade_account+? WHERE fi_habitation=?`, spent, town); err != nil {
				return false, err
			}
			if _, err := p.db.ExecContext(ctx, `UPDATE trel_market_x_item SET dd_amount_stored=?,dd_buy_price=?,dd_sale_price=? WHERE fi_market=? AND fi_item=2`, food.stored, price*factor*p.tradeVariation(.05), food.sale*p.tradeVariation(.05), town); err != nil {
				return false, err
			}
			if p.loc.building > 0 {
				spent = min(funds, spent+math.Round(2.5*p.vary(.5))/10)
			}
			if _, err := p.getMoney(ctx, restCharacter, p.id, spent); err != nil {
				return false, err
			}
			if err := p.giveFood(ctx, "character", p.id, amount, food.condition); err != nil {
				return false, err
			}
			p.note(ctx, fmt.Sprintf("Bought %g food for %g.", amount, spent), fmt.Sprintf("%g Nahrung für %g gekauft.", amount, spent))
		}
	}
	_, err = p.db.ExecContext(ctx, `UPDATE tkey_character SET dn_time_left=? WHERE id_character=?`, p.days-duration*p.tradeVariation(.2), p.id)
	return amount > 0, err
}

// Buy_Food_In_Estate: only offers covering the entire request are considered;
// shortage of money, unlike shortage of inventory, permits a partial sale.
func (p *supplyPerson) estateFood(ctx context.Context, want float64) (bool, error) {
	own, skill := 0., 1.
	if !p.soldier {
		own = p.balance(ctx, restCharacter, p.id)
		skill = p.skill(ctx, 44)
	}
	group := p.balance(ctx, restGroup, p.physicalGroup)
	if own+group <= 1 {
		return false, nil
	}
	rows, err := p.db.QueryContext(ctx, `SELECT id_estate,dn_food,dd_food_storage,dn_food_consumption_factor,(SELECT total(dl_number_of_individuals) FROM trel_rural_pop_subgroup WHERE fi_estate=id_estate)
 FROM tkey_estate JOIN tkey_rural_pop_group ON fi_estate=id_estate JOIN tkey_race ON id_race=fi_race WHERE fi_map=? AND fi_x_coord=? AND fi_y_coord=? ORDER BY sin(id_estate*?),id_estate`, p.loc.world, p.loc.x, p.loc.y, p.tradeSeed())
	if err != nil {
		return false, err
	}
	defer rows.Close()
	type offer struct {
		id                           int
		level, stock, factor, people float64
	}
	var offers []offer
	for rows.Next() {
		var o offer
		if err := rows.Scan(&o.id, &o.level, &o.stock, &o.factor, &o.people); err != nil {
			return false, err
		}
		offers = append(offers, o)
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	for _, o := range offers {
		reserve, err := p.reserve(ctx, o.id)
		if err != nil {
			return false, err
		}
		stored := o.stock - reserve*.5*p.vary(.1)
		surplus := (o.level - 1) * o.factor * o.people
		if max(stored, surplus) < want || o.people < 100*p.vary(.1) || o.level < .4*p.vary(.25) {
			continue
		}
		unit := p.price / o.level * (1 + .4*p.vary(.5)) * max(.85, 1.5-.05*skill)
		if unit <= 0 {
			return false, errors.New("zero estate food price")
		}
		cost := min(own+group, want*unit)
		amount := cost / unit
		personal := min(own, cost)
		if personal > 0 {
			if _, err := p.getMoney(ctx, restCharacter, p.id, personal); err != nil {
				return false, err
			}
			if err := p.giveFood(ctx, "character", p.id, personal/unit, 1); err != nil {
				return false, err
			}
		}
		if cost > personal {
			if _, err := p.getMoney(ctx, restGroup, p.physicalGroup, cost-personal); err != nil {
				return false, err
			}
			if err := p.giveFood(ctx, "group", p.physicalGroup, (cost-personal)/unit, 1); err != nil {
				return false, err
			}
		}
		if stored > surplus {
			o.stock -= amount
		} else {
			o.level -= amount / (o.factor * o.people)
		}
		_, err = p.db.ExecContext(ctx, `UPDATE tkey_estate SET dd_trade_account=dd_trade_account+?,dd_food_storage=?,dn_food=? WHERE id_estate=?`, cost, o.stock, o.level, o.id)
		if err != nil {
			return false, err
		}
		p.note(ctx, fmt.Sprintf("Bought %g food at estate #%d for %g.", amount, o.id, cost), fmt.Sprintf("%g Nahrung auf Gut #%d für %g gekauft.", amount, o.id, cost))
		return true, nil
	}
	if len(offers) > 0 {
		p.note(ctx, "No estate could supply food.", "Kein Gut konnte Nahrung liefern.")
	}
	return false, nil
}
