// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func init() {
	// The wrapper also accepts buildings and rural or urban population
	// groups (morg_player_order_code:2951). lookupActor resolves only
	// characters, groups and soldier units, so those executors end with
	// the wrong-position report.
	playerActions["TRIT"] = playerAction{routine: "myr_TRansfer_ITem", kinds: []int{restCharacter, restGroup}, maxParams: -1,
		params: transferParams, run: (*simulation).transferItems}
}

// myr_TRansfer_ITem compile code (morg_player_order_code:2920–2935): the
// target, an optional urgency, then pairs of an amount and an item.
func transferParams(args []argument) bool {
	if len(args) == 0 || optionalMissing(args, 0) || !checkBool(args, 1, true) {
		return false
	}
	for i := 2; i < len(args); i += 2 {
		if !checkNumber(args, i, true, true, true) {
			return false
		}
	}
	return true
}

type transferSlot struct {
	item              int
	amount, condition float64
}

// GOB_by_Name restricted to items. Unknown names resolve to item zero.
func (s *simulation) orderItemID(ctx context.Context, name string) (int, error) {
	if prefix, tail, ok := strings.Cut(name, "#"); ok {
		if prefix != "" {
			var item bool
			if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tfix_game_object WHERE id_game_object=14 AND (ds_input_letters=?1 OR ds_input_letters_german=?1))`, strings.TrimSpace(prefix)).Scan(&item); err != nil || !item {
				return 0, err
			}
		}
		name = tail
	}
	var id int
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(min(id_item),0) FROM tkey_item WHERE id_item>0 AND (CAST(id_item AS TEXT)=?1 OR upper(?1) IN
 (upper(ds_item_name),upper(ds_plural_name),upper(ds_item_name_german),upper(ds_plural_name_german)))`, strings.TrimSpace(name)).Scan(&id)
	return id, err
}

type transferOwned struct {
	item              int
	amount, condition float64
	divisible         bool
}

type transferParty struct {
	gameObject
	people []restMember
	owner  int
	en, de string
}

func (s *simulation) transferParty(ctx context.Context, a executor, people []restMember) (transferParty, error) {
	p := transferParty{gameObject: gameObject{kind: a.kind, id: a.id}, people: people, owner: a.id}
	if a.kind == restGroup {
		en, de, err := s.groupName(ctx, a.id)
		if err != nil {
			return p, err
		}
		p.en, p.de = "the "+en, "die "+de
		err = s.db.QueryRowContext(ctx, `SELECT fi_leading_character FROM tkey_group WHERE id_group=?`, a.id).Scan(&p.owner)
		return p, err
	}
	if len(people) != 1 {
		return p, fmt.Errorf("character #%d not found", a.id)
	}
	p.en, p.de = people[0].en, people[0].de
	return p, nil
}

// Check_Constellation_Of_Spheres tests the acting object's values even
// when checking the target (#123). The source stops on either failure.
func (s *simulation) itemMaterial(ctx context.Context, a executor) error {
	spirit, err := s.restSpirit(ctx, a, a.id)
	if err != nil {
		return err
	}
	if spirit {
		panic("Check_Constellation_Of_Spheres: spirit space")
	} // #39
	if a.kind == restCharacter {
		var material bool
		if err := s.db.QueryRowContext(ctx, `SELECT (NOT db_separated_soul OR db_soul_materializing) AND NOT db_illusion FROM tkey_character WHERE id_character=?`, a.id).Scan(&material); err != nil {
			return err
		}
		if !material {
			panic("Check_Constellation_Of_Spheres: no material body")
		}
	}
	return nil
}

// Have_Minimum_Ableness and Have_Minimum_Age (mstd_game_object:6908,6976)
// each require one qualifying character, not necessarily the same one.
func (s *simulation) itemRequirements(ctx context.Context, people []restMember, minimum float64, age float64) (int, error) {
	able, old := false, false
	for _, p := range people {
		if p.kind != restCharacter {
			continue
		}
		if !old {
			years, err := s.standardAge(ctx, p.id)
			if err != nil {
				return 0, err
			}
			old = years >= age
		}
		if !able {
			ability, err := s.currentAbleness(ctx, p.id, true, true)
			if err != nil {
				return 0, err
			}
			able = ability >= minimum
		}
		if old && able {
			return 0, nil
		}
	}
	if !old {
		return 8187, nil
	}
	return 8185, nil
}

