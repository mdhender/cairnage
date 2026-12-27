// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"strings"
)

func init() {
	// morg_player_order_code:3684,3806. Only the optional target follows
	// the character or group. Both wrappers pass just the resolved ID.
	for code, routine := range map[string]string{"EXAB": "myr_EXAmine_Building", "EXAH": "myr_EXAmine_Habitation"} {
		playerActions[code] = playerAction{routine: routine, kinds: []int{restCharacter, restGroup}, maxParams: 1,
			params: func(args []argument) bool { return len(args) <= 1 && habitationSyntax(args) },
			run:    (*simulation).examinePlace}
	}
}

// GOB_by_Name without a position (morg_player_order_execution:1422,1685).
// Numeric references survive even if missing. An explicit prefix selects
// the search table, not the type the wrapper ultimately passes to Ensure.
func (s *simulation) examinePlaceID(ctx context.Context, kind int, args []argument) (int, error) {
	name := strings.ToUpper(strings.Join(strings.Fields(optionalString(args, 1, "")), " "))
	if prefix, tail, ok := strings.Cut(name, "#"); ok {
		name = strings.TrimSpace(tail)
		if prefix = strings.TrimSpace(prefix); prefix != "" {
			if err := s.db.QueryRowContext(ctx, `SELECT coalesce(min(id_game_object),0) FROM tfix_game_object WHERE ds_input_letters=?`, prefix).Scan(&kind); err != nil {
				return 0, err
			}
		}
	}
	if name == "" || kind == gobNone {
		return 0, nil
	}
	if id, ok := (argument{text: name}).integer(); ok {
		return max(0, id), nil
	}
	if kind != gobBuilding && kind != gobHabitation {
		return 0, nil
	}
	place, err := s.lookupObjects(ctx, 0, []int{kind}, []argument{{text: name}})
	return place.id, err
}

