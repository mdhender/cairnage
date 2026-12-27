// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"math"
	"slices"
	"strconv"
)

// Taverns_Drinking_Contest (:3230). Calculate skill only on admission;
// each round costs freshness even for those knocked out in that round.
func (v *tavernVisit) contest(ctx context.Context) error {
	type drinker struct {
		restMember
		skill float64
	}
	var team []drinker
	var en, de string
	for _, p := range v.visitors {
		if p.kind != restCharacter {
			continue
		}
		x := skillUser{supplyPerson: supplyPerson{simulation: v.simulation, id: p.id}}
		skill := p.constitution * math.Pow(1.1, x.effective(ctx, 2))
		if x.err != nil {
			return x.err
		}
		a, err := v.currentAbleness(ctx, p.id, false, true)
		if err != nil {
			return err
		}
		skill *= a
		if skill < 2*randomVariation(.3, v.random.Float64()) {
			continue
		}
		switch len(team) {
		case 0:
			en, de = p.en, p.de
		case 1:
			en, de = p.en+" and "+en, p.de+" und "+de
		default:
			en, de = p.en+", "+en, p.de+", "+de
		}
		team = append(team, drinker{p, skill})
	}
	if len(team) == 0 {
		return nil
	}
	if err := v.say(ctx, v.randomSelect(2739, 3), []any{en, len(team)}, []any{de, len(team)}); err != nil {
		return err
	}
	others := make([]float64, max(1, int(math.RoundToEven(float64(len(team))*randomVariation(2, v.random.Float64())))))
	base, variation := 3., .3
	switch v.kind {
	case 3:
		base, variation = 4, .4
	case 2:
		base, variation = 3.5, 2
	}
	for i := range others {
		others[i] = base * randomVariation(variation, v.random.Float64())
	}
	if err := v.say(ctx, v.randomSelect(2742, 3), []any{len(others)}, []any{len(others)}); err != nil {
		return err
	}
	for round := 1; ; round++ {
		ordinal := strconv.Itoa(round)
		suffix := "th"
		if round%100 < 11 || round%100 > 13 {
			switch round % 10 {
			case 1:
				suffix = "st"
			case 2:
				suffix = "nd"
			case 3:
				suffix = "rd"
			}
		}
		if err := v.say(ctx, v.randomSelect(2763, 2), []any{ordinal + suffix}, []any{ordinal + "."}); err != nil {
			return err
		}
		survivors := team[:0]
		for _, p := range team {
			if _, err := v.db.ExecContext(ctx, `UPDATE tkey_character SET dd_current_freshness=dd_current_freshness*.8 WHERE id_character=?`, p.id); err != nil {
				return err
			}
			player := supplyPerson{simulation: v.simulation, id: p.id}
			var text int
			if player.luck(ctx, false) <= chatUnopposed(p.skill, float64(round)) {
				survivors = append(survivors, p)
				text = v.pick([]int{2765, 2766, 2775, 2776, 2777, 2778})
			} else {
				text = v.randomSelect(2747, 12)
			}
			if err := v.say(ctx, text, []any{p.en}, []any{p.de}); err != nil {
				return err
			}
		}
		team = survivors
		if len(others) > 0 {
			left := others[:0]
			luck := supplyPerson{simulation: v.simulation}
			for _, skill := range others {
				if luck.luck(ctx, false) <= chatUnopposed(skill, float64(round)) {
					left = append(left, skill)
				}
			}
			out := len(others) - len(left)
			others = left
			if out == 0 {
				if err := v.say(ctx, v.randomSelect(2761, 2), nil, nil); err != nil {
					return err
				}
			} else {
				if out > 1 {
					if err := v.say(ctx, v.randomSelect(2745, 2), []any{out}, []any{out}); err != nil {
						return err
					}
				}
				for i := range max(1, int(math.RoundToEven(float64(out)*v.random.Float64()))) {
					text := v.randomSelect(2747, 12)
					a, b := "one", "einer"
					if i > 0 {
						v.random.Float64()
						a, b = "another", "ein weiterer"
					}
					if err := v.say(ctx, text, []any{a}, []any{b}); err != nil {
						return err
					}
				}
			}
		}
		if len(team)+len(others) <= 1 {
			first := 2769
			switch {
			case round == 1:
				first = 2773 // even with a surviving winner (#160)
			case len(team) > 0:
				first = 2767
			case len(others) == 0:
				first = 2771
			}
			return v.say(ctx, v.randomSelect(first, 2), nil, nil)
		}
	}
}

