// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"math/rand/v2"
)

// Building_Handle_Special_Types:6265. Draw from the same weighted
// exhibit list on each visit to this building (ordering assumption #157).
func (s *simulation) visitBestiary(ctx context.Context, o executionOrder, r *orderResult, visitors []restMember, building int) (bool, error) {
	s.random.Float64() // d_old_random_seed = Rnd(1)
	rows, err := s.db.QueryContext(ctx, `SELECT fi_appearance_picture,fi_appearance_text,coalesce(ds_race_name,''),coalesce(ds_race_name_german,''),
 fi_name_gender_german,dn_intelligence,dn_attack_value+dn_min_combat_skill FROM tkey_race
 WHERE db_monster_type AND NOT db_artificial AND NOT db_magical ORDER BY id_race`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	type beast struct {
		picture, text, gender int
		en, de                string
		strength, limit       float64
	}
	var beasts []beast
	var sum float64
	for rows.Next() {
		var b beast
		var intelligence float64
		if err = rows.Scan(&b.picture, &b.text, &b.en, &b.de, &b.gender, &intelligence, &b.strength); err != nil {
			return false, err
		}
		if intelligence+b.strength <= 0 {
			rows.Close()
			s.record(ctx, true, "msim_character_actions_information: Building_Handle_Special_Types", "Invalid monster weight")
			return false, nil
		}
		sum += math.Pow(intelligence+b.strength, -1.5)
		b.limit = sum
		beasts = append(beasts, b)
	}
	if err = rows.Err(); err != nil {
		return false, err
	}
	if len(beasts) == 0 {
		rows.Close()
		s.record(ctx, true, "msim_character_actions_information: Building_Handle_Special_Types", "No monster to display")
		return false, nil
	}
	draw := rand.New(rand.NewPCG(uint64(building), 0)).Float64() * sum
	var b beast
	for _, b = range beasts {
		if draw < b.limit {
			break
		}
	}
	level := min(5, max(1, int(b.strength))) - 1
	en := "a " + [...]string{"very harmless", "harmless", "dangerous", "fearsome", "very fearsome"}[level] + " " + b.en
	article, ending := "ein ", "es"
	if b.gender == 1 {
		article, ending = "eine ", "e"
	} else if b.gender == 2 {
		ending = "er"
	}
	de := article + [...]string{"sehr harmlos", "harmlos", "gefährlich", "fürchterlich", "sehr fürchterlich"}[level] + ending + " " + b.de
	if b.picture > 0 {
		if r.report == 0 {
			if err = s.restLink(ctx, o, r, true); err != nil {
				return false, err
			}
		}
		if _, err = s.db.ExecContext(ctx, `INSERT INTO trel_report_x_picture(fi_report,fi_picture,ds_caption,ds_caption_german) VALUES(?,?,?,?) ON CONFLICT DO NOTHING`, r.report, b.picture, en, de); err != nil {
			return false, err
		}
		if err = s.actionFeedback(ctx, o, r, fmt.Sprintf("(Picture #%d, %s)", b.picture, en), fmt.Sprintf("(Bild #%d, %s)", b.picture, de)); err != nil {
			return false, err
		}
	}
	if b.text > 0 {
		en, de, _ = s.getText(ctx, b.text)
	}
	if err = s.orderText(ctx, o, r, s.randomSelect(2977, 2), []any{en}, []any{de}); err != nil {
		return false, err
	}
	return true, s.visitExperience(ctx, visitors, 2, .1)
}

func (s *simulation) visitExperience(ctx context.Context, visitors []restMember, skill int, test float64) error {
	for _, p := range visitors {
		if p.kind == restCharacter {
			if err := s.skillExperienceByDoing(ctx, p.id, skill, test, 1, 1); err != nil {
				return err
			}
		}
	}
	return nil
}

// Building_Knowledge_Gain:6350 and Get_Stories_From_Building
// (mstd_rumor_and_story:856), without keywords or controller access.
func (s *simulation) visitKnowledge(ctx context.Context, o executionOrder, r *orderResult, visitors []restMember, building int, dislike float64) (bool, error) {
	// Understand_Others_Level_GOL tests rs.NoMatch, not rs_other.NoMatch,
	// so every location accepts any spoken language. The CInt/CLng ByRef
	// temporaries leave the literacy check looking at language zero (#157).
	var understands, reads bool
	// Speech uses gob_main (the original party), not only those admitted.
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_character_x_language JOIN tkey_language ON fi_language=id_language
 JOIN tkey_character ON id_character=fi_character WHERE id_language>0 AND NOT db_momentarily_forgotten AND NOT db_imprisoned AND NOT db_hospitalized
 AND ((?1=6 AND id_character=?2) OR (?1=12 AND fi_soul_in_group IN (SELECT id_group FROM tkey_group WHERE id_group=?2 OR fi_parent_group=?2))))`, r.actor.kind, r.actor.id).Scan(&understands)
	if err != nil {
		return false, err
	}
	lying := 2 * randomVariation(2, s.random.Float64())
	detect, err := s.visitSkill(ctx, visitors, r.actor.worldMap, 2, 40)
	if err != nil {
		return false, err
	}
	if !understands {
		return false, s.orderText(ctx, o, r, 2974, nil, nil)
	}
	var condition float64
	var inhabited, inTown bool
	var name, german string
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(dn_condition,0),db_inhabitated,fi_habitation>0,coalesce(ds_building_name,''),coalesce(ds_building_name_german,'') FROM tkey_building WHERE id_building=?`, building).Scan(&condition, &inhabited, &inTown, &name, &german)
	if err != nil {
		return false, err
	}
	type story struct {
		written, lie bool
		reveal, full int
	}
	var stories []story
	listener := supplyPerson{simulation: s}
	tooPoor := condition < .3*randomVariation(.1, s.random.Float64())
	if tooPoor || !inhabited {
		first := 2906
		if !tooPoor {
			first = 2908
		}
		if err = s.orderText(ctx, o, r, s.randomSelect(first, 2), []any{name}, []any{german}); err != nil {
			return false, err
		}
	} else {
		if !inTown {
			dislike = 0
		}
		chance := .5 + math.Atan(dislike/2*math.Tan(1.4*math.Pi))/math.Pi
		candidates, e := s.tradeRows(ctx, func(rows *sql.Rows, t *story) error {
			return rows.Scan(&t.written, &t.lie, &t.reveal, &t.full)
		}, `SELECT db_written,db_is_lying,fi_revelation_text,fi_full_text FROM trel_building_x_story JOIN tkey_story ON id_story=fi_story
 WHERE fi_building=? AND fi_secrecy_level<=0 ORDER BY db_written DESC,fi_story`, building)
		if e != nil {
			return false, e
		}
		for _, t := range candidates {
			threshold := chance
			if t.written {
				threshold *= condition
			}
			if listener.luck(ctx, false) <= threshold {
				stories = append(stories, t)
			}
		}
	}
	if len(stories) == 0 {
		return false, s.orderText(ctx, o, r, s.randomSelect(2964, 2), nil, nil)
	}
	for _, p := range visitors {
		if p.kind == restCharacter {
			err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_character_x_language WHERE fi_character=? AND fi_language=0 AND db_literate AND NOT db_momentarily_forgotten)`, p.id).Scan(&reads)
			if err != nil {
				return false, err
			}
			if reads {
				break
			}
		}
	}
	told := false
	for i, t := range stories {
		if t.written && !reads {
			continue
		}
		if i == 0 {
			if err = s.orderText(ctx, o, r, s.randomSelect(2966, 2), nil, nil); err != nil {
				return false, err
			}
		}
		kind, first := 2, 2970
		if t.written {
			kind, first = 1, 2968
		}
		if t.reveal <= 0 {
			t.reveal = s.randomSelect(first, 2)
		}
		en, de, _ := s.getText(ctx, t.reveal)
		// A known language is at least .8 (full story). Both templates use
		// German; time is a ByRef expression discarded by the caller (#157).
		_, body, _ := s.getText(ctx, t.full)
		if err = s.orderText(ctx, o, r, s.randomSelect(2972, 2), []any{en, body, kind}, []any{de, body, kind}); err != nil {
			return false, err
		}
		told = true
		if roll := listener.luck(ctx, false); t.lie && (t.written || roll <= chatUnopposed(detect, lying+1)) {
			if err = s.orderText(ctx, o, r, s.randomSelect(2920, 2), nil, nil); err != nil {
				return false, err
			}
		}
	}
	if told {
		err = s.visitExperience(ctx, visitors, 4, 1)
	}
	return told, err
}
