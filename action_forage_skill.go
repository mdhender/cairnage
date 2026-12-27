// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Mental_Handicap_Factor.
func forageMental(intelligence, standard float64) float64 {
	if standard > 0 && intelligence < standard/3 {
		return math.Pow(3*intelligence/standard, 2)
	}
	return 1
}

// Current_Ableness (mstd_character). A nil spirit computes
// Inside_Spirit_Space; Forage passes False explicitly.
func (s *simulation) forageAbleness(ctx context.Context, id int, ignoreImmaturity, soulCenter bool, spirit ...bool) (float64, error) {
	var age, body, maturity, intelligence, standard, fresh, health, soul float64
	var separated, materializing, possessing bool
	err := s.db.QueryRowContext(ctx, `SELECT dd_age,dd_body_age,coalesce(r.dn_maturity_age,0),c.dn_intelligence,coalesce(r.dn_intelligence,3),dd_current_freshness,
 dd_current_health,dd_current_soul_health,db_separated_soul,db_soul_materializing,EXISTS(SELECT 1 FROM trel_character_x_mutation WHERE fi_possessing_character=c.id_character)
 FROM tkey_character c LEFT JOIN tkey_race r ON r.id_race=c.fi_race WHERE c.id_character=?`, id).
		Scan(&age, &body, &maturity, &intelligence, &standard, &fresh, &health, &soul, &separated, &materializing, &possessing)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, "mstd_character: Current_Ableness", fmt.Sprintf("Unknown character id# %d", id))
		return 1, nil
	}
	if err != nil {
		return 0, err
	}
	inside := false
	if len(spirit) > 0 {
		inside = spirit[0]
	} else {
		a := executor{kind: restCharacter, id: id}
		if _, err := s.restArea(ctx, &a); err != nil {
			return 0, err
		}
		if inside, err = s.restSpirit(ctx, a, 0); err != nil {
			return 0, err
		}
	}
	if possessing || !separated && health <= 0 || !soulCenter && separated && inside {
		return 0, nil
	}
	ability := 1.
	if age < maturity {
		ability *= age / maturity
	}
	ability *= forageMental(intelligence, standard)
	if !inside && !materializing {
		ability *= math.Sqrt(fresh) * max(health, 0)
		if !ignoreImmaturity && body < maturity {
			ability *= body / maturity
		}
	} else {
		ability *= math.Sqrt(fresh) * max(soul, 0)
	}
	return ability, nil
}

// Age_Of(..., True) normalizes the age to a maturity of fifteen.
func (s *simulation) forageAge(ctx context.Context, id int) (float64, error) {
	var age, maturity float64
	err := s.db.QueryRowContext(ctx, `SELECT dd_age,coalesce(r.dn_maturity_age,15) FROM tkey_character c LEFT JOIN tkey_race r ON r.id_race=c.fi_race WHERE c.id_character=?`, id).Scan(&age, &maturity)
	if err != nil || maturity <= 0 {
		return age, err
	}
	return age * 15 / maturity, nil
}

