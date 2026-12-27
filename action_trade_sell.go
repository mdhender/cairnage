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

// Sell_Kernel results (msim_economy:242-251). ci_SELL_KERNEL_ERROR equals
// ci_SELL_KERNEL_STILL_SELLING, so an error matches no case in Sell.
const (
	sellError = iota
	sellPriceTooLow
	sellCapacity
	sellCapacityNothing
	sellNoMoney
	sellNoMoneyNothing
	sellPriceTooLowNothing
	sellIsMoney
	sellAllSold
)

const sellMinimum = 20. / 600 // cd_SELL_MINIMUM_TIME_TO_SELL, 20 work minutes

// Get_Possession_List and Cvt_Recordset_to_Possession_List
// (mstd_item_and_possession_list:288,388): amount and condition by item.
func (s *simulation) marketPossessions(ctx context.Context, kind, id int) (map[int][2]float64, error) {
	owner := marketOwner(kind)
	rows, err := s.db.QueryContext(ctx, `SELECT fi_item,coalesce(dl_amount,0),coalesce(dn_fraction,0),coalesce(dn_item_condition,1) FROM trel_`+owner+`_x_item WHERE fi_`+owner+`=? AND fi_item>0`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := map[int][2]float64{}
	for rows.Next() {
		var item int
		var whole, frac, condition float64
		if err := rows.Scan(&item, &whole, &frac, &condition); err != nil {
			return nil, err
		}
		amount := frac
		if whole != 0 || frac >= .1 {
			amount = math.RoundToEven((whole+frac)*1e6) / 1e6 // Round(..., gci_SNG_EXACT)
		}
		list[item] = [2]float64{amount, condition}
	}
	return list, rows.Err()
}

// myr_SELL (morg_player_order_code:6356-6470) and Sell (msim_economy:5815-6060).
func (s *simulation) marketSell(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	if err := s.marketPreflight(ctx, r, people); err != nil {
		return r, err
	}
	// Fill the possession list (6436-6448). Add_to_Possession_List merges a
	// repeated item, but the minimum price goes to the last slot (#92).
	rest := args[1:]
	var slots []marketSlot
	for i := 0; i < len(rest); i += 3 {
		amount := optionalFloat(rest, i, -1)
		if i+1 >= len(rest) {
			continue
		}
		item, err := s.marketItem(ctx, o, rest[i+1])
		if err != nil {
			return r, err
		}
		slots, _ = marketAdd(slots, item, amount)
		slots[len(slots)-1].limit = optionalFloat(rest, i+2, 0)
	}
	if err := s.marketEffects(ctx, slots); err != nil {
		return r, err
	}
	// Preparation_Days_Over with a zero threshold returns today's time as
	// d_time; Sell reduces d_days by reference.
	start := gobTimeLeft(people)
	_, _, today := preparationOver(&r, start, 0)
	days := start
	finish := func() (orderResult, error) {
		return r, s.reduceTime(ctx, people, today-days, start, r.status)
	}
	n, err := s.marketNames(ctx, r.actor, people)
	if err != nil {
		return r, err
	}
	place, err := s.marketPlace(ctx, r.actor, gobHabitation, gobDungeon)
	if err != nil {
		return r, err
	}
	if ok, err := s.marketEnsure(ctx, o, &r, people, n, place, []int{gobHabitation}, [2]string{}, true, true); err != nil || !ok {
		return r, err
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return r, err
	}
	his, seine := n.hisEn, n.hisDe
	if n.group {
		his, seine = "their", "ihre"
	}
	if err := s.orderText(ctx, o, &r, []int{627, 622}[int(s.random.Float64()*2)], []any{date, n.theEn, his}, []any{datum, n.theDe, seine}); err != nil {
		return r, err
	}
	// The price list always matches the slots, so text 624 is unreachable.
	// Without slots, UBound fails on the unallocated arrays before text 610
	// and Sell_Err returns 0 (#111).
	if len(slots) == 0 {
		s.record(ctx, true, "msim_economy: sell", "Subscript out of range")
		r.status = 0
		return finish()
	}
	var market bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_market WHERE fi_habitation=?)`, place.id).Scan(&market); err != nil {
		return r, err
	}
	if !market {
		r.status = 5
		if err := s.orderText(ctx, o, &r, 632, []any{place.en, n.heEn}, []any{place.de, n.heDe}); err != nil {
			return r, err
		}
		return finish()
	}
	if err := s.orderText(ctx, o, &r, 633, []any{n.heEn}, []any{n.heDe}); err != nil {
		return r, err
	}
	skill, err := s.marketGroupSkill(ctx, people, marketTrading, false)
	if err != nil {
		return r, err
	}
	if days < sellMinimum*float64(len(slots))/max(skill, 1) {
		r.userError = 1
		if err := s.orderText(ctx, o, &r, 620, []any{n.heEn}, []any{n.heDe}); err != nil {
			return r, err
		}
		return finish()
	}
	var cycle float64
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(dl_production_cycle,1) FROM tkey_Mystic_Realms_game WHERE id_game=?`, s.game).Scan(&cycle); err != nil {
		return r, err
	}
	// Habitation_Market_Capacity_Left with Economic_Period_Days.
	m, err := s.tradeMarket(ctx, place.id, cycle)
	if err != nil {
		return r, err
	}
	capacity := m.capacity
	owned, err := s.marketPossessions(ctx, r.actor.kind, r.actor.id)
	if err != nil {
		return r, err
	}
	var allSold, noCapacity, noCapacityNothing, noMoney, noMoneyNothing, tooLow, tooLowNothing, notOwned []marketSlot
	var allSoldEarned, noCapacityEarned, noMoneyEarned, tooLowEarned []float64
	var sum float64
	exceeded := false
	for l, slot := range slots {
		have := owned[slot.item]
		amount := have[0]
		if slot.amount >= 0 {
			amount = min(slot.amount, have[0])
		}
		if amount == 0 {
			notOwned = append(notOwned, marketSlot{item: slot.item, amount: 2})
			continue
		}
		// The ninth argument fills Sell_Kernel's d_days (#88).
		code, sold, earned, err := s.marketSellKernel(ctx, place.id, slot.item, amount, slot.limit, &capacity, skill, have[1], cycle)
		if err != nil {
			return r, err
		}
		got := marketSlot{item: slot.item, amount: sold, condition: 1}
		switch code {
		case sellAllSold:
			allSold, allSoldEarned = append(allSold, got), append(allSoldEarned, earned)
		case sellCapacity:
			noCapacity, noCapacityEarned = append(noCapacity, got), append(noCapacityEarned, earned)
		case sellCapacityNothing:
			noCapacityNothing = append(noCapacityNothing, marketSlot{item: slot.item, amount: 2})
		case sellNoMoney:
			// The earnings go to d_money_earned_all_sold(UBound(pol_no_capacity))
			// (#89); an invalid index ends Sell through Sell_Err with 0.
			noMoney = append(noMoney, got)
			noMoneyEarned = append(noMoneyEarned, 0)
			index := len(noCapacity) - 1
			if index < 0 || index >= len(allSoldEarned) {
				s.record(ctx, true, "msim_economy: sell", "Subscript out of range")
				r.status = 0
				return finish()
			}
			allSoldEarned[index] = earned
		case sellNoMoneyNothing:
			noMoneyNothing = append(noMoneyNothing, marketSlot{item: slot.item, amount: 2})
		case sellPriceTooLow:
			tooLow, tooLowEarned = append(tooLow, got), append(tooLowEarned, earned)
		case sellPriceTooLowNothing:
			tooLowNothing = append(tooLowNothing, got)
		case sellIsMoney:
			name, german, err := s.marketItemName(ctx, slot.item, true)
			if err != nil {
				return r, err
			}
			if err := s.orderText(ctx, o, &r, 685, []any{n.heEn, name}, []any{n.heDe, german}); err != nil {
				return r, err
			}
		}
		sum += earned
		days -= sellMinimum * randomVariation(.2, s.randomRoll()) / max(skill, 1)
		if days < sellMinimum/max(skill, 1) && l < len(slots)-1 {
			exceeded = true
			break
		}
	}
	r.status = 5
	if sum > 0 {
		r.status = 7
		if _, err := s.giveMoney(ctx, r.actor.kind, r.actor.id, sum); err != nil {
			return r, err
		}
	}
	counter := 0
	// Sell_Sold_Limited_Amount (6064) downgrades full success for every
	// list, including pol_all_sold (#90).
	limited := func(list []marketSlot, earned []float64, first, second int) error {
		if len(list) == 0 {
			return nil
		}
		en, de, err := s.marketList(ctx, list, earned, [2]string{" for ", ""})
		if err != nil {
			return err
		}
		id := second
		if counter == 1 {
			id = first
		}
		if err := s.orderText(ctx, o, &r, id, []any{n.heEn, en}, []any{n.heDe, de}); err != nil {
			return err
		}
		counter++
		if r.status == 7 {
			r.status = 6
		}
		return nil
	}
	// Sell_Sold_Nothing (6100) swaps the insertions and keeps the counter.
	nothing := func(list []marketSlot, first, second int) error {
		if len(list) == 0 {
			return nil
		}
		en, de, err := s.marketList(ctx, list, nil, [2]string{})
		if err != nil {
			return err
		}
		id := first
		if counter > 0 {
			id = second
		}
		if err := s.orderText(ctx, o, &r, id, []any{en, n.heEn}, []any{de, n.heDe}); err != nil {
			return err
		}
		if r.status == 7 {
			r.status = 6
		}
		return nil
	}
	for _, g := range []struct {
		list          []marketSlot
		earned        []float64
		first, second int
	}{{allSold, allSoldEarned, 634, 634}, {noCapacity, noCapacityEarned, 635, 636}, {noMoney, noMoneyEarned, 686, 687}, {tooLow, tooLowEarned, 641, 642}} {
		if err := limited(g.list, g.earned, g.first, g.second); err != nil {
			return r, err
		}
	}
	for _, g := range []struct {
		list          []marketSlot
		first, second int
	}{{noMoneyNothing, 688, 689}, {noCapacityNothing, 637, 638}, {tooLowNothing, 639, 640}, {notOwned, 645, 646}} {
		if err := nothing(g.list, g.first, g.second); err != nil {
			return r, err
		}
	}
	if exceeded {
		if err := s.orderText(ctx, o, &r, 647, []any{n.heEn}, []any{n.heDe}); err != nil {
			return r, err
		}
		if r.status == 7 {
			r.status = 6
		}
	}
	timeEn, timeDe := marketMinutes((start - days) * 600) // gcn_MINUTES_PER_WORK_DAY
	if err := s.orderText(ctx, o, &r, 614, []any{n.theEn, timeEn}, []any{n.theDe, timeDe}); err != nil {
		return r, err
	}
	if sum > 0 {
		purse, besitz := n.hisEn, "seinem Besitz"
		if n.gender == 1 {
			besitz = "ihrem Besitz"
		}
		if n.group {
			purse, besitz = "the group's", "der Gruppenkasse"
		}
		// Number_To_Money_Description (mstd_string_and_text:3805) replaces
		// its German zero word with the one word and leaves the one word empty.
		total := math.RoundToEven(sum)
		unit, einheit := "shillings", "Schillinge"
		if total <= 1 {
			unit, einheit = "shilling", "Schilling"
		}
		money, geld := numberDescription(total, false, "no", "")+" "+unit, numberDescription(total, true, "einen", "")+" "+einheit
		if err := s.orderText(ctx, o, &r, 643, []any{money, purse}, []any{geld, besitz}); err != nil {
			return r, err
		}
	} else if err := s.orderText(ctx, o, &r, 644, []any{n.heEn}, []any{n.heDe}); err != nil {
		return r, err
	}
	// Goods sold to a market out of money stay with the seller (#89).
	owner := marketOwner(r.actor.kind)
	for _, list := range [][]marketSlot{allSold, noCapacity, tooLow} {
		for _, slot := range list {
			if err := s.changeItemAmount(ctx, owner, r.actor.id, slot.item, -slot.amount, slot.condition); err != nil {
				return r, err
			}
		}
	}
	// 'If gob_seller.id = gci_CHARACTER' compares the ID with 6 (#91).
	exp := math.Sqrt(float64(len(slots))) * .2 / max(skill, 1)
	if r.actor.id == restCharacter {
		err = s.skillExperienceByDoing(ctx, r.actor.id, marketTrading, 1.5, exp, days)
	} else {
		err = s.marketGroupExperience(ctx, r.actor.id, 1.5, exp, days)
	}
	if err != nil {
		return r, err
	}
	return finish()
}

