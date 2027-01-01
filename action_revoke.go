// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
)

func init() {
	playerActions["REOR"] = playerAction{routine: "myr_REvoke_ORders", kinds: []int{restCharacter, restGroup}, maxParams: 4, ownerOnly: true,
		params: func(args []argument) bool { return len(args) <= 4 && checkDate(args, 0) && checkDate(args, 1) },
		run:    (*simulation).revokeOrders}
	// REAO has no executor, so its parameters start at the first runtime slot.
	playerActions["REAO"] = playerAction{routine: "myr_REvoke_All_Orders", maxParams: 3,
		params: func(args []argument) bool { return len(args) <= 3 && checkDate(args, 0) && checkDate(args, 1) },
		run:    (*simulation).revokeAllOrders}
}

// Datestring_to_Number's Like patterns (mstd_date:44).
var dateLike = regexp.MustCompile(`^[0-9].*(-.*-|:.*:|:.*/|\..*\.)[0-9]`)

// Check_Parameters_Correctness for an optional vbDate. Convert_to_Game_World_Date
// leaves its syntax flag unset for numbers, so only date strings pass.
func checkDate(args []argument, i int) bool {
	return optionalMissing(args, i) || args[i].quoted && dateLike.MatchString(args[i].text)
}

// Get_Optional_Parameters with vbDate: a date string, or an offset from today.
func (s *simulation) optionalDate(ctx context.Context, args []argument, i, def int) (int, error) {
	if optionalMissing(args, i) {
		return def, nil
	}
	if args[i].quoted {
		return s.dateNumber(ctx, args[i].text)
	}
	return s.date + optionalLong(args, i, 0), nil
}

// myr_REvoke_ORders (morg_player_order_code:3564) checks only the position:
// no availability or time, and no time is spent.
func (s *simulation) revokeOrders(ctx context.Context, o executionOrder, r orderResult, _ []restMember, args []argument) (orderResult, error) {
	until, err := s.optionalDate(ctx, args, 1, s.date-1)
	if err != nil {
		return r, err
	}
	from, err := s.optionalDate(ctx, args, 2, 0)
	if err != nil {
		return r, err
	}
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	r.status, err = s.revokeFor(ctx, o, &r, gameObject{kind: r.actor.kind, id: r.actor.id}, from, until, optionalBool(args, 3, false), optionalBool(args, 4, false), false)
	return r, err
}

// revokeRange is the date filter and texts Revoke_Orders and
// Revoke_All_Orders choose from their from and until dates.
type revokeRange struct {
	filter              string
	revoked, none, date int
	dated               bool
}

func (s *simulation) revokeRange(from, until int) revokeRange {
	switch {
	case from > 0 && until > 0:
		return revokeRange{fmt.Sprintf("dl_module_day>=%d AND dl_module_day<=%d", from, until), 1312, 1313, until, true}
	case from > 0:
		return revokeRange{fmt.Sprintf("dl_module_day>=%d", from), 1329, 1330, from, true}
	case until > 0:
		return revokeRange{fmt.Sprintf("dl_module_day<=%d", until), 1312, 1313, until, true}
	}
	return revokeRange{"1", 1335, 1336, s.date, false}
}

// revokeText reports how many orders one executor lost.
func (s *simulation) revokeText(ctx context.Context, o executionOrder, r *orderResult, rr revokeRange, count int, name [2]string) error {
	today, heute, err := s.restDate(ctx)
	if err != nil {
		return err
	}
	if !rr.dated {
		id := rr.none
		if count > 0 {
			id = rr.revoked
		}
		return s.orderText(ctx, o, r, id, []any{today, name[0]}, []any{heute, name[1]})
	}
	date, datum, err := s.fancyDate(ctx, rr.date)
	if err != nil {
		return err
	}
	if count == 0 {
		return s.orderText(ctx, o, r, rr.none, []any{today, date, name[0]}, []any{heute, datum, name[1]})
	}
	n := float64(count)
	return s.orderText(ctx, o, r, rr.revoked, []any{today, date, count, numberDescription(n, false, "no", "one"), name[0]},
		[]any{heute, datum, count, numberDescription(n, true, "kein", "einen"), name[1]})
}

