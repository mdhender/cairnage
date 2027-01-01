// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

func init() {
	playerActions["SWPG"] = playerAction{routine: "myr_SWitch_Parent_Group", kinds: []int{restGroup}, maxParams: 2,
		params: func(args []argument) bool { return len(args) >= 1 && len(args) <= 2 && habitationSyntax(args) }, run: (*simulation).switchGroup}
	playerActions["DGRP"] = playerAction{routine: "myr_DiSsolve_GRoup", kinds: []int{restGroup}, maxParams: 0,
		params: func(args []argument) bool { return len(args) == 0 }, run: (*simulation).dissolveGroup}
	// Assigning a Null parent to the wrapper's String raises an error.
	playerActions["SEFG"] = playerAction{routine: "myr_SEparate_From_Group", kinds: []int{restGroup}, maxParams: 2,
		params: func(args []argument) bool {
			return len(args) <= 2 && (len(args) == 0 || !optionalMissing(args, 0) && habitationSyntax(args))
		}, run: (*simulation).separateGroup}
}

// myr_SEparate_From_Group (morg_player_order_code:3311), Separate_Group
// (msim_organizational_actions:546). The parent is read only when a third
// parameter follows (#186), and the texts don't match the outcome (#187).
func (s *simulation) separateGroup(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	parent := 0
	if len(args) > 2 {
		// GOB_by_Name without a position.
		p, err := s.lookupObjects(ctx, 0, []int{restGroup}, args[1:])
		if err != nil {
			return r, err
		}
		parent = p.id
	}
	me := gameObject{kind: restGroup, id: r.actor.id}
	en, de, err := s.groupName(ctx, r.actor.id)
	if err != nil {
		return r, err
	}
	at, err := s.locationOf(ctx, me)
	if err != nil {
		return r, err
	}
	days := gobTimeLeft(people)
	r.status = 2
	// Ensure_Correct_Action_Parameters with a group as the only allowed
	// location and no other checks that can fail here.
	if at.kind != restGroup {
		place := [2]string{"somewhere", "irgendwo"}
		id, fill := 2210, [2][]any{nil, nil}
		if at.kind != 0 {
			if place[0], place[1], err = s.checkGOBName(ctx, at, o.position); err != nil {
				return r, err
			}
			id, fill = 2209, [2][]any{{place[0]}, {place[1]}}
		}
		actor := [2]string{}
		if actor[0], actor[1], err = s.checkGOBName(ctx, me, o.position); err != nil {
			return r, err
		}
		lead, leadDe, err := s.leadingSentence(ctx, o, at, actor, [2]string{"something", "etwas"}, place, [2]string{})
		if err != nil {
			return r, err
		}
		if err := s.orderText(ctx, o, &r, 90, lead, leadDe); err != nil {
			return r, err
		}
		err = s.orderText(ctx, o, &r, id, fill[0], fill[1])
		return r, err
	}
	if parent != 0 && parent != at.id {
		err = s.orderText(ctx, o, &r, 8323, []any{en}, []any{de})
		return r, err
	}
	parentEn, parentDe, err := s.groupName(ctx, at.id)
	if err != nil {
		return r, err
	}
	english, german := []any{en, parentEn}, []any{de, parentDe}
	if err := s.orderText(ctx, o, &r, 8317, english, german); err != nil {
		return r, err
	}
	size, err := s.groupSizeAlt(ctx, r.actor.id, false)
	if err != nil {
		return r, err
	}
	cost := (600. / 36000) * float64(size)
	r.status = 5
	if days <= cost {
		cost = days
		err = s.orderText(ctx, o, &r, 8316, []any{en}, []any{de})
	} else {
		var sub subareaLocation
		var direction int
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(dy_half_axis,1),coalesce(dd_traverse_point,0),coalesce(db_is_fleet,0),coalesce(dy_move_direction,1)
 FROM tkey_group WHERE id_group=?`, at.id).Scan(&sub.axis, &sub.point, &sub.edge, &direction)
		if err != nil {
			return r, err
		}
		var target gameObject
		if target, err = s.locationOfUntilNot(ctx, me, restGroup); err != nil {
			return r, err
		}
		var moved bool
		moved, err = s.relocateWithText(ctx, o, &r, people, target, sub, direction)
		if moved && err == nil {
			r.status = 7
			// Get_Text without filling leaves the <#1> marker.
			text, german, _ := s.getText(ctx, 8318)
			err = s.actionFeedback(ctx, o, &r, text, german)
		}
	}
	if err != nil {
		return r, err
	}
	return r, s.reduceTime(ctx, people, cost, days, r.status)
}

// myr_SWitch_Parent_Group (morg_player_order_code:3437), Switch_Group
// (msim_organizational_actions:632). Ensure checks the current location,
// not the proposed parent. Neither urgency nor consent affects the move (#164).
func (s *simulation) switchGroup(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	parent, err := s.lookupActor(ctx, o, args[1:])
	if err != nil {
		return r, err
	}
	en, de, err := s.groupName(ctx, r.actor.id)
	if err != nil {
		return r, err
	}
	at, err := s.locationOf(ctx, gameObject{kind: restGroup, id: r.actor.id})
	if err != nil {
		return r, err
	}
	if at.kind == restGroup {
		err = s.orderText(ctx, o, &r, 8319, []any{en}, []any{de})
		return r, err
	}
	parentEn, parentDe, err := s.groupName(ctx, parent.id)
	if err != nil {
		return r, err
	}
	english, german := []any{en, parentEn}, []any{de, parentDe}
	if err := s.orderText(ctx, o, &r, 8320, english, german); err != nil {
		return r, err
	}
	// Only direct members set the cost, but subgroups also pay it.
	size, err := s.groupSizeAlt(ctx, r.actor.id, false)
	if err != nil {
		return r, err
	}
	days := gobTimeLeft(people)
	cost := (600. / 36000) * float64(size)
	r.status = 5
	if days <= cost {
		cost = days
		err = s.orderText(ctx, o, &r, 8321, english, german)
	} else {
		var moved bool
		moved, err = s.relocateWithText(ctx, o, &r, people, gameObject{kind: restGroup, id: parent.id}, subareaLocation{axis: 1}, 1)
		if moved && err == nil {
			r.status = 7
			err = s.orderText(ctx, o, &r, 8322, nil, nil)
		}
	}
	if err != nil {
		return r, err
	}
	return r, s.reduceTime(ctx, people, cost, days, r.status)
}

// myr_DiSsolve_GRoup (morg_player_order_code:5867), Dissolve_Group
// (mstd_group:1015). This wrapper spends no time, even on success.
func (s *simulation) dissolveGroup(ctx context.Context, o executionOrder, r orderResult, people []restMember, _ []argument) (orderResult, error) {
	// Link before deletion. The trigger removes the group link, leaving
	// the order report addressed to its issuing position.
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	en, de, err := s.groupName(ctx, r.actor.id)
	if err != nil {
		return r, err
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return r, err
	}
	r.status = 5
	text := 8697
	if len(people) == 0 {
		var items bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_group_x_item WHERE fi_group=?)`, r.actor.id).Scan(&items); err != nil {
			return r, err
		}
		text = 8696
		if !items {
			deleted, err := s.deleteEmptyGroup(ctx, r.actor.id)
			if err != nil {
				return r, err
			}
			if !deleted {
				g := groupOrder{s: s, o: o, r: &r}
				return g.reject(ctx, "Dissolving groups with dependent people or caches", "Auflösen von Gruppen mit abhängigen Personen oder Lagern")
			}
			r.status = 7
			text = 8695 - s.randomSelect(0, 2)
		}
	}
	err = s.orderText(ctx, o, &r, text, []any{date, en}, []any{datum, de})
	return r, err
}

// Delete_GOB (morg_generate_game_data:4013) deletes children first.
// Preflight the entire tree: the source's one-level person list misses
// separated bodies and deeper descendants (#166).
func (s *simulation) deleteEmptyGroup(ctx context.Context, id int) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `WITH RECURSIVE tree(id,depth) AS (SELECT ?,0 UNION ALL
 SELECT id_group,depth+1 FROM tkey_group JOIN tree ON fi_parent_group=id)
 SELECT id,EXISTS(SELECT 1 FROM tkey_character WHERE fi_group=id OR fi_soul_in_group=id)
 OR EXISTS(SELECT 1 FROM tkey_soldier_unit WHERE fi_group=id)
 OR EXISTS(SELECT 1 FROM tdta_dungeon_adventure WHERE fi_cache_group=id)
 FROM tree ORDER BY depth DESC,id`, id)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	var groups []int
	for rows.Next() {
		var group int
		var dependent bool
		if err := rows.Scan(&group, &dependent); err != nil || dependent {
			return false, err
		}
		groups = append(groups, group)
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	for _, group := range groups {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tkey_group WHERE id_group=?`, group); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}
