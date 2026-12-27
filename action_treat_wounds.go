// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

func init() {
	playerActions["TRWO"] = playerAction{routine: "myr_TReat_WOunds", kinds: []int{restCharacter}, maxParams: 2,
		params: func(args []argument) bool {
			return len(args) <= 2 && !optionalMissing(args, 0) && habitationSyntax(args) && checkNumber(args, 1, true, true, false)
		}, run: soloAction((*simulation).treatWounds)}
}

// myr_TReat_WOunds (morg_player_order_code:4565) replaces the healer's
// time left with the requested days before Preparation_Days_Over. As for
// REST, the threshold is zero and d_time - d_days is never positive.
func (s *simulation) treatWounds(ctx context.Context, o executionOrder, r orderResult, p restMember, args []argument) (orderResult, error) {
	who, err := s.lookupObjects(ctx, 0, []int{restCharacter, restGroup, restSoldier}, args[1:])
	if err != nil {
		return r, err
	}
	over, days, _ := preparationOver(&r, optionalFloat(args, 2, 1), 0)
	if !over {
		r.status = 4
		return r, nil
	}
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	actor := gameObject{kind: restCharacter, id: p.id}
	target := gameObject{kind: who.kind, id: who.id}
	name := [2]string{"something", "etwas"}
	if who.kind != gobNone {
		name[0], name[1], err = s.checkGOBName(ctx, target, o.position)
		if err != nil {
			return r, err
		}
	}
	place, err := s.physicalLocationOf(ctx, actor, true)
	if err != nil {
		return r, err
	}
	en, de, _, err := s.locationName(ctx, place)
	if err != nil {
		return r, err
	}
	healer := [2]string{p.en, p.de}
	lead, german, err := s.leadingSentence(ctx, o, place, healer, name, [2]string{en, de}, [2]string{})
	if err != nil {
		return r, err
	}
	added := false
	fail := func(id int, subject [2]string) error {
		if !added {
			added = true
			if err := s.orderText(ctx, o, &r, 90, lead, german); err != nil {
				return err
			}
		}
		if id == 2204 {
			return s.orderText(ctx, o, &r, id, lead[:1], german[:1])
		}
		return s.orderText(ctx, o, &r, id, []any{subject[0]}, []any{subject[1]})
	}
	// Treat_Wounds (msim_character_actions_healing:238) excludes soldiers
	// even though the wrapper accepts them. Invalid targets exit first.
	if who.kind == gobNone {
		return r, fail(2204, name)
	}
	var exists, dead bool
	err = s.db.QueryRowContext(ctx, `SELECT CASE ?1
	 WHEN 6 THEN EXISTS(SELECT 1 FROM tkey_character WHERE id_character=?2)
	 WHEN 12 THEN EXISTS(SELECT 1 FROM tkey_group WHERE id_group=?2) ELSE 0 END,
	 EXISTS(SELECT 1 FROM tkey_character WHERE ?1=6 AND id_character=?2 AND dd_current_health<=0)`, who.kind, who.id).Scan(&exists, &dead)
	if err != nil {
		return r, err
	}
	if !exists {
		return r, fail(1929, name)
	}
	if actor == target {
		if err := fail(8110, healer); err != nil {
			return r, err
		}
	}
	if days <= 0 {
		if err := fail([]int{1927, 1930, 1931}[s.randomSelect(0, 3)], healer); err != nil {
			return r, err
		}
	}
	if who.kind == restGroup {
		size, err := s.groupSizeAlt(ctx, who.id, true)
		if err != nil {
			return r, err
		}
		if size == 0 {
			if err := fail(2212, name); err != nil {
				return r, err
			}
		}
	}
	if err := s.itemMaterial(ctx, r.actor); err != nil {
		return r, err
	}
	status, err := s.buildingStatus(ctx, r.actor, false)
	if err != nil {
		return r, err
	}
	if status != 0 {
		if err := fail(status, healer); err != nil {
			return r, err
		}
	}
	if dead {
		return r, fail(8182, name)
	}
	if added {
		return r, nil
	}
	// CSng(Missing) fails before Find_Main (#95). Ensure returns False,
	// so neither the debugging Stop at :246 nor First_Aid_Kernel runs (#168).
	s.record(ctx, true, "mstd_character_actions_check: Check_Same_Physical_Location", "Type mismatch")
	return r, s.orderText(ctx, o, &r, 90, lead, german)
}
