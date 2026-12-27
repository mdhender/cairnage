// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"math"
)

const tavernMinimum = 45. / 1440

// Visit_Taverns (msim_character_actions_information:3765), after the
// accidental adventure check. d_money_amount is never read (#153).
func (s *simulation) visitTaverns(ctx context.Context, o executionOrder, r *orderResult, people []restMember, buildingID int, days *float64, urgent bool, money float64, significance int) (int, error) {
	if *days < tavernMinimum {
		return 2, s.chatSay(ctx, r.report, 2602, 2, []any{"time"}, []any{"Zeit"})
	}
	location, err := s.physicalLocationOf(ctx, gameObject{kind: r.actor.kind, id: r.actor.id}, false)
	if err != nil {
		return 0, err
	}
	// Taverns_Init_All (:1128) rejects even visitors inside their chosen tavern.
	if location.kind != gobHabitation {
		return 2, s.chatSay(ctx, r.report, 2600, 2, nil, nil)
	}
	// The SQLite market key permits only one row per habitation.
	var food, luxury sql.NullFloat64
	err = s.db.QueryRowContext(ctx, `SELECT dn_food,dn_luxury_goods FROM tkey_market WHERE fi_habitation=?`, location.id).Scan(&food, &luxury)
	if errors.Is(err, sql.ErrNoRows) {
		return 2, s.chatSay(ctx, r.report, 2661, 2, nil, nil)
	}
	if err != nil {
		return 0, err
	}
	if !food.Valid || !luxury.Valid {
		s.record(ctx, true, "msim_character_actions_information: Taverns_Init_All", "Invalid use of Null")
		return 2, nil
	}
	enoughFood := food.Float64 > .2*randomVariation(.25, s.random.Float64())
	enoughLuxury := luxury.Float64 > .2*randomVariation(.25, s.random.Float64())
	if !enoughFood || !enoughLuxury {
		return 2, s.chatSay(ctx, r.report, 2661, 2, nil, nil)
	}
	able, err := s.tavernAble(ctx, people)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, p := range able {
		count += p.amount
	}
	if buildingID == 0 {
		var population int
		if err := s.db.QueryRowContext(ctx, `SELECT coalesce(cf_inhabitants,0) FROM tkey_habitation WHERE id_habitation=?`, location.id).Scan(&population); err != nil {
			return 0, err
		}
		capacity := float64(population) * randomVariation(.2, s.random.Float64())
		if population < 100 || capacity < float64(count) {
			return 2, s.chatSay(ctx, r.report, 2604, 2, nil, nil)
		}
	} else if ok, err := s.tavernBuilding(ctx, r.report, buildingID, count); err != nil || !ok {
		return 2, err
	}
	supply := float64(float32(.6*float64(float32(food.Float64)) + .4*float64(float32(luxury.Float64))))
	rate := 2 * randomVariation(3, s.random.Float64()) / max(supply, .0001)
	n, err := s.marketNames(ctx, r.actor, people)
	if err != nil {
		return 0, err
	}
	place := marketPlace{kind: location.kind, id: location.id}
	if err := s.marketPlaceName(ctx, &place); err != nil {
		return 0, err
	}
	if buildingID != 0 {
		if err := s.itemMaterial(ctx, r.actor); err != nil {
			return 0, err
		}
	}
	if ok, err := s.marketEnsure(ctx, o, r, people, n, place, nil, [2]string{}, true, false); err != nil || !ok {
		return 2, err
	}
	// VTAV omits the traveling restriction, but like ENTB checks whether
	// *any* member is imprisoned, hospitalized, dead or enslaved (#40).
	if n.group {
		status, err := s.buildingStatus(ctx, r.actor, false)
		if err != nil {
			return 2, err
		}
		if status != 0 {
			a, b, err := s.leadingSentence(ctx, o, location, [2]string{n.en, n.de}, [2]string{"something", "etwas"}, [2]string{place.en, place.de}, [2]string{})
			if err != nil {
				return 2, err
			}
			if err := s.orderText(ctx, o, r, 90, a, b); err != nil {
				return 2, err
			}
			return 2, s.orderText(ctx, o, r, status, []any{n.en}, []any{n.de})
		}
	}
	if buildingID != 0 {
		// #95, #153: the find switch is true but d_hiddeness_of_target is
		// missing. No specific request reaches Enter_Dungeon_By_Accident.
		s.record(ctx, true, "mstd_character_actions_check: Check_Same_Physical_Location", "Type mismatch")
		en, de, _, err := s.locationName(ctx, gameObject{kind: gobBuilding, id: buildingID})
		if err != nil {
			return 0, err
		}
		e, d, err := s.leadingSentence(ctx, o, location, [2]string{n.en, n.de}, [2]string{en, de}, [2]string{place.en, place.de}, [2]string{})
		if err != nil {
			return 0, err
		}
		return 2, s.orderText(ctx, o, r, 90, e, d)
	}
	visitors, err := s.tavernVisitors(ctx, r.report, r.actor.worldMap, able, *days*rate, urgent)
	if err != nil {
		return 0, err
	}
	if len(visitors) == 0 {
		return 5, s.chatSay(ctx, r.report, 2611, 2, nil, nil)
	}
	// Correct_Time (:3674) considers the entire party, not just entrants.
	spent, err := s.visitTime(ctx, r, *days, rate, 0)
	if err != nil || spent <= tavernMinimum {
		return 5, err
	}
	for _, p := range visitors {
		if p.kind == restCharacter {
			if err := s.skillExperienceByDoing(ctx, p.id, 2, 1, .5, spent); err != nil {
				return 0, err
			}
		}
	}
	en, de, err := s.payVisit(ctx, visitors, spent*rate)
	if err != nil {
		return 0, err
	}
	if err := s.tavernEvents(ctx, o, r, visitors, location, buildingID, spent, 0, significance); err != nil {
		return 6, err
	}
	*days -= spent
	// Even if the events picked a famous inn, Building_Apply_Moral_Bonus
	// selects dd_morale but accesses dn_morale, so nothing changes (#153).
	if err := s.chatAdd(ctx, r.report, en, de); err != nil {
		return 6, err
	}
	if err := s.tavernHangover(ctx, r.report, r.actor.worldMap, visitors, spent); err != nil {
		return 6, err
	}
	return 7, nil
}

