// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

func init() {
	playerActions["DITM"] = playerAction{routine: "myr_Destroy_ITeM", kinds: []int{restCharacter, restGroup}, maxParams: -1, run: (*simulation).destroyItems,
		params: func(args []argument) bool {
			// myr_Destroy_ITeM (:6013) only checks the last item name.
			for i := 0; i < len(args); i += 2 {
				if !checkNumber(args, i, false, true, true) || i+1 == len(args) || i+2 == len(args) && !marketItemSyntax(args[i+1]) {
					return false
				}
			}
			return true
		}}
}

// Destroy_Item (msim_organizational_actions_transfer:602). The wrapper
// passes the available day by reference but the action never reduces it.
func (s *simulation) destroyItems(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	var request []marketSlot
	for i := 1; i+1 < len(args); i += 2 {
		id, err := s.orderItemID(ctx, args[i+1].text)
		if err != nil {
			return r, err
		}
		if id == 0 {
			err = s.actionFeedback(ctx, o, &r, "DITM requires a known item after each amount.", "DITM erfordert nach jeder Menge einen bekannten Gegenstand.")
			return r, err
		}
		amount := optionalFloat(args, i, -1)
		// Add_to_Possession_List combines duplicate requests before testing -1.
		request, _ = marketAdd(request, id, amount)
	}
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	// The empty target bypasses Check_Constellation_Of_Spheres (:494).
	n, err := s.marketNames(ctx, r.actor, people)
	if err != nil {
		return r, err
	}
	text := func(id int, en, de []any) error { return s.orderText(ctx, o, &r, id, en, de) }
	problem, err := s.itemRequirements(ctx, people, .05, 1)
	if err != nil {
		return r, err
	}
	if n.group {
		if len(people) == 0 {
			problem = 2211
		}
	} else {
		if people[0].hospital {
			problem = 8204
		}
		if people[0].dead {
			problem = 8182
		}
	}
	if problem != 0 {
		err = text(problem, []any{n.en}, []any{n.de})
		return r, err
	}
	owner := marketOwner(r.actor.kind)
	var destroyed, missing, protected, replacements []transferSlot
	for _, req := range request {
		slot := transferSlot{item: req.item, amount: req.amount, condition: 1}
		var held float64
		var destructible, spell bool
		var broken int
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(sum(dl_amount+dn_fraction),0),coalesce(max(db_destructible),0),coalesce(max(fi_broken_item),0),coalesce(max(db_equip AND fi_continuous_effect>0),0)
 FROM trel_`+owner+`_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_`+owner+`=? AND fi_item=?`, r.actor.id, slot.item).Scan(&held, &destructible, &broken, &spell)
		if err != nil {
			return r, err
		}
		switch {
		case held == 0:
			slot.amount = 2
			missing = append(missing, slot)
		case !destructible:
			slot.amount = 2
			protected = append(protected, slot)
		case spell && !n.group:
			err = s.actionFeedback(ctx, o, &r, "DITM cannot remove items with continuous spell effects yet.", "DITM kann Gegenstände mit Dauerzauberwirkung noch nicht entfernen.")
			return r, err
		default:
			// The replacement uses the whole holding even for a partial loss (#146).
			if broken > 0 {
				replacements = append(replacements, transferSlot{item: broken, amount: held, condition: 1})
			}
			if slot.amount == -1 {
				slot.amount = held
			}
			slot.amount = min(slot.amount, held)
			destroyed = append(destroyed, slot)
		}
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return r, err
	}
	if err = text(s.randomSelect(8650, 2), []any{date, n.theEn}, []any{datum, n.theDe}); err != nil {
		return r, err
	}
	if len(request) == 0 {
		err = text(8652, []any{n.heEn}, []any{n.heDe})
		return r, err
	}
	for i, list := range [][]transferSlot{destroyed, protected, missing} {
		if len(list) == 0 {
			continue
		}
		en, de, err := s.transferEnumeration(ctx, list, i == 0)
		if err != nil {
			return r, err
		}
		id := 8655
		switch i {
		case 0:
			id = s.randomSelect(8653, 2)
			r.status = 7
		case 1:
			if len(destroyed) > 0 {
				id = 8656
				r.status = 6
			}
		case 2:
			id = 8657
			if len(protected)+len(destroyed) > 0 {
				id = 8658
			}
			if len(destroyed) > 0 {
				r.status = 6
			}
		}
		if err = text(id, []any{n.heEn, en, n.hisEn}, []any{n.heDe, de}); err != nil {
			return r, err
		}
	}
	for _, slot := range destroyed {
		if slot.amount < 0 {
			s.record(ctx, true, "mstd_item_and_possession_list: Get_Item_From", "Negative amount")
			continue
		}
		if err = s.changeItemAmount(ctx, owner, r.actor.id, slot.item, -slot.amount, 1); err != nil {
			return r, err
		}
	}
	for _, slot := range replacements {
		if err = s.changeItemAmount(ctx, owner, r.actor.id, slot.item, slot.amount, 1); err != nil {
			return r, err
		}
	}
	err = s.reduceTime(ctx, people, 0, gobTimeLeft(people), r.status)
	return r, err
}
