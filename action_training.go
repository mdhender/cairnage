// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"math"
)

const (
	gobSkill    = 31
	gobLanguage = 32
)

func init() {
	playerActions["TRN"] = playerAction{routine: "myr_TRaiN", kinds: []int{restCharacter}, maxParams: 5, run: soloAction((*simulation).trainingOrder), params: func(a []argument) bool {
		return len(a) <= 5 && !optionalMissing(a, 0) && chatTargetSyntax(a[0]) && (len(a) < 2 || chatTargetSyntax(a[1])) && checkNumber(a, 2, true, true, false) && checkNumber(a, 4, true, true, true)
	}}
	playerActions["TEAC"] = playerAction{routine: "myr_TEACh", kinds: []int{restCharacter}, maxParams: -1, run: soloAction((*simulation).trainingOrder), params: func(a []argument) bool {
		if optionalMissing(a, 0) || !chatTargetSyntax(a[0]) || !checkNumber(a, 1, true, true, false) || !checkNumber(a, 2, true, true, false) || !checkNumber(a, 3, true, true, true) {
			return false
		}
		for i := 4; i < len(a); i++ {
			if optionalMissing(a, i) || !chatTargetSyntax(a[i]) {
				return false
			}
		}
		return true
	}}
}

// The two wrappers share today's attendance, but only TRN advances the
// pupil's remaining time. Keep the original order date across executions.
type lesson struct {
	*simulation
	order                   executionOrder
	result                  *orderResult
	teacher, pupil, subject int
	skill                   bool
	en, de                  string
	teacherKind             int
}

