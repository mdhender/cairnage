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
	"strconv"
	"strings"
)

func init() {
	playerActions["BUY"] = playerAction{routine: "myr_BUY", kinds: []int{restCharacter, restGroup}, params: marketTradeParams, maxParams: -1, run: marketRun((*simulation).marketBuy)}
	playerActions["SELL"] = playerAction{routine: "myr_SELL", kinds: []int{restCharacter, restGroup}, params: marketTradeParams, maxParams: -1, run: marketRun((*simulation).marketSell)}
}

// The compile branches of myr_BUY (morg_player_order_code:5244-5258) and
// myr_SELL (6406-6420): amount, item, then a positive price limit.
func marketTradeParams(args []argument) bool {
	for i := 0; i < len(args); {
		if !checkNumber(args, i, true, true, true) {
			return false
		}
		if i++; i < len(args) {
			if !marketItemSyntax(args[i]) {
				return false
			}
			if i++; i < len(args) {
				if !checkNumber(args, i, true, false, false) {
					return false
				}
				i++
			}
		}
	}
	return true
}

// GOB_by_Name's syntax check: a name, positive if numeric. The type prefix
// is verified against tfix_game_object during execution.
func marketItemSyntax(a argument) bool {
	text := strings.TrimSpace(a.text)
	if _, tail, ok := strings.Cut(text, "#"); ok {
		text = strings.TrimSpace(tail)
	}
	if text == "" {
		return false
	}
	if n, err := strconv.ParseFloat(text, 64); err == nil && n <= 0 {
		return false
	}
	return true
}

// GOB_by_Name(name, , , , Array(gci_ITEM)) and Search_GOB_By_Name for items
// (morg_player_order_execution:1685,1422). Unknown names return item 0.
func (s *simulation) marketItem(ctx context.Context, o executionOrder, a argument) (int, error) {
	name := strings.TrimSpace(a.text)
	var german bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_Mystic_Realms_position WHERE id_position=? AND db_alternative_language)`, o.position).Scan(&german); err != nil {
		return 0, err
	}
	if prefix, tail, ok := strings.Cut(name, "#"); ok {
		name = strings.TrimSpace(tail)
		if prefix = strings.TrimSpace(prefix); prefix != "" {
			var kind int
			err := s.db.QueryRowContext(ctx, `SELECT id_game_object FROM tfix_game_object WHERE ds_input_letters=?1 OR (?2 AND ds_input_letters_german=?1)
 ORDER BY (?2 AND ds_input_letters_german=?1) DESC,id_game_object LIMIT 1`, prefix, german).Scan(&kind)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return 0, err
			}
			if kind != 0 && kind != 14 {
				return 0, marketReject{"Only items can be traded: " + a.text + ".", "Nur Gegenstände können gehandelt werden: " + a.text + "."}
			}
		}
	}
	name = strings.ToUpper(strings.Join(strings.Fields(name), " "))
	if name == "" {
		return 0, nil
	}
	if id, ok := (argument{text: name}).integer(); ok {
		return max(id, 0), nil
	}
	query := `SELECT id_item,coalesce(ds_item_name,''),coalesce(ds_plural_name,'') FROM tkey_item WHERE id_item>0 ORDER BY id_item`
	if german {
		query = `SELECT id_item,coalesce(ds_item_name_german,''),coalesce(ds_plural_name_german,'') FROM tkey_item WHERE id_item>0 ORDER BY id_item`
	}
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	best, distance, direct, hits := 0, 5, 0, 0
	for rows.Next() {
		var id int
		var single, plural string
		if err := rows.Scan(&id, &single, &plural); err != nil {
			return 0, err
		}
		if strings.ToUpper(single) == name || strings.ToUpper(plural) == name {
			direct = id
			hits++
		}
		// Equal distances keep the lower ID: items have no game position.
		if d := min(restDistance(name, single), restDistance(name, plural)); d < distance {
			best, distance = id, d
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if hits == 1 {
		return direct, nil
	}
	return best, nil
}

func (s *simulation) marketItemName(ctx context.Context, item int, plural bool) (string, string, error) {
	var en, de, ens, des string
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_item_name,''),coalesce(nullif(ds_item_name_german,''),ds_item_name,''),coalesce(nullif(ds_plural_name,''),ds_item_name,''),
 coalesce(nullif(ds_plural_name_german,''),ds_plural_name,ds_item_name,'') FROM tkey_item WHERE id_item=?`, item).Scan(&en, &de, &ens, &des)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Sprintf("item #%d", item), fmt.Sprintf("Gegenstand Nr. %d", item), nil
	}
	if plural {
		return ens, des, err
	}
	return en, de, err
}

