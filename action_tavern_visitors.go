// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
)

// Check_For_Ableness (mstd_game_object_list) removes prisoners and
// hospitalized characters, but not exhausted people (zero is not < 0).
func (s *simulation) tavernAble(ctx context.Context, people []restMember) ([]restMember, error) {
	var able []restMember
	for _, p := range people {
		if p.hospital {
			continue
		}
		query := `SELECT db_imprisoned FROM tkey_character WHERE id_character=?`
		if p.kind == restSoldier {
			query = `SELECT db_prisoners FROM tkey_soldier_unit WHERE id_soldier_unit=?`
		}
		var prisoner bool
		if err := s.db.QueryRowContext(ctx, query, p.id).Scan(&prisoner); err != nil {
			return nil, err
		}
		if !prisoner {
			able = append(able, p)
		}
	}
	return able, nil
}

// Soldier_Unit_Ableness (mstd_soldier:378), including intelligence
// changes from the soldier type's mutation and active ailments.
func (s *simulation) tavernSoldier(ctx context.Context, world, id int) (ability, morality float64, amount int, err error) {
	var fresh, health, intelligence, mutation float64
	var physical bool
	err = s.db.QueryRowContext(ctx, `SELECT u.dn_freshness,u.dn_unwounded,coalesce(r.dn_morality,3),u.dl_amount,r.dn_intelligence,coalesce(x.dn_intelligence_factor,1),
 NOT (t.db_separated_soul AND NOT u.db_soul_materializing) AND EXISTS(SELECT 1 FROM tkey_map JOIN tkey_plane ON id_plane=fi_plane WHERE id_map=? AND db_material)
 FROM tkey_soldier_unit u JOIN tkey_soldier_type t ON id_soldier_type=u.fi_soldier_type JOIN tkey_race r ON id_race=t.fi_race
 LEFT JOIN tkey_mutation x ON x.id_mutation=t.fi_mutation AND x.id_mutation<>0 WHERE id_soldier_unit=?`, world, id).Scan(&fresh, &health, &morality, &amount, &intelligence, &mutation, &physical)
	if err != nil {
		return 0, 0, 0, err
	}
	ability = math.Sqrt(fresh) * health
	if physical {
		factors, err := s.tradeRows(ctx, func(rows *sql.Rows, f *float64) error { return rows.Scan(f) }, `SELECT dn_intelligence_factor FROM trel_soldier_unit_x_ailment JOIN tfix_ailment ON id_ailment=fi_ailment WHERE fi_soldier_unit=? AND NOT db_momentarily_ineffective`, id)
		if err != nil {
			return 0, 0, 0, err
		}
		for _, factor := range factors {
			mutation *= factor
		}
		ability *= mentalHandicap(float64(float32(intelligence*mutation)), intelligence)
	}
	return ability, morality, amount, nil
}

// Taverns_Create_Visitor_GOL (:1252). For generic taverns the town name
// is still empty when the description is constructed (#153).
func (s *simulation) tavernVisitors(ctx context.Context, report, world int, able []restMember, cost float64, urgent bool) ([]restMember, error) {
	var visitors []restMember
	for _, p := range able {
		text := 0
		en, de := []any{p.en, "the taverns of "}, []any{p.de, "die Tavernen von "}
		if p.kind == restSoldier {
			if p.missing || p.amount == 0 {
				continue
			}
			ability, morality, _, err := s.tavernSoldier(ctx, world, p.id)
			if err != nil {
				return nil, err
			}
			unit := supplyPerson{simulation: s}
			if unit.luck(ctx, true) < chatUnopposed(morality, 6) {
				text = 2617
			} else if ability < .4*randomVariation(.25, s.random.Float64()) {
				text = 2619
			}
		} else {
			ability, err := s.currentAbleness(ctx, p.id, false, false)
			if err != nil {
				return nil, err
			}
			var age, maturity, morality float64
			var class, sex int
			err = s.db.QueryRowContext(ctx, `SELECT coalesce(c.dd_age,0),coalesce(r.dn_maturity_age,0),coalesce(c.dn_morality,3),coalesce(c.fi_social_class,0),coalesce(c.fi_sex,0)
 FROM tkey_character c JOIN tkey_race r ON id_race=c.fi_race WHERE id_character=?`, p.id).Scan(&age, &maturity, &morality, &class, &sex)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			switch {
			case ability < .4*randomVariation(.25, s.random.Float64()):
				text = 2613
			case errors.Is(err, sql.ErrNoRows):
				continue
			case age < maturity*randomVariation(.05, s.random.Float64()):
				text = 2703
			default:
				actor := supplyPerson{simulation: s, id: p.id}
				check := loyaltyArgs{id: p.id, danger: 1, morality: -.2, wealth: cost, urgent: urgent, verbEn: "to enter the taverns of ", verbDe: "die Tavernen von  zu betreten"}
				if actor.luck(ctx, true) < chatUnopposed(morality, 6) {
					ok, _, _, err := s.loyaltyCheck(ctx, check)
					if err != nil {
						return nil, err
					}
					if !ok {
						text = 2615
						// The German template also receives the English possessive.
						pronoun := map[int]string{1: "her", 2: "his"}[sex]
						en, de = append(en, pronoun), append(de, pronoun)
					}
				}
				if text == 0 && class >= 5 && actor.luck(ctx, true) < chatUnopposed(s.traitValue(ctx, p.id, 16), 3) {
					ok, e, d, err := s.loyaltyCheck(ctx, check)
					if err != nil {
						return nil, err
					}
					if !ok {
						if err := s.chatAdd(ctx, report, e, d); err != nil {
							return nil, err
						}
						continue
					}
				}
			}
		}
		if text == 0 {
			visitors = append(visitors, p)
		} else if err := s.chatSay(ctx, report, text, 2, en, de); err != nil {
			return nil, err
		}
	}
	return visitors, nil
}

