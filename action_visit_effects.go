// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"math"
)

// Visit_Building, msim_character_actions_information:6818–6864. Admission
// and the conversion back to the order's remaining time belong to the caller.
func (s *simulation) visitEffects(ctx context.Context, o executionOrder, r *orderResult, visitors []restMember, buildingID int, days *float64, dislike float64) (int, error) {
	var kind, faith int
	var entertainment, hospital, knowledge, pray bool
	var condition, reputation float64
	err := s.db.QueryRowContext(ctx, `SELECT id_building_type,coalesce(fi_consecration,0),coalesce(dn_condition,0),coalesce(dn_reputation,3),
 db_entertainment AND NOT (db_serve_food OR db_lodging OR db_spell_effect_on_demand OR db_miracle_on_demand OR db_knowledge_gain
 OR db_serve_intoxicants OR db_religious_practice OR db_bank OR db_hospitalization),db_hospitalization,db_knowledge_gain,db_religious_practice
 FROM tkey_building JOIN tfix_building_type ON fi_building_type=id_building_type WHERE id_building=?`, buildingID).Scan(&kind, &faith, &condition, &reputation, &entertainment, &hospital, &knowledge, &pray)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, "msim_character_actions_information: Visit_Building", "Something strange is going on")
		return 5, nil
	}
	if err != nil {
		return 0, err
	}
	text := func(first int) error { return s.orderText(ctx, o, r, s.randomSelect(first, 2), nil, nil) }
	// Building_Apply_Moral_Bonus selects dd_morale but accesses dn_morale.
	// The local handler exits before any update or subgroup recursion (#156).
	morale := func() {
		if r.actor.kind == restGroup {
			s.record(ctx, true, "msim_character_actions_information: Building_Apply_Moral_Bonus", "Field dn_morale not found in recordset")
		}
	}
	persons := 0
	for _, p := range visitors {
		persons += p.amount
	}
	special := true
	switch kind {
	case 20:
		en, de, e := s.restDate(ctx)
		if e != nil {
			return 0, e
		}
		err = s.orderText(ctx, o, r, 2950, []any{en}, []any{de})
	case 59:
		err = s.orderText(ctx, o, r, 2951, nil, nil)
	case 18, 19:
		err = text(2954)
	case 30:
		if err = text(2952); err == nil {
			err = s.visitRest(ctx, visitors, *days*1.5, condition, reputation)
		}
	case 13:
		err = text(2956)
		morale()
	case 21:
		if hospital {
			var health float64
			for _, p := range visitors {
				h, e := s.visitHealth(ctx, p)
				if e != nil {
					return 0, e
				}
				health += h * float64(p.amount)
			}
			if persons == 0 {
				s.record(ctx, true, "msim_character_actions_information: Building_Handle_Special_Types", "Division by zero")
				return 7, nil
			}
			special = health/float64(persons) > .6*randomVariation(.25, s.random.Float64())
		}
		if special {
			morale()
			if err = s.visitRest(ctx, visitors, *days*.3, condition, reputation); err == nil {
				_, err = s.visitHeal(ctx, visitors, persons, r.actor.worldMap, *days*.25, reputation*condition)
			}
		}
	case 27:
		special, err = s.visitBestiary(ctx, o, r, visitors, buildingID)
		if !special {
			// Handled error precedes the special type's time reset.
			return 7, err
		}
	default:
		special = false
	}
	if special {
		*days = 0
		return 7, err
	}

	// Building_Check_For_Flags: a matching guild adds another knowledge
	// flag to the divisor, but the effect itself runs only once (#156).
	var guild bool
	for _, p := range visitors {
		if p.kind != restCharacter {
			continue
		}
		err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_building_type_as_guild JOIN tkey_character ON coalesce(tkey_character.fi_character_class,0)=trel_building_type_as_guild.fi_character_class WHERE fi_building_type=? AND id_character=?)`, kind, p.id).Scan(&guild)
		if err != nil {
			return 0, err
		}
		if guild {
			break
		}
	}
	flags := 0
	for _, used := range []bool{entertainment, hospital, knowledge, pray, guild} {
		if used {
			flags++
		}
	}
	if flags == 0 {
		return 7, text(2962)
	}
	successes, attempts := 0, 0
	count := func(ok bool) {
		attempts++
		if ok {
			successes++
		}
	}
	if entertainment {
		if err = text(2958); err != nil {
			return 0, err
		}
		morale()
		count(true)
	}
	if hospital {
		if err = text(2960); err != nil {
			return 0, err
		}
		// Both calls omit l_building: the time expression is coerced to a
		// Long building ID; 2 and .6 become the durations, not modifiers (#156).
		id := int(math.RoundToEven(*days / float64(flags)))
		condition, reputation = 1, 3
		if id > 0 {
			err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(dn_condition),0),coalesce(max(dn_reputation),3) FROM tkey_building WHERE id_building=?`, id).Scan(&condition, &reputation)
			if err != nil {
				return 0, err
			}
		}
		if err = s.visitRest(ctx, visitors, 2, condition, reputation); err != nil {
			return 0, err
		}
		wounded, e := s.visitHeal(ctx, visitors, persons, r.actor.worldMap, .6, reputation*condition)
		if e != nil {
			return 0, e
		}
		if wounded {
			count(true)
		}
	}
	if pray {
		for _, p := range visitors {
			// Pray (mstd_faith:63) returns an empty text and no individual
			// state change. Soldier origins really are three inner joins (#156).
			ok := faith == 0
			if !ok {
				q := `SELECT EXISTS(SELECT 1 FROM tkey_character WHERE id_character=? AND fi_faith=?)`
				if p.kind == restSoldier {
					q = `SELECT EXISTS(SELECT 1 FROM tkey_soldier_unit JOIN tkey_people ON fi_origin_people=id_people
 JOIN tkey_rural_pop_group rural ON rural.fi_estate=fi_origin_rural_pop_group JOIN tkey_urban_pop_group urban ON id_urban_pop_group=fi_origin_urban_pop_group
 WHERE id_soldier_unit=? AND CASE WHEN fi_origin_urban_pop_group>0 THEN urban.fi_faith WHEN fi_origin_rural_pop_group>0 THEN rural.fi_faith WHEN fi_origin_people>0 THEN fi_dominant_faith END=?)`
				}
				if err = s.db.QueryRowContext(ctx, q, p.id, faith).Scan(&ok); err != nil {
					return 0, err
				}
			}
			count(ok)
		}
	}
	if knowledge || guild {
		ok, e := s.visitKnowledge(ctx, o, r, visitors, buildingID, dislike)
		if e != nil {
			return 0, e
		}
		count(ok)
	}
	*days = 0
	if successes*2 >= attempts {
		return 7, nil
	}
	if successes > 0 {
		return 6, nil
	}
	return 5, nil
}

