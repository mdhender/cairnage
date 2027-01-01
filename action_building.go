// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

func init() {
	// morg_player_order_code:4056,4176. EXIB's reversed UBound check
	// skips validation of the building when urgency is present (#155).
	playerActions["ENTB"] = playerAction{routine: "myr_ENTer_Building", kinds: []int{restCharacter, restGroup}, maxParams: 2,
		params: func(args []argument) bool { return len(args) <= 2 && habitationSyntax(args) }, run: (*simulation).buildingOrder}
	playerActions["EXIB"] = playerAction{routine: "myr_EXIt_Building", kinds: []int{restCharacter, restGroup}, maxParams: 2,
		params: func(args []argument) bool { return len(args) == 2 || len(args) < 2 && habitationSyntax(args) }, run: (*simulation).buildingOrder}
}

func (s *simulation) buildingOrder(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	id, err := s.examinePlaceID(ctx, gobBuilding, args)
	if err != nil {
		return r, err
	}
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	n, err := s.marketNames(ctx, r.actor, people)
	if err != nil {
		return r, err
	}
	actor := gameObject{kind: r.actor.kind, id: r.actor.id}
	at, err := s.locationOf(ctx, actor)
	if err != nil {
		return r, err
	}
	start := gobTimeLeft(people)
	days := start
	target := gameObject{kind: gobBuilding, id: id}
	if o.code == "ENTB" {
		var urgent bool
		if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(db_default_urgency),0) FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=?`, o.id).Scan(&urgent); err != nil {
			return r, err
		}
		r.status, err = s.enterBuilding(ctx, o, &r, people, n, actor, at, target, &days, optionalBool(args, 2, urgent))
	} else {
		r.status, err = s.exitBuilding(ctx, o, &r, people, n, at, target, &days)
	}
	if err != nil {
		return r, err
	}
	return r, s.reduceTime(ctx, people, start-days, start, r.status)
}

// Ensure_Correct_Action_Parameters, msim_enter_building:115. Unlike
// ENTH this passes False for b_call_find_routine, bypassing #95.
func (s *simulation) buildingEntryChecks(ctx context.Context, o executionOrder, r *orderResult, n marketActor, at, target gameObject) (bool, error) {
	name, exists, err := s.examinePlaceName(ctx, target, o.position)
	if err != nil {
		return false, err
	}
	place, valid, err := s.examinePlaceName(ctx, at, o.position)
	if err != nil {
		return false, err
	}
	var en, de string
	failed := false
	add := func(id int, values [2]string) {
		failed = true
		a, b := s.filledText(ctx, id, []any{values[0]}, []any{values[1]})
		en, de = habitationConcat(en, a), habitationConcat(de, b)
	}
	if !exists || target.id == 0 {
		add(1929, name)
	}
	switch {
	case at.kind == gobNone:
		date, datum, err := s.restDate(ctx)
		if err != nil {
			return false, err
		}
		add(2210, [2]string{date, datum})
	case at.kind == restGroup:
		add(2231, place)
	case !valid || at.kind != gobArea && at.kind != gobHabitation:
		add(2209, place)
	}
	if !failed {
		spirit, err := s.restSpirit(ctx, r.actor, r.actor.id)
		if err != nil {
			return false, err
		}
		if spirit {
			panic("Check_Constellation_Of_Spheres: spirit space") // #39
		}
		status, err := s.buildingStatus(ctx, r.actor, true)
		if err != nil {
			return false, err
		}
		if status > 0 {
			add(status, [2]string{n.en, n.de})
		}
	}
	if !failed {
		return true, nil
	}
	a, b, err := s.leadingSentence(ctx, o, at, [2]string{n.en, n.de}, name, place, [2]string{"a building was to be entered", "versucht wurde, ein Gebäude zu betreten"})
	if err != nil {
		return false, err
	}
	if err := s.orderText(ctx, o, r, 90, a, b); err != nil {
		return false, err
	}
	return false, s.actionFeedback(ctx, o, r, en, de)
}

// MUST_BE_FALSE_FOR_ALL uses the 'any' query. Its unparenthesized
// OR counts every direct group member as flagged (#40). The broken
// fi_in_group fallback never finds soldiers. Last failure wins.
func (s *simulation) buildingStatus(ctx context.Context, actor executor, checkTravel bool) (int, error) {
	var status int
	query := `SELECT CASE WHEN ?2 AND db_soul_currently_moving THEN 2217 WHEN db_enslaved THEN 8197 WHEN dd_current_health<=0 THEN 8182
 WHEN db_hospitalized THEN 8204 WHEN db_imprisoned THEN 8190 ELSE 0 END FROM tkey_character WHERE id_character=?1`
	if actor.kind == restGroup {
		query = `SELECT CASE WHEN ?2 AND (SELECT p.db_currently_moving FROM tkey_group g JOIN tkey_group p ON p.id_group=iif(g.fi_parent_group>0,g.fi_parent_group,g.id_group) WHERE g.id_group=?1) THEN 2219
 WHEN max(id_group=?1 OR db_enslaved) THEN 8199 WHEN max(dd_current_health<=0) THEN 8184 WHEN max(db_hospitalized) THEN 8206 WHEN max(db_imprisoned) THEN 8193 ELSE 0 END
 FROM tkey_character JOIN tkey_group ON fi_soul_in_group=id_group WHERE id_group=?1 OR fi_parent_group=?1`
	}
	err := s.db.QueryRowContext(ctx, query, actor.id, checkTravel).Scan(&status)
	return status, err
}

// Enter_Building (msim_enter_building:88). The location check above
// preempts the branches for being inside another building or group.
func (s *simulation) enterBuilding(ctx context.Context, o executionOrder, r *orderResult, people []restMember, n marketActor, actor, at, target gameObject, days *float64, urgent bool) (int, error) {
	if ok, err := s.buildingEntryChecks(ctx, o, r, n, at, target); err != nil || !ok {
		return 2, err
	}
	if n.group {
		en, de, err := s.groupName(ctx, actor.id)
		if err != nil {
			return 2, err
		}
		n.theEn, n.theDe, n.heEn = "the "+en, "die "+de, "it"
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return 2, err
	}
	var en, de string
	var public, lodging bool
	var site, appearance int
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(ds_building_name,''),coalesce(ds_building_name_german,''),coalesce(db_public,0),coalesce(db_lodging,0),
 iif(db_special_site,1,2),coalesce(fi_appearance_text,0) FROM tkey_building LEFT JOIN tfix_building_type ON id_building_type=fi_building_type WHERE id_building=?`, target.id).Scan(&en, &de, &public, &lodging, &site, &appearance)
	if err != nil {
		return 2, err
	}
	if err := s.orderText(ctx, o, r, 8700, []any{date, n.theEn, en, site}, []any{datum, n.theDe, de, site}); err != nil {
		return 2, err
	}
	parent, err := s.locationOf(ctx, target)
	if err != nil {
		return 2, err
	}
	find := at.kind == gobHabitation
	if find {
		if parent != at {
			x, y, _, err := s.locationName(ctx, at)
			if err != nil {
				return 2, err
			}
			return 2, s.orderText(ctx, o, r, 8704, []any{x}, []any{y})
		}
	} else {
		if parent.kind == gobEstate {
			parent, err = s.locationOf(ctx, parent)
			if err != nil {
				return 2, err
			}
		}
		if parent != at {
			return 2, s.orderText(ctx, o, r, 8705, []any{n.theEn}, []any{n.theDe})
		}
		sub, err := s.subareaLocationIn(ctx, actor)
		if err != nil {
			return 2, err
		}
		// Buildings and estates both use Subarea_Center.
		find = !s.isSameSubareaLocation(ctx, sub, subareaLocation{axis: 1})
	}
	if find {
		f := search{simulation: s, actor: actor, position: o.position, people: people, scope: searchScope{towns: true}}
		result, err := f.resolve(ctx, target, *days)
		if err != nil {
			return 2, err
		}
		*days = result.left
		if err := result.finish(ctx, r.report, false); err != nil || result.status != 7 {
			return result.status, err
		}
	}
	cost := 5. / 1440 * randomVariation(.2, s.random.Float64())
	if *days < cost {
		return 4, s.orderText(ctx, o, r, 8706, []any{n.heEn}, []any{n.heDe})
	}
	*days -= cost
	allowed, err := s.buildingAccess(ctx, o.position, actor, target.id)
	if err != nil {
		return 2, err
	}
	if !allowed && public && !lodging {
		status, err := s.visitBuilding(ctx, o, r, people, target.id, days, urgent)
		if err != nil {
			return status, err
		}
		return status, s.orderText(ctx, o, r, 8734, []any{site}, []any{site})
	}
	if appearance > 0 {
		if err := s.orderText(ctx, o, r, appearance, nil, nil); err != nil {
			return 2, err
		}
	}
	if !allowed {
		if !public {
			return 2, s.orderText(ctx, o, r, 8709, []any{n.heEn}, []any{n.heDe, n.theDe})
		}
		if err := s.orderText(ctx, o, r, 8708, []any{n.heEn}, []any{n.heDe}); err != nil {
			return 2, err
		}
	}
	if ok, err := s.relocateWithText(ctx, o, r, people, target, subareaLocation{axis: 1}, 1); err != nil || !ok {
		return 2, err
	}
	return 7, s.orderText(ctx, o, r, 8707, []any{n.heEn}, []any{n.heDe})
}