type marketSlot struct {
	item                             int
	amount, limit, condition, earned float64
}

// Add_to_Possession_List merges a repeated item into its first slot.
func marketAdd(list []marketSlot, item int, amount float64) ([]marketSlot, bool) {
	for i := range list {
		if list[i].item == item {
			list[i].amount += amount
			return list, true
		}
	}
	return append(list, marketSlot{item: item, amount: amount, condition: 1}), false
}

// Possessions with continuous effects would need Apply_Spell_Effect.
func (s *simulation) marketEffects(ctx context.Context, slots []marketSlot) error {
	for _, slot := range slots {
		var effect bool
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_continuous_effect,0)>0 FROM tkey_item WHERE id_item=?`, slot.item).Scan(&effect)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if effect {
			return marketReject{"Trading items with continuous magical effects is not supported.", "Handel mit Gegenständen mit dauerhafter magischer Wirkung wird nicht unterstützt."}
		}
	}
	return nil
}

// Create_Enumeration_From_Variant.
func marketJoin(list []string, and string) string {
	if len(list) < 2 {
		return strings.Join(list, "")
	}
	return strings.Join(list[:len(list)-1], ", ") + " " + and + " " + list[len(list)-1]
}

// Create_Enumeration_from_POL, optionally with the money of each slot.
func (s *simulation) marketList(ctx context.Context, slots []marketSlot, money []float64, word [2]string) (string, string, error) {
	var en, de []string
	for i, slot := range slots {
		var e, d string
		if money == nil {
			name, german, err := s.marketItemName(ctx, slot.item, true)
			if err != nil {
				return "", "", err
			}
			e, d = name, german
		} else {
			name, german, err := s.marketItemName(ctx, slot.item, slot.amount != 1)
			if err != nil {
				return "", "", err
			}
			e, d = formatNumber(slot.amount, false)+" "+name, formatNumber(slot.amount, true)+" "+german
			if i >= len(money) {
				panic("Create_Enumeration_Text: subscript out of range") // #86
			}
			n := math.RoundToEven(money[i])
			amount, betrag := marketNumber(n, false, "less than one", "one"), marketNumber(n, true, "weniger als einen", "einen")
			unit, einheit := "shilling", "Schilling"
			if n > 1 {
				unit, einheit = "shillings", "Schillinge"
			}
			e += word[0] + amount + " " + unit
			d += " für insgesamt " + betrag + " " + einheit
		}
		en, de = append(en, e), append(de, d)
	}
	return marketJoin(en, "and"), marketJoin(de, "und"), nil
}

// Number_Description (mstd_string_and_text:1225) for whole numbers.
func marketNumber(n float64, german bool, zero, one string) string {
	words := []string{"two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}
	if german {
		words = []string{"zwei", "drei", "vier", "fünf", "sechs", "sieben", "acht", "neun", "zehn", "elf", "zwölf"}
	}
	switch whole := math.Trunc(n); {
	case n < 0 || n != whole:
		return formatNumber(n, german)
	case n == 0:
		return zero
	case n == 1:
		return one
	case n <= 12:
		return words[int(n)-2]
	default:
		return formatNumber(whole, false)
	}
}

// Minutes_To_Time_Description, simplified to whole minutes.
func marketMinutes(m float64) (string, string) {
	m = math.RoundToEven(m)
	if m == 1 {
		return "1 minute", "1 Minute"
	}
	return formatNumber(m, false) + " minutes", formatNumber(m, true) + " Minuten"
}

func marketOwner(kind int) string {
	if kind == restGroup {
		return "group"
	}
	return "character"
}

const (
	buyError = iota
	buyNotOnMarket
	buyNotStored
	buyPriceTooLow
	buyPriceTooHigh
	buyNoMoney
	buyEverything
	buyPartMoney
	buyNotEnoughStored
	buyBecameTooHigh
	buyIsMoney
)

// myr_BUY (morg_player_order_code:5196-5330) and Buy (msim_economy:5347-5800).
func (s *simulation) marketBuy(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	if err := s.marketPreflight(ctx, r, people); err != nil {
		return r, err
	}
	rest := args[1:]
	var slots []marketSlot
	entries, repeated := 0, false
	for i := 0; i < len(rest)-1; i += 3 {
		item, err := s.marketItem(ctx, o, rest[i+1])
		if err != nil {
			return r, err
		}
		var dup bool
		slots, dup = marketAdd(slots, item, optionalFloat(rest, i, 1))
		repeated = repeated || dup
		if !dup {
			slots[len(slots)-1].limit = optionalFloat(rest, i+2, -1)
		}
		entries++
	}
	if err := s.marketEffects(ctx, slots); err != nil {
		return r, err
	}
	start := gobTimeLeft(people)
	days := start
	n, err := s.marketNames(ctx, r.actor, people)
	if err != nil {
		return r, err
	}
	// Physical_Location_Of; a building inside a town sends a carrier boy.
	place, err := s.marketPlace(ctx, r.actor, marketArea, marketTown, marketBuilding, marketDungeon)
	if err != nil {
		return r, err
	}
	carrier := false
	if place.kind == marketBuilding {
		outer, err := s.marketPlace(ctx, executor{kind: marketBuilding, id: place.id}, marketTown, marketEstate)
		if err != nil {
			return r, err
		}
		if outer.kind == marketTown {
			place, carrier = outer, true
		}
	}
	ok, err := s.marketEnsure(ctx, o, &r, people, n, place, []int{marketTown, marketArea}, [2]string{"<#1> was buying <#2>", "<#1> <#2> kaufen sollte"}, true, false)
	if err != nil || !ok {
		return r, err
	}
	if len(slots) == 0 {
		panic("Buy: subscript out of range in Buy_Err resume loop") // #86
	}
	finish := func() (orderResult, error) {
		return r, s.reduceTime(ctx, people, start-days, start, r.status)
	}
	if repeated {
		if err := s.orderText(ctx, o, &r, 648, nil, nil); err != nil {
			return r, err
		}
		s.record(ctx, true, "msim_economy: buy", "possession list and list of maximum prices are not of same size")
		return finish()
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return r, err
	}
	var itemEn, itemDe string
	if len(slots) == 1 {
		amount := slots[0].amount
		name, german, err := s.marketItemName(ctx, slots[0].item, amount != 1)
		if err != nil {
			return r, err
		}
		itemEn, itemDe = formatNumber(amount, false)+" "+name, formatNumber(amount, true)+" "+german
	}
	if err := s.orderText(ctx, o, &r, 600+int(s.random.Float64()*3), []any{date, n.theEn, len(slots), itemEn}, []any{datum, n.theDe, len(slots), itemDe}); err != nil {
		return r, err
	}
	saved, err := s.marketMoney(ctx, r.actor.kind, r.actor.id)
	if err != nil {
		return r, err
	}
	if saved == 0 {
		return r, s.orderText(ctx, o, &r, 623, []any{n.theEn, n.heEn}, []any{n.theDe, n.heDe})
	}
	skill, err := s.marketGroupSkill(ctx, people, marketTrading, false)
	if err != nil {
		return r, err
	}
	const minimum = 20. / 600 // cd_BUY_MINIMUM_TIME_TO_BUY
	factor := 1.
	if place.kind == marketArea {
		factor = 4
	}
	if days < factor*minimum*float64(len(slots))/max(skill, 1) {
		r.userError = 1
		return r, s.orderText(ctx, o, &r, 625, []any{n.heEn}, []any{n.heDe})
	}
	if place.kind == marketArea {
		// Only food (gcl_ITEM_FOOD) can be bought on an estate (5490-5513).
		if slices.ContainsFunc(slots, func(slot marketSlot) bool { return slot.item == 2 }) {
			return r, marketReject{"Buying food from estates is not supported yet.", "Der Kauf von Nahrung auf Landgütern wird noch nicht unterstützt."}
		}
		return r, s.orderText(ctx, o, &r, 699, nil, nil)
	}
	var stocked, market bool
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_market_x_item WHERE fi_market=?1),EXISTS(SELECT 1 FROM tkey_market WHERE fi_habitation=?1)`, place.id).Scan(&stocked, &market)
	if err != nil {
		return r, err
	}
	if !stocked {
		r.status = 5
		if err := s.orderText(ctx, o, &r, 605, []any{place.en, n.theEn}, []any{place.de, n.theDe}); err != nil {
			return r, err
		}
		return finish()
	}
	if carrier {
		return r, marketReject{"Buying through a carrier boy from inside a building is not supported yet.", "Einkäufe durch einen Botenjungen aus einem Gebäude werden noch nicht unterstützt."}
	}
	if err := s.orderText(ctx, o, &r, 607, []any{n.heEn}, []any{n.heDe}); err != nil {
		return r, err
	}
	if !market {
		panic("Buy: no tkey_market row in Buy_Err resume loop") // #86
	}
	cash := saved
	eof := false
	var bought, part, became, enough, noMoney, tooHigh, missing []marketSlot
	var boughtSpent, partSpent, becameSpent, enoughSpent []float64
	for l, slot := range slots {
		code, spent, amount, condition, err := s.marketBuyKernel(ctx, place.id, slot, &cash, skill, &eof)
		if err != nil {
			return r, err
		}
		got := marketSlot{item: slot.item, amount: amount, condition: condition}
		switch code {
		case buyError, buyNotOnMarket, buyNotStored:
			missing = append(missing, marketSlot{item: slot.item, amount: 2})
		case buyIsMoney:
			name, german, err := s.marketItemName(ctx, slot.item, true)
			if err != nil {
				return r, err
			}
			if err := s.orderText(ctx, o, &r, 684, []any{n.heEn, name}, []any{n.heDe, german}); err != nil {
				return r, err
			}
		case buyEverything:
			bought, boughtSpent = append(bought, got), append(boughtSpent, spent)
		case buyNoMoney:
			noMoney = append(noMoney, marketSlot{item: slot.item, amount: 2})
		case buyPartMoney:
			part, partSpent = append(part, got), append(partSpent, spent)
		case buyPriceTooHigh:
			tooHigh = append(tooHigh, marketSlot{item: slot.item, amount: 2})
		case buyBecameTooHigh:
			// The ReDim uses the bounds of the not-enough-stored list (#86).
			if len(enough) == 0 {
				panic("Buy: subscript out of range in Buy_Err resume loop") // #86
			}
			became = append(became, got)
			becameSpent = append(becameSpent, make([]float64, max(0, len(enough)-len(becameSpent)))...)[:len(enough)]
			becameSpent[len(enough)-1] = spent
		case buyNotEnoughStored:
			enough, enoughSpent = append(enough, got), append(enoughSpent, spent)
		}
		days -= minimum * marketVariation(.2, s.randomRoll()) / max(skill, 1)
		if days < minimum/max(skill, 1) && l < len(slots)-1 {
			break
		}
	}
	r.status = 5
	counter := 0
	boughtText := func(list []marketSlot, spent []float64, extra int) error {
		en, de, err := s.marketList(ctx, list, spent, [2]string{" at ", ""})
		if err != nil {
			return err
		}
		id := 606
		if counter > 0 {
			id = 697
		}
		if err := s.orderText(ctx, o, &r, id, []any{n.heEn, en, len(list)}, []any{n.heDe, de, len(list)}); err != nil {
			return err
		}
		counter++
		if extra > 0 {
			return s.orderText(ctx, o, &r, extra, []any{n.heEn}, []any{n.heDe})
		}
		return nil
	}
	if len(bought) > 0 {
		if err := boughtText(bought, boughtSpent, 0); err != nil {
			return r, err
		}
		r.status = 7
	}
	for _, g := range []struct {
		list  []marketSlot
		spent []float64
		text  int
	}{{became, becameSpent, 608}, {enough, enoughSpent, 613}, {part, partSpent, 616}} {
		if len(g.list) > 0 {
			if err := boughtText(g.list, g.spent, g.text); err != nil {
				return r, err
			}
			r.status = 6
		}
	}
	for _, g := range []struct {
		list []marketSlot
		text int
		step bool
	}{{noMoney, 617, true}, {tooHigh, 609, false}, {missing, 621, false}} {
		if len(g.list) == 0 {
			continue
		}
		en, de, err := s.marketList(ctx, g.list, nil, [2]string{})
		if err != nil {
			return r, err
		}
		which, also := 1, ""
		if counter > 0 {
			which, also = 2, "auch "
		}
		if err := s.orderText(ctx, o, &r, g.text, []any{which, n.heEn, en}, []any{which, n.heDe, de, also}); err != nil {
			return r, err
		}
		if g.step {
			counter++
		}
		if r.status == 7 {
			r.status = 6
		}
	}
	owner := marketOwner(r.actor.kind)
	if r.status == 6 || r.status == 7 {
		if _, err := s.getMoney(ctx, r.actor.kind, r.actor.id, saved-cash); err != nil {
			return r, err
		}
		for _, list := range [][]marketSlot{bought, part, became, enough} {
			for _, slot := range list {
				if err := s.marketChangeItem(ctx, owner, r.actor.id, slot.item, slot.amount, slot.condition); err != nil {
					return r, err
				}
			}
		}
	}
	timeEn, timeDe := marketMinutes((start - days) * 1440)
	if err := s.orderText(ctx, o, &r, 611, []any{timeEn, n.theEn, n.heEn}, []any{timeDe, n.theDe, n.heDe}); err != nil {
		return r, err
	}
	exp := math.Sqrt(float64(len(slots))) * .2 / max(skill, 1)
	if n.group {
		err = s.marketGroupExperience(ctx, r.actor.id, 1, exp, days)
	} else {
		err = s.marketExperience(ctx, r.actor.id, 1, exp, days)
	}
	if err != nil {
		return r, err
	}
	return finish()
}