// Get_Variation_Modifier (mstd_character_actions:894). Opposed tests
// center the same curve as Unopposed one skill point higher.
func tavernVariation(skill, test, limit float64) float64 {
	return 1 + (limit-1)*(1-chatUnopposed(skill, test+1))
}

// Taverns_Gambling (:2994). The apparent purse cap is computed *after*
// the stake and never used. Get_Money_From handles insufficient funds.
func (v *tavernVisit) gamble(ctx context.Context) error {
	skills := make([]float64, len(v.visitors))
	weights := make([]float64, len(v.visitors))
	for i, p := range v.visitors {
		if p.kind != restCharacter {
			continue
		}
		var intelligence float64
		if err := v.db.QueryRowContext(ctx, `SELECT coalesce(dn_intelligence,3) FROM tkey_character WHERE id_character=?`, p.id).Scan(&intelligence); err != nil {
			return err
		}
		x := skillUser{supplyPerson: supplyPerson{simulation: v.simulation, id: p.id}}
		skill := max(.8*intelligence, x.effective(ctx, 19), .8*x.effective(ctx, 2), .4*x.effective(ctx, 41))
		if x.err != nil {
			return x.err
		}
		if skill >= .5 {
			skills[i] = skill
		}
		weights[i] = skills[i] * randomVariation(tavernVariation(v.traitValue(ctx, p.id, 6), 1, 10), v.random.Float64()) * math.Pow(1/1.4, v.traitValue(ctx, p.id, 10)-3)
	}
	if slices.Max(weights) == 0 {
		return nil
	}
	i := v.weighted(weights)
	p := v.visitors[i]
	player := supplyPerson{simulation: v.simulation, id: p.id}
	temptation := (v.traitValue(ctx, p.id, 18) + v.traitValue(ctx, p.id, 6) + v.traitValue(ctx, p.id, 10)) / 3
	base, variation := 1.5, 2.
	if v.kind == 4 {
		base, variation = 2.5, 1.7
	}
	opponent := base * randomVariation(variation, player.luck(ctx, false))
	estimate := opponent * randomVariation(tavernVariation(skills[i], 2, 2), v.random.Float64())
	prob := chatUnopposed(skills[i], opponent+1)
	result := prob - player.luck(ctx, false)
	money := math.Abs(result) * 10 * randomVariation(tavernVariation(temptation, 1, 50), v.random.Float64())
	var err error
	outcome := 2
	if result > 0 {
		outcome = 1
		_, err = v.giveMoney(ctx, restCharacter, p.id, money)
	} else if result < 0 {
		_, err = v.getMoney(ctx, restCharacter, p.id, money)
	}
	if err != nil {
		return err
	}
	bonus, err := v.marketExactness(ctx, p.id)
	if err != nil {
		return err
	}
	money = math.Floor(v.reportRound(ctx, money, 2+bonus) + v.random.Float64())
	var sex int
	if err := v.db.QueryRowContext(ctx, `SELECT coalesce(fi_sex,0) FROM tkey_character WHERE id_character=?`, p.id).Scan(&sex); err != nil {
		return err
	}
	difference := 1 + int(math.RoundToEven(skills[i]-estimate))
	chance := strconv.Itoa(int(math.RoundToEven(100*prob))) + "%"
	level := math.RoundToEven(estimate)
	en := numberDescription(money, false, "no", "one") + " shilling"
	if money != 1 {
		en += "s"
	}
	de := numberDescription(money, true, "keinen", "einen") + " Shilling"
	return v.say(ctx, v.randomSelect(2722, 2), []any{p.en, sex, chance, level, difference, en, outcome}, []any{p.de, sex, chance, level, difference, de, outcome})
}
