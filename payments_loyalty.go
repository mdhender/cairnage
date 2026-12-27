// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"math"
	"strings"
)

// Loyalty_Check (mstd_character:2718) specialized to the nonurgent,
// neutral, legal, danger-free payment check. Arrears are a wealth gain (#57).
func (s *simulation) hireLoyalty(ctx context.Context, h hire) (bool, error) {
	var controller int
	var morality, loyalty, wealth, consistency, charisma, intelligence, dislike, will, sign float64
	var fanatic, bonded, main bool
	err := s.db.QueryRowContext(ctx, `SELECT c.fi_controlling_character,c.dn_morality,c.dn_loyalty,c.cf_wealth,c.dn_consistency,
	 coalesce(p.dn_charisma,3),coalesce(p.dn_intelligence,3),coalesce(dn_amount_of_dislike,0),c.dn_willpower,
	 EXISTS(SELECT 1 FROM trel_character_x_karmic_sign WHERE fi_character=c.id_character AND fi_karmic_sign=9 AND NOT db_momentarily_ineffective)
	 + CASE WHEN c.cf_numerological_number<>0 AND c.cf_numerological_number IN (di_numerological_number,di_numerological_number2) THEN .25 ELSE 0 END,
	 c.db_fanatic,c.fi_social_class=1 OR c.db_enslaved,EXISTS(SELECT 1 FROM tkey_Mystic_Realms_position WHERE fi_game=? AND fi_main_character=c.id_character)
	 FROM tkey_character c LEFT JOIN tkey_character p ON p.id_character=c.fi_controlling_character
	 LEFT JOIN trel_character_dislike ON fi_disliking_character=c.id_character AND fi_disliked_character=p.id_character
	 LEFT JOIN tfix_karmic_sign ON id_karmic_sign=9 WHERE c.id_character=? AND (c.fi_controlling_character<=0 OR p.id_character IS NOT NULL)`, s.game, h.id).
		Scan(&controller, &morality, &loyalty, &wealth, &consistency, &charisma, &intelligence, &dislike, &will, &sign, &fanatic, &bonded, &main)
	if err != nil {
		return false, err
	}
	alignment := attributeEffect(morality)
	if alignment <= 1 {
		alignment--
	} else {
		alignment = 1 - 1/alignment
	}
	a := math.Abs(alignment)
	gain := 2.0
	if alignment < 0 {
		gain = 1.3333
	}
	if fanatic {
		gain *= 1.5
	}
	moral := (4.0/3+2*gain*a)/(2.0/3+2*a*a)*a*a - gain*a
	bonus := h.balance / max(10, wealth) * math.Pow(.3, s.traitValue(ctx, h.id, 17)-3) * math.Pow(.5, 9/min(3, s.traitValue(ctx, h.id, 13))-3) * math.Pow(.7, morality-3)
	if alignment > 0 || fanatic {
		bonus *= math.Sqrt(1 - a)
	}
	bonus *= math.Pow(2, sign*math.Sqrt(attributeEffect(will)))
	rational := s.traitValue(ctx, h.id, 5) - 3
	variation := 1 + .2*attributeEffect(9/consistency)*math.Pow(.5, rational)
	used := loyalty * .8 * math.Pow(1.4142, -max(0, rational)*bonus)
	if main {
		used *= 3
	}
	used *= (variation-1/variation)*math.Pow(s.random.Float64(), variation) + 1/variation
	test := moral + bonus
	loss := min(test, 0)
	var ratio float64
	refused := false
	if test >= 1.0/30000 {
		ratio = test / max(used, 1.0/30000)
		if ratio <= 1 {
			exponent := 1.5
			if bonded {
				exponent = 3
			}
			refused = s.random.Float64() < math.Pow(ratio, exponent)
			if !refused {
				loss = test
			}
		} else {
			refused = true
			loss = test - used
			s.random.Float64() // VBA evaluates even the nonurgent And operand.
		}
	}
	quit, resent := false, false
	if loss != 0 && controller > 0 && controller != h.id {
		if loss > 0 {
			loss *= .5
		}
		// Calc_New_Loyalty catches division by zero and returns zero.
		var next float64
		if used != 0 {
			next = min((used-loss*.08)*loyalty/used, max(loyalty, consistency*attributeEffect(charisma)-dislike))
		} else {
			s.record(ctx, true, "mstd_character: Calc_New_Loyalty", "Division by zero")
		}
		if next <= 0 {
			quit, refused = true, true
			_, err = s.db.ExecContext(ctx, `UPDATE tkey_character SET fi_controlling_character=0,dn_loyalty=(dn_consistency+dn_morality)/2 WHERE id_character=?`, h.id)
			resent = loss > 0 && s.random.Float64() < loss*loss
		} else {
			_, err = s.db.ExecContext(ctx, `UPDATE tkey_character SET dn_loyalty=? WHERE id_character=?`, float32(next), h.id)
		}
		if err != nil {
			return quit, err
		}
	}
	// The description itself goes to txt_dummy unless service ends. Get_Text
	// still updates the use counts and Random_Select still consumes rolls.
	text := func(first, count int) (string, string) {
		id := first
		if count > 1 {
			id += int(s.random.Float64() * float64(count))
		}
		var en, de string
		if err := s.db.QueryRowContext(ctx, `UPDATE tkey_text SET dl_times_used=dl_times_used+1 WHERE id_text=? RETURNING coalesce(dm_text,''),coalesce(dm_text_german,'')`, id).Scan(&en, &de); err != nil {
			s.record(ctx, true, "mstd_string_and_text: Get_Text", err.Error())
		}
		return en, de
	}
	if !refused {
		if loss < 0 {
			text(310, 2)
		} else if ratio > .5 {
			text(312, 3)
		}
		return false, nil
	}
	s.random.Float64() // Random_Select_by_Weights
	var why, warum string
	switch {
	case moral <= 0:
		s.record(ctx, true, "mstd_character: Loyalty_Check", "No reason for failure of loyalty check was found")
		why, warum = text(321, 1)
	case alignment < 0:
		why, warum = text(327, 2)
	default:
		why, warum = text(325, 2)
	}
	en, de := text(318, 3)
	if !quit {
		return false, nil
	}
	end, ende := text(315, 3)
	he, er := "he", "er"
	if h.sex == 1 {
		he, er = "she", "sie"
	}
	fill := func(t, name, action, reason string) string {
		return strings.NewReplacer("<#1>", name, "<#2>", action, "<#3>", reason).Replace(t)
	}
	en = fill(en, h.en, "to work any more for thou", fill(why, he, "", "")) + " " + fill(end, h.en, he, "")
	de = fill(de, h.de, "weiterhin für Euch zu arbeiten", fill(warum, er, "", "")) + " " + fill(ende, h.de, er, "")
	if resent {
		if err := s.hireResentment(ctx, h.id, controller, alignment, loss, en, de); err != nil {
			s.record(ctx, true, "mstd_game_object: Change_Specific_Dislike", err.Error())
		}
		if s.random.Float64() < .5*attributeEffect(intelligence) {
			x, y := text(337, 1)
			en += " " + fill(x, h.en, he, "")
			de += " " + fill(y, h.de, er, "")
		}
	}
	x, y := text(336, 1)
	var report int
	err = s.db.QueryRowContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,dl_module_day,dm_text,dm_text_german) VALUES(4,?,?,?,?) RETURNING id_report`, s.game, s.date, fill(x, h.en, "", "")+"\n"+en, fill(y, h.de, "", "")+"\n"+de).Scan(&report)
	if err == nil {
		_, err = s.db.ExecContext(ctx, `INSERT INTO trel_report_x_character VALUES(?,?)`, report, controller)
	}
	return true, err
}

// Change_Specific_Dislike (mstd_game_object:6127). Use the alignment base
// for new relationships until the complete first-impression rules are ported.
func (s *simulation) hireResentment(ctx context.Context, id, controller int, alignment, loss float64, en, de string) error {
	var dislike float64
	var background int
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(dn_amount_of_dislike,?),coalesce(fi_background_text,0) FROM (SELECT 1) LEFT JOIN trel_character_dislike ON fi_disliking_character=? AND fi_disliked_character=?`, -1.5*alignment, id, controller).Scan(&dislike, &background)
	if err != nil {
		return err
	}
	if math.Abs(dislike) > 3 {
		dislike = math.Copysign(math.Pow(9, math.Abs(dislike)-3)+2, dislike)
	}
	dislike += loss
	if math.Abs(dislike) > 3 {
		dislike = math.Copysign(math.Log(math.Abs(dislike)-2)/math.Log(9)+3, dislike)
	}
	if background == 0 {
		err = s.db.QueryRowContext(ctx, `INSERT INTO tkey_text(id_text,fi_creation_origin,dm_text,dm_text_german) SELECT coalesce(max(id_text),0)+1,4,?,? FROM tkey_text RETURNING id_text`, en, de).Scan(&background)
	} else {
		_, err = s.db.ExecContext(ctx, `UPDATE tkey_text SET dm_text=coalesce(dm_text||char(10),'')||?,dm_text_german=coalesce(dm_text_german||char(10),'')||? WHERE id_text=?`, en, de, background)
	}
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO trel_character_dislike VALUES(?,?,?,?) ON CONFLICT DO UPDATE SET dn_amount_of_dislike=excluded.dn_amount_of_dislike,fi_background_text=excluded.fi_background_text`, id, controller, dislike, background)
	return err
}