// Sell_Kernel (msim_economy:3044-3225) for a player: fractions only for
// divisible items, sold goods enter at condition 1 (#88). An error after a
// partial sale returns the earnings without saving the market (Sell_Kernel_Err).
func (s *simulation) marketSellKernel(ctx context.Context, town, item int, amount, minimum float64, capacity *float64, skill, days, cycle float64) (code int, sold, earned float64, err error) {
	const proc = "msim_economy: Sell_Kernel"
	if days == 0 {
		days = cycle
	}
	m, items, err := s.tradeSupply(ctx, town, days)
	if err != nil {
		return 0, 0, 0, err
	}
	var divisible, money bool
	var price, bulk float64
	err = s.db.QueryRowContext(ctx, `SELECT db_divisible,db_money,coalesce(dn_price,0),coalesce(dn_bulk,0) FROM tkey_item WHERE id_item=?`, item).Scan(&divisible, &money, &price, &bulk)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, proc, fmt.Sprintf("Invalid item #%d", item))
		return sellError, 0, 0, nil
	}
	if err != nil {
		return 0, 0, 0, err
	}
	if money {
		return sellIsMoney, 0, 0, nil
	}
	target, err := s.tradeMarket(ctx, town, days)
	if err != nil {
		return 0, 0, 0, err
	}
	cash := target.account + s.tradeCredit(target, days)
	if cash <= 0 {
		return sellNoMoneyNothing, 0, 0, nil
	}
	if len(items) == 0 {
		// MoveFirst on an empty recordset.
		s.record(ctx, true, proc, "No current record.")
		return sellError, 0, 0, nil
	}
	index := slices.IndexFunc(items, func(i townItem) bool { return i.id == item })
	if index < 0 {
		// A new item enters the market with prices from Get_Sell_Price.
		if _, err := s.db.ExecContext(ctx, `INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_consumption) VALUES(?,?,0,0)`, town, item); err != nil {
			return 0, 0, 0, err
		}
		fresh, err := s.townItems(ctx, town)
		if err != nil {
			return 0, 0, 0, err
		}
		i := fresh[slices.IndexFunc(fresh, func(i townItem) bool { return i.id == item })]
		i.sale = s.tradePrice(ctx, &m, i, 0)
		buy := i.sale * tradeFactor(i.average(m.supply, false), i.sale)
		if _, err := s.db.ExecContext(ctx, `UPDATE trel_market_x_item SET dd_buy_price=?,dd_sale_price=? WHERE fi_market=? AND fi_item=?`, buy, i.sale, town, item); err != nil {
			return 0, 0, 0, err
		}
		items, index = append(items, i), len(items)
	}
	i := items[index]
	if price == 0 {
		s.record(ctx, true, proc, "Division by zero")
		return sellError, 0, 0, nil
	}
	largest := 100 / price // cd_TRANSACTION_SIZE_MAX_PRICE
	consumption := i.consumption * days
	factor := .7 + skill*.1*randomVariation(.15, s.random.Float64()) // Trading_Skill_Price_Factor
	sale := i.sale * factor
	old, condition := i.stored, i.condition
	units := func(x float64) float64 { return tradeUnits(x, divisible) }
	remaining, size, stalls := amount, 0., 0
	for code == sellError {
		if err := ctx.Err(); err != nil {
			return 0, 0, 0, err
		}
		if sale < minimum && remaining > 0 {
			code = sellPriceTooLow
			if size == 0 {
				code = sellPriceTooLowNothing
			}
			continue
		}
		switch {
		case remaining > largest:
			size = largest
		case remaining <= 0:
			code = sellAllSold
		default:
			size = remaining
		}
		if code == sellAllSold {
			break
		}
		if size*bulk > *capacity*1000 {
			if bulk == 0 {
				s.record(ctx, true, proc, "Division by zero")
				return sellError, sold, earned, nil
			}
			size = max(0, units(*capacity*1000/bulk))
			// Chosen before this transaction is booked (#112).
			code = sellCapacity
			if sold <= 0 {
				code = sellCapacityNothing
			}
		}
		if size*sale > cash {
			size = max(0, units(cash/sale))
			code = sellNoMoney
		}
		if consumption > 0 && size+i.stored > i.high*consumption {
			size = max(0, units(i.high*consumption-i.stored))
		}
		if size <= 0 {
			if stalls++; stalls > 4 {
				if code == sellError {
					code = sellPriceTooLow
				}
				s.record(ctx, true, proc, fmt.Sprintf("Exiting infinite loop where sale could not be completed for %g items #%d with a minimum sale price of %g. Make sure a proper minimum price is given.", remaining, item, minimum))
				break
			}
		}
		remaining = max(0, remaining-size)
		earned += size * sale
		cash -= size * sale
		sold += size
		i.stored += size
		*capacity -= size * bulk // litres deducted from cubic metres (#55)
		if i.stored < 0 {
			s.record(ctx, true, proc, "Negative stored amount calculated. Stored amount set to 0.")
			i.stored = 0
		}
		sale = s.tradePrice(ctx, &m, i, size) * factor
	}
	if i.stored != old {
		buy := sale * tradeFactor(i.average(m.supply, false), sale) / factor
		_, err := s.db.ExecContext(ctx, `UPDATE trel_market_x_item SET dd_buy_price=?,dd_sale_price=?,dn_item_condition=?,dd_amount_stored=? WHERE fi_market=? AND fi_item=?`,
			buy, sale/factor, newItemCondition(old, condition, sold, 1), i.stored, town, item)
		if err != nil {
			return 0, 0, 0, err
		}
	}
	if earned > 0 {
		if _, err := s.db.ExecContext(ctx, `UPDATE tkey_market SET dd_trade_account=dd_trade_account-? WHERE fi_habitation=?`, earned, town); err != nil {
			return 0, 0, 0, err
		}
	}
	return code, sold, earned, nil
}