// Game_Position_Of and Owner_Of (mstd_game_object:3267,3500) prefer
// personal possession, then title, then the local ruler. Under_Siege is
// an empty function. Military alliances use the owners, not controllers.
func (s *simulation) buildingOwner(ctx context.Context, id int) (int, error) {
	var owner int
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(nullif(b.fi_personal_possession,0),t.fi_title_holder,0)
 FROM tkey_building b LEFT JOIN tkey_habitation h ON h.id_habitation=b.fi_habitation AND b.fi_habitation>0
 LEFT JOIN tkey_estate e ON e.id_estate=b.fi_estate AND b.fi_estate>0
 LEFT JOIN tkey_title t ON t.id_title>0 AND t.id_title=CASE WHEN b.fi_titular_possession>0 THEN b.fi_titular_possession
 WHEN b.fi_habitation>0 THEN iif(h.fi_government_type<>1,h.fi_current_ruler,0) ELSE e.fi_current_ruler END WHERE b.id_building=?`, id).Scan(&owner)
	return owner, err
}

func (s *simulation) buildingAccess(ctx context.Context, position int, actor gameObject, id int) (bool, error) {
	owner, err := s.buildingOwner(ctx, id)
	if err != nil || owner == 0 {
		return false, err
	}
	other, err := s.restOwner(ctx, executor{kind: restCharacter, id: owner})
	if err != nil || other != 0 && other == position {
		return err == nil, err
	}
	var allied bool
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_character a JOIN tkey_character b ON b.id_character=?1
 JOIN tkey_alliance ON id_alliance IN (a.fi_primary_political_affiliation,a.fi_secondary_political_affiliation)
 AND id_alliance IN (b.fi_primary_political_affiliation,b.fi_secondary_political_affiliation)
 WHERE id_alliance>0 AND db_military_cooperation AND a.id_character=iif(?2=12,(SELECT fi_leading_character FROM tkey_group WHERE id_group=?3),?3))`, owner, actor.kind, actor.id).Scan(&allied)
	return allied, err
}