// Skill_Level with Amateur_Skill_Level, without the ableness factor.
func (s *simulation) forageSkillLevel(ctx context.Context, id, skill int) (float64, error) {
	const attributes = "charisma intelligence supernaturalism willpower morality consistency agility beauty constitution quickness strength perception size"
	var trained float64
	var amateur bool
	var values, exponents [13]float64
	dest := []any{&trained, &amateur}
	columns := ""
	for i, a := range strings.Fields(attributes) {
		columns += ",c.dn_" + a + ",s.dn_" + a + "_factor_exponent"
		dest = append(dest, &values[i], &exponents[i])
	}
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(dn_effective_skill_level,0),db_allow_amateur_level`+columns+`
 FROM tkey_character c JOIN tfix_skill s ON id_skill=?2 LEFT JOIN trel_character_x_skill ON fi_character=id_character AND fi_skill=id_skill AND NOT db_momentarily_forgotten
 WHERE id_character=?1 AND (fi_special_ability_needed=0 OR db_special_ability_only_for_spellcasting OR EXISTS(
 SELECT 1 FROM trel_character_x_special_ability WHERE fi_character=?1 AND fi_special_ability=fi_special_ability_needed AND NOT db_momentarily_ineffective))`, id, skill).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	factor := 1.
	for i, v := range values {
		factor *= math.Pow(attributeEffect(v), exponents[i])
	}
	factor = math.Sqrt(factor)
	if amateur {
		trained = max(trained, min(1, factor/2))
	}
	return trained * factor, nil
}

// Current_Encumbrance_Factor with Carry_Capacity_Left over all possessions
// (mstd_character:2340, 3187). Check_Mount_Suitable assumes a character on
// land outside water, flight and combat, which is where Forage runs.
func (s *simulation) forageEncumbrance(ctx context.Context, id, equipment int) (float64, error) {
	var strength, intelligence float64
	if err := s.db.QueryRowContext(ctx, `SELECT dn_strength,dn_intelligence FROM tkey_character WHERE id_character=?`, id).Scan(&strength, &intelligence); err != nil {
		return 0, err
	}
	capacity := 7 * strength // cn_CARRY_CAPACITY_PER_STRENGTH
	control := forageMental(intelligence, 3)
	weight := 0.
	// Jet orders by control/(weight+capacity); ties by item ID (#126).
	rows, err := s.db.QueryContext(ctx, `SELECT dl_amount+dn_fraction,i.fi_travel_mode,dn_weight,dn_control_needed,dn_carrying_capacity,db_divisible,db_aquatic
 FROM trel_character_x_item JOIN tkey_item i ON id_item=fi_item JOIN tfix_travel_mode ON id_travel_mode=i.fi_travel_mode
 WHERE fi_character=? AND fi_item>0 ORDER BY dn_control_needed/(dn_weight+dn_carrying_capacity),fi_item`, id)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var amount, w, need, carry float64
		var mode int
		var divisible, aquatic bool
		if err := rows.Scan(&amount, &mode, &w, &need, &carry, &divisible, &aquatic); err != nil {
			return 0, err
		}
		mount := func(n float64) {
			if aquatic {
				weight += n * w
				return
			}
			capacity += n * carry
			control -= n * need
		}
		switch {
		case mode == 0:
			weight += amount * w
			if need < 0 {
				control -= amount * need
			}
		case control >= amount*need:
			mount(amount)
		default:
			controlled := control / need
			if !divisible {
				controlled = math.Floor(controlled)
			}
			if carried := amount - controlled; carried > 0 {
				weight += carried * w
			}
			if controlled > 0 {
				mount(controlled)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var armor float64
	err = s.db.QueryRowContext(ctx, `SELECT total(dn_weight*min(c.dl_amount,w.dl_amount)) FROM tkey_item JOIN trel_equipment_x_item_worn w ON id_item=w.fi_item
 JOIN trel_character_x_item c ON c.fi_item=w.fi_item WHERE fi_armor_protection_type>0 AND fi_armor_hindrance_type>0 AND c.fi_character=? AND w.fi_equipment=?`, id, equipment).Scan(&armor)
	if err != nil {
		return 0, err
	}
	weight -= .5 * armor // gcn_WORN_ARMOR_WEIGHT_FACTOR
	// Current_Encumbrance_Factor_Calc (mstd_character:2382).
	left := capacity - weight
	switch {
	case left >= 0:
		return 1, nil
	case capacity == 0 || (-left+capacity)/capacity > 10:
		return 0, nil
	}
	return 1 / math.Pow(2, -left/capacity), nil
}

// Current_Hindrance_Factor (mstd_character:2425) outside spirit space.
// Equipment and body zones have no ORDER BY; we use item and zone IDs (#126).
func (s *simulation) forageHindrance(ctx context.Context, id, equipment int) (float64, error) {
	held := map[int]float64{}
	rows, err := s.db.QueryContext(ctx, `SELECT fi_item,dl_amount+dn_fraction FROM trel_character_x_item WHERE fi_character=?`, id)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var item int
		var amount float64
		if err := rows.Scan(&item, &amount); err != nil {
			rows.Close()
			return 0, err
		}
		held[item] = amount
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(held) == 0 {
		return 1, err
	}
	var zones [20]float64 // ci_MAX_BODY_ZONES
	for i := range zones {
		zones[i] = 1
	}
	rows, err = s.db.QueryContext(ctx, `SELECT w.fi_item,w.fi_body_zone,w.dl_amount,a.dn_hindrance_factor FROM tfix_armor_type a JOIN tkey_item i ON a.id_armor_type=i.fi_armor_hindrance_type
 JOIN trel_equipment_x_item_worn w ON i.id_item=w.fi_item WHERE i.fi_armor_hindrance_type>0 AND w.fi_equipment=? ORDER BY w.fi_item`, equipment)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var item, zone int
		var worn, factor float64
		if err := rows.Scan(&item, &zone, &worn, &factor); err != nil {
			rows.Close()
			return 0, err
		}
		have, ok := held[item]
		if !ok {
			continue
		}
		amount := math.Min(worn, math.Floor(have))
		held[item] = max(0, have-amount)
		if amount <= 0 {
			continue
		}
		for i := range zones {
			if zone&(1<<i) != 0 {
				zones[i] *= math.Pow(factor, amount)
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	rows, err = s.db.QueryContext(ctx, `SELECT dn_hindrance_weighting FROM tfix_body_zone WHERE NOT db_combined AND id_body_zone>0 ORDER BY id_body_zone LIMIT 20`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	total := 0.
	for i := 0; rows.Next(); i++ {
		var weighting float64
		if err := rows.Scan(&weighting); err != nil {
			return 0, err
		}
		total += zones[i] * weighting
	}
	if total == 0 {
		total = 1
	}
	return total, rows.Err()
}

// Skill_Utensil_Factor (mstd_character:2180) with Break_Test
// (mstd_item_and_possession_list:519). Utensils have no ORDER BY; we use
// item IDs (#126). Magic utensils need Location_has_Magic and are rejected.
func (s *simulation) forageUtensils(ctx context.Context, p *supplyPerson, skill, group int) (float64, bool, error) {
	type utensil struct {
		item, location         int
		used, unused, breakage float64
		lend, ignoreGroups     bool
		magic, destructible    bool
		chance                 float64
		broken, text           int
	}
	rows, err := s.db.QueryContext(ctx, `SELECT u.fi_item,u.fi_location_restriction,u.dn_skill_factor_when_used,u.dn_skill_factor_when_not_used,u.dn_breakage_test_prob,
 u.db_lend_use,u.db_ignore_groups_as_location,coalesce(i.db_magical,0),coalesce(i.db_destructible,0),coalesce(i.dn_break_chance,0),coalesce(i.fi_broken_item,0),coalesce(i.fi_break_text,0)
 FROM trel_skill_utensil u LEFT JOIN tkey_item i ON i.id_item=u.fi_item WHERE u.fi_skill=? ORDER BY u.fi_item`, skill)
	if err != nil {
		return 0, false, err
	}
	var list []utensil
	for rows.Next() {
		var u utensil
		if err := rows.Scan(&u.item, &u.location, &u.used, &u.unused, &u.breakage, &u.lend, &u.ignoreGroups, &u.magic, &u.destructible, &u.chance, &u.broken, &u.text); err != nil {
			rows.Close()
			return 0, false, err
		}
		list = append(list, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, false, err
	}
	factor := 1.
	for _, u := range list {
		where := 4 // Forage requires an area as the physical location.
		if group > 0 && !u.ignoreGroups {
			where = restGroup
		}
		if u.location != 0 && u.location != where {
			continue
		}
		owner, ownerKind := p.id, restCharacter
		var condition float64
		err := s.db.QueryRowContext(ctx, `SELECT dn_item_condition FROM trel_character_x_item WHERE fi_character=? AND fi_item=?`, p.id, u.item).Scan(&condition)
		found := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, false, err
		}
		if !found && u.lend && group > 0 {
			err := s.db.QueryRowContext(ctx, `SELECT dn_item_condition FROM trel_group_x_item WHERE dl_amount>0 AND fi_group=? AND fi_item=? ORDER BY dn_item_condition DESC`, group, u.item).Scan(&condition)
			if err == nil {
				found, owner, ownerKind = true, group, restGroup
			} else if !errors.Is(err, sql.ErrNoRows) {
				return 0, false, err
			} else {
				order := ""
				if s.random.Float64() < .5 {
					order = " DESC"
				}
				type lender struct {
					id        int
					condition float64
				}
				var lenders []lender
				rows, err := s.db.QueryContext(ctx, `SELECT x.fi_character,x.dn_item_condition FROM tkey_character c JOIN trel_character_x_item x ON c.id_character=x.fi_character
 WHERE x.dl_amount>0 AND c.fi_soul_in_group=? AND x.fi_item=? ORDER BY x.dn_item_condition DESC,x.fi_character`+order, group, u.item)
				if err != nil {
					return 0, false, err
				}
				for rows.Next() {
					var l lender
					if err := rows.Scan(&l.id, &l.condition); err != nil {
						rows.Close()
						return 0, false, err
					}
					lenders = append(lenders, l)
				}
				rows.Close()
				if len(lenders) > 0 {
					l := lenders[int(s.random.Float64()*float64(len(lenders)))] // Random_Recordmove
					found, owner, condition = true, l.id, l.condition
				}
			}
		}
		if !found {
			factor *= u.unused
			continue
		}
		factor *= math.Pow(u.used, condition)
		if p.luck(ctx, false) <= u.breakage {
			continue
		}
		roll := p.luck(ctx, false)
		if !u.destructible || u.chance <= 0 {
			continue
		}
		if u.magic {
			return 0, true, nil
		}
		if 1-roll <= condition*u.chance {
			continue
		}
		if u.text > 0 {
			s.forageText(ctx, u.text, nil, nil)
		}
		table := "character"
		if ownerKind == restGroup {
			table = "group"
		}
		var whole int
		var fraction float64
		err = s.db.QueryRowContext(ctx, `SELECT dl_amount,dn_fraction FROM trel_`+table+`_x_item WHERE fi_`+table+`=? AND fi_item=?`, owner, u.item).Scan(&whole, &fraction)
		if err != nil {
			return 0, false, err
		}
		if float64(whole)+fraction < 1 {
			continue
		}
		whole, fraction = transferChange(whole, fraction, -1)
		if whole <= 0 && fraction <= 0 {
			_, err = s.db.ExecContext(ctx, `DELETE FROM trel_`+table+`_x_item WHERE fi_`+table+`=? AND fi_item=?`, owner, u.item)
		} else {
			_, err = s.db.ExecContext(ctx, `UPDATE trel_`+table+`_x_item SET dl_amount=?,dn_fraction=? WHERE fi_`+table+`=? AND fi_item=?`, whole, fraction, owner, u.item)
		}
		if err != nil {
			return 0, false, err
		}
		if u.broken > 0 {
			_, err := s.db.ExecContext(ctx, `INSERT INTO trel_`+table+`_x_item(fi_`+table+`,fi_item,dl_amount,dn_fraction,dn_item_condition) VALUES(?1,?2,1,0,1)
 ON CONFLICT DO UPDATE SET dl_amount=dl_amount+1`, owner, u.broken)
			if err != nil {
				return 0, false, err
			}
		}
	}
	return factor, false, nil
}

// Skill_Learning_Curve.
func forageCurve(experience float64) float64 {
	if experience < 100 {
		return 0
	}
	return math.Sqrt(experience / 100)
}

// Get_Skill_Experience_by_Doing (mstd_character:4089) without
// spellcasting, opposition, dungeon or combat. The karmic additions for
// covert, trading, administrative and scholarly skills do not apply to
// foraging (ranger category).
func (s *simulation) forageExperience(ctx context.Context, id, skill int, test, factor float64) error {
	const proc = "mstd_character: Get_Skill_Experience_by_Doing"
	if factor <= 0 {
		return nil
	}
	if test <= 0 {
		s.record(ctx, true, proc, fmt.Sprintf("Invalid skill test skill level: %g given", test))
		return nil
	}
	var acquire, blocked, exists bool
	var difficulty, experience, effective, intelligence, intelExponent float64
	var class, category int
	err := s.db.QueryRowContext(ctx, `SELECT s.db_acquire_by_doing,coalesce(s.dn_difficulty,1),s.fi_skill_category,s.dn_intelligence_factor_exponent,
 s.fi_special_ability_needed>0 AND NOT s.db_special_ability_only_for_spellcasting AND NOT EXISTS(SELECT 1 FROM trel_character_x_special_ability
 WHERE fi_character=c.id_character AND fi_special_ability=s.fi_special_ability_needed AND NOT db_momentarily_ineffective),
 x.fi_skill IS NOT NULL,coalesce(x.dd_experience_points,0),coalesce(x.dn_effective_skill_level,0),coalesce(c.fi_character_class,0),c.dn_intelligence
 FROM tkey_character c JOIN tfix_skill s ON s.id_skill=?2 LEFT JOIN trel_character_x_skill x ON x.fi_character=c.id_character AND x.fi_skill=s.id_skill
 WHERE c.id_character=?1`, id, skill).Scan(&acquire, &difficulty, &category, &intelExponent, &blocked, &exists, &experience, &effective, &class, &intelligence)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, proc, fmt.Sprintf("Unknown character #%d given", id))
		return nil
	}
	if err != nil || blocked {
		return err
	}
	if category == 1 || category == 3 || skill == 32 || skill == 44 {
		return fmt.Errorf("experience karma for skill #%d is not ported", skill)
	}
	if !exists {
		if !acquire {
			return nil
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO trel_character_x_skill(fi_character,fi_skill) VALUES(?,?)`, id, skill); err != nil {
			return err
		}
	} else if !acquire && experience < 100 {
		return nil
	}
	const attributes = "charisma intelligence supernaturalism willpower morality consistency agility beauty constitution quickness strength perception size"
	var values, exponents [13]float64
	var dest []any
	columns := ""
	for i, a := range strings.Fields(attributes) {
		if columns != "" {
			columns += ","
		}
		columns += "c.dn_" + a + ",s.dn_" + a + "_factor_exponent"
		dest = append(dest, &values[i], &exponents[i])
	}
	if err := s.db.QueryRowContext(ctx, `SELECT `+columns+` FROM tkey_character c JOIN tfix_skill s ON s.id_skill=?2 WHERE c.id_character=?1`, id, skill).Scan(dest...); err != nil {
		return err
	}
	attribute := 1.
	for i, v := range values {
		if exponents[i] != 0 {
			attribute *= math.Pow(attributeEffect(v), exponents[i])
		}
	}
	curve := forageCurve(experience)
	gain := 2 * math.Sqrt(attribute) * (.8 + .4*s.randomRoll()) * forageMental(intelligence, 3) * factor * test / max(curve, 1) / difficulty
	if intelExponent != 0 {
		gain *= math.Pow(attributeEffect(s.traitValue(ctx, id, 5)), intelExponent*.5)
	}
	var relation int
	var relationFactor float64
	err = s.db.QueryRowContext(ctx, `SELECT x.fi_skill_class_relation,f.dn_difficulty_factor FROM trel_skill_x_character_class x
 JOIN tfix_skill_class_relation_factor f ON f.id_skill_class_relation=x.fi_skill_class_relation WHERE x.fi_character_class=? AND x.fi_skill=?`, class, skill).Scan(&relation, &relationFactor)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		gain /= 4 // cn_UNRELATED_SKILL_DIFFICULTY
	case err != nil:
		return err
	default:
		gain /= relationFactor
		if relation == 2 {
			gain *= 1 + s.forageKarma(ctx, id, 2)*(max(math.Sqrt(curve), 1)-1)
		}
	}
	if gain <= 0 {
		s.record(ctx, true, proc, fmt.Sprintf("Invalid experience point gain of %g calculated", gain))
		return nil
	}
	variation := 1.
	if curve > 0 {
		variation = effective / curve
	}
	_, err = s.db.ExecContext(ctx, `UPDATE trel_character_x_skill SET dd_experience_points=?,dn_effective_skill_level=? WHERE fi_character=? AND fi_skill=?`,
		experience+gain, float64(float32(variation*forageCurve(experience+gain))), id, skill)
	return err
}
