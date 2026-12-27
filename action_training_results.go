// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Train (msim_character_actions_training:1373). With a teacher the wrapper
// requests Find but omits hiddenness. Only self-study reaches Actual_Training.
func (l *lesson) study(ctx context.Context, days float64) (float64, error) {
	p, err := l.chatLoad(ctx, l.pupil)
	if err != nil || !p.exists {
		return 0, err
	}
	if err = l.restLink(ctx, l.order, l.result, true); err != nil {
		return 0, err
	}
	if l.teacherKind != 0 {
		other := orderResult{actor: p.exec, report: l.result.report}
		if l.order.code == "TRN" {
			other.actor = executor{kind: l.teacherKind, id: l.teacher}
		}
		if err = l.restLink(ctx, l.order, &other, true); err != nil {
			return 0, err
		}
		if err = l.itemMaterial(ctx, p.exec); err != nil {
			return 0, err
		}
		if l.teacherKind == restCharacter {
			t, err := l.chatLoad(ctx, l.teacher)
			if err != nil {
				return 0, err
			}
			if !t.exists {
				return 0, l.actionFeedback(ctx, l.order, l.result, "Unknown teacher.", "Unbekannter Lehrer.")
			}
			// Both material checks use the pupil's body (#108).
			if status, err := l.buildingStatus(ctx, t.exec, true); err != nil {
				return 0, err
			} else if status != 0 {
				return 0, l.orderText(ctx, l.order, l.result, status, []any{t.en}, []any{t.de})
			}
		}
	}
	if days <= 0 {
		return 0, l.orderText(ctx, l.order, l.result, []int{1927, 1930, 1931}[l.randomSelect(0, 3)], nil, nil)
	}
	status, err := l.buildingStatus(ctx, p.exec, true)
	if err != nil {
		return 0, err
	}
	if status != 0 {
		return 0, l.orderText(ctx, l.order, l.result, status, []any{p.en}, []any{p.de})
	}
	if l.teacherKind != 0 {
		target := gameObject{kind: l.teacherKind, id: l.teacher}
		name, german, err := l.checkGOBName(ctx, target, l.order.position)
		if err != nil {
			return 0, err
		}
		place, err := l.physicalLocationOf(ctx, gameObject{kind: restCharacter, id: p.id}, true)
		if err != nil {
			return 0, err
		}
		en, de, _, err := l.locationName(ctx, place)
		if err != nil {
			return 0, err
		}
		lead, leadDe, err := l.leadingSentence(ctx, l.order, place, [2]string{p.en, p.de}, [2]string{name, german}, [2]string{en, de}, [2]string{})
		if err != nil {
			return 0, err
		}
		l.record(ctx, true, "mstd_character_actions_check: Check_Same_Physical_Location", "Type mismatch") // #95, #171
		return 0, l.orderText(ctx, l.order, l.result, 90, lead, leadDe)
	}
	date, datum, err := l.restDate(ctx)
	if err != nil {
		return 0, err
	}
	if err = l.orderText(ctx, l.order, l.result, 3035, []any{date, p.en, l.en}, []any{datum, p.de, l.de}); err != nil {
		return 0, err
	}
	if days <= 20./1440 {
		return 0, l.orderText(ctx, l.order, l.result, 3020, nil, nil)
	}
	if !l.skill {
		return 0, l.orderText(ctx, l.order, l.result, 3008, nil, nil)
	}
	var xp, difficulty float64
	var mental, literacy, first bool
	err = l.db.QueryRowContext(ctx, `SELECT coalesce(x.dd_experience_points,0),s.dn_difficulty,s.db_ignore_physical_handicap,s.db_literacy_needed,
 coalesce((SELECT dn_exp_points=0 FROM tdta_train_results WHERE fi_character=?1),1)
 FROM tfix_skill s LEFT JOIN trel_character_x_skill x ON x.fi_character=?1 AND x.fi_skill=s.id_skill WHERE id_skill=?2`, p.id, l.subject).Scan(&xp, &difficulty, &mental, &literacy, &first)
	if err != nil {
		return 0, err
	}
	if skillLearningCurve(xp) < 1 {
		return 0, l.orderText(ctx, l.order, l.result, 3009, []any{p.en, 1}, []any{p.de, 1})
	}
	// Get_Other_Training_Modifiers (:735,820). No teacher means no access
	// to a teacher's library, even when the pupil is inside a building.
	modifier := 1.
	if difficulty == 0 {
		l.record(ctx, true, "msim_character_actions_training: Get_Other_Training_Modifiers", "Division by zero")
	} else {
		modifier = .5 / difficulty
		if literacy {
			modifier /= 2
		}
	}
	ability, err := l.currentAbleness(ctx, p.id, true, true)
	if err != nil {
		return 0, err
	}
	if !mental {
		physical, err := l.currentAbleness(ctx, p.id, false, true)
		if err != nil {
			return 0, err
		}
		ability *= physical
	}
	factor, _, _, err := l.skillAttributeFactor(ctx, p.id, l.subject)
	if err != nil {
		return 0, err
	}
	points := days * modifier * ability * factor
	if first {
		points = max(points, .000001)
		if err = l.orderText(ctx, l.order, l.result, 3021, []any{p.en, l.en, date}, []any{p.de, l.de, datum}); err != nil {
			return 0, err
		}
	}
	_, err = l.db.ExecContext(ctx, `INSERT INTO tdta_train_results(fi_character,db_teach_skill,fi_object_id,dn_exp_points,dn_time_spent,dn_teacher_skill_level) VALUES(?,1,?,?,?,0)
 ON CONFLICT(fi_character,fi_soldier_unit) DO UPDATE SET dn_exp_points=dn_exp_points+excluded.dn_exp_points,dn_time_spent=dn_time_spent+excluded.dn_time_spent,dn_teacher_skill_level=0`, p.id, l.subject, points, days)
	return days, err
}