func (s *simulation) visitHealth(ctx context.Context, p restMember) (float64, error) {
	q := `SELECT coalesce(dd_current_health,0) FROM tkey_character WHERE id_character=?`
	if p.kind == restSoldier {
		q = `SELECT coalesce(dn_unwounded,0) FROM tkey_soldier_unit WHERE id_soldier_unit=?`
	}
	var h float64
	err := s.db.QueryRowContext(ctx, q, p.id).Scan(&h)
	return h, err
}

func (s *simulation) visitRest(ctx context.Context, visitors []restMember, days, condition, reputation float64) error {
	// Building_Apply_Some_Rest applies condition twice (#156).
	seconds := days * attributeEffect(reputation) * condition * 86400 * condition
	for _, p := range visitors {
		if p.missing {
			s.record(ctx, true, "msim_character_actions_information: Building_Apply_Some_Rest", "No data for soldier unit")
			continue
		}
		fresh := min(1, 1-math.Pow(math.Pow(.001, 1./86400), seconds*attributeEffect(p.constitution))*(1-p.fresh))
		q := `UPDATE tkey_character SET dd_current_freshness=? WHERE id_character=?`
		if p.kind == restSoldier {
			q = `UPDATE tkey_soldier_unit SET dn_freshness=? WHERE id_soldier_unit=?`
		}
		if _, err := s.db.ExecContext(ctx, q, fresh, p.id); err != nil {
			return err
		}
	}
	return nil
}

// Building_Apply_Healing only reports success for wounded soldiers (#156).
func (s *simulation) visitHeal(ctx context.Context, visitors []restMember, persons, world int, days, skill float64) (bool, error) {
	wounded := false
	for _, p := range visitors {
		if p.missing {
			continue
		}
		h, err := s.visitHealth(ctx, p)
		if err != nil {
			return false, err
		}
		if p.kind == restSoldier {
			if h > 0 {
				wounded = wounded || h < 1
				_, err = s.db.ExecContext(ctx, `UPDATE tkey_soldier_unit SET dn_unwounded=? WHERE id_soldier_unit=?`, min(1, h+days*.05*math.Pow(1.5, p.constitution-3)), p.id)
			}
		} else {
			if _, err = s.db.ExecContext(ctx, `UPDATE tkey_character SET db_hospitalized=1 WHERE id_character=?`, p.id); err != nil {
				return false, err
			}
			err = s.visitFirstAid(ctx, p.id, world, h, skill*.5, days/float64(persons)*86400)
			if err == nil && !p.hospital {
				_, err = s.db.ExecContext(ctx, `UPDATE tkey_character SET db_hospitalized=0 WHERE id_character=?`, p.id)
			}
		}
		if err != nil {
			return false, err
		}
	}
	return wounded, nil
}

// First_Aid_Kernel (mstd_character:7066), for a living, hospitalized
// visitor without ongoing wounds, self-treatment or healer experience.
func (s *simulation) visitFirstAid(ctx context.Context, id, world int, h, skill, seconds float64) error {
	if h >= 1 || h <= 0 || seconds <= 0 {
		return nil
	}
	spirit, err := s.restSpirit(ctx, executor{kind: restCharacter, id: id, worldMap: world}, 0)
	if err != nil || spirit {
		return err
	}
	if skill < 1 {
		s.getText(ctx, 9218) // description is discarded, Get_Text still counts
		return nil
	}
	var known bool
	if err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_character JOIN tkey_race ON fi_race=id_race WHERE id_character=?)`, id).Scan(&known); err != nil {
		return err
	}
	if !known {
		s.record(ctx, true, "mstd_character: First_Aid_Kernel", "Unknown wounded character")
		return nil
	}
	patient := supplyPerson{simulation: s, id: id}
	needed := 600 * max(.1, math.Sqrt(1-h)) * randomVariation(.2, patient.luck(ctx, false)) / skill
	if patient.luck(ctx, false) > seconds/needed {
		return nil
	}
	chance := chatUnopposed(skill, 1+3*(1-h))
	// Multiple_Successes counts the initial run, positive or negative.
	attempt := func() int {
		n := 0
		for range 4 {
			if patient.luck(ctx, false) <= chance {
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
	n := max(attempt(), attempt())
	switch {
	case n > 0:
		h = min(1, h+.05*float64(n)*randomVariation(.5, patient.luck(ctx, true)))
	case n == -4:
		h -= .5 * (1 - h) * randomVariation(.5, patient.luck(ctx, false))
	default:
		return nil
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_character SET dd_current_health=? WHERE id_character=?`, h, id)
	return err
}
