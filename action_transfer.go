// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func init() {
	// The wrapper also accepts buildings and rural or urban population
	// groups (morg_player_order_code:2951). lookupActor resolves only
	// characters, groups and soldier units, so those executors end with
	// the wrong-position report; groups are rejected in transferItems.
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

type transferOwned struct {
	item              int
	amount, condition float64
	divisible         bool
}

// transferPlace is a game object for Location_Of and Physical_Location_Of.
type transferPlace struct{ kind, id, x, y int }

// Location_Of for a character and Physical_Location_Of(..., True): the
// direct container and the first area, habitation, building or dungeon.
func (s *simulation) transferPlaces(ctx context.Context, character int) (transferPlace, transferPlace, error) {
	var direct, physical transferPlace
	var group, town, building, dungeon, world, x, y int
	err := s.db.QueryRowContext(ctx, `SELECT fi_soul_in_group,fi_soul_in_habitation,fi_soul_in_building,fi_soul_in_dungeon,
 iif(db_separated_soul,fi_soul_map,fi_body_map),iif(db_separated_soul,fi_soul_x_coord,fi_body_x_coord),iif(db_separated_soul,fi_soul_y_coord,fi_body_y_coord)
 FROM tkey_character WHERE id_character=?`, character).Scan(&group, &town, &building, &dungeon, &world, &x, &y)
	if err != nil {
		return direct, physical, err
	}
	seen := map[int]bool{}
	for first := true; ; first = false {
		var p transferPlace
		switch {
		case group > 0:
			p = transferPlace{kind: restGroup, id: group}
		case town > 0:
			p = transferPlace{kind: 13, id: town}
		case building > 0:
			p = transferPlace{kind: 5, id: building}
		case dungeon > 0:
			p = transferPlace{kind: 8, id: dungeon}
		default:
			p = transferPlace{kind: 4, id: world, x: x, y: y}
		}
		if first {
			direct = p
		}
		if p.kind != restGroup || seen[p.id] {
			return direct, p, nil
		}
		seen[p.id] = true
		err := s.db.QueryRowContext(ctx, `SELECT fi_parent_group,fi_habitation,fi_building,fi_dungeon,fi_map,fi_x_coord,fi_y_coord FROM tkey_group WHERE id_group=?`, p.id).
			Scan(&group, &town, &building, &dungeon, &world, &x, &y)
		if err != nil {
			return direct, p, err
		}
	}
}