// Taverns_Is_Building_Tavern (:1064) checks capacity even after failing
// the flags test. A missing row triggers the local handler after text 2606.
func (s *simulation) tavernBuilding(ctx context.Context, report, id, count int) (bool, error) {
	var open bool
	var capacity int
	err := s.db.QueryRowContext(ctx, `SELECT db_public AND db_working AND db_inhabitated AND db_serve_intoxicants AND db_entertainment,coalesce(dl_maximum_visitors,0)
 FROM tkey_building JOIN tfix_building_type ON id_building_type=fi_building_type WHERE id_building=?`, id).Scan(&open, &capacity)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, "msim_character_actions_information: Taverns_Is_Building_Tavern", "No current record")
		if report == 0 {
			return false, nil
		}
		return false, s.chatSay(ctx, report, 2606, 1, nil, nil)
	}
	if err != nil {
		return false, err
	}
	if report == 0 {
		return open && capacity >= count, nil
	}
	if !open {
		if err := s.chatSay(ctx, report, 2607, 2, nil, nil); err != nil {
			return false, err
		}
	}
	if capacity < count {
		return false, s.chatSay(ctx, report, 2609, 2, nil, nil)
	}
	return open, nil
}

// Minimum_Money_Possession (:1387). The group object really has id=12
// and id2=actor.id (#153). Body membership, not soul membership, controls
// the division and the minimum personal balance.
func (s *simulation) tavernFunds(ctx context.Context, a executor) (float64, error) {
	if a.kind == restCharacter {
		return s.marketMoney(ctx, a.kind, a.id)
	}
	amount, err := s.marketMoney(ctx, restGroup, restGroup)
	if err != nil {
		return 0, err
	}
	var soldiers int
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(sum(dl_amount),0) FROM tkey_soldier_unit WHERE fi_group=?`, a.id).Scan(&soldiers); err != nil {
		return 0, err
	}
	ids, err := s.tradeRows(ctx, tradeID, `SELECT id_character FROM tkey_character WHERE fi_group=?`, a.id)
	if err != nil {
		return 0, err
	}
	if size := soldiers + len(ids); size > 0 {
		amount /= float64(size)
	}
	if soldiers == 0 && len(ids) > 0 {
		least := math.Inf(1)
		for _, id := range ids {
			owned, err := s.marketMoney(ctx, restCharacter, id)
			if err != nil {
				return 0, err
			}
			least = min(least, owned)
		}
		amount += least
	}
	groups, err := s.tradeRows(ctx, tradeID, `SELECT id_group FROM tkey_group WHERE fi_parent_group=?`, a.id)
	if err != nil {
		return 0, err
	}
	for _, id := range groups {
		sub := executor{kind: restGroup, id: id}
		members, err := s.restMembers(ctx, sub)
		if err != nil {
			return 0, err
		}
		able, err := s.tavernAble(ctx, members)
		if err != nil {
			return 0, err
		}
		if len(able) > 0 {
			funds, err := s.tavernFunds(ctx, sub)
			if err != nil {
				return 0, err
			}
			amount = min(amount, funds)
		}
	}
	return amount, nil
}