// Examine_Building and Examine_Habitation (msim_character_actions_examine:
// 1539,1699). Neither reaches its description, sightings or time charge:
// even a visible target fails Check_Same_Physical_Location (#95).
func (s *simulation) examinePlace(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	actor := gameObject{kind: r.actor.kind, id: r.actor.id}
	kind := gobBuilding
	if o.code == "EXAH" {
		kind = gobHabitation
	}
	id, err := s.examinePlaceID(ctx, kind, args)
	if err != nil {
		return r, err
	}
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	place := gameObject{kind: kind, id: id}
	if kind == gobBuilding {
		place, err = s.physicalLocationOf(ctx, actor, false)
		if err == nil && id == 0 && place.kind == gobBuilding {
			// :1553 reads undeclared gob_building_location.id, not
			// gob_acting_location.id. The local handler returns 0 (#148).
			s.record(ctx, true, "msim_character_actions_examine: Examine_Building", "Object required")
			r.status = 0
			return r, nil
		}
	} else if id == 0 {
		place, err = s.locationOfUntil(ctx, actor, gobHabitation)
		if place.kind == gobHabitation {
			id = place.id
		}
	}
	if err != nil {
		return r, err
	}
	actorEn, actorDe, err := s.checkGOBName(ctx, actor, o.position)
	if err != nil {
		return r, err
	}
	// Check_GOB_OK combines target and location failures into one text.
	target := [2]string{"something", "etwas"}
	location := [2]string{"somewhere", "irgendwo"}
	var en, de string
	invalid := false
	add := func(text int, values [2]string) {
		invalid = true
		e, d := s.filledText(ctx, text, []any{values[0]}, []any{values[1]})
		en, de = habitationConcat(en, e), habitationConcat(de, d)
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return r, err
	}
	if id == 0 {
		add(2204, [2]string{date, datum})
	} else {
		var exists bool
		target, exists, err = s.examinePlaceName(ctx, gameObject{kind: kind, id: id}, o.position)
		if err != nil {
			return r, err
		}
		if !exists {
			add(1929, target)
		}
	}
	if place.kind == gobNone {
		add(2210, [2]string{date, datum})
	} else {
		var exists bool
		location, exists, err = s.examinePlaceName(ctx, place, o.position)
		if err != nil {
			return r, err
		}
		if !exists || kind == gobHabitation && place.kind != gobHabitation {
			add(2209, location)
		}
	}
	// Local_Add_Text_To_Report emits the lead only on the first failure.
	// In particular, a Stop in the material check may precede any text.
	failed := false
	fail := func(text int) error {
		if !failed {
			lead, leadDe, err := s.leadingSentence(ctx, o, place, [2]string{actorEn, actorDe}, target, location, [2]string{})
			if err != nil {
				return err
			}
			if err := s.orderText(ctx, o, &r, 90, lead, leadDe); err != nil {
				return err
			}
			failed = true
		}
		if text == 0 {
			if en == "" && de == "" {
				return nil
			}
			return s.actionFeedback(ctx, o, &r, en, de)
		}
		return s.orderText(ctx, o, &r, text, []any{actorEn}, []any{actorDe})
	}
	if invalid {
		err = fail(0)
		return r, err
	}
	size := 0
	for _, p := range people {
		size += p.amount
	}
	if actor.kind == restGroup && size == 0 {
		if err := fail(2211); err != nil {
			return r, err
		}
	}
	if kind == gobHabitation {
		if err := s.itemMaterial(ctx, r.actor); err != nil {
			return r, err
		}
	} else {
		able := false
		for _, p := range people {
			if p.kind != restCharacter {
				continue
			}
			ability, err := s.currentAbleness(ctx, p.id, true, true)
			if err != nil {
				return r, err
			}
			if ability >= .1 {
				able = true
				break
			}
		}
		if !able {
			if err := fail(8185); err != nil {
				return r, err
			}
		}
	}
	// Check_All_Parameters keeps the last failing status. Group flag
	// checks pass (#40); Current_Speed_Of still applies to EXAH.
	status := 0
	if actor.kind == restCharacter && size > 0 {
		var imprisoned bool
		if err := s.db.QueryRowContext(ctx, `SELECT db_imprisoned FROM tkey_character WHERE id_character=?`, actor.id).Scan(&imprisoned); err != nil {
			return r, err
		}
		switch p := people[0]; {
		case p.slave:
			status = 8197
		case p.dead:
			status = 8182
		case p.hospital:
			status = 8204
		case imprisoned:
			status = 8190
		}
	}
	if kind == gobHabitation && size > 0 {
		group, err := s.locationOfUntil(ctx, actor, restGroup)
		if err != nil {
			return r, err
		}
		var moving bool
		if group.kind == restGroup {
			err = s.db.QueryRowContext(ctx, `SELECT p.db_currently_moving FROM tkey_group g JOIN tkey_group p ON p.id_group=iif(g.fi_parent_group>0,g.fi_parent_group,g.id_group) WHERE g.id_group=?`, group.id).Scan(&moving)
		} else {
			err = s.db.QueryRowContext(ctx, `SELECT db_soul_currently_moving FROM tkey_character WHERE id_character=?`, actor.id).Scan(&moving)
		}
		if err != nil {
			return r, err
		}
		if moving {
			status = 2217
			if actor.kind == restGroup {
				status = 2216
			}
		}
	}
	if status != 0 {
		err = fail(status)
	} else if !failed {
		// Both calls omit d_hiddeness_of_target. CSng(Missing) fails
		// before Find_Main, leaving only the leading sentence (#95).
		s.record(ctx, true, "mstd_character_actions_check: Check_Same_Physical_Location", "Type mismatch")
		err = fail(0)
	}
	return r, err
}

func (s *simulation) examinePlaceName(ctx context.Context, g gameObject, position int) ([2]string, bool, error) {
	var name [2]string
	var exists bool
	var err error
	switch g.kind {
	case gobArea:
		err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_area WHERE fi_map=? AND id_x_coord=? AND id_y_coord=?)`, g.id, g.id2, g.id3).Scan(&exists)
	case gobBuilding:
		err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_building WHERE id_building=?)`, g.id).Scan(&exists)
	case gobHabitation:
		err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_habitation WHERE id_habitation=?)`, g.id).Scan(&exists)
	}
	if err == nil {
		name[0], name[1], err = s.checkGOBName(ctx, g, position)
	}
	return name, exists, err
}
