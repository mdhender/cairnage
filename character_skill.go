// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Mental_Handicap_Factor (mstd_character:2551).
func mentalHandicap(intelligence, standard float64) float64 {
	if intelligence < standard/3 { // cn_MIN_NONHANDICAP_INTELLIGENCE_PORTION
		return math.Pow(3*intelligence/standard, 2)
	}
	return 1
}

// Current_Ableness (mstd_character:1412). Without spirit it computes
// Inside_Spirit_Space; callers that know it pass it.
func (s *simulation) currentAbleness(ctx context.Context, id int, ignoreImmaturity, soulCenter bool, spirit ...bool) (float64, error) {
	const proc = "mstd_character: Current_Ableness"
	if id <= 0 {
		s.record(ctx, true, proc, fmt.Sprintf("Invalid character #%d given", id))
		return 1, nil
	}
	var age, body, maturity, intelligence, standard, fresh, health, soul float64
	var separated, materializing, possessing bool
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(c.dd_age,0),coalesce(c.dd_body_age,0),coalesce(r.dn_maturity_age,0),coalesce(c.dn_intelligence,0),coalesce(r.dn_intelligence,0),
 coalesce(c.dd_current_freshness,0),coalesce(c.dd_current_health,0),coalesce(c.dd_current_soul_health,0),coalesce(c.db_separated_soul,0),coalesce(c.db_soul_materializing,0),
 EXISTS(SELECT 1 FROM trel_character_x_mutation WHERE fi_possessing_character=c.id_character)
 FROM tkey_character c LEFT JOIN tkey_race r ON r.id_race=c.fi_race WHERE c.id_character=?`, id).
		Scan(&age, &body, &maturity, &intelligence, &standard, &fresh, &health, &soul, &separated, &materializing, &possessing)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, proc, fmt.Sprintf(" Unknown character id# %d", id))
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
	ability *= mentalHandicap(intelligence, standard)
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

// Age_Of(character, True) (mstd_character:9084): the age relative to a
// maturity age of gcn_STANDARD_MATURITY_AGE (15). The source divides before
// Save_Division, so a maturity age of zero raises Division by zero and a
// missing one Invalid use of Null; the handler keeps the plain age.
func (s *simulation) standardAge(ctx context.Context, id int) (float64, error) {
	var age float64
	var maturity sql.NullFloat64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce((SELECT dd_age FROM tkey_character WHERE id_character=?1),0),
 (SELECT dn_maturity_age FROM tkey_race WHERE id_race=coalesce((SELECT fi_race FROM tkey_character WHERE id_character=?1),0))`, id).Scan(&age, &maturity)
	switch {
	case err != nil:
		return 0, err
	case !maturity.Valid:
		s.record(ctx, true, "mstd_character: Age_Of", "Invalid use of Null")
		return age, nil
	case maturity.Float64 == 0:
		s.record(ctx, true, "mstd_character: Age_Of", "Division by zero")
		return age, nil
	}
	return age * 15 / maturity.Float64, nil
}

const skillAttributes = "charisma intelligence supernaturalism willpower morality consistency agility beauty constitution quickness strength perception size"

// The attribute factor of Amateur_Skill_Level, Skill_Level and
// Get_Skill_Experience_by_Doing (mstd_character:1274, 1966, 4089). It also
// returns the intelligence and its exponent.
func (s *simulation) skillAttributeFactor(ctx context.Context, id, skill int) (factor, intelligence, intelligenceExponent float64, err error) {
	var values, exponents [13]float64
	dest := []any{}
	columns := []string{}
	for i, a := range strings.Fields(skillAttributes) {
		columns = append(columns, "coalesce(c.dn_"+a+",3)", "coalesce(s.dn_"+a+"_factor_exponent,0)")
		dest = append(dest, &values[i], &exponents[i])
	}
	err = s.db.QueryRowContext(ctx, `SELECT `+strings.Join(columns, ",")+` FROM tkey_character c JOIN tfix_skill s ON s.id_skill=? WHERE c.id_character=?`, skill, id).Scan(dest...)
	factor = 1
	for i, v := range values {
		if exponents[i] != 0 {
			factor *= math.Pow(attributeEffect(v), exponents[i])
		}
	}
	return factor, values[1], exponents[1], err
}

