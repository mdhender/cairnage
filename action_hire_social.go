// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"math"
)

func hireAntiEffect(level float64) float64 {
	if level <= 0 {
		return 10000
	}
	return attributeEffect(9 / level)
}

// General_Diplomatic_Factor (:3046), Expected_Wages and the standard
// character branch of Estimate_Bribery_Difficulty (mstd_character_actions:
// 918,377). The gift is withdrawn, not credited to the target.
func (h *hireAttempt) difficulty(ctx context.Context, x *skillUser, offer float64) (float64, float64, error) {
	a, b := h.actor, h.target
	var race, monster, undead bool
	var base, level, prestige, wealth, morality, corruption, consistency float64
	err := h.db.QueryRowContext(ctx, `SELECT r.id_race IS NOT NULL,coalesce(r.db_monster_type,0),EXISTS(SELECT 1 FROM trel_character_x_mutation JOIN tkey_mutation ON id_mutation=fi_mutation WHERE fi_character=?1 AND NOT db_momentarily_ineffective AND db_undead),
 coalesce(k.dn_odd_job_income_base,.5),iif(k.id_character_class IS NULL,0,coalesce(c.dn_class_level,0)),iif(k.id_character_class IS NULL,0,coalesce(c.cf_prestige,0)),
 coalesce(c.cf_wealth,0),coalesce(c.dn_morality,3),coalesce(p.dn_corruption_level,3),coalesce(c.dn_consistency,3)
 FROM tkey_character c LEFT JOIN tkey_race r ON r.id_race=c.fi_race LEFT JOIN tfix_character_class k ON k.id_character_class=c.fi_character_class
 LEFT JOIN tkey_people p ON p.id_people=c.fi_people WHERE c.id_character=?1`, b.id).Scan(&race, &monster, &undead, &base, &level, &prestige, &wealth, &morality, &corruption, &consistency)
	if err != nil {
		return 0, 0, err
	}
	wage := 30 * max(.5, base*max(level, math.Sqrt(math.Abs(prestige))))
	test := 1.05 * hireAntiEffect(h.traitValue(ctx, b.id, 16)) * math.Pow(1.37972966146121, h.dislike)
	if undead {
		test *= 4
	}
	if monster {
		test *= 5
	}
	if race {
		if h.boss == 0 {
			test *= .75
		} else {
			test *= 1.05
		}
	}
	if offer == 0 {
		return test, wage, nil
	}
	money, err := h.marketMoney(ctx, restCharacter, a.id)
	if err != nil || money <= 0 {
		return test, wage, err
	}
	skill := max(x.effective(ctx, 32), .7*x.effective(ctx, 40), .4*x.effective(ctx, 44))
	if x.err != nil {
		return 0, 0, x.err
	}
	greed := h.traitValue(ctx, b.id, 17)
	bribery := 0.
	if greed != 0 {
		bribery = 9 / greed * (1 - currentAlignment(morality)) * attributeEffect(corruption)
	}
	bribery *= randomVariation(1+.1*hireAntiEffect(consistency), h.randomRoll())
	resistance := 0.
	if bribery != 0 {
		resistance = 9 / bribery
	}
	factor := .9
	if h.dislike > 0 {
		factor = 1.5
	}
	wanted := attributeEffect(resistance) * math.Pow(factor, h.dislike) * .25 * max(wage, wealth)
	variation := 1 + 24*(1-chatUnopposed(skill, resistance+1))
	gift := math.Floor(10*min(money, offer, wanted*randomVariation(variation, h.randomRoll()))) / 10
	if gift <= 0 {
		return test, wage, nil
	}
	paid, err := h.getMoney(ctx, restCharacter, a.id, gift)
	if err != nil || !paid {
		return test, wage, err
	}
	modifier := math.Pow(.8, resistance/max(.001, math.Floor(10*wanted)/10/max(1, gift))-3)
	if modifier > 1 && h.roll(ctx, a.id) <= chatUnopposed(a.intelligence, 2.5) {
		modifier = 1
	}
	if modifier != 1 {
		text := 2497
		if modifier > 1 {
			text = 2501
		}
		if err := h.chatSay(ctx, h.report, text, 2, []any{max(1, b.sex), gift}, []any{max(1, b.sex), gift}); err != nil {
			return 0, 0, err
		}
		if err := h.chatSay(ctx, h.other, text+2, 2, []any{a.en}, []any{a.de}); err != nil {
			return 0, 0, err
		}
	}
	return test * modifier, wage, nil
}

