// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"math"
)

func attributeEffect(value float64) float64 {
	return max(.0001, min(value/3, 10000))
}

// Character_Trait_Value looks at at most two rows. Numerology only
// affects luck if a trait is active (#34, #36).
func (s *simulation) traitValue(ctx context.Context, character, trait int) float64 {
	var value float64
	err := s.db.QueryRowContext(ctx, `SELECT 3+CASE WHEN db_extreme THEN dn_extreme_variation ELSE dn_basic_variation END
	 + CASE WHEN ?2=11 THEN CASE cf_numerological_number WHEN 17 THEN .5 WHEN 13 THEN -.5 ELSE 0 END ELSE 0 END
	 FROM (SELECT x.*,t.*,c.cf_numerological_number FROM trel_character_x_character_trait x
	 JOIN tfix_character_trait t ON id_character_trait=fi_character_trait JOIN tkey_character c ON id_character=fi_character
	 WHERE fi_character=?1 AND (id_character_trait=?2 OR fi_opposite_trait=?2)
	 ORDER BY (?2=11 AND id_character_trait=?2) DESC,id_character_trait LIMIT 2)
	 WHERE NOT db_momentarily_forgotten LIMIT 1`, character, trait).Scan(&value)
	if err == sql.ErrNoRows {
		return 3
	}
	if err != nil {
		s.record(ctx, true, "mstd_character: Character_Trait_Value", err.Error())
	}
	return value
}

// Self_Heal_Ailments (mstd_character:6674) rolls against a snapshot,
// even if a previous success already removed an included ailment.
func (s *simulation) selfHealAilments(ctx context.Context, character int, constitution float64) error {
	rows, err := s.db.QueryContext(ctx, `SELECT fi_ailment,dn_self_heal_probability FROM trel_character_x_ailment
	 JOIN tfix_ailment ON id_ailment=fi_ailment WHERE fi_character=? AND dn_self_heal_probability>0 ORDER BY fi_ailment`, character)
	if err != nil {
		return err
	}
	defer rows.Close()
	type candidate struct {
		id          int
		probability float64
	}
	var list []candidate
	for rows.Next() {
		var a candidate
		if err := rows.Scan(&a.id, &a.probability); err != nil {
			return err
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil || len(list) == 0 {
		return err
	}
	luck := s.traitValue(ctx, character, 11)
	for _, n := range []int{s.month, s.dayOfMonth} {
		switch n {
		case 17:
			luck += .5
		case 13:
			luck -= .5
		}
	}
	factor := 10000.
	if constitution > 0 {
		factor = attributeEffect(9 / constitution)
	}
	// Personal_Luck uses Random_Roll (mstd_math:751) with the initial
	// chaos level of zero. Day begin never changes it.
	exponent := math.Pow(1.5, luck-3)
	for _, a := range list {
		if math.Pow(s.random.Float64(), exponent) > a.probability*factor {
			continue
		}
		if a.id <= 0 {
			s.record(ctx, true, "mstd_character: Unapply_Ailment", "Invalid ailment")
			continue
		}
		removed, err := s.unapplyAilment(ctx, character, a.id)
		if err != nil {
			s.record(ctx, true, "mstd_character: Unapply_Ailment", err.Error())
		}
		if !removed {
			continue
		}
		// The delete trigger removes every subeffect of each matching spell (#36).
		if _, err := s.db.ExecContext(ctx, `DELETE FROM tdta_spell_in_effect WHERE fi_game_object=6 AND dl_game_object_id=?
		 AND id_spell_in_effect IN (SELECT fi_spell_in_effect FROM tdta_spell_in_effect_subeffect
		 WHERE fi_game_object_cross_table=3 AND dl_table_index1=?)`, character, a.id); err != nil {
			return err
		}
	}
	return nil
}

// Unapply_Ailment (mstd_character:6561), including descendants even
// when an intermediate ailment isn't held by this character.
func (s *simulation) unapplyAilment(ctx context.Context, character, ailment int) (bool, error) {
	rows, err := s.db.QueryContext(ctx, `WITH RECURSIVE included(id) AS (VALUES(?) UNION
	 SELECT id_ailment FROM tfix_ailment JOIN included ON fi_ailment_already_included_by=id ORDER BY 1)
	 SELECT id,db_momentarily_ineffective,db_allow_multiple_applications AND di_multiple_application<>1
	 FROM included JOIN trel_character_x_ailment ON fi_ailment=id JOIN tfix_ailment ON id_ailment=id WHERE fi_character=?`, ailment, character)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	type application struct {
		id                 int
		inactive, multiple bool
	}
	var held []application
	for rows.Next() {
		var a application
		if err := rows.Scan(&a.id, &a.inactive, &a.multiple); err != nil {
			return false, err
		}
		held = append(held, a)
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	removed := false
	for _, a := range held {
		if !a.inactive {
			_, err := s.db.ExecContext(ctx, `UPDATE tkey_character SET
			 dn_charisma=dn_charisma/dn_charisma_factor,dn_intelligence=dn_intelligence/dn_intelligence_factor,
			 dn_supernaturalism=dn_supernaturalism/dn_supernaturalism_factor,dn_morality=dn_morality/dn_morality_factor,
			 dn_agility=dn_agility/dn_agility_factor,dn_beauty=dn_beauty/dn_beauty_factor,
			 dn_constitution=dn_constitution/dn_constitution_factor,dn_strength=dn_strength/dn_strength_factor,
			 dn_perception=dn_perception/dn_perception_factor,dn_quickness=dn_quickness/dn_quickness_factor,
			 dn_weight=dn_weight/dn_weight_factor,dn_willpower=dn_willpower/dn_willpower_factor
			 FROM tfix_ailment WHERE id_ailment=? AND id_character=?`, a.id, character)
			if err != nil {
				return removed, err
			}
		}
		stmt := `DELETE FROM trel_character_x_ailment`
		if a.multiple {
			stmt = `UPDATE trel_character_x_ailment SET di_multiple_application=di_multiple_application-1`
		}
		if _, err := s.db.ExecContext(ctx, stmt+` WHERE fi_character=? AND fi_ailment=?`, character, a.id); err != nil {
			return removed, err
		}
		removed = true
	}
	return removed, nil
}