// myr_TRansfer_ITem (morg_player_order_code:2955–3010) and Transfer_Item
// (msim_organizational_actions_transfer:177–520) within one position.
func (s *simulation) transferItems(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	reject := func(en, de string) (orderResult, error) {
		err := s.actionFeedback(ctx, o, &r, en, de)
		return r, err
	}
	giver, err := s.transferParty(ctx, r.actor, people)
	if err != nil {
		return r, err
	}
	current := gobTimeLeft(people)
	days := current
	targetOrder := o
	targetOrder.position = 0 // GOB_by_Name without a position
	target, err := s.lookupActor(ctx, targetOrder, args[1:])
	if err != nil {
		return r, err
	}
	var urgent bool
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(db_default_urgency),0) FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=?`, o.id).Scan(&urgent); err != nil {
		return r, err
	}
	urgent = optionalBool(args, 2, urgent)
	var request []transferSlot
	seen := map[int]bool{}
	for i := 3; i < len(args); i += 2 {
		slot := transferSlot{amount: optionalFloat(args, i, -1), condition: 1}
		if i+1 < len(args) {
			slot.item, err = s.orderItemID(ctx, args[i+1].text)
			if err != nil {
				return r, err
			}
		}
		// Unknown items reach Create_Enumeration_from_POL as item 0, and
		// Combine_Possession_Lists merging of duplicates is not ported.
		if slot.item == 0 {
			return reject("TRIT requires a known item after each amount.", "TRIT erfordert nach jeder Menge einen bekannten Gegenstand.")
		}
		if seen[slot.item] {
			return reject("TRIT cannot list an item twice.", "TRIT kann einen Gegenstand nicht zweimal aufführen.")
		}
		seen[slot.item] = true
		var spell bool
		if err := s.db.QueryRowContext(ctx, `SELECT fi_continuous_effect>0 AND db_equip FROM tkey_item WHERE id_item=?`, slot.item).Scan(&spell); err != nil {
			return r, err
		}
		if spell {
			return reject("Items with continuous spell effects cannot be transferred yet.", "Gegenstände mit Dauerzauberwirkung können noch nicht übergeben werden.")
		}
		request = append(request, slot)
	}
	switch target.kind {
	case 0:
	case restCharacter, restGroup:
		owner, err := s.restOwner(ctx, target)
		if err != nil {
			return r, err
		}
		// Belongs_to_Same_Game_Position makes Find_Main a trivial case.
		// Other positions need the search rules and the receiver report.
		if owner == 0 || owner != o.position {
			return reject("TRIT requires a character or group of your own position.", "TRIT erfordert einen Charakter oder eine Gruppe der eigenen Position.")
		}
	default:
		return reject("TRIT requires a character or group.", "TRIT erfordert einen Charakter oder eine Gruppe.")
	}
	giverPlace, err := s.physicalLocationOf(ctx, giver.gameObject, true)
	if err != nil {
		return r, err
	}
	var targetPlace gameObject
	receiver := transferParty{en: "something", de: "etwas"}
	if target.kind != 0 {
		members, err := s.restMembers(ctx, target)
		if err != nil {
			return r, err
		}
		receiver, err = s.transferParty(ctx, target, members)
		if err != nil {
			return r, err
		}
		targetPlace, err = s.physicalLocationOf(ctx, receiver.gameObject, true)
		if err != nil {
			return r, err
		}
		// Check_Same_Physical_Location moves the giver to the target's
		// subarea with Movement_Main, which is not ported here.
		if giverPlace.kind == gobArea && giverPlace == targetPlace {
			from, err := s.subareaLocationIn(ctx, giver.gameObject)
			if err != nil {
				return r, err
			}
			to, err := s.subareaLocationIn(ctx, receiver.gameObject)
			if err != nil {
				return r, err
			}
			if !sameSubarea(from, to) {
				return reject("TRIT cannot yet walk to another part of the area.", "TRIT kann noch nicht in einen anderen Teil des Gebiets gehen.")
			}
		}
	}
	executor, receiverName := [2]string{giver.en, giver.de}, [2]string{receiver.en, receiver.de}
	// Leading_Sentence_For_User_Error (morg_player_order_execution:2130)
	// at the giver's Physical_Location_Of, which Ensure_Correct_Action_Parameters
	// uses for the missing location.
	lead := func() error {
		placeEn, placeDe, _, err := s.locationName(ctx, giverPlace)
		if err != nil {
			return err
		}
		en, de, err := s.leadingSentence(ctx, o, giverPlace, executor, receiverName, [2]string{placeEn, placeDe}, [2]string{})
		if err != nil {
			return err
		}
		return s.orderText(ctx, o, &r, 90, en, de)
	}
	failed := false
	fail := func(id int, en, de []any) error {
		if !failed {
			if err := lead(); err != nil {
				return err
			}
			failed = true
		}
		if id == 0 {
			return nil
		}
		return s.orderText(ctx, o, &r, id, en, de)
	}
	finish := func(status int) (orderResult, error) {
		r.status = status
		err := s.reduceTime(ctx, people, current-days, current, status)
		return r, err
	}
	// Ensure_Correct_Action_Parameters (mstd_character_actions_check:1164).
	if target.kind == 0 {
		if err := fail(2204, nil, nil); err != nil {
			return r, err
		}
		return finish(2)
	}
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	if receiver.gameObject == giver.gameObject {
		if err := fail(8110, []any{executor[0]}, []any{executor[1]}); err != nil {
			return r, err
		}
	}
	if err := s.itemMaterial(ctx, r.actor); err != nil {
		return r, err
	}
	for _, p := range []transferParty{giver, receiver} {
		text, err := s.itemRequirements(ctx, p.people, .1, 0)
		if err != nil {
			return r, err
		}
		if text != 0 {
			if err := fail(text, []any{p.en}, []any{p.de}); err != nil {
				return r, err
			}
		}
	}
	// Check_All_Parameters keeps only the last failing status text.
	for i, p := range []transferParty{giver, receiver} {
		// Group flag checks return false (#40); travel follows the outer group.
		moving, err := s.marketTraveling(ctx, p.owner)
		if err != nil {
			return r, err
		}
		var imprisoned bool
		if err := s.db.QueryRowContext(ctx, `SELECT db_imprisoned FROM tkey_character WHERE id_character=?`, p.owner).Scan(&imprisoned); err != nil {
			return r, err
		}
		text := 0
		if p.kind == restCharacter && i == 0 && imprisoned {
			text = 8190
		}
		if p.kind == restCharacter && p.people[0].dead {
			text = 8182
		}
		if moving {
			text = 2217
		}
		if text > 0 {
			if err := fail(text, []any{p.en}, []any{p.de}); err != nil {
				return r, err
			}
		}
	}
	if failed {
		return finish(2)
	}
	// Check_Same_Physical_Location calls Find_Main, whose own parameter
	// check also rejects hospitalized and enslaved searchers.
	if giver.kind == restCharacter && (people[0].hospital || people[0].slave) {
		text := 8204
		if people[0].slave {
			text = 8197
		}
		if err := lead(); err != nil {
			return r, err
		}
		if err := s.orderText(ctx, o, &r, text, []any{giver.en}, []any{giver.de}); err != nil {
			return r, err
		}
		if err := fail(1935, []any{receiverName[0]}, []any{receiverName[1]}); err != nil {
			return r, err
		}
		return finish(2)
	}
	days -= 5. / 1440 // ci_SIMPLE_CASE_FOUND: cd_TIME_FOR_NEARLY_TRIVIAL_CASES
	if giverPlace != targetPlace {
		if err := fail(1935, []any{receiverName[0]}, []any{receiverName[1]}); err != nil {
			return r, err
		}
		return finish(2)
	}
	status, err := s.transferKernel(ctx, o, &r, giver, receiver, request, giverPlace, &days, urgent)
	if err != nil {
		return r, err
	}
	return finish(status)
}

// Transfer_Item after Ensure_Correct_Action_Parameters. A status of zero is
// the handled runtime error that leaves Transfer_Item unset.
func (s *simulation) transferKernel(ctx context.Context, o executionOrder, r *orderResult, giver, receiver transferParty, request []transferSlot, place gameObject, days *float64, urgent bool) (int, error) {
	const proc = "msim_organizational_actions_transfer: Transfer_Item"
	if len(request) == 0 {
		// UBound on the empty list raises an error before any text (#122).
		s.record(ctx, true, proc, "Subscript out of range")
		return 0, nil
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return 0, err
	}
	text := func(id int, en, de []any) error { return s.orderText(ctx, o, r, id, en, de) }
	if err := text(8108, []any{date, giver.en, receiver.en}, []any{datum, giver.de, receiver.de}); err != nil {
		return 0, err
	}
	// Get_Possession_List has no ORDER BY; the item order is our choice (#120, #126).
	from, to := marketOwner(giver.kind), marketOwner(receiver.kind)
	rows, err := s.db.QueryContext(ctx, `SELECT fi_item,dl_amount+dn_fraction,dn_item_condition,db_divisible FROM trel_`+from+`_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_`+from+`=? ORDER BY fi_item`, giver.id)
	if err != nil {
		return 0, err
	}
	var owns []transferOwned
	for rows.Next() {
		var p transferOwned
		if err := rows.Scan(&p.item, &p.amount, &p.condition, &p.divisible); err != nil {
			rows.Close()
			return 0, err
		}
		owns = append(owns, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(owns) == 0 {
		return 5, text(8103, []any{giver.en}, []any{giver.de})
	}
	var given, notOwned, late []transferSlot
	for l, slot := range request {
		var held transferOwned
		for _, p := range owns {
			if p.item == slot.item {
				held = p
			}
		}
		switch {
		case slot.amount > 0 && held.amount == 0:
			notOwned = append(notOwned, transferSlot{item: slot.item, amount: 2, condition: 1})
		case slot.amount > 0:
			// The condition comes from the giver's l-th possession, not
			// from the requested item (#120).
			if l >= len(owns) {
				s.record(ctx, true, proc, "Subscript out of range")
				return 0, nil
			}
			given = append(given, transferSlot{item: slot.item, amount: min(slot.amount, held.amount), condition: float64(float32(owns[l].condition))})
		case held.amount == 0:
			notOwned = append(notOwned, transferSlot{item: slot.item, amount: 1, condition: 1})
		case held.divisible:
			given = append(given, transferSlot{item: slot.item, amount: -slot.amount * held.amount, condition: held.condition})
		default:
			given = append(given, transferSlot{item: slot.item, amount: max(1, math.RoundToEven(-slot.amount*held.amount)), condition: held.condition})
		}
	}
	if len(given) == 0 {
		return 2, text(8675, []any{giver.en}, []any{giver.de})
	}
	const perItem = 10. / 1440
	if *days <= perItem {
		return 5, text(8104, nil, nil)
	}
	if *days <= perItem*float64(len(given)) {
		count := int(*days / perItem)
		given, late = given[:count], given[count:]
		// Rebuilding the timed list omits the condition (:369).
		for i := range given {
			given[i].condition = 1
		}
	}
	wealth, err := s.transferValue(ctx, given, place, true)
	if err != nil {
		return 0, err
	}
	market, err := s.transferValue(ctx, given, place, false)
	if err != nil {
		return 0, err
	}
	gain := -wealth
	value := strconv.FormatFloat(math.RoundToEven(market), 'f', -1, 64)
	giverFactor := s.transferFactor(ctx, giver.owner, receiver, gain > 0)
	give, en, de, err := s.loyaltyCheck(ctx, loyaltyArgs{id: giver.owner, wealth: gain * giverFactor, urgent: urgent,
		verbEn: "to transfer items with a total value of " + value + " shillings",
		verbDe: "Gegenstände im Gesamtwert von " + value + " Schillingn zu übergeben"})
	if err != nil {
		return 0, err
	}
	if !give {
		if err := s.actionFeedback(ctx, o, r, en, de); err != nil {
			return 0, err
		}
		return 5, nil
	}
	receive := true
	if s.transferDislike(ctx, receiver, giver) > 1-.8+1.6*s.random.Float64() {
		if receiver.kind == restGroup {
			// rs_receiving!dd_morale on an unopened recordset (#147).
			s.record(ctx, true, proc, "Object variable or With block variable not set")
			return 0, nil
		}
		factor := s.transferFactor(ctx, receiver.id, giver, gain > 0)
		receive, en, de, err = s.loyaltyCheck(ctx, loyaltyArgs{id: receiver.id, wealth: -gain * factor, urgent: urgent,
			verbEn: "to receive items with a total value of " + value + " shillings",
			verbDe: "Gegenstände im Gesamtwert von " + value + " Schillingn entgegenzunehmen"})
		if err != nil {
			return 0, err
		}
		if !receive {
			if err := s.actionFeedback(ctx, o, r, en, de); err != nil {
				return 0, err
			}
			return 5, nil
		}
	}
	for _, slot := range given {
		if slot.amount <= 0 {
			continue
		}
		if err := s.changeItemAmount(ctx, from, giver.id, slot.item, -slot.amount, slot.condition); err != nil {
			return 0, err
		}
		if err := s.changeItemAmount(ctx, to, receiver.id, slot.item, slot.amount, slot.condition); err != nil {
			return 0, err
		}
	}
	list, liste, err := s.transferEnumeration(ctx, given, true)
	if err != nil {
		return 0, err
	}
	if err := text(8105, []any{list}, []any{liste}); err != nil {
		return 0, err
	}
	if len(late) > 0 {
		list, liste, err := s.transferEnumeration(ctx, late, true)
		if err != nil {
			return 0, err
		}
		if err := text(8106, []any{list}, []any{liste}); err != nil {
			return 0, err
		}
	}
	if len(notOwned) > 0 {
		list, liste, err := s.transferEnumeration(ctx, notOwned, false)
		if err != nil {
			return 0, err
		}
		if err := text(8107, []any{list}, []any{liste}); err != nil {
			return 0, err
		}
		return 6, nil
	}
	// Items left for lack of time fill pol_not_enough_time, but status 6
	// tests the never-filled pol_no_time_to_give (#121).
	return 7, nil
}

// Factor_For_Wealth_Gain uses the owner's opinion, even for group stores.
func (s *simulation) transferFactor(ctx context.Context, from int, to transferParty, positive bool) float64 {
	d := s.transferDislike(ctx, transferParty{gameObject: gameObject{kind: restCharacter, id: from}, people: []restMember{{kind: restCharacter, id: from, amount: 1}}}, to)
	factor := 1.
	switch {
	case positive && d < 0:
		factor = math.Pow((-d+3)/3, 2)
	case positive && d > 0:
		factor = 3 / (3 + d)
	case d < 0:
		factor = 3 / (3 - d)
	case d > 0:
		factor = math.Pow((d+3)/3, 2)
	}
	if positive {
		return factor * 4
	}
	return factor * .25
}

// Calculate_Value_Of_Possession_List (mstd_item_and_possession_list:908)
// with Item_Current_Price (msim_economy:5257) at Location_Of_Until(giver,
// habitation, area). The wealth value includes magic and important items.
func (s *simulation) transferValue(ctx context.Context, items []transferSlot, place gameObject, special bool) (float64, error) {
	town := 0
	if place.kind == gobHabitation {
		town = place.id
	}
	total := 0.
	for _, slot := range items {
		var market, price, money, energy float64
		var isMoney bool
		var importance int
		err := s.db.QueryRowContext(ctx, `SELECT coalesce((SELECT dd_buy_price FROM trel_market_x_item WHERE fi_market=?2 AND fi_item=id_item),0),
 dn_price,db_money,dn_money_value,dd_spell_energy,fi_module_importance FROM tkey_item WHERE id_item=?1`, slot.item, town).
			Scan(&market, &price, &isMoney, &money, &energy, &importance)
		if err != nil {
			return 0, err
		}
		current := market
		switch {
		case town > 0 && current != 0:
		case isMoney:
			current = money
		case town > 0:
			m, err := s.townData(ctx, town, 1, true)
			if err != nil {
				return 0, err
			}
			var i townItem
			v := &i.value
			if err := s.db.QueryRowContext(ctx, `SELECT dn_arms_supply_value,dn_food_supply_value,dn_manufactured_supply_value,dn_luxury_supply_value,dn_raw_material_supply_value FROM tkey_item WHERE id_item=?`, slot.item).
				Scan(&v[0], &v[1], &v[2], &v[3], &v[4]); err != nil {
				return 0, err
			}
			current = price / i.average(m.supply, false)
		default:
			current = price
		}
		switch {
		case current > 0:
			total += current * slot.amount
		case !special:
		case energy > 0:
			total += energy * slot.amount * 10
		case energy == 0 && importance >= 1 && importance <= 3:
			total += []float64{10000, 100000, 1000000}[importance-1] * slot.amount
		}
	}
	return total, nil
}

// Dislike_Level_Person_List (mstd_game_object:4792). Only a group
// evaluating another party gives extra weight to either leader (:4208,4312).
func (s *simulation) transferDislike(ctx context.Context, from, to transferParty) float64 {
	if from.kind == restCharacter && to.kind == restCharacter {
		return s.dislikeCharacter(ctx, from.id, to.id)
	}
	leader := func(p transferParty) int {
		if from.kind == restGroup && p.kind == restGroup && len(p.people) > 1 {
			for _, m := range p.people {
				if m.kind == restCharacter && m.id == p.owner {
					return p.owner
				}
			}
		}
		return 0
	}
	a, b := leader(from), leader(to)
	if len(from.people)*len(to.people) > 100 {
		reduce := func(list []restMember, id int) []restMember {
			if id > 0 {
				return []restMember{{kind: restCharacter, id: id, amount: 1}}
			}
			if len(list) <= 10 {
				return list
			}
			out := make([]restMember, 10)
			for i := range out {
				out[i] = list[s.random.IntN(len(list))]
			}
			return out
		}
		switch {
		case a > 0 && len(to.people) <= 100:
			from.people = reduce(from.people, a)
		case b > 0 && len(from.people) <= 100:
			to.people = reduce(to.people, b)
		default:
			from.people, to.people = reduce(from.people, a), reduce(to.people, b)
		}
		return s.transferDislike(ctx, from, to)
	}
	var n, m int
	for _, p := range from.people {
		n += p.amount
	}
	for _, p := range to.people {
		m += p.amount
	}
	var sums [2][2]float64
	for _, p := range from.people {
		for _, q := range to.people {
			if p.kind == q.kind && p.id == q.id {
				m = max(1, m-1)
				continue
			}
			var d float64
			switch {
			case p.kind == restCharacter && q.kind == restCharacter:
				d = s.dislikeCharacter(ctx, p.id, q.id)
			case p.kind == restCharacter:
				d = s.dislikeCharacterSoldier(ctx, p.id, q.id)
			case q.kind == restCharacter:
				d = s.dislikeSoldierCharacter(ctx, p.id, q.id)
			default:
				x, ok := s.dislikeSoldier(ctx, p.id)
				if !ok {
					continue
				}
				y, ok := s.dislikeSoldier(ctx, q.id)
				if !ok {
					continue
				}
				if x.home > 0 && x.home == y.home {
					d -= 2
				}
				if x.race > 0 && y.race > 0 {
					d += .8 * s.dislikeRace(ctx, x.race, y.race)
				}
				if x.people <= 0 {
					x.people = s.soldierUnitPeople(ctx, p.id)
				}
				if y.people <= 0 {
					y.people = s.soldierUnitPeople(ctx, q.id)
				}
				if x.people > 0 && y.people > 0 {
					d += .5 * s.dislikePeople(ctx, x.people, y.people)
				}
				d = calcDislike(d)
			}
			i, j := 0, 0
			if p.kind == restCharacter && p.id == a {
				i = 1
			}
			if q.kind == restCharacter && q.id == b {
				j = 1
			}
			sums[i][j] += d * float64(p.amount) * float64(q.amount)
		}
	}
	weights := func(count, id int) [2]float64 {
		if id == 0 {
			return [2]float64{1 / float64(max(1, count)), 0}
		}
		w := min(1, .3+1/float64(count))
		return [2]float64{(1 - w) / float64(max(1, count-1)), w}
	}
	x, y := weights(n, a), weights(m, b)
	return sums[1][1]*x[1]*y[1] + sums[1][0]*x[1]*y[0] + sums[0][1]*x[0]*y[1] + sums[0][0]*x[0]*y[0]
}

// Change_Item_Amount (mstd_item_and_possession_list): Fix and Frac.
func transferChange(whole int, fraction, delta float64) (int, float64) {
	fix := math.Trunc(delta)
	whole += int(fix)
	fraction += delta - fix
	if fraction >= 1 {
		whole++
		fraction--
	} else if fraction < 0 {
		whole--
		fraction++
	}
	if whole <= -1 {
		return 0, 0
	}
	return whole, fraction
}

// Create_Enumeration_from_POL (mstd_string_and_text:1829) with plain
// amounts instead of Describe_Weight and Number_Description.
func (s *simulation) transferEnumeration(ctx context.Context, items []transferSlot, amounts bool) (string, string, error) {
	var en, de []string
	for _, slot := range items {
		var name, plural, german, plural2 string
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_item_name,''),coalesce(ds_plural_name,''),coalesce(ds_item_name_german,''),coalesce(ds_plural_name_german,'') FROM tkey_item WHERE id_item=?`, slot.item).
			Scan(&name, &plural, &german, &plural2)
		if err != nil {
			return "", "", err
		}
		if slot.amount != 1 && plural != "" {
			name = plural
		}
		if slot.amount != 1 && plural2 != "" {
			german = plural2
		}
		if amounts {
			n := strconv.FormatFloat(math.RoundToEven(slot.amount*1000)/1000, 'f', -1, 64)
			name, german = n+" "+name, strings.Replace(n, ".", ",", 1)+" "+german
		}
		en, de = append(en, name), append(de, german)
	}
	join := func(list []string, and string) string {
		if len(list) < 2 {
			return strings.Join(list, "")
		}
		return strings.Join(list[:len(list)-1], ", ") + and + list[len(list)-1]
	}
	return join(en, " and "), join(de, " und "), nil
}