// Taverns_Apply_Hangover (:1703) rolls after the events, so re-read
// ableness and unit size. Even a failed Apply_Ailment gets reported.
func (s *simulation) tavernHangover(ctx context.Context, report, world int, visitors []restMember, spent float64) error {
	var en, de []string
	count := 0
	for _, p := range visitors {
		who := supplyPerson{simulation: s}
		if p.kind == restCharacter {
			who.id = p.id
			ability, err := s.currentAbleness(ctx, p.id, false, false)
			if err != nil {
				return err
			}
			chance := spent * .3 / max(ability, .01) * math.Pow(.5, s.traitValue(ctx, p.id, 15)-3)
			if who.luck(ctx, true) >= chance {
				continue
			}
			if err := s.applyTavernAilment(ctx, p.id, 51); err != nil {
				return err
			}
			count++
		} else {
			ability, _, amount, err := s.tavernSoldier(ctx, world, p.id)
			if err != nil {
				return err
			}
			if who.luck(ctx, false) >= spent*.3/max(ability, .01) || amount <= 0 {
				continue
			}
			if _, err := s.db.ExecContext(ctx, `INSERT INTO trel_soldier_unit_x_ailment(fi_soldier_unit,fi_ailment) VALUES(?,51)`, p.id); err != nil {
				s.record(ctx, true, "msim_character_actions_information: Taverns_Apply_Hangover", err.Error())
				return nil
			}
			count += amount
		}
		en, de = append(en, p.en), append(de, p.de)
	}
	if count == 0 {
		return nil
	}
	text := 2621
	if count > 1 {
		text = 2623
	}
	slices.Reverse(en)
	slices.Reverse(de)
	return s.chatSay(ctx, report, text, 2, []any{marketJoin(en, "and")}, []any{marketJoin(de, "und")})
}

// Apply_Ailment (mstd_character:6354) for non-stacking ailments 49 and 51
// with no containing or contained ailments. Immune_vs_Ailment
// checks for *any* race/mutation immunity, not the visitor's own (#154).
func (s *simulation) applyTavernAilment(ctx context.Context, id, ailment int) error {
	var immune, known bool
	err := s.db.QueryRowContext(ctx, `SELECT (fi_race>0 AND EXISTS(SELECT 1 FROM trel_race_immunity_vs_ailment WHERE fi_ailment=?1)) OR
 (EXISTS(SELECT 1 FROM trel_character_x_mutation WHERE fi_character=id_character AND fi_mutation>0 AND NOT db_momentarily_ineffective)
 AND EXISTS(SELECT 1 FROM trel_mutation_immunity_vs_ailment WHERE fi_ailment=?1)),EXISTS(SELECT 1 FROM tfix_ailment WHERE id_ailment=?1)
 FROM tkey_character WHERE id_character=?2`, ailment, id).Scan(&immune, &known)
	if err != nil || immune {
		return err
	}
	if !known {
		s.record(ctx, true, "mstd_character: Apply_Ailment", fmt.Sprintf("Unknown ailment #%d given", ailment))
		return nil
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO trel_character_x_ailment(fi_character,fi_ailment,di_multiple_application) VALUES(?,?,1)
 ON CONFLICT(fi_character,fi_ailment) DO UPDATE SET di_multiple_application=di_multiple_application+1
 WHERE NOT db_momentarily_ineffective AND di_multiple_application=0`, id, ailment)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_character SET
 dn_charisma=dn_charisma*dn_charisma_factor,dn_intelligence=dn_intelligence*dn_intelligence_factor,
 dn_supernaturalism=dn_supernaturalism*dn_supernaturalism_factor,dn_morality=dn_morality*dn_morality_factor,
 dn_agility=dn_agility*dn_agility_factor,dn_beauty=dn_beauty*dn_beauty_factor,
 dn_constitution=dn_constitution*dn_constitution_factor,dn_strength=dn_strength*dn_strength_factor,
 dn_perception=dn_perception*dn_perception_factor,dn_quickness=dn_quickness*dn_quickness_factor,
 dn_weight=dn_weight*dn_weight_factor,dn_willpower=dn_willpower*dn_willpower_factor
 FROM tfix_ailment WHERE id_ailment=? AND id_character=?`, ailment, id)
	return err
}
