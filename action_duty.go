// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
)

func init() {
	playerActions["ADTY"] = playerAction{routine: "myr_Assign_DuTY", kinds: []int{restCharacter, restGroup}, maxParams: 3,
		// GOB_by_Name passes an empty name without a syntax check.
		params: func(args []argument) bool { return len(args) <= 3 },
		run:    (*simulation).assignDuty}
	playerActions["RDTY"] = playerAction{routine: "myr_Relieve_DuTY", kinds: []int{restCharacter, restGroup}, maxParams: 1,
		params: func(args []argument) bool { return len(args) <= 1 },
		run:    (*simulation).relieveDuty}
}

// myr_Assign_DuTY (morg_player_order_code:7165) and Assign_Duty
// (msim_duty). Ensure_Correct_Action_Parameters calls the find routine
// without a hiddeness, so every order with a target fails there (#95);
// #196 lists what the rest of Assign_Duty would then do.
func (s *simulation) assignDuty(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	days := gobTimeLeft(people)
	// GOB_by_Name cannot name areas here, so an area is no target.
	target, err := s.lookupObjects(ctx, 0, []int{gobBuilding, restCharacter, restGroup, gobHabitation}, args[min(1, len(args)):min(2, len(args))])
	if err != nil {
		return r, err
	}
	duty, err := s.lookupObjects(ctx, 0, []int{gobDuty}, args[min(2, len(args)):min(3, len(args))])
	if err != nil {
		return r, err
	}
	r.status = 2
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	if duty.id == 0 {
		s.record(ctx, true, "msim_duty: Assign_Duty", "Illegal duty type gci_DUTY_TYPE_NOT_A_DUTY given as new duty")
		return r, s.reduceTime(ctx, people, 0, days, r.status)
	}
	_, err = s.ensureAction(ctx, o, &r, people, ensureCall{
		acting:    ensureStates{imprisoned: true, hospitalized: true, dead: true, enslaved: true, traveling: true},
		target:    ensureStates{imprisoned: true, enslaved: true, spirit: ensureSame},
		hasTarget: true, targetGOB: gameObject{kind: target.kind, id: target.id},
		emptyGroup: true, age: 5, able: .05, find: true,
		desc: [2]string{"<#1> was assigned a duty", "<#1> eine Pflicht auferlegt wurde"}})
	if err != nil {
		return r, err
	}
	return r, s.reduceTime(ctx, people, 0, days, r.status)
}

// myr_Relieve_DuTY (morg_player_order_code:7289) and Relieve_Duty
// (msim_duty).
func (s *simulation) relieveDuty(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	if len(args) < 2 {
		// The wrapper reads the duty only when its slot is the last one or
		// beyond it, so an omitted duty is out of range (#197).
		s.record(ctx, true, "morg_player_order_code: myr_Relieve_DuTY", "Subscript out of range")
		r.executed = false
		return r, nil
	}
	days := gobTimeLeft(people)
	duty, err := s.lookupObjects(ctx, 0, []int{gobDuty}, args[1:2])
	if err != nil {
		return r, err
	}
	r.status = 2
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	ok, err := s.ensureAction(ctx, o, &r, people, ensureCall{
		acting: ensureStates{imprisoned: true, dead: true, enslaved: true},
		age:    5, able: .01,
		desc: [2]string{"<#1> was relieved from a duty", "<#1> von einer Pflicht entlassen wurde"}})
	if err != nil || !ok {
		return r, err
	}
	r.status, err = s.relieve(ctx, o, &r, duty.id)
	if err != nil {
		return r, err
	}
	return r, s.reduceTime(ctx, people, 0, days, r.status)
}

// The rest of Relieve_Duty. The character branch uses its gender before
// setting it, so the pronoun is empty (#198).
func (s *simulation) relieve(ctx context.Context, o executionOrder, r *orderResult, dutyType int) (int, error) {
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return 0, err
	}
	var name, pronoun [2]string
	table, key := "tdta_character_duty", "fi_character"
	if r.actor.kind == restGroup {
		en, de, err := s.groupName(ctx, r.actor.id)
		if err != nil {
			return 0, err
		}
		name = [2]string{"the " + en, "die " + de}
		pronoun = [2]string{"the group", "man"}
		table, key = "tdta_group_duty", "fi_group"
	} else if name[0], name[1], err = s.checkGOBName(ctx, gameObject{kind: restCharacter, id: r.actor.id}, o.position); err != nil {
		return 0, err
	}
	var current int
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(fi_duty_type,0) FROM `+table+` WHERE `+key+`=?`, r.actor.id).Scan(&current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if current == 0 {
		return 2, s.orderText(ctx, o, r, 9584, []any{date, name[0]}, []any{datum, name[1]})
	}
	if current != dutyType && dutyType != -1 {
		var duty [2]string
		if dutyType > 0 {
			err = s.db.QueryRowContext(ctx, `SELECT coalesce(ds_duty_name,''),coalesce(ds_duty_name_german,'') FROM tfix_duty_type WHERE id_duty_type=?`, dutyType).Scan(&duty[0], &duty[1])
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return 0, err
			}
		} else {
			// Name_Of an improper game object, once per language.
			for range 2 {
				s.record(ctx, true, "mstd_game_object: Is_Proper_Game_Object", "Even though they exist as records, objects with id #0 are not proper game objects! Check the following error message to see where this occured.")
				s.record(ctx, true, "mstd_game_object: Name_Of", "Improper game object given")
			}
		}
		return 2, s.orderText(ctx, o, r, 9018, []any{date, name[0], duty[0]}, []any{datum, name[1], duty[1]})
	}
	_, err = s.db.ExecContext(ctx, `UPDATE `+table+` SET fi_duty_type=0,fi_target_character=0,fi_target_building=0,fi_target_habitation=0,
 fi_target_group=0,fi_map=0,fi_x_coord=0,fi_y_coord=0,db_follow_target=0,db_anchors_soul_to_target=0 WHERE `+key+`=?`, r.actor.id)
	if err != nil {
		// A group duty must stay above zero, so Access rejects the update
		// and the handler returns the preset system error (#199).
		s.record(ctx, true, "msim_duty: Relieve_Duty", err.Error())
		return 1, nil
	}
	return 7, s.orderText(ctx, o, r, 9583, []any{date, name[0], pronoun[0]}, []any{datum, name[1], pronoun[1]})
}