// Exit_Building (msim_enter_building:372). Zero means any building.
func (s *simulation) exitBuilding(ctx context.Context, o executionOrder, r *orderResult, people []restMember, n marketActor, at, target gameObject, days *float64) (int, error) {
	place, err := s.physicalLocationOf(ctx, gameObject{kind: r.actor.kind, id: r.actor.id}, true)
	if err != nil {
		return 2, err
	}
	x, y, _, err := s.locationName(ctx, place)
	if err != nil {
		return 2, err
	}
	if ok, err := s.marketEnsure(ctx, o, r, people, n, marketPlace{kind: place.kind, en: x, de: y}, nil, [2]string{}, true, false); err != nil || !ok {
		return 2, err
	}
	if n.group {
		en, de, err := s.groupName(ctx, r.actor.id)
		if err != nil {
			return 2, err
		}
		n.theEn, n.theDe, n.heEn = "the "+en, "die der "+de, "everyone"
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return 2, err
	}
	if target.id == 0 {
		err = s.orderText(ctx, o, r, 8721, []any{date, n.theEn, n.heEn}, []any{datum, n.theDe, n.heDe})
	} else {
		var exists bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_building WHERE id_building=?)`, target.id).Scan(&exists); err != nil {
			return 2, err
		}
		if !exists {
			return 2, s.orderText(ctx, o, r, 8723, []any{date, n.theEn, target.id}, []any{datum, n.theDe, target.id, n.heDe})
		}
		en, de, _, err := s.locationName(ctx, target)
		if err != nil {
			return 2, err
		}
		if err := s.orderText(ctx, o, r, 8722, []any{date, n.theEn, en}, []any{datum, n.theDe, de}); err != nil {
			return 2, err
		}
	}
	if err != nil {
		return 2, err
	}
	member := at.kind == restGroup
	if member {
		en, de, err := s.groupName(ctx, at.id)
		if err != nil {
			return 2, err
		}
		if err := s.orderText(ctx, o, r, 8726, []any{n.heEn, en}, []any{n.heDe, de}); err != nil {
			return 2, err
		}
		at, err = s.locationOf(ctx, at)
		if err != nil {
			return 2, err
		}
	}
	if at.kind != gobBuilding {
		text := 8729
		if member {
			text = 8728
		}
		return 2, s.orderText(ctx, o, r, text, []any{n.heEn}, []any{n.heDe})
	}
	if target.id != 0 && at != target {
		text := 8725
		if member {
			text = 8727
		}
		en, de, _, err := s.locationName(ctx, at)
		if err != nil {
			return 2, err
		}
		return 2, s.orderText(ctx, o, r, text, []any{n.heEn, en}, []any{n.heDe, de})
	}
	if member {
		return 2, nil
	}
	cost := 10. / 1440 * randomVariation(.2, s.random.Float64())
	if *days < cost {
		return 4, s.orderText(ctx, o, r, 8730, []any{n.heEn}, []any{n.heDe})
	}
	*days -= cost
	parent, err := s.locationOf(ctx, at)
	if err != nil {
		return 1, err
	}
	if ok, err := s.relocateWithText(ctx, o, r, people, parent, subareaLocation{axis: 1}, 1); err != nil || !ok {
		return 1, err
	}
	return 7, s.orderText(ctx, o, r, 8724, []any{n.heEn, n.hisEn}, []any{n.heDe, n.hisDe})
}