// Skill_Level (mstd_character:1966) with Amateur_Skill_Level (1274),
// without spellcasting. The result is a Single.
func (s *simulation) skillLevel(ctx context.Context, id, skill int) (float64, error) {
	var knownSkill, knownCharacter, amateur, hasRow, forgotten, special bool
	var trained float64
	err := s.db.QueryRowContext(ctx, `SELECT s.id_skill IS NOT NULL,c.id_character IS NOT NULL,coalesce(s.db_allow_amateur_level,0),x.fi_skill IS NOT NULL,
 coalesce(x.db_momentarily_forgotten,0),coalesce(x.dn_effective_skill_level,0),coalesce(s.fi_special_ability_needed>0 AND NOT s.db_special_ability_only_for_spellcasting
 AND NOT EXISTS(SELECT 1 FROM trel_character_x_special_ability WHERE fi_character=?1 AND fi_special_ability=s.fi_special_ability_needed AND NOT db_momentarily_ineffective),0)
 FROM (SELECT 1) LEFT JOIN tfix_skill s ON s.id_skill=?2 LEFT JOIN tkey_character c ON c.id_character=?1
 LEFT JOIN trel_character_x_skill x ON x.fi_character=?1 AND x.fi_skill=?2`, id, skill).
		Scan(&knownSkill, &knownCharacter, &amateur, &hasRow, &forgotten, &trained, &special)
	switch {
	case err != nil:
		return 0, err
	case !knownSkill:
		s.record(ctx, true, "mstd_character: Skill_Level", fmt.Sprintf("Unknown skill #%d given", skill))
		return 0, nil
	case (!hasRow || forgotten) && !amateur, special:
		return 0, nil
	case !knownCharacter:
		proc := "mstd_character: Skill_Level"
		if !hasRow || forgotten {
			proc = "mstd_character: Amateur_Skill_Level"
		}
		s.record(ctx, true, proc, fmt.Sprintf("Unknown character #%d given", id))
		return 0, nil
	}
	factor, _, _, err := s.skillAttributeFactor(ctx, id, skill)
	if err != nil {
		return 0, err
	}
	root := math.Sqrt(factor)
	level := 0.
	if amateur {
		level = min(root/2, 1) * root // cn_MAX_AMATEUR_LEVEL = 1
	}
	if hasRow && !forgotten {
		if trained >= 1 {
			level = trained * root
		} else {
			level = max(level, trained*root)
		}
	}
	return float64(float32(level)), nil
}