// Revoke_Orders (msim_organizational_actions:718). Every matching order of
// the position is revoked, whoever executes it (#183). The member pass
// passes its arguments shifted by one (#184).
func (s *simulation) revokeFor(ctx context.Context, o executionOrder, r *orderResult, g gameObject, from, until int, members, subgroups, onlyIfRevoked bool) (int, error) {
	types := "1,7,14,15,18"
	switch g.kind {
	case restCharacter:
	case restGroup:
		types = "1,12,14,18"
	default:
		return 2, nil
	}
	rr := s.revokeRange(from, until)
	ids, err := s.tradeRows(ctx, tradeID, `SELECT id_order_to_be_executed FROM tdta_order_to_be_executed JOIN tfix_order ON id_order_code=fi_order
 WHERE fi_game=? AND fi_position=? AND `+rr.filter+` AND fi_executor_parameter_type IN (`+types+`) AND `+restActive+`
 ORDER BY id_order_to_be_executed`, s.game, o.position)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, id := range ids {
		revoked, err := s.revokeSingleOrder(ctx, id)
		if err != nil {
			return 0, err
		}
		if revoked {
			count++
		}
	}
	name, err := s.revokeName(ctx, executor{kind: g.kind, id: g.id})
	if err != nil {
		return 0, err
	}
	if count > 0 || !onlyIfRevoked {
		if err := s.revokeText(ctx, o, r, rr, count, name); err != nil {
			return 0, err
		}
	}
	if g.kind == restGroup && (members || subgroups) {
		// Cvt_GObject_to_Person_List has no ORDER BY; use IDs (#184).
		people, err := s.tradeRows(ctx, func(rows *sql.Rows, p *gameObject) error { return rows.Scan(&p.kind, &p.id) },
			`SELECT 6,id_character FROM tkey_character WHERE fi_soul_in_group IN (SELECT id_group FROM tkey_group WHERE id_group=?1 OR (?2 AND fi_parent_group=?1))
 UNION ALL SELECT 25,id_soldier_unit FROM tkey_soldier_unit WHERE fi_group IN (SELECT id_group FROM tkey_group WHERE id_group=?1 OR (?2 AND fi_parent_group=?1))
 ORDER BY 1,2`, g.id, subgroups)
		if err != nil {
			return 0, err
		}
		shifted := 0
		if members {
			shifted = -1 // CLng(True)
		}
		for _, p := range people {
			if _, err := s.revokeFor(ctx, o, r, p, until, shifted, subgroups, true, false); err != nil {
				return 0, err
			}
		}
	}
	return 7, nil
}

// Name_Of for the executors Revoke_Orders reports on.
func (s *simulation) revokeName(ctx context.Context, a executor) ([2]string, error) {
	if a.kind == restGroup {
		en, de, err := s.groupName(ctx, a.id)
		return [2]string{en, de}, err
	}
	people, err := s.restMembers(ctx, a)
	if err != nil || len(people) == 0 {
		return [2]string{}, err
	}
	return [2]string{people[0].en, people[0].de}, nil
}