func (s *simulation) trainingOrder(ctx context.Context, o executionOrder, r orderResult, p restMember, args []argument) (orderResult, error) {
	l := lesson{simulation: s, order: o, result: &r}
	if len(args) < 2 {
		return r, nil
	}
	var date int
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(dl_module_day,0) FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=?`, o.id).Scan(&date); err != nil {
		return r, err
	}
	table, key := "tdta_train", "fi_character"
	if o.code == "TEAC" {
		table, key = "tdta_teach", "fi_teacher"
	}
	err := s.db.QueryRowContext(ctx, `SELECT db_teach_skill,fi_object_id FROM `+table+` WHERE `+key+`=? AND fi_order_to_be_executed=?`, p.id, o.id).Scan(&l.skill, &l.subject)
	start := errors.Is(err, sql.ErrNoRows)
	if start {
		subject, err := s.lookupObjects(ctx, o.position, []int{gobSkill, gobLanguage}, args[1:2])
		if err != nil {
			return r, err
		}
		l.skill, l.subject = subject.kind == gobSkill, subject.id
	} else if err != nil {
		return r, err
	}
	query := `SELECT coalesce(ds_skill_name,id_skill),coalesce(ds_skill_name_german,ds_skill_name,id_skill) FROM tfix_skill WHERE id_skill=? AND id_skill>0`
	if !l.skill {
		query = `SELECT coalesce(ds_language_name,id_language),coalesce(ds_language_name_german,ds_language_name,id_language) FROM tkey_language WHERE id_language=? AND id_language>0`
	}
	err = s.db.QueryRowContext(ctx, query, l.subject).Scan(&l.en, &l.de)
	if errors.Is(err, sql.ErrNoRows) {
		err = s.actionFeedback(ctx, o, &r, "Unknown skill or language.", "Unbekannte Fertigkeit oder Sprache.")
		return r, err
	}
	if err != nil {
		return r, err
	}
	if o.code == "TEAC" {
		l.teacher = p.id
		l.teacherKind = restCharacter
		err = l.teach(ctx, p, args, date, start)
	} else {
		l.pupil = p.id
		err = l.train(ctx, p, args, date, start)
	}
	return r, err
}

// myr_TEACh (morg_player_order_code:9720). Reserve the whole day even
// for a shorter course or an empty class. The offer survives until cleanup.
func (l *lesson) teach(ctx context.Context, p restMember, args []argument, date int, start bool) error {
	if start {
		var only []int
		for i := 5; i < len(args); i++ {
			a, err := l.lookupObjects(ctx, l.order.position, []int{restCharacter}, args[i:i+1])
			if err != nil {
				return err
			}
			if a.id == 0 {
				return l.actionFeedback(ctx, l.order, l.result, "Specify individual pupils.", "Einzelne Schüler angeben.")
			}
			only = append(only, a.id)
		}
		if _, err := l.db.ExecContext(ctx, `DELETE FROM tdta_teach WHERE fi_teacher=?`, p.id); err != nil {
			return err
		}
		_, err := l.db.ExecContext(ctx, `INSERT INTO tdta_teach(fi_teacher,fi_order_to_be_executed,dl_module_date,db_teach_skill,fi_object_id,dn_time,dn_salary,dn_teach_capacity_left) VALUES(?,?,?,?,?,?,?,?)`, p.id, l.order.id, date, l.skill, l.subject, optionalFloat(args, 2, 1), optionalFloat(args, 3, 0), optionalFloat(args, 4, 10))
		if err != nil {
			return err
		}
		for _, id := range only {
			if _, err := l.db.ExecContext(ctx, `INSERT OR IGNORE INTO tdta_teacher_restrictions(fi_teacher,fi_character,dl_module_date) VALUES(?,?,?)`, p.id, id, date); err != nil {
				return err
			}
		}
		if err := l.actionFeedback(ctx, l.order, l.result, p.en+" started teaching "+l.en+".", p.de+" begann Unterricht in "+l.de+"."); err != nil {
			return err
		}
	}
	var days float64
	err := l.db.QueryRowContext(ctx, `UPDATE tdta_teach SET dn_last_day_capacity=iif(dl_last_day_teached<?1,dn_teach_capacity_left,dn_last_day_capacity),dl_last_day_teached=?1,dn_current_day_amount=?2 WHERE fi_teacher=?3 RETURNING dn_time`, l.date, p.time, p.id).Scan(&days)
	if err != nil {
		return err
	}
	// TEAC may run after TRN. Break capacity ties by order ID (#169).
	type waiting struct {
		id, position int
		amount       float64
	}
	pupils, err := l.tradeRows(ctx, func(rows *sql.Rows, w *waiting) error { return rows.Scan(&w.id, &w.position, &w.amount) }, `SELECT fi_character,fi_position,min(dn_training_time,dn_current_day_amount) FROM tdta_train JOIN tdta_order_to_be_executed ON id_order_to_be_executed=fi_order_to_be_executed
 WHERE fi_teacher_type=6 AND fi_teacher=?1 AND dl_current_day=?2 AND dn_current_day_amount>0 AND dl_module_date<=?2 AND db_teach_skill=?3 AND fi_object_id=?4 AND fi_character>0 ORDER BY fi_order_to_be_executed,fi_character`, p.id, l.date, l.skill, l.subject)
	if err != nil {
		return err
	}
	for _, w := range pupils {
		l.pupil = w.id
		if _, err := l.attend(ctx, min(w.amount, p.time, days), w.position); err != nil {
			return err
		}
	}
	days -= p.time
	l.result.status = 4
	if days <= 0 {
		l.result.status = 7
		if err := l.actionFeedback(ctx, l.order, l.result, p.en+" finished teaching "+l.en+".", p.de+" beendete den Unterricht in "+l.de+"."); err != nil {
			return err
		}
	}
	if err := l.reduceTime(ctx, []restMember{p}, p.time, -1, l.result.status); err != nil {
		return err
	}
	_, err = l.db.ExecContext(ctx, `UPDATE tdta_teach SET dn_time=? WHERE fi_teacher=?`, days, p.id)
	return err
}

// myr_TRaiN (morg_player_order_code:9349). dn_time counts charged days;
// dn_training_time counts actual lesson time (or XP in pure mode).
func (l *lesson) train(ctx context.Context, p restMember, args []argument, date int, start bool) error {
	if start {
		var teacher executor
		if optionalString(args, 2, "") != "" {
			var err error
			teacher, err = l.lookupObjects(ctx, l.order.position, []int{restCharacter, gobBuilding}, args[2:3])
			if err != nil {
				return err
			}
			if teacher.id == 0 {
				return l.actionFeedback(ctx, l.order, l.result, "Unknown teacher.", "Unbekannter Lehrer.")
			}
		}
		_, err := l.db.ExecContext(ctx, `INSERT OR REPLACE INTO tdta_train(fi_character,fi_order_to_be_executed,dl_module_date,db_teach_skill,fi_object_id,fi_teacher_type,fi_teacher,dn_time,dn_training_time,dn_total_time,db_pure_training_time,dn_salary) VALUES(?1,?2,?3,?4,?5,?6,?7,?8,?8,?8,?9,?10)`, p.id, l.order.id, date, l.skill, l.subject, teacher.kind, teacher.id, optionalFloat(args, 3, 1), optionalBool(args, 4, false), optionalFloat(args, 5, -1))
		if err != nil {
			return err
		}
		if _, err = l.db.ExecContext(ctx, `INSERT OR REPLACE INTO tdta_train_results(fi_character,db_teach_skill,fi_object_id,dn_teacher_skill_level) VALUES(?,?,?,NULL)`, p.id, l.skill, l.subject); err != nil {
			return err
		}
	}
	var total, left, remaining float64
	var pure bool
	err := l.db.QueryRowContext(ctx, `UPDATE tdta_train SET dl_current_day=?,dn_current_day_amount=? WHERE fi_character=? RETURNING fi_teacher,fi_teacher_type,dn_total_time,dn_time,dn_training_time,db_pure_training_time`, l.date, p.time, p.id).Scan(&l.teacher, &l.teacherKind, &total, &left, &remaining, &pure)
	if err != nil {
		return err
	}
	var used float64
	if l.teacherKind != restCharacter {
		used, err = l.study(ctx, min(p.time, left))
		if used > 0 {
			l.result.status = 7
		}
	} else {
		var offered float64
		err = l.db.QueryRowContext(ctx, `SELECT dn_current_day_amount FROM tdta_teach WHERE fi_teacher=?1 AND dl_module_date<=?2 AND dl_last_day_teached=?2 AND dn_current_day_amount>0 AND db_teach_skill=?3 AND fi_object_id=?4`, l.teacher, l.date, l.skill, l.subject).Scan(&offered)
		if errors.Is(err, sql.ErrNoRows) {
			used, l.result.status, err = p.time, 5, nil
		} else if err == nil {
			l.result.status, err = l.attend(ctx, min(p.time, remaining, offered), l.order.position)
		}
	}
	if err != nil {
		return err
	}
	// The wrapper publishes its status BEFORE the final Finish_Training.
	// A completed pupil can therefore run once more (#169).
	if remaining > 0 && (!pure || left > 0) && l.result.status != 1 {
		l.result.status = 4
		var points, learned float64
		err = l.db.QueryRowContext(ctx, `SELECT dn_exp_points,dn_time_spent FROM tdta_train_results WHERE fi_character=?`, p.id).Scan(&points, &learned)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if pure {
			learned = points
		}
		remaining = max(0, total-learned)
		spent := total - left
		left -= used
		// Is_Training_Ineffective uses time charged BEFORE today's lesson.
		if spent >= 3 {
			ratio := max(0, points/spent)
			if ratio < .3 && l.random.Float64() < math.Pow(1-ratio/.3, 2) {
				l.result.status = 5
				event := orderResult{actor: l.result.actor}
				date, datum, err := l.restDate(ctx)
				if err != nil {
					return err
				}
				if err = l.orderText(ctx, executionOrder{}, &event, l.randomSelect(3031, 2), []any{p.en, l.en, int(spent), date}, []any{p.de, l.de, int(spent), datum}); err != nil {
					return err
				}
			}
		}
	}
	if err = l.reduceTime(ctx, []restMember{p}, used, p.time, l.result.status); err != nil {
		return err
	}
	if _, err = l.db.ExecContext(ctx, `UPDATE tdta_train SET dn_time=?,dn_training_time=? WHERE fi_character=?`, left, remaining, p.id); err != nil {
		return err
	}
	if remaining <= 0 || pure && left <= 0 || l.result.status != 4 {
		return l.finishTraining(ctx, p)
	}
	return nil
}

func (l *lesson) attend(ctx context.Context, days float64, position int) (int, error) {
	var allowed, space bool
	err := l.db.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM tdta_teacher_restrictions WHERE fi_teacher=?1) OR EXISTS(SELECT 1 FROM tdta_teacher_restrictions WHERE fi_teacher=?1 AND fi_character=?2),dn_last_day_capacity>=1 FROM tdta_teach WHERE fi_teacher=?1`, l.teacher, l.pupil).Scan(&allowed, &space)
	if err != nil {
		return 0, err
	}
	if !allowed || !space {
		en, de := "The teacher declined this pupil.", "Der Lehrer lehnte diesen Schüler ab."
		if allowed {
			en, de = "The class is full.", "Der Kurs ist voll."
		}
		r := l.result
		if l.order.code == "TEAC" {
			r = &orderResult{}
		}
		return 5, l.actionFeedback(ctx, executionOrder{position: position}, r, en, de)
	}
	if _, err = l.db.ExecContext(ctx, `UPDATE tdta_teach SET dn_last_day_capacity=dn_last_day_capacity-1 WHERE fi_teacher=?`, l.teacher); err != nil {
		return 0, err
	}
	_, err = l.study(ctx, days) // Named lessons always fail before consuming time (#171).
	return 2, err
}