// Skill_Utensil_Factor (mstd_character:2180) with Break_Test
// (mstd_item_and_possession_list:519). Utensils have no ORDER BY; we use
// item IDs (#126). Breaking a magical utensil needs Location_has_Magic,
// which is not ported: a breakable magical utensil the character could use
// is rejected before anything changes.
func (s *simulation) skillUtensilFactor(ctx context.Context, id, skill int) (factor float64, rejected bool, err error) {
	type utensil struct {
		item, restriction  int
		used, unused, test float64
		lend, ignoreGroups bool
		magical            bool
		destructible       bool
		chance             float64
		broken, text       int
	}
	rows, err := s.db.QueryContext(ctx, `SELECT u.fi_item,coalesce(u.fi_location_restriction,0),u.dn_skill_factor_when_used,u.dn_skill_factor_when_not_used,u.dn_breakage_test_prob,
 u.db_lend_use,u.db_ignore_groups_as_location,coalesce(i.db_magical,0),coalesce(i.db_destructible,0),coalesce(i.dn_break_chance,0),coalesce(i.fi_broken_item,0),coalesce(i.fi_break_text,0)
 FROM trel_skill_utensil u LEFT JOIN tkey_item i ON i.id_item=u.fi_item WHERE u.fi_skill=? ORDER BY u.fi_item`, skill)
	if err != nil {
		return 0, false, err
	}
	var list []utensil
	for rows.Next() {
		var u utensil
		if err := rows.Scan(&u.item, &u.restriction, &u.used, &u.unused, &u.test, &u.lend, &u.ignoreGroups, &u.magical, &u.destructible, &u.chance, &u.broken, &u.text); err != nil {
			rows.Close()
			return 0, false, err
		}
		list = append(list, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(list) == 0 {
		return 1, false, err
	}
	with, err := s.locationOf(ctx, gameObject{kind: restCharacter, id: id})
	if err != nil {
		return 0, false, err
	}
	without := with
	if with.kind == restGroup {
		if without, err = s.locationOfUntilNot(ctx, with, restGroup); err != nil {
			return 0, false, err
		}
	}
	applies := func(u utensil) bool {
		where := with
		if u.ignoreGroups {
			where = without
		}
		return u.restriction == 0 || where.kind == u.restriction
	}
	for _, u := range list {
		if !applies(u) || !u.destructible || u.chance <= 0 || !u.magical {
			continue
		}
		group := 0
		if u.lend && with.kind == restGroup {
			group = with.id
		}
		var findable bool
		err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_character_x_item WHERE fi_character=?1 AND fi_item=?3)
 OR EXISTS(SELECT 1 FROM trel_group_x_item WHERE ?2>0 AND fi_group=?2 AND fi_item=?3 AND dl_amount>0)
 OR EXISTS(SELECT 1 FROM tkey_character c JOIN trel_character_x_item x ON x.fi_character=c.id_character WHERE ?2>0 AND c.fi_soul_in_group=?2 AND x.fi_item=?3 AND x.dl_amount>0)`,
			id, group, u.item).Scan(&findable)
		if err != nil || findable {
			return 0, findable, err
		}
	}
	luck := supplyPerson{simulation: s, id: id}
	factor = 1
	for _, u := range list {
		if !applies(u) {
			continue
		}
		owner, ownerID, condition := "character", id, 0.
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(dn_item_condition,1) FROM trel_character_x_item WHERE fi_character=? AND fi_item=?`, id, u.item).Scan(&condition)
		found := err == nil
		if errors.Is(err, sql.ErrNoRows) && u.lend && with.kind == restGroup {
			err = s.db.QueryRowContext(ctx, `SELECT coalesce(dn_item_condition,1) FROM trel_group_x_item WHERE dl_amount>0 AND fi_group=? AND fi_item=? ORDER BY dn_item_condition DESC LIMIT 1`, with.id, u.item).Scan(&condition)
			owner, ownerID, found = "group", with.id, err == nil
			if errors.Is(err, sql.ErrNoRows) {
				order := ""
				if s.random.Float64() < .5 {
					order = " DESC"
				}
				type lender struct {
					id        int
					condition float64
				}
				lenders, qerr := s.tradeRows(ctx, func(rows *sql.Rows, l *lender) error { return rows.Scan(&l.id, &l.condition) },
					`SELECT x.fi_character,coalesce(x.dn_item_condition,1) FROM tkey_character c JOIN trel_character_x_item x ON x.fi_character=c.id_character
 WHERE x.dl_amount>0 AND c.fi_soul_in_group=? AND x.fi_item=? ORDER BY x.dn_item_condition DESC,x.fi_character`+order, with.id, u.item)
				if qerr != nil {
					return 0, false, qerr
				}
				if len(lenders) > 0 {
					// Random_Recordmove: a random record of the snapshot.
					l := lenders[min(len(lenders)-1, int(s.random.Float64()*float64(len(lenders))))]
					owner, ownerID, condition, found = "character", l.id, l.condition, true
				}
			}
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, false, err
		}
		if !found {
			factor *= u.unused
			continue
		}
		factor *= math.Pow(u.used, condition)
		if luck.luck(ctx, false) <= u.test {
			continue
		}
		// Break_Test receives a second Personal_Luck roll as its argument.
		roll := luck.luck(ctx, false)
		if !u.destructible || u.chance <= 0 || 1-roll <= condition*u.chance {
			continue
		}
		if u.text > 0 {
			s.getText(ctx, u.text) // added to a report text nobody reads
		}
		var have float64
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(dl_amount,0)+coalesce(dn_fraction,0) FROM trel_`+owner+`_x_item WHERE fi_`+owner+`=? AND fi_item=?`, ownerID, u.item).Scan(&have)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, false, err
		}
		if err := s.changeItemAmount(ctx, owner, ownerID, u.item, -1, 1); err != nil {
			return 0, false, err
		}
		// Get_Item_From returns the amount taken.
		if min(1, have) >= 1 && u.broken > 0 {
			if err := s.changeItemAmount(ctx, owner, ownerID, u.broken, 1, 1); err != nil {
				return 0, false, err
			}
		}
	}
	return factor, false, nil
}

// Skill_Learning_Curve (mstd_character:552) without b_continuous_curve.
func skillLearningCurve(experience float64) float64 {
	if experience < 100 {
		return 0
	}
	return math.Sqrt(experience / 100)
}

// Get_Skill_Experience_by_Doing (mstd_character:4089) without
// spellcasting, opposition, dungeon or combat. The karmic signs of
// brilliance, salvation, infamy, wealth and domination apply. For the
// wisdom skills the source computes the sign into the domination
// variable and adds the missing wisdom argument, a type mismatch that the
// handler stops on; those skills are not ported.
func (s *simulation) skillExperienceByDoing(ctx context.Context, id, skill int, test, factor, days float64) error {
	const proc = "mstd_character: Get_Skill_Experience_by_Doing"
	switch {
	case factor <= 0:
		return nil
	case id <= 0:
		s.record(ctx, true, proc, fmt.Sprintf("Invalid character #%d given", id))
		return nil
	case skill <= 0:
		s.record(ctx, true, proc, fmt.Sprintf("Invalid skill #%d given", skill))
		return nil
	case test <= 0:
		s.record(ctx, true, proc, fmt.Sprintf("Invalid skill test skill level: %g given", test))
		return nil
	case days <= 0:
		s.record(ctx, true, proc, fmt.Sprintf("Invalid number of days: %g given", days))
		return nil
	}
	var acquire, blocked, exists bool
	var difficulty, experience, effective float64
	var class, category int
	err := s.db.QueryRowContext(ctx, `SELECT s.db_acquire_by_doing,coalesce(s.dn_difficulty,1),coalesce(s.fi_skill_category,0),
 s.fi_special_ability_needed>0 AND NOT s.db_special_ability_only_for_spellcasting AND NOT EXISTS(SELECT 1 FROM trel_character_x_special_ability
 WHERE fi_character=c.id_character AND fi_special_ability=s.fi_special_ability_needed AND NOT db_momentarily_ineffective),
 x.fi_skill IS NOT NULL,coalesce(x.dd_experience_points,0),coalesce(x.dn_effective_skill_level,0),coalesce(c.fi_character_class,0)
 FROM tkey_character c JOIN tfix_skill s ON s.id_skill=?2 LEFT JOIN trel_character_x_skill x ON x.fi_character=c.id_character AND x.fi_skill=s.id_skill
 WHERE c.id_character=?1`, id, skill).Scan(&acquire, &difficulty, &category, &blocked, &exists, &experience, &effective, &class)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, proc, fmt.Sprintf("Unknown character #%d given", id))
		return nil
	}
	if err != nil || blocked {
		return err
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
	attributes, intelligence, exponent, err := s.skillAttributeFactor(ctx, id, skill)
	if err != nil {
		return err
	}
	curve := skillLearningCurve(experience)
	gain := 2 * math.Sqrt(attributes) * randomVariation(.2, s.randomRoll()) * max(1, days) * mentalHandicap(intelligence, 3) * factor * test / max(curve, 1) / difficulty
	if exponent != 0 {
		gain *= math.Pow(attributeEffect(s.traitValue(ctx, id, 5)), exponent*.5) // gci_TRAIT_RATIONAL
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
		if skill == 6 || skill == 8 || skill == 36 { // astrology, clairvoyance, science and philosophy
			return fmt.Errorf("experience karma for skill #%d is not ported", skill)
		}
		karma := func(sign int) float64 {
			k, e := s.karmicIndicator(ctx, id, sign)
			err = cmp.Or(err, e)
			return k
		}
		if relation == 2 { // ci_BASIC_SKILL_CLASS_RELATION: brilliance
			gain *= 1 + karma(2)*(max(math.Sqrt(curve), 1)-1)
		}
		if skill == 15 || skill == 33 { // healing and medicine, praying: salvation
			gain += karma(5) * (1.8 - 1)
		}
		if category == 3 { // covert: infamy
			gain += karma(7) * (1.4 - 1)
		}
		if skill == 44 { // trading: wealth
			gain += karma(9) * (2 - 1)
		}
		if category == 1 || skill == 32 { // administrative, persuasion: domination
			gain += karma(1) * (1.6 - 1)
		}
		if err != nil {
			return err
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
		experience+gain, float64(float32(variation*skillLearningCurve(experience+gain))), id, skill)
	return err
}

// Current_Encumbrance_Factor_Calc (mstd_character:2382).
func currentEncumbranceFactorCalc(capacity, weight float64) float64 {
	left := capacity - weight
	switch {
	case left >= 0:
		return 1
	case capacity == 0 || (-left+capacity)/capacity > 10: // cd_ENCUMBRANCE_MAX_OVERLOAD; zero capacity raises Division by zero
		return 0
	}
	return 1 / math.Pow(2, -left/capacity) // cd_ENCUMBRANCE_BASE
}

// Current_Hindrance_Factor (mstd_character:2425) outside spirit space for
// the given equipment. The worn items of one item and the non-combined
// body zones have no ORDER BY; we use body zone IDs (#115, #126).
func (s *simulation) currentHindranceFactor(ctx context.Context, id, equipment int) (float64, error) {
	type slot struct {
		item   int
		amount float64
	}
	owned, err := s.tradeRows(ctx, func(rows *sql.Rows, v *slot) error { return rows.Scan(&v.item, &v.amount) },
		`SELECT fi_item,iif(dl_amount=0 AND dn_fraction<.1,dn_fraction,round(dl_amount+dn_fraction,6)) FROM trel_character_x_item WHERE fi_character=? ORDER BY fi_item`, id)
	if err != nil || len(owned) == 0 {
		return 1, err
	}
	type worn struct {
		item, zone, amount int
		factor             float64
	}
	items, err := s.tradeRows(ctx, func(rows *sql.Rows, v *worn) error { return rows.Scan(&v.item, &v.zone, &v.amount, &v.factor) },
		`SELECT w.fi_item,w.fi_body_zone,w.dl_amount,a.dn_hindrance_factor FROM trel_equipment_x_item_worn w
 JOIN tkey_item i ON id_item=w.fi_item JOIN tfix_armor_type a ON id_armor_type=i.fi_armor_hindrance_type
 WHERE w.fi_equipment=? AND i.fi_armor_hindrance_type>0 ORDER BY w.fi_item,w.fi_body_zone`, equipment)
	if err != nil {
		return 1, err
	}
	var zones [20]float64 // ci_MAX_BODY_ZONES
	for i := range zones {
		zones[i] = 1
	}
	for _, w := range items {
		for i := range owned {
			if owned[i].item != w.item {
				continue
			}
			n := min(w.amount, int(owned[i].amount))
			owned[i].amount = max(0, owned[i].amount-float64(n))
			for z := range zones {
				if n > 0 && w.zone&(1<<z) != 0 {
					zones[z] *= math.Pow(w.factor, float64(n))
				}
			}
			break
		}
	}
	return s.weightedHindrance(ctx, zones)
}

// Characters and soldier units use the same body-zone weights (#115).
func (s *simulation) weightedHindrance(ctx context.Context, zones [20]float64) (float64, error) {
	weights, err := s.tradeRows(ctx, func(rows *sql.Rows, v *float64) error { return rows.Scan(v) },
		`SELECT coalesce(dn_hindrance_weighting,0) FROM tfix_body_zone WHERE NOT db_combined AND id_body_zone>0 ORDER BY id_body_zone`)
	if err != nil {
		return 1, err
	}
	total := 0.
	for i, w := range weights {
		if i < len(zones) {
			total += zones[i] * w
		}
	}
	if total == 0 {
		total = 1
	}
	return roundEven(total, 6), nil // gci_SNG_EXACT
}

type skillUser struct {
	supplyPerson
	equipment int
	err       error
}

// Eff_Skill_Level uses physical encumbrance and worn armor only for
// skills that do not ignore physical handicaps. Never cache levels: each
// Skill_Utensil_Factor call may break a tool.
func (x *skillUser) effective(ctx context.Context, id int) float64 {
	if x.err != nil {
		return 0
	}
	var ignore bool
	err := x.db.QueryRowContext(ctx, `SELECT db_ignore_physical_handicap FROM tfix_skill WHERE id_skill=?`, id).Scan(&ignore)
	if errors.Is(err, sql.ErrNoRows) {
		return 0
	}
	if err != nil {
		x.err = err
		return 0
	}
	ability, err := x.currentAbleness(ctx, x.id, ignore, true)
	if err != nil {
		x.err = err
		return 0
	}
	if !ignore {
		enc, err := x.forageEncumbrance(ctx, x.id, x.equipment)
		if err != nil {
			x.err = err
			return 0
		}
		hindrance, err := x.currentHindranceFactor(ctx, x.id, x.equipment)
		if err != nil {
			x.err = err
			return 0
		}
		ability *= enc * hindrance
	}
	level, err := x.skillLevel(ctx, x.id, id)
	if err != nil {
		x.err = err
		return 0
	}
	factor, rejected, err := x.skillUtensilFactor(ctx, x.id, id)
	if err != nil {
		x.err = err
		return 0
	}
	if rejected {
		x.record(ctx, true, "mstd_character: Eff_Skill_Level", "Breakable magical tools are unsupported")
		return 0
	}
	return float64(float32(float64(float32(level*ability)) * factor))
}