// Finish_Training (:1152) consumes the pending result once. The wrapper
// can call this twice, and an empty result set does not create a report.
func (l *lesson) finishTraining(ctx context.Context, p restMember) error {
	var points, days float64
	err := l.db.QueryRowContext(ctx, `DELETE FROM tdta_train_results WHERE fi_character=? RETURNING dn_exp_points,dn_time_spent`, p.id).Scan(&points, &days)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	event := orderResult{actor: l.result.actor}
	date, datum, err := l.restDate(ctx)
	if err != nil {
		return err
	}
	progress, fortschritt := "nothing", "nichts"
	quality, qualityDe := "poor", "schlecht"
	if l.skill {
		if points > 0 {
			_, err = l.db.ExecContext(ctx, `INSERT INTO trel_character_x_skill(fi_character,fi_skill,dd_experience_points) VALUES(?,?,?) ON CONFLICT(fi_character,fi_skill) DO UPDATE SET dd_experience_points=dd_experience_points+excluded.dd_experience_points`, p.id, l.subject, points)
			if err != nil {
				return err
			}
			if days > 0 {
				progress = fmt.Sprintf("%.4g XP", points)
				fortschritt = fmt.Sprintf("%.4g EP", points)
				if points/days >= .5 {
					quality, qualityDe = "good", "gut"
				}
			}
		}
		err = l.orderText(ctx, executionOrder{}, &event, 3018, []any{p.en, progress, date, l.en}, []any{p.de, fortschritt, datum, l.de})
	} else {
		err = l.orderText(ctx, executionOrder{}, &event, 3017, []any{p.en, date, l.en}, []any{p.de, datum, l.de})
	}
	if err != nil {
		return err
	}
	return l.orderText(ctx, executionOrder{}, &event, l.randomSelect(3024, 2), []any{quality}, []any{qualityDe})
}
