// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
	"math"
	"strings"
)

func init() {
	playerActions["CRIT"] = playerAction{routine: "myr_CRaft_Item", kinds: []int{restCharacter, restGroup}, maxParams: 4,
		params: craftParams, run: marketRun((*simulation).craftItem)}
}

func craftParams(args []argument) bool {
	return len(args) <= 4 && checkNumber(args, 0, false, true, true) && !optionalMissing(args, 1) &&
		checkNumber(args, 2, true, true, false) && checkNumber(args, 3, true, false, false)
}

// myr_CRaft_Item (morg_player_order_code:8620) and Craft_Item
// (msim_character_actions:1970). The wrapper charges today's request less
// the days left by Craft_Item, not the accumulated preparation time.
func (s *simulation) craftItem(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	item, err := s.orderItemID(ctx, optionalString(args, 2, ""))
	if err != nil {
		return r, err
	}
	if item == 0 || optionalMissing(args, 1) {
		return r, marketReject{"CRIT requires an amount and a known item.", "CRIT benötigt eine Menge und einen bekannten Gegenstand."}
	}
	wanted := optionalFloat(args, 1, 0)
	over, days, spent := preparationOver(&r, optionalFloat(args, 3, 1), 0)
	if !over {
		r.status = 4
		return r, s.reduceTime(ctx, people, spent-days, gobTimeLeft(people), r.status)
	}
	variation := optionalLong(args, 4, 0)
	if variation < math.MinInt16 || variation > math.MaxInt16 {
		s.record(ctx, true, "morg_player_order_code: myr_CRaft_Item", "Overflow")
		r.executed = false
		return r, nil
	}
	n, err := s.marketNames(ctx, r.actor, people)
	if err != nil {
		return r, err
	}
	ok, err := s.marketEnsure(ctx, o, &r, people, n, marketPlace{}, nil, [2]string{"<#1> was crafting an item", "<#1> einen Gegenstand anfertigen wollte"}, false, true)
	if err != nil || !ok {
		return r, err
	}
	if days <= 0 {
		return r, s.orderText(ctx, o, &r, s.forageSelectOf(1927, 1930, 1931), nil, nil)
	}
	if err := s.itemMaterial(ctx, r.actor); err != nil {
		return r, err
	}
	for _, p := range people {
		if p.kind == restSoldier {
			return r, marketReject{"CRIT cannot yet craft with soldier units.", "CRIT unterstützt noch keine Soldateneinheiten."}
		}
	}
	problem, err := s.itemRequirements(ctx, people, .05, 0)
	if err != nil {
		return r, err
	}
	if problem != 0 {
		return r, s.orderText(ctx, o, &r, problem, []any{n.en}, []any{n.de})
	}
	name, german, err := s.marketItemName(ctx, item, wanted != 1)
	if err != nil {
		return r, err
	}
	start := *s
	start.date -= int(math.Ceil(days))
	date, datum, err := start.restDate(ctx)
	if err != nil {
		return r, err
	}
	text := func(id int, en, de []any) error { return s.orderText(ctx, o, &r, id, en, de) }
	if err := text(1316, []any{date, n.theEn, wanted, name}, []any{datum, n.theDe, wanted, german}); err != nil {
		return r, err
	}
	recipes, err := s.craftRecipes(ctx, r.actor, item, variation)
	if err != nil {
		return r, err
	}
	if len(recipes) == 0 {
		return r, text(1317, nil, nil)
	}
	var chosen *craftRecipe
	for i := range recipes {
		v := &recipes[i]
		if v.advancement > 0 {
			has, err := s.craftAdvancement(ctx, people, v.advancement)
			if err != nil {
				return r, err
			}
			if !has {
				v.failure = 1318
				continue
			}
		}
		if days < v.minimum {
			v.failure = 1319
			continue
		}
		v.successes = 1
		if v.skill > 0 && v.level > 0 {
			level, err := s.marketGroupSkill(ctx, people, v.skill, true)
			if err != nil {
				return r, err
			}
			if level <= 0 {
				v.failure = 1321
				continue
			}
			v.successes = s.craftSuccesses(level, v.level)
			if v.successes < 1 {
				v.failure = 1320
				if chosen == nil {
					chosen = v
				}
				continue
			}
		}
		// #138: the first lookup uses i_variation_chosen (zero), not
		// id_variation. No legal material row matches; -1 fails > 0.
		if chosen == nil {
			v.failure = 1322
			continue
		}
		if v.limit == -1 || v.limit > 0 && v.limit > chosen.limit*float64(v.successes) {
			chosen = v
		} else if v.limit <= 0 {
			v.failure = 1322
		}
	}
	if chosen != nil {
		amount, left, err := s.craftProduce(ctx, r.actor, people, item, chosen, wanted, days)
		if err != nil {
			return r, err
		}
		r.status = 5
		if amount >= wanted {
			r.status = 7
			verb := 1
			if n.group {
				verb = 2
			}
			err = text(1324, []any{n.heEn, wanted, name, verb}, []any{n.heDe, wanted, german, verb})
		} else if amount > 0 {
			r.status = 6
			factor := 1
			if amount == chosen.limit {
				factor = 2
			}
			en, de, e := s.marketItemName(ctx, item, amount != 1)
			if e != nil {
				return r, e
			}
			err = text(1325, []any{n.theEn, amount, en, factor}, []any{n.theDe, amount, de, factor})
		}
		if err != nil {
			return r, err
		}
		if err := s.reduceTime(ctx, people, spent-left, gobTimeLeft(people), r.status); err != nil {
			return r, err
		}
		if r.status != 5 {
			return r, nil
		}
	}
	for _, v := range recipes {
		if v.failure == 0 {
			continue
		}
		var en, de any
		switch v.failure {
		case 1318:
			en, de = v.advEn, v.advDe
		case 1319:
			en, de = v.minimum, v.minimum
		case 1320, 1321:
			en, de = v.skillEn, v.skillDe
		case 1323:
			en, de = v.work, v.work
		}
		if err := text(v.failure, []any{en}, []any{de}); err != nil {
			return r, err
		}
		if v.failure == 1323 {
			continue
		}
		a, b := name, german
		if len(recipes) > 1 {
			a += fmt.Sprintf(" (variation #%d)", v.id)
			b += fmt.Sprintf(" (Variante Nr. %d)", v.id)
		}
		var inputs, material []string
		for _, m := range v.materials {
			inputs = append(inputs, formatNumber(m.amount, false)+" "+m.en)
			material = append(material, formatNumber(m.amount, true)+" "+m.de)
		}
		if err := text(1327, []any{a, v.advEn, v.skillEn, v.level, v.work, v.minimum, strings.Join(inputs, ", ")}, []any{b, v.advDe, v.skillDe, v.level, v.work, v.minimum, strings.Join(material, ", ")}); err != nil {
			return r, err
		}
	}
	if chosen != nil && chosen.successes <= -2 {
		return r, text(1328, nil, nil)
	}
	return r, text(1326, []any{n.theEn}, []any{n.theDe})
}
