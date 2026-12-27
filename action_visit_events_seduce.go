// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"math"
	"slices"
)

// Taverns_Seduce (:2864). Each previous selection quarters that
// visitor's weight, but the health consequences wait until departure.
func (v *tavernVisit) seduce(ctx context.Context) error {
	weights := make([]float64, len(v.visitors))
	for i, p := range v.visitors {
		if p.kind != restCharacter {
			continue
		}
		var beauty, charisma, prestige, wealth float64
		err := v.db.QueryRowContext(ctx, `SELECT coalesce(dn_beauty,3),coalesce(dn_charisma,3),coalesce(cf_prestige,0),coalesce(cf_wealth,0) FROM tkey_character WHERE id_character=?`, p.id).Scan(&beauty, &charisma, &prestige, &wealth)
		if err != nil {
			return err
		}
		ability, err := v.currentAbleness(ctx, p.id, false, true)
		if err != nil {
			return err
		}
		appeal := beauty*attributeEffect(charisma) + .1*prestige + max(-1, min(6, math.Log10(max(1, wealth))-2))
		weights[i] = appeal * math.Pow(.25, float64(v.seduced[p.id])) * ability * math.Pow(.4, v.traitValue(ctx, p.id, 9)-3)
	}
	if slices.Max(weights) < .2 {
		return nil
	}
	p := v.visitors[v.weighted(weights)]
	if v.seduced == nil {
		v.seduced = make(map[int]int)
	}
	v.seduced[p.id]++
	var sex int
	if err := v.db.QueryRowContext(ctx, `SELECT coalesce(fi_sex,0) FROM tkey_character WHERE id_character=?`, p.id).Scan(&sex); err != nil {
		return err
	}
	return v.say(ctx, v.randomSelect(2717, 5), []any{p.en, sex}, []any{p.de, sex})
}

// Taverns_Apply_Modifiers_for_Seduce (:2939), Becoming_Pregnant
// (msim_birth_and_marriage:1419) and Getting_Sexual_Desease
// (mstd_character_actions:967), both with an anonymous partner.
func (v *tavernVisit) afterSeduction(ctx context.Context) error {
	factor := .6
	switch v.kind {
	case 5:
		factor = 10
	case 6:
		factor = .3
	case 3:
		factor = 4
	}
	for _, p := range v.visitors {
		if p.kind != restCharacter || v.seduced[p.id] == 0 {
			continue
		}
		modifier := float64(v.seduced[p.id]) * factor
		var eligible, infected bool
		err := v.db.QueryRowContext(ctx, `SELECT coalesce(fi_sex IN (1,3) AND NOT db_pregnant,0),EXISTS(SELECT 1 FROM trel_character_x_ailment WHERE fi_character=id_character AND fi_ailment=49) FROM tkey_character WHERE id_character=?`, p.id).Scan(&eligible, &infected)
		if err != nil {
			return err
		}
		person := supplyPerson{simulation: v.simulation, id: p.id}
		if eligible && person.luck(ctx, false) <= .15*modifier {
			if _, err := v.db.ExecContext(ctx, `UPDATE tkey_character SET db_pregnant=1,dl_conception_date=?,fi_conception_father=-1 WHERE id_character=?`, v.date, p.id); err != nil {
				return err
			}
			if err := v.say(ctx, v.randomSelect(2476, 2), nil, nil); err != nil {
				return err
			}
		}
		luck := supplyPerson{simulation: v.simulation}
		if !infected && luck.luck(ctx, false) <= .015*modifier {
			if err := v.applyTavernAilment(ctx, p.id, 49); err != nil {
				return err
			}
			if err := v.say(ctx, v.randomSelect(2484, 2), nil, nil); err != nil {
				return err
			}
		}
	}
	return nil
}