// Leading_Sentence_For_User_Error (morg_player_order_execution:2130).
func (s *simulation) transferLead(ctx context.Context, o executionOrder, r *orderResult, actor, target [2]string) error {
	var desc, german string
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_order_description,''),coalesce(ds_order_description_german,'') FROM tfix_order WHERE id_order_code=?`, o.code).Scan(&desc, &german)
	if errors.Is(err, sql.ErrNoRows) {
		desc, german = "<#1> was trying to do something, but couldn't remember what it was", "<#1> irgendetwas etwas machen wollte, sich aber nicht mehr daran erinnen konnte, was"
	} else if err != nil {
		return err
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return err
	}
	desc = s.fillTemplate(ctx, desc, false, []any{actor[0], target[0]})
	german = s.fillTemplate(ctx, german, true, []any{actor[1], target[1]})
	return s.orderText(ctx, o, r, 90, []any{date, desc}, []any{datum, german})
}

// myr_TRansfer_ITem (morg_player_order_code:2955–3010) and Transfer_Item
// (msim_organizational_actions_transfer:177–520) for one character giving
// to another character of the same position.
func (s *simulation) transferItems(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	reject := func(en, de string) (orderResult, error) {
		err := s.actionFeedback(ctx, o, &r, en, de)
		return r, err
	}
	if r.actor.kind != restCharacter || len(people) != 1 {
		return reject("TRIT supports only a character giving items.", "TRIT unterstützt nur einen Charakter als Geber.")
	}
	giver := people[0]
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
			name := strings.TrimSpace(args[i+1].text)
			err := s.db.QueryRowContext(ctx, `SELECT id_item FROM tkey_item WHERE id_item>0 AND (CAST(id_item AS TEXT)=?1 OR upper(?1) IN
 (upper(ds_item_name),upper(ds_plural_name),upper(ds_item_name_german),upper(ds_plural_name_german))) ORDER BY id_item LIMIT 1`, name).Scan(&slot.item)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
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
	case restCharacter:
		owner, err := s.restOwner(ctx, target)
		if err != nil {
			return r, err
		}
		// Belongs_to_Same_Game_Position makes Find_Main a trivial case.
		// Other positions need the search rules and the receiver report.
		if owner == 0 || owner != o.position {
			return reject("TRIT can only give items to a character of your own position.", "TRIT kann Gegenstände nur an Charaktere der eigenen Position übergeben.")
		}
	default:
		// Dislike_Level_Person_List (mstd_game_object) is not ported.
		return reject("TRIT cannot give items to a group yet.", "TRIT kann noch keine Gegenstände an Gruppen übergeben.")
	}
	var giverPlace, targetDirect, targetPlace transferPlace
	if _, giverPlace, err = s.transferPlaces(ctx, giver.id); err != nil {
		return r, err
	}
	var receiver restMember
	if target.kind == restCharacter {
		if targetDirect, targetPlace, err = s.transferPlaces(ctx, target.id); err != nil {
			return r, err
		}
		members, err := s.restMembers(ctx, target)
		if err != nil {
			return r, err
		}
		if len(members) != 1 {
			return r, fmt.Errorf("character #%d not found", target.id)
		}
		receiver = members[0]
		// Check_Same_Physical_Location moves the giver to the target's
		// subarea with Movement_Main, which is not ported here.
		if targetDirect.kind == 4 && giverPlace == targetPlace {
			var same bool
			err := s.db.QueryRowContext(ctx, `SELECT a.dy_half_axis=b.dy_half_axis AND a.dd_traverse_point=b.dd_traverse_point FROM tkey_character a JOIN tkey_character b ON b.id_character=? WHERE a.id_character=?`, target.id, giver.id).Scan(&same)
			if err != nil {
				return r, err
			}
			if !same {
				return reject("TRIT cannot yet walk to another part of the area.", "TRIT kann noch nicht in einen anderen Teil des Gebiets gehen.")
			}
		}
	}
	names := func(p restMember) [2]string { return [2]string{p.en, p.de} }
	executor, receiverName := names(giver), [2]string{"something", "etwas"}
	if target.kind == restCharacter {
		receiverName = names(receiver)
	}
	failed := false
	fail := func(id int, en, de []any) error {
		if !failed {
			if err := s.transferLead(ctx, o, &r, executor, receiverName); err != nil {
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
	if target.id == giver.id {
		if err := fail(8110, []any{executor[0]}, []any{executor[1]}); err != nil {
			return r, err
		}
	}
	spirit, err := s.restSpirit(ctx, r.actor, 0)
	if err != nil {
		return r, err
	}
	var material bool
	if err := s.db.QueryRowContext(ctx, `SELECT (NOT db_separated_soul OR db_soul_materializing) AND NOT db_illusion FROM tkey_character WHERE id_character=?`, giver.id).Scan(&material); err != nil {
		return r, err
	}
	// Check_Constellation_Of_Spheres tests the target's sphere and body
	// with the acting character's values (#123) and stops.
	if spirit {
		panic("Check_Constellation_Of_Spheres: spirit space") // #39
	}
	if !material {
		panic("Check_Constellation_Of_Spheres: no material body") // #123
	}
	for _, p := range []struct {
		id   int
		name [2]string
	}{{giver.id, executor}, {receiver.id, receiverName}} {
		ability, err := s.forageAbleness(ctx, p.id, true, true)
		if err != nil {
			return r, err
		}
		if ability < .1 {
			if err := fail(8185, []any{p.name[0]}, []any{p.name[1]}); err != nil {
				return r, err
			}
		}
	}
	// Check_All_Parameters keeps only the last failing status text.
	for i, p := range []restMember{giver, receiver} {
		var imprisoned, moving bool
		if err := s.db.QueryRowContext(ctx, `SELECT db_imprisoned,db_currently_moving FROM tkey_character WHERE id_character=?`, p.id).Scan(&imprisoned, &moving); err != nil {
			return r, err
		}
		text := 0
		if i == 0 && imprisoned {
			text = 8190
		}
		if p.dead {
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
	if giver.hospital || giver.slave {
		text := 8204
		if giver.slave {
			text = 8197
		}
		if err := s.transferLead(ctx, o, &r, executor, receiverName); err != nil {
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
func (s *simulation) transferKernel(ctx context.Context, o executionOrder, r *orderResult, giver, receiver restMember, request []transferSlot, place transferPlace, days *float64, urgent bool) (int, error) {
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
	rows, err := s.db.QueryContext(ctx, `SELECT fi_item,dl_amount+dn_fraction,dn_item_condition,db_divisible FROM trel_character_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_character=? ORDER BY fi_item`, giver.id)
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
	giverFactor, err := s.transferFactor(ctx, giver.id, receiver.id, gain > 0)
	if err != nil {
		return 0, err
	}
	give, en, de, err := s.forageLoyalty(ctx, forageCheck{id: giver.id, wealth: gain * giverFactor, urgent: urgent,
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
	dislike, err := s.transferDislike(ctx, receiver.id, giver.id)
	if err != nil {
		return 0, err
	}
	receive := true
	if dislike > 1-.8+1.6*s.random.Float64() {
		factor, err := s.transferFactor(ctx, receiver.id, giver.id, gain > 0)
		if err != nil {
			return 0, err
		}
		receive, en, de, err = s.forageLoyalty(ctx, forageCheck{id: receiver.id, wealth: -gain * factor, urgent: urgent,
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
		if err := s.transferMove(ctx, giver.id, receiver.id, slot); err != nil {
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

// Factor_For_Wealth_Gain for two characters of the same position.
func (s *simulation) transferFactor(ctx context.Context, from, to int, positive bool) (float64, error) {
	d, err := s.transferDislike(ctx, from, to)
	if err != nil {
		return 0, err
	}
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
		return factor * 4, nil
	}
	return factor * .25, nil
}

// Calculate_Value_Of_Possession_List (mstd_item_and_possession_list:908)
// with Item_Current_Price (msim_economy:5257) at Location_Of_Until(giver,
// habitation, area). The wealth value includes magic and important items.
func (s *simulation) transferValue(ctx context.Context, items []transferSlot, place transferPlace, special bool) (float64, error) {
	town := 0
	if place.kind == 13 {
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

// Take_Away_Possession_List_From_GOB and Give_Possession_List_To_GOB for
// characters. Add_Character_Possession_List keeps the receiver's condition,
// and a new row takes the column default.
func (s *simulation) transferMove(ctx context.Context, from, to int, slot transferSlot) error {
	if slot.amount <= 0 {
		return nil
	}
	var whole int
	var fraction float64
	err := s.db.QueryRowContext(ctx, `SELECT dl_amount,dn_fraction FROM trel_character_x_item WHERE fi_character=? AND fi_item=?`, from, slot.item).Scan(&whole, &fraction)
	if err != nil {
		return err
	}
	whole, fraction = transferChange(whole, fraction, -slot.amount)
	if whole <= 0 && fraction <= 0 {
		_, err = s.db.ExecContext(ctx, `DELETE FROM trel_character_x_item WHERE fi_character=? AND fi_item=?`, from, slot.item)
	} else {
		_, err = s.db.ExecContext(ctx, `UPDATE trel_character_x_item SET dl_amount=?,dn_fraction=? WHERE fi_character=? AND fi_item=?`, whole, fraction, from, slot.item)
	}
	if err != nil {
		return err
	}
	whole, fraction = 0, 0
	err = s.db.QueryRowContext(ctx, `SELECT dl_amount,dn_fraction FROM trel_character_x_item WHERE fi_character=? AND fi_item=?`, to, slot.item).Scan(&whole, &fraction)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(?,?,0)`, to, slot.item); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	whole, fraction = transferChange(whole, fraction, slot.amount)
	if whole <= 0 && fraction <= 0 {
		_, err = s.db.ExecContext(ctx, `DELETE FROM trel_character_x_item WHERE fi_character=? AND fi_item=?`, to, slot.item)
	} else {
		_, err = s.db.ExecContext(ctx, `UPDATE trel_character_x_item SET dl_amount=?,dn_fraction=? WHERE fi_character=? AND fi_item=?`, whole, fraction, to, slot.item)
	}
	return err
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