// Buy_Kernel (msim_economy:399-645) for a player: no minimum stock limit,
// skill-adjusted prices and randomized saved prices.
func (s *simulation) marketBuyKernel(ctx context.Context, town int, slot marketSlot, cash *float64, skill float64, eof *bool) (code int, spent, bought, condition float64, err error) {
	const proc = "msim_economy: Buy_Kernel"
	condition = 1
	if slot.amount <= 0 {
		s.record(ctx, true, proc, fmt.Sprintf("Tried to buy invalid amount of %g", slot.amount))
		return buyError, 0, 0, 1, nil
	}
	if *eof {
		// After a missing item the recordset stays at EOF (#85).
		s.record(ctx, true, proc, "No current record.")
		s.record(ctx, true, proc, "No current record.")
		return buyError, 0, 0, 1, nil
	}
	var stored, buyPrice, salePrice, consumption, quality float64
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(dd_amount_stored,0),coalesce(dd_buy_price,0),coalesce(dd_sale_price,0),coalesce(dd_consumption,0),coalesce(dn_item_condition,1)
 FROM trel_market_x_item WHERE fi_market=? AND fi_item=?`, town, slot.item).Scan(&stored, &buyPrice, &salePrice, &consumption, &quality)
	if errors.Is(err, sql.ErrNoRows) {
		*eof = true
		return buyNotOnMarket, 0, 0, 1, nil
	}
	if err != nil {
		return 0, 0, 0, 1, err
	}
	if stored == 0 {
		return buyNotStored, 0, 0, 1, nil
	}
	var divisible, money bool
	var standard float64
	err = s.db.QueryRowContext(ctx, `SELECT db_divisible,db_money,coalesce(dn_price,0) FROM tkey_item WHERE id_item=?`, slot.item).Scan(&divisible, &money, &standard)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, proc, fmt.Sprintf("Unknown item #%d", slot.item))
		return buyError, 0, 0, 1, nil
	}
	if err != nil {
		return 0, 0, 0, 1, err
	}
	if money {
		return buyIsMoney, 0, 0, 1, nil
	}
	var days float64
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(dl_production_cycle,1) FROM tkey_Mystic_Realms_game WHERE id_game=?`, s.game).Scan(&days); err != nil {
		return 0, 0, 0, 1, err
	}
	m, items, err := s.tradeSupply(ctx, town, days)
	if err != nil {
		return 0, 0, 0, 1, err
	}
	index := slices.IndexFunc(items, func(i townItem) bool { return i.id == slot.item })
	if index < 0 {
		return 0, 0, 0, 1, sql.ErrNoRows
	}
	i := items[index]
	// Trading_Skill_Price_Factor (6123).
	variation := 1 / (.7 + skill*.1*marketVariation(.15, s.random.Float64()))
	price := max(buyPrice*variation, 0)
	if price <= 0 {
		s.record(ctx, true, proc, "Market has items for sale with an invalid price")
		return buyPriceTooLow, 0, 0, 1, nil
	}
	limit := 100.
	if standard != 0 {
		limit = 100 / standard
	}
	transactions := min(math.Floor(slot.amount/limit)+1, math.Floor(slot.amount)+1)
	consumption *= days
	remaining := slot.amount
	sale := salePrice
	if transactions > 32767 {
		s.record(ctx, true, proc, "Overflow")
		transactions = 0
	}
	for t := 1; t <= int(transactions); t++ {
		if price <= 0 {
			s.record(ctx, true, proc, "Market has items for sale with an invalid price")
			code = buyPriceTooLow
			break
		}
		if price > slot.limit && slot.limit >= 0 {
			code = buyPriceTooHigh
			if bought > 0 {
				code = buyBecameTooHigh
			}
			break
		}
		units := func(x float64) float64 {
			if divisible {
				return x
			}
			return math.Floor(x)
		}
		var need float64
		switch {
		case stored-remaining < 0:
			need = price * max(0, units(stored))
		case remaining <= limit:
			need = price * units(remaining)
		default:
			need = price * units(limit)
		}
		got := need / price
		if got == 0 {
			code = buyNotStored
			if bought > 0 {
				code = buyNotEnoughStored
			}
			break
		}
		exhausted := false
		if *cash >= need {
			spent += need
			*cash -= need
		} else {
			exhausted = true
			if divisible {
				got = *cash / price
				spent += *cash
				*cash = 0
			} else if got = math.Floor(*cash / price); got > 0 {
				spent += got * price
				*cash -= got * price
			}
		}
		remaining -= got
		bought += got
		stored -= got
		if stored < 0 {
			s.record(ctx, true, proc, "Amount stored is <0, now set to 0")
			stored = 0
		}
		i.stored = stored
		sale = s.tradePrice(ctx, &m, i, -got)
		i.sale = sale
		price = max(sale*tradeFactor(i.average(m.supply, false), price)*variation, 0)
		if exhausted || t >= int(transactions) {
			switch {
			case bought == 0:
				code = buyNoMoney
			case bought == slot.amount:
				code = buyEverything
			default:
				code = buyPartMoney // also for a stock shortage (#87)
			}
			break
		}
	}
	if spent > 0 {
		if _, err := s.db.ExecContext(ctx, `UPDATE tkey_market SET dd_trade_account=dd_trade_account+? WHERE fi_habitation=?`, spent, town); err != nil {
			return 0, 0, 0, 1, err
		}
	}
	buy := price * marketVariation(.05, s.randomRoll()) / variation
	sale *= marketVariation(.05, s.randomRoll())
	_, err = s.db.ExecContext(ctx, `UPDATE trel_market_x_item SET dd_buy_price=?,dd_sale_price=?,dd_amount_stored=? WHERE fi_market=? AND fi_item=?`, buy, sale, stored, town, slot.item)
	return code, spent, bought, quality, err
}