// Social_Interaction (:2716) receives both time and difficulty ByRef.
func (h *hireAttempt) social(ctx context.Context, skill float64, test *float64) error {
	if h.days <= .25 {
		return nil
	}
	a, b := h.actor, h.target
	start := h.days
	h.days -= 10. / 1440
	if a.greeting != 0 {
		en, de, _ := h.getText(ctx, a.greeting)
		if err := h.chatSay(ctx, h.report, 2511, 2, []any{b.en}, []any{b.de}); err != nil {
			return err
		}
		if err := h.chatSay(ctx, h.other, 2513, 2, []any{a.en, en}, []any{a.de, de}); err != nil {
			return err
		}
	}
	if b.greeting != 0 {
		en, de, _ := h.getText(ctx, b.greeting)
		if err := h.chatSay(ctx, h.report, 2513, 2, []any{b.en, en}, []any{b.de, de}); err != nil {
			return err
		}
		if err := h.chatSay(ctx, h.other, 2515, 2, []any{a.en}, []any{a.de}); err != nil {
			return err
		}
	}
	var calm [2]float64
	for i, c := range []chatPerson{a, b} {
		var charisma, will float64
		var fanatic bool
		if err := h.db.QueryRowContext(ctx, `SELECT dn_charisma,dn_willpower,db_fanatic FROM tkey_character WHERE id_character=?`, c.id).Scan(&charisma, &will, &fanatic); err != nil {
			return err
		}
		factor := math.Pow(1.4, charisma-3) * math.Pow(1.25, will-3) * math.Pow(1.1, c.intelligence-3)
		if i == 0 {
			if fanatic {
				factor *= .667
			}
			*test /= factor
		} else {
			*test *= factor
		}
		tight := h.traitValue(ctx, c.id, 7)
		if tight != 0 {
			tight = 9 / tight
		}
		calm[i] = min(h.traitValue(ctx, c.id, 19), h.traitValue(ctx, c.id, 6), h.traitValue(ctx, c.id, 14), tight)
		if fanatic {
			calm[0] *= .667
		} // even a fanatic target affects actor (#165)
	}
	score := 0.
	var lost, otherLost bool
	for tries := 1; ; tries++ {
		h.days -= randomVariation(.25, h.random.Float64())
		score += (chatUnopposed(skill, *test+1) - h.roll(ctx, a.id)) / 10
		lost = h.roll(ctx, 0) > chatUnopposed(hireAntiEffect(calm[0]), float64(tries)*.1)
		otherLost = h.roll(ctx, 0) > chatUnopposed(hireAntiEffect(calm[1]), float64(tries)*.1)
		if h.days <= .25 || score >= .75 || score <= -1 || lost || otherLost {
			break
		}
	}
	*test /= math.Exp2(max(-1, min(1, score)))
	interval := max(2, math.RoundToEven(start-h.days))
	days, tage := numberDescription(interval, false, "", ""), numberDescription(interval, true, "", "")
	en, de := "moderate", "mäßigem"
	if score > .2 {
		en, de = "good", "gutem"
	} else if score < -.2 {
		en, de = "little", "geringem"
	}
	he, er := personalPronoun(b.sex)
	if err := h.chatSay(ctx, h.report, 2452, 2, []any{days, en, b.en, he + " could get a better-paid job"}, []any{tage, de, b.de, er + " eine besser bezahlte Stelle bekommen könnte"}); err != nil {
		return err
	}
	he, er = personalPronoun(a.sex)
	if err := h.chatSay(ctx, h.other, 2454, 2, []any{days, en, a.en, he + " could offer a better-paid job"}, []any{tage, de, a.de, er + " eine besser bezahlte Stelle anbieten könnte"}); err != nil {
		return err
	}
	if otherLost || lost {
		first, second, person := h.report, h.other, b
		if !otherLost {
			first, second, person = h.other, h.report, a
		}
		he, er = personalPronoun(person.sex)
		if err := h.chatSay(ctx, first, 2456, 2, []any{he}, []any{er}); err != nil {
			return err
		}
		return h.chatSay(ctx, second, 2458, 2, nil, nil)
	}
	return nil
}

// Failure_In_Social_Interaction (:2889). The core action has already
// finished when these optional retaliations are attempted.
func (h *hireAttempt) failure(ctx context.Context, level float64, text int) error {
	a, b := h.actor, h.target
	en, de, _ := h.getText(ctx, text)
	if level < .5 {
		return nil
	}
	en = h.fillTemplate(ctx, en, false, []any{a.en, b.en, "to hire"})
	de = h.fillTemplate(ctx, de, true, []any{a.de, b.de, "anzustellen"})
	// Change_Specific_Dislike uses first impressions after control is
	// released. Seed the shared helper's -1.5*alignment fallback with it.
	basis := h.dislikeCharacter(ctx, b.id, a.id)
	if err := h.hireResentment(ctx, b.id, a.id, -basis/1.5, level*.5, en, de); err != nil {
		return err
	}
	rumor := h.roll(ctx, a.id) <= chatUnopposed(level, 3.5)
	arrest := h.roll(ctx, a.id) <= chatUnopposed(level, 5)
	attack := h.roll(ctx, a.id) <= chatUnopposed(level, 6.3) && h.roll(ctx, b.id) > chatUnopposed(h.traitValue(ctx, b.id, 19), 4.3)
	if rumor || arrest || attack {
		return h.chatAdd(ctx, h.report, "Retaliation by rumor, arrest or combat is not supported yet.", "Gerüchte, Festnahme oder Kampf als Vergeltung werden noch nicht unterstützt.")
	}
	if err := h.chatSay(ctx, h.report, 2434, 2, nil, nil); err != nil {
		return err
	}
	return h.chatSay(ctx, h.other, 2436, 2, nil, nil)
}
