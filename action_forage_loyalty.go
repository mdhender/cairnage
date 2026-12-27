// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
)

// forageCheck holds the arguments of Loyalty_Check (mstd_character:2718)
// that FOR and TRIT pass.
type forageCheck struct {
	id                       int
	danger, morality, wealth float64
	prestige                 float64
	legality                 int
	urgent                   bool
	verbEn, verbDe           string
	keepMorality             bool // b_change_morality = False
	keepLoyalty              bool // b_change_loyalty = False
}

// Current_Alignment (mstd_character:8412).
func forageAlignment(morality float64) float64 {
	a := attributeEffect(morality)
	if a <= 1 {
		return a - 1
	}
	return 1 - 1/a
}

func forageSign(x float64) float64 {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	}
	return 0
}

// Karmic_Indicator (mstd_karmic_effects:42).
func (s *simulation) forageKarma(ctx context.Context, id, sign int) float64 {
	var has, known bool
	var number, first, second, will float64
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_character_x_karmic_sign WHERE fi_character=?1 AND fi_karmic_sign=?2 AND NOT db_momentarily_ineffective),
 EXISTS(SELECT 1 FROM tfix_karmic_sign WHERE id_karmic_sign=?2),coalesce(c.cf_numerological_number,0),coalesce(k.di_numerological_number,0),coalesce(k.di_numerological_number2,0),coalesce(c.dn_willpower,3)
 FROM tkey_character c LEFT JOIN tfix_karmic_sign k ON k.id_karmic_sign=?2 WHERE c.id_character=?1`, id, sign).Scan(&has, &known, &number, &first, &second, &will)
	if err != nil {
		s.record(ctx, true, "mstd_karmic_effect: Karmic_Indicator", fmt.Sprintf("Unknown character #%d given", id))
		return 0
	}
	k := 0.
	if has {
		k = 1
	}
	if !known {
		return k
	}
	if number != 0 && (number == first || number == second) {
		k += .25
	}
	return k * math.Sqrt(attributeEffect(will))
}

// Personal_Pronoun in the nominative case.
func foragePronoun(sex int) (string, string) {
	switch sex {
	case 1:
		return "she", "sie"
	case 2:
		return "he", "er"
	}
	return "it", "es"
}

// Text_Id with Get_Text's use count, filled by Fill_Template_Text_List.
func (s *simulation) forageText(ctx context.Context, id int, en, de []any) (string, string) {
	var text, german string
	err := s.db.QueryRowContext(ctx, `UPDATE tkey_text SET dl_times_used=dl_times_used+1 WHERE id_text=? RETURNING coalesce(dm_text,''),coalesce(dm_text_german,'')`, id).Scan(&text, &german)
	if err != nil {
		s.record(ctx, true, "mstd_string_and_text: Get_Text", fmt.Sprintf("Unknown text #%d", id))
		return "", ""
	}
	return s.fillTemplate(ctx, text, false, en), s.fillTemplate(ctx, german, true, de)
}

// Random_Select(Rnd, first, ..., first+count-1).
func (s *simulation) forageSelect(first, count int) int {
	return first + int(s.random.Float64()*float64(count))
}

// forageJoin is Concat_Texts.
func forageJoin(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + " " + b
}

// Loyalty_Check (mstd_character:2718–3080) without a group morale. It
// returns the result and txt_description.
func (s *simulation) forageLoyalty(ctx context.Context, c forageCheck) (bool, string, string, error) {
	const proc = "mstd_character: Loyalty_Check"
	if c.danger < 0 || c.legality < 0 || c.legality > 2 {
		s.record(ctx, true, proc, "Illegal danger or legality level given")
		return true, "", "", nil
	}
	var morality, wealth, prestige, consistency, loyalty, will float64
	var fanatic, enslaved bool
	var controller, class, sex int
	var name, german string
	err := s.db.QueryRowContext(ctx, `SELECT dn_morality,coalesce(cf_wealth,0),coalesce(cf_prestige,0),dn_consistency,dn_loyalty,dn_willpower,db_fanatic,
 fi_controlling_character,fi_social_class,fi_sex,db_enslaved,coalesce(nullif(cf_name_presented,''),concat_ws(' ',ds_first_name,ds_family_name)),
 coalesce(nullif(cf_name_presented_german,''),concat_ws(' ',ds_first_name,ds_family_name)) FROM tkey_character WHERE id_character=?`, c.id).
		Scan(&morality, &wealth, &prestige, &consistency, &loyalty, &will, &fanatic, &controller, &class, &sex, &enslaved, &name, &german)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, proc, fmt.Sprintf("Unknown character #%d given", c.id))
		return true, "", "", nil
	}
	if err != nil {
		return true, "", "", err
	}
	alignment := forageAlignment(morality)
	if controller == c.id {
		controller = 0
	}
	var power, charisma, intelligence float64
	if controller > 0 {
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(cf_power,0),dn_charisma,dn_intelligence FROM tkey_character WHERE id_character=?`, controller).Scan(&power, &charisma, &intelligence)
		if errors.Is(err, sql.ErrNoRows) {
			s.record(ctx, true, proc, fmt.Sprintf("Unknown controlling character #%d given", controller))
			return true, "", "", nil
		}
		if err != nil {
			return true, "", "", err
		}
	}
	trait := func(t int) float64 { return s.traitValue(ctx, c.id, t) }
	exp := func(base, value float64) float64 { return math.Pow(base, value-3) } // Attribute_Exp_Effect_Factor
	danger := 3 * math.Pow(c.danger/3, 1.75) * exp(1.8, trait(9))
	danger *= math.Pow(exp(.5, trait(1)), max(0, 1-math.Abs(c.morality-alignment)/.5))
	danger *= math.Pow(.5, s.forageKarma(ctx, c.id, 8))
	infamy := math.Pow(.5, s.forageKarma(ctx, c.id, 7))
	gain := 2.
	if alignment < 0 {
		gain = 1.3333
	}
	if fanatic {
		gain *= 1.5
	}
	relative := c.morality
	if alignment < 0 {
		relative = -relative
	}
	a := math.Abs(alignment)
	moral := (4./3+2*gain*a)/(2./3+2*a*a)*math.Pow(relative-a, 2) - gain*a // Morality_Bonus
	moral *= math.Pow(infamy, -(forageSign(c.morality) * forageSign(moral)))
	legal := []float64{0, 3, 9}[c.legality] * math.Pow((1+alignment)/2, 1.5) * infamy
	if trait(4) < 3 {
		legal = min(legal, 0)
	}
	wealthBonus := -(c.wealth / max(10, wealth)) * exp(.3, trait(17)) * exp(.5, 9/min(3, trait(13))) * exp(.7, morality)
	if wealthBonus < 0 && (c.morality < alignment || fanatic) {
		wealthBonus *= math.Sqrt(1 - min(1, math.Abs(alignment-c.morality)))
	}
	if danger < 3 {
		wealthBonus *= math.Pow(2, s.forageKarma(ctx, c.id, 9)) * min(1, 3-danger)
	}
	glory := -(c.prestige / max(1, prestige)) * 1.5 * exp(.25, trait(15)) * exp(.75, morality)
	if glory < 0 && (c.morality < alignment || fanatic) {
		glory *= math.Sqrt(1 - min(1, math.Abs(alignment-c.morality)))
	}
	glory *= math.Pow(2, forageSign(glory)*s.forageKarma(ctx, c.id, 4))
	glory *= math.Pow(infamy, forageSign(glory))
	level := loyalty
	if c.urgent {
		level *= exp(.6667, will)
		if controller > 0 {
			level *= 1 + math.Sqrt(power/100)
		}
	} else {
		level *= .8
	}
	variation := 10000.
	if consistency > 0 {
		variation = attributeEffect(9 / consistency)
	}
	variation *= .2
	if rational := trait(5); rational < 3 {
		variation *= exp(.5, rational)
	} else if rational > 3 {
		variation *= exp(.5, rational)
		level *= math.Pow(1.4142, -((rational - 3) * (wealthBonus + glory + danger)))
	}
	var main bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_Mystic_Realms_position WHERE fi_game=? AND fi_main_character=?)`, s.game, c.id).Scan(&main); err != nil {
		return true, "", "", err
	}
	if main {
		level *= 3
	}
	v := 1 + variation // Random_Variation above one
	level *= (v-1/v)*math.Pow(s.randomRoll(), v) + 1/v
	test := danger + moral + legal + wealthBonus + glory
	if wealthBonus > 0 {
		test += 2*wealthBonus + .5*glory
	}
	ok, follower := true, true
	var loss, ratio float64
	bonded := class == 1 || enslaved
	if test < 1./30000 {
		loss = min(test, 0)
	} else {
		ratio = test / max(level, 1./30000)
		if ratio <= 1 {
			exponent := 1.5
			if bonded || c.urgent {
				exponent = 3
			}
			if s.randomRoll() < math.Pow(ratio, exponent) {
				ok = false
			} else {
				loss = test
			}
		} else {
			ok = false
			loss = test - level
			// VBA's And evaluates the roll whether or not the order is urgent.
			if roll := s.randomRoll(); c.urgent && !bonded && roll < (ratio-1)*math.Sqrt(attributeEffect(consistency)) {
				follower = false
			}
		}
	}
	resentment := false
	if (loss != 0 || !follower) && controller > 0 {
		var dislike float64
		if err := s.db.QueryRowContext(ctx, `SELECT coalesce((SELECT dn_amount_of_dislike FROM trel_character_dislike WHERE fi_disliking_character=? AND fi_disliked_character=?),0)`, c.id, controller).Scan(&dislike); err != nil {
			return ok, "", "", err
		}
		if (bonded || !c.urgent) && loss > 0 {
			loss *= .5
		}
		change := loss * .1
		if !c.urgent {
			change *= .8
		}
		// Calc_New_Loyalty catches division by zero and returns zero.
		next := 0.
		if level != 0 {
			next = (level - change) * loyalty / level
			if next > 0 {
				next = min(next, max(loyalty, consistency*attributeEffect(charisma)-dislike))
			} else {
				next = 0
			}
		} else {
			s.record(ctx, true, "mstd_character: Calc_New_Loyalty", "Division by zero")
		}
		next = float64(float32(next))
		if next <= 0 || !follower {
			ok, follower = false, false
			if !c.keepLoyalty {
				if _, err := s.db.ExecContext(ctx, `UPDATE tkey_character SET fi_controlling_character=0,dn_loyalty=(dn_consistency+dn_morality)/2 WHERE id_character=?`, c.id); err != nil {
					return ok, "", "", err
				}
			}
			if loss > 0 && s.randomRoll() < loss*loss {
				resentment = true
			}
		} else if !c.keepLoyalty {
			if _, err := s.db.ExecContext(ctx, `UPDATE tkey_character SET dn_loyalty=? WHERE id_character=?`, next, c.id); err != nil {
				return ok, "", "", err
			}
		}
	}
	he, er := foragePronoun(sex)
	var en, de string
	if ok {
		id := 0
		if loss < 0 {
			id = s.forageSelect(310, 2)
		} else if ratio > .5 {
			id = s.forageSelect(312, 3)
		}
		if id > 0 {
			en, de = s.forageText(ctx, id, []any{name, c.verbEn}, []any{german, c.verbDe})
		}
	} else {
		reasons := []float64{max(danger, 0), max(moral, 0), max(legal, 0), max(wealthBonus, 0), max(glory, 0)}
		total := 0.
		for _, r := range reasons {
			total += r
		}
		reason := 0
		if total > 0 {
			choice, sum := s.random.Float64(), 0.
			for i, r := range reasons {
				sum += r / total
				if choice < sum {
					reason = i + 1
					break
				}
			}
		}
		var why, warum string
		switch reason {
		case 1:
			why, warum = s.forageText(ctx, s.forageSelect(322, 3), []any{he}, []any{er})
		case 2:
			first := 327
			if c.morality <= alignment {
				first = 325
			}
			why, warum = s.forageText(ctx, s.forageSelect(first, 2), []any{he}, []any{er})
		case 3:
			why, warum = s.forageText(ctx, s.forageSelect(329, 2), []any{he}, []any{er})
		case 4:
			why, warum = s.forageText(ctx, s.forageSelect(331, 2), []any{he}, []any{er})
		case 5:
			if prestige >= 0 {
				his, ihr := "his", "seiner"
				if sex == 1 {
					his, ihr = "her", "ihrer"
				}
				why, warum = s.forageText(ctx, s.forageSelect(333, 2), []any{his}, []any{ihr})
			} else {
				why, warum = s.forageText(ctx, 335, []any{he}, []any{er})
			}
		default:
			s.record(ctx, true, proc, "Could not find any test level bonus >0 so that no reason for failure of loyalty check was found")
			why, warum = s.forageText(ctx, 321, nil, nil)
		}
		en, de = s.forageText(ctx, s.forageSelect(318, 3), []any{name, c.verbEn, why}, []any{german, c.verbDe, warum})
		if !follower {
			x, y := s.forageText(ctx, s.forageSelect(315, 3), []any{name, he}, []any{german, er})
			en, de = forageJoin(en, x), forageJoin(de, y)
			if resentment {
				if err := s.hireResentment(ctx, c.id, controller, alignment, loss, en, de); err != nil {
					s.record(ctx, true, "mstd_game_object: Change_Specific_Dislike", err.Error())
				}
				if s.random.Float64() < .5*attributeEffect(intelligence) {
					x, y := s.forageText(ctx, 337, []any{name, he}, []any{german, er})
					en, de = forageJoin(en, x), forageJoin(de, y)
				}
			}
			x, y = s.forageText(ctx, 336, []any{name}, []any{german})
			var report int
			err := s.db.QueryRowContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,dl_module_day,dm_text,dm_text_german) VALUES(4,?,?,?,?) RETURNING id_report`, s.game, s.date, x+"\n"+en, y+"\n"+de).Scan(&report)
			if err == nil {
				_, err = s.db.ExecContext(ctx, `INSERT INTO trel_report_x_character VALUES(?,?)`, report, controller)
			}
			if err != nil {
				return ok, en, de, err
			}
		}
	}
	if ok && c.morality != 0 && !c.keepMorality {
		if _, err := s.db.ExecContext(ctx, `UPDATE tkey_character SET dn_morality=dn_morality*pow(3,?) WHERE id_character=?`, c.morality, c.id); err != nil {
			return ok, en, de, err
		}
	}
	return ok, en, de, nil
}
