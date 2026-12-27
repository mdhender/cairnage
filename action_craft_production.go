// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

type craftRecipe struct {
	id, advancement, skill, successes, failure int
	advEn, advDe, skillEn, skillDe             string
	minimum, work, level, limit                float64
	divisible                                  bool
	materials                                  []craftMaterial
}

type craftMaterial struct {
	id        int
	en, de    string
	divisible bool
	amount    float64
}

// Snapshot possessions before any utensil breakage. Amount_Produceable
// rounds only the first denominator, in material ID order (#143).
func (s *simulation) craftRecipes(ctx context.Context, a executor, item, variation int) ([]craftRecipe, error) {
	owner := moneyOwner(a.kind)
	rows, err := s.db.QueryContext(ctx, `SELECT v.id_variation,coalesce(v.fi_advancement_restriction,0),coalesce(v.fi_skill_restriction,0),
 coalesce(v.dn_skill_level_restriction,0),coalesce(v.dn_minimum_days,0),coalesce(v.dn_workdays,0),coalesce(i.db_divisible,0),
 coalesce(d.ds_advancement_name,'none'),coalesce(d.ds_advancement_name_german,d.ds_advancement_name,'keins'),
 coalesce(k.ds_skill_name,'none'),coalesce(k.ds_skill_name_german,k.ds_skill_name,'keins'),
 coalesce(m.fi_material,0),coalesce(m.dn_amount,0),coalesce(t.db_divisible,0),coalesce(t.ds_item_name,''),coalesce(t.ds_item_name_german,t.ds_item_name,''),
 coalesce(x.dl_amount,0)+coalesce(x.dn_fraction,0)
 FROM tkey_item_production v JOIN tkey_item i ON i.id_item=v.fi_item
 LEFT JOIN tfix_advancement d ON d.id_advancement=v.fi_advancement_restriction AND d.id_advancement>0
 LEFT JOIN tfix_skill k ON k.id_skill=v.fi_skill_restriction AND k.id_skill>0
 LEFT JOIN trel_material_to_make_item m ON m.fi_item=v.fi_item AND m.fi_variation=v.id_variation
 LEFT JOIN tkey_item t ON t.id_item=m.fi_material
 LEFT JOIN trel_`+owner+`_x_item x ON x.fi_item=m.fi_material AND x.fi_`+owner+`=?3
 WHERE v.fi_item=?1 AND (?2<=0 OR v.id_variation=?2) ORDER BY v.id_variation,m.fi_material`, item, variation, a.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var recipes []craftRecipe
	for rows.Next() {
		v := craftRecipe{limit: -1}
		var m craftMaterial
		var owned float64
		if err := rows.Scan(&v.id, &v.advancement, &v.skill, &v.level, &v.minimum, &v.work, &v.divisible, &v.advEn, &v.advDe, &v.skillEn, &v.skillDe, &m.id, &m.amount, &m.divisible, &m.en, &m.de, &owned); err != nil {
			return nil, err
		}
		if len(recipes) == 0 || recipes[len(recipes)-1].id != v.id {
			recipes = append(recipes, v)
		}
		if m.id == 0 {
			continue
		}
		r := &recipes[len(recipes)-1]
		r.materials = append(r.materials, m)
		if r.limit == -1 {
			r.limit = owned / s.reportRound(ctx, m.amount, 6)
		} else {
			r.limit = min(r.limit, owned/m.amount)
		}
	}
	return recipes, rows.Err()
}

// Has_Advancement (mstd_advancement:44,136). The civilization test
// deliberately compares the people ID, not fi_civilization (#144).
func (s *simulation) craftAdvancement(ctx context.Context, people []restMember, id int) (bool, error) {
	for _, p := range people {
		var known bool
		err := s.db.QueryRowContext(ctx, `WITH origin AS (
 SELECT coalesce(nullif(c.fi_origin_region,0),h.fi_region,0) region,c.fi_people people FROM tkey_character c
 LEFT JOIN tkey_habitation h ON h.id_habitation=c.fi_origin_habitation AND h.id_habitation>0 WHERE c.id_character=?1),
 source AS (SELECT region,coalesce(nullif(people,0),l.fi_dominant_people,0) pop FROM origin
 LEFT JOIN tkey_region r ON r.id_region=region AND region>0 LEFT JOIN tkey_realm l ON l.id_realm=r.fi_realm)
 SELECT EXISTS(SELECT 1 FROM trel_character_x_advancement WHERE fi_character=?1 AND fi_advancement=?2 AND NOT db_momentarily_forgotten)
 OR EXISTS(SELECT 1 FROM trel_region_x_advancement WHERE fi_region=region AND region>0 AND fi_advancement=?2)
 OR (pop>0 AND (EXISTS(SELECT 1 FROM trel_people_x_advancement WHERE fi_people=pop AND fi_advancement=?2)
 OR EXISTS(SELECT 1 FROM tkey_people JOIN trel_advancement_x_civilization x ON x.fi_civilization=id_people
 WHERE id_people=pop AND tkey_people.fi_civilization>0 AND x.fi_advancement=?2 AND x.db_necessary))) FROM source`, p.id, id).Scan(&known)
		if err != nil || known {
			return known, err
		}
	}
	return false, nil
}

// Multiple_Successes receives a Boolean converted to Double (#139).
// Personal_Luck's date adjustment leaves the zero endpoint unchanged.
func (s *simulation) craftSuccesses(level, test float64) int {
	if level < test-1 {
		return -1
	}
	prob := 0.
	if s.randomRoll() <= chatUnopposed(level, test) {
		prob = -1
	}
	n := 0
	for range 4 {
		if s.randomRoll() <= prob {
			if n < 0 {
				break
			}
			n++
		} else {
			if n > 0 {
				break
			}
			n--
		}
	}
	return n
}

// Personal_Productivity (msim_character_actions:2359), including the
// labor contributed by possessions of each member and the group itself.
func (s *simulation) craftProductivity(ctx context.Context, a executor, people []restMember) (float64, error) {
	total := 0.
	workers := func(owner string, id int) error {
		var labor float64
		err := s.db.QueryRowContext(ctx, `SELECT total(r.dn_manpower_factor*(x.dl_amount+x.dn_fraction)*x.dn_item_condition)
 FROM trel_`+owner+`_x_item x JOIN tkey_item i ON i.id_item=x.fi_item JOIN tkey_race r ON r.id_race=i.fi_enslaved_being_race
 WHERE x.fi_`+owner+`=? AND r.id_race>0 AND r.dn_intelligence>=2 AND r.dn_agility>=2`, id).Scan(&labor)
		total += labor
		return err
	}
	for _, p := range people {
		ability, err := s.currentAbleness(ctx, p.id, true, true)
		if err != nil {
			return 0, err
		}
		var factor float64
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(r.dn_manpower_factor,0)*coalesce(f.dn_productivity,1)*coalesce(x.dn_productivity_factor,1)
 FROM tkey_character c LEFT JOIN tkey_race r ON r.id_race=c.fi_race AND r.dn_intelligence>=2 AND r.dn_agility>=2
 LEFT JOIN tfix_character_class k ON k.id_character_class=c.fi_character_class AND k.fi_profession_category>0
 LEFT JOIN tfix_profession_category f ON f.id_profession_category=k.fi_profession_category
 LEFT JOIN trel_people_x_profession_category x ON x.fi_people=c.fi_people AND x.fi_profession_category=k.fi_profession_category WHERE c.id_character=?`, p.id).Scan(&factor)
		if err != nil {
			return 0, err
		}
		total += ability * factor
		if err := workers("character", p.id); err != nil {
			return 0, err
		}
	}
	if a.kind == restGroup {
		if err := workers("group", a.id); err != nil {
			return 0, err
		}
	}
	return total, nil
}

// Craft_Item and Remove_Materials (msim_character_actions:2144,2318).
func (s *simulation) craftProduce(ctx context.Context, a executor, people []restMember, item int, v *craftRecipe, wanted, days float64) (amount, left float64, err error) {
	if v.successes > 0 {
		prod, err := s.craftProductivity(ctx, a, people)
		if err != nil {
			return 0, 0, err
		}
		rate := v.limit
		if v.work != 0 {
			rate = prod * float64(v.successes) / v.work
		}
		capacity := days * rate
		amount = min(v.limit, capacity)
		if wanted > 0 {
			amount = min(amount, wanted)
		}
		if !v.divisible {
			if amount < .5 {
				amount, v.failure, v.successes = 0, 1323, -1
			} else {
				amount = float64(s.populationRound(amount))
				if amount == 0 {
					v.failure, v.successes = 1323, -2
				}
			}
		}
		if amount < capacity {
			left = amount / capacity // #139
		}
	}
	// Even a critical failure rolls for indivisible inputs, but the
	// amount passed to Remove_Materials is zero (#139).
	if amount >= wanted || amount > 0 || v.successes <= -2 {
		owner := moneyOwner(a.kind)
		for _, m := range v.materials {
			used := m.amount * amount
			if !m.divisible {
				used = float64(s.populationRound(used))
			}
			if used > 0 {
				if err := s.changeItemAmount(ctx, owner, a.id, m.id, -used, 1); err != nil {
					return 0, 0, err
				}
			}
		}
		if amount > 0 {
			err = s.changeItemAmount(ctx, owner, a.id, item, amount, 1)
		}
	}
	return amount, left, err
}