// Revoke_Single_Order (msim_organizational_actions:967). Dungeon
// exploration keeps running.
func (s *simulation) revokeSingleOrder(ctx context.Context, id int) (bool, error) {
	var o executionOrder
	err := s.db.QueryRowContext(ctx, `SELECT id_order_to_be_executed,fi_position,coalesce(di_first_runtime_param_index,0),fi_order,coalesce(ds_order_line,'')
 FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=?`, id).Scan(&o.id, &o.position, &o.runtime, &o.code, &o.line)
	if err != nil || o.code == "EXDU" {
		return false, err
	}
	switch o.code {
	case "TRN":
		a, err := s.orderExecutor(ctx, o)
		if err != nil {
			return false, err
		}
		if a.kind == restCharacter {
			if err := s.revokeTraining(ctx, a); err != nil {
				return false, err
			}
		}
	case "MOV", "MOVT":
		if _, err := s.db.ExecContext(ctx, `DELETE FROM tdta_movement WHERE fi_order_to_be_executed=?`, id); err != nil {
			return false, err
		}
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tdta_order_to_be_executed SET fi_order_execution_status=3 WHERE id_order_to_be_executed=?`, id)
	return err == nil, err
}

// Finish_Training for a pupil whose order is revoked: it saves the points
// gathered so far.
func (s *simulation) revokeTraining(ctx context.Context, a executor) error {
	l := lesson{simulation: s, result: &orderResult{actor: a}}
	err := s.db.QueryRowContext(ctx, `SELECT db_teach_skill,fi_object_id FROM tdta_train_results WHERE fi_character=?`, a.id).Scan(&l.skill, &l.subject)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	query := `SELECT coalesce(ds_skill_name,id_skill),coalesce(ds_skill_name_german,ds_skill_name,id_skill) FROM tfix_skill WHERE id_skill=?`
	if !l.skill {
		query = `SELECT coalesce(ds_language_name,id_language),coalesce(ds_language_name_german,ds_language_name,id_language) FROM tkey_language WHERE id_language=?`
	}
	if err := s.db.QueryRowContext(ctx, query, l.subject).Scan(&l.en, &l.de); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	people, err := s.restMembers(ctx, a)
	if err != nil || len(people) == 0 {
		return err
	}
	return l.finishTraining(ctx, people[0])
}

// myr_REvoke_All_Orders (morg_player_order_code:8748) and Revoke_All_Orders
// (msim_organizational_actions:847). By default every earlier order of the
// position is revoked too, finished or not (#185).
func (s *simulation) revokeAllOrders(ctx context.Context, o executionOrder, r orderResult, _ []restMember, args []argument) (orderResult, error) {
	until, err := s.optionalDate(ctx, args, 0, s.date-1)
	if err != nil {
		return r, err
	}
	from, err := s.optionalDate(ctx, args, 1, 0)
	if err != nil {
		return r, err
	}
	before := 0
	if optionalBool(args, 2, true) {
		before = o.id
	}
	// Get_Current_Orders_Report(Empty_GOB, position, compilation report),
	// then proportional font.
	if r.report == 0 {
		err = s.db.QueryRowContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,fi_player_position,dl_module_day,db_non_proportional_font)
 VALUES(2,?,?,?,0) RETURNING id_report`, s.game, o.position, s.date).Scan(&r.report)
	} else {
		_, err = s.db.ExecContext(ctx, `UPDATE tdta_report SET db_non_proportional_font=0 WHERE id_report=?`, r.report)
	}
	if err != nil {
		return r, err
	}
	rr := s.revokeRange(from, until)
	type row struct {
		o        executionOrder
		executor bool
	}
	// Orders sharing an executor have no defined order; use IDs (#185).
	rows, err := s.tradeRows(ctx, func(rows *sql.Rows, x *row) error {
		return rows.Scan(&x.o.id, &x.o.position, &x.o.runtime, &x.o.code, &x.o.line, &x.executor)
	}, `SELECT id_order_to_be_executed,fi_position,coalesce(di_first_runtime_param_index,0),fi_order,coalesce(ds_order_line,''),db_executor_parameter
 FROM tdta_order_to_be_executed JOIN tfix_order ON id_order_code=fi_order
 WHERE fi_game=? AND fi_position=? AND ((`+restActive+` AND `+rr.filter+`) OR id_order_to_be_executed<?)
 ORDER BY coalesce(fi_executing_game_object_type,0),coalesce(dl_executing_game_object_id,0),id_order_to_be_executed`, s.game, o.position, before)
	if err != nil {
		return r, err
	}
	var previous executor
	count := 0
	flush := func(next executor) error {
		if previous.kind != 0 && previous.id > 0 {
			name, err := s.revokeName(ctx, previous)
			if err != nil {
				return err
			}
			if err := s.revokeText(ctx, o, &r, rr, count, name); err != nil {
				return err
			}
		}
		count, previous = 0, next
		return nil
	}
	for _, x := range rows {
		if !x.executor {
			continue
		}
		a, err := s.orderExecutor(ctx, x.o)
		if err != nil {
			return r, err
		}
		if a.kind != 0 && a.id > 0 && (a.kind != previous.kind || a.id != previous.id) {
			if err := flush(a); err != nil {
				return r, err
			}
		}
		revoked, err := s.revokeSingleOrder(ctx, x.o.id)
		if err != nil {
			return r, err
		}
		if revoked {
			count++
		}
	}
	if err := flush(executor{}); err != nil {
		return r, err
	}
	r.status = 7
	return r, nil
}
