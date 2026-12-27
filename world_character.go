// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"unicode/utf8"
)

type worldCharacter struct {
	id, position             int
	separated                bool
	health, fresh, life      float64
	age, level, paid, wealth sql.NullFloat64
	name, german             sql.NullString
}

// msim_day_end:594. The update frequency is one, so every day qualifies.
func (s *simulation) worldCharacters(ctx context.Context, lo, hi int) error {
	people, err := s.tradeRows(ctx, func(r *sql.Rows, c *worldCharacter) error {
		return r.Scan(&c.id, &c.position, &c.separated, &c.health, &c.fresh, &c.life, &c.age, &c.level, &c.paid, &c.name, &c.german)
	}, `SELECT id_character,cf_ordering_game_position,db_separated_soul,coalesce(dd_current_health,0),coalesce(dd_current_freshness,1),
 dn_life_span,dd_age,dn_class_level,dn_payments_made,cf_name_presented,cf_name_presented_german
 FROM tkey_character JOIN tkey_race ON fi_race=id_race WHERE cf_ordering_game=? AND id_character BETWEEN ? AND ? ORDER BY id_character`, s.game, lo, hi)
	if err != nil {
		return err
	}
	if len(people) == 0 {
		s.record(ctx, true, "msim_day_begin: Do_Character_Checks", "No characters found to update this day.")
	}
	worker := recoveryWorker{simulation: s}
	for _, c := range people {
		loc := worker.location(ctx, recoveryMember{id: c.id, separated: c.separated})
		if c.health <= 0 {
			continue
		}
		// The ambition value is unused, but its lookup can issue a warning.
		s.traitValue(ctx, c.id, 13)
		if err := s.correctCharacter(ctx, &c); err != nil {
			s.record(ctx, true, "msim_day_end: Character_Checks_Corrective_And_Program_Error_Checks", err.Error())
		}
		if err := s.worldPassage(ctx, &c, loc); err != nil {
			s.record(ctx, true, "msim_day_end: Character_Checks_Passage_Of_Time", err.Error())
		}
		_, err := s.db.ExecContext(ctx, `INSERT INTO ttmp_character_day_end(id_character,dd_current_freshness,dd_current_health,dn_class_level,cf_name_presented,cf_name_presented_german,dd_age,dn_payments_made,cf_wealth)
 VALUES(?,?,?,?,?,?,?,?,?)`, c.id, c.fresh, c.health, c.level, c.name, c.german, c.age, c.paid, c.wealth)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *simulation) correctCharacter(ctx context.Context, c *worldCharacter) error {
	var peak, sum float64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(dd_experience_points),0),total(dd_experience_points) FROM trel_character_x_skill x
 JOIN trel_skill_x_character_class k USING(fi_skill) JOIN tkey_character c ON c.id_character=x.fi_character AND k.fi_character_class=coalesce(c.fi_character_class,0)
 WHERE x.fi_character=? AND k.fi_skill_class_relation=2`, c.id).Scan(&peak, &sum)
	if err != nil {
		return err
	}
	// Calc_Class_Level: the continuous learning curve is capped by the best basic skill.
	level := float64(float32(math.Sqrt(max(0, min(peak, sum/2)) / 100)))
	if c.level.Valid && math.Abs(c.level.Float64-level) >= .05 {
		c.level.Float64 = level
	}
	name, err := s.worldName(ctx, c.id, c.level.Float64)
	if err != nil {
		s.record(ctx, true, "mstd_character: Compute_Presentation_Name", err.Error())
	}
	// #73: comparisons to NULL aren't true, and the temporary record was
	// never seeded with the previous wealth, even if the owner was rich.
	if c.name.Valid && !strings.EqualFold(c.name.String, name[0]) || c.german.Valid && !strings.EqualFold(c.german.String, name[1]) {
		// DAO checks field width at assignment, before rs_tmp.Update. A
		// rejected name ends this correction, not the whole character range.
		if utf8.RuneCountInString(name[0]) > 100 {
			return errors.New("cf_name_presented exceeds 100 characters")
		}
		c.name = sql.NullString{String: name[0], Valid: true}
		if utf8.RuneCountInString(name[1]) > 100 {
			return errors.New("cf_name_presented_german exceeds 100 characters")
		}
		c.german = sql.NullString{String: name[1], Valid: true}
	}
	wealth, err := s.characterWealth(ctx, c.id)
	if err == nil && math.Abs(wealth) >= 1 {
		c.wealth = sql.NullFloat64{Float64: wealth, Valid: true}
	}
	return err
}

// Compute_Presentation_Name and Character_Class_Titulation (mstd_character).
func (s *simulation) worldName(ctx context.Context, id int, level float64) ([2]string, error) {
	var names, origin, title, description [2]string
	var first, last, appellation string
	var prefix, useTitle, titlePrefix, female, urban bool
	var class, chosen int
	var morality float64
	var of sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(iif(c.db_use_first_name,c.ds_first_name,''),''),coalesce(iif(c.db_use_family_name,c.ds_family_name,''),''),
 coalesce(iif(c.db_use_appellation_as_prefix OR c.db_use_appellation_in_name,c.ds_appellation,''),''),c.db_use_appellation_as_prefix,
 c.db_use_title,c.db_use_title_as_prefix,c.fi_sex=1,c.fi_origin_habitation>0,c.fi_character_class,c.fi_title_of_choice,c.dn_morality,
 coalesce(iif(c.db_use_title_as_prefix,coalesce(nullif(iif(c.fi_sex=1,t.ds_append_female,''),''),t.ds_append),
 coalesce(nullif(iif(c.fi_sex=1,t.ds_full_title_name_female,''),''),t.ds_full_title_name)),''),
 coalesce(h.ds_habitation_name,nullif(r.ds_region_name,''),r.ds_translated_name,''),
 coalesce(h.ds_habitation_name,nullif(r.ds_region_name,''),r.ds_translated_name_german,''),l.ds_of_word,
 coalesce(a.ds_race_name,''),coalesce(a.ds_race_name_german,'')
 FROM tkey_character c JOIN tkey_race a ON a.id_race=c.fi_race LEFT JOIN tkey_title t ON t.id_title=c.fi_title_of_choice AND t.id_title>0
 LEFT JOIN tkey_habitation h ON c.db_use_origin AND h.id_habitation=c.fi_origin_habitation AND h.id_habitation>0
 LEFT JOIN tkey_region r ON c.db_use_origin AND r.id_region=coalesce(h.fi_region,c.fi_origin_region) AND r.id_region>0
 LEFT JOIN tkey_realm w ON w.id_realm=r.fi_realm LEFT JOIN tkey_people p ON p.id_people=w.fi_dominant_people AND p.id_people>0
 LEFT JOIN tkey_language l ON l.id_language=p.fi_language AND l.id_language>0 WHERE id_character=?`, id).Scan(&first, &last, &appellation, &prefix, &useTitle, &titlePrefix, &female, &urban, &class, &chosen, &morality, &title[0], &origin[0], &origin[1], &of, &description[0], &description[1])
	if err != nil {
		return names, err
	}
	title[1] = title[0]
	if useTitle && chosen <= 0 && level >= 1 {
		rank := min(int(level), 4)
		field := "ds_titulation"
		if female {
			field = "ds_female_titulation"
		}
		var alternate bool
		switch {
		case class == 28 && rank == 1:
			alternate = urban
		case class == 31:
			if attributeEffect(morality) >= 1.5 {
				field = "ds_alternative_titulation"
			} else if attributeEffect(morality) <= 2.0/3 {
				field = "ds_alternative2_titulation"
			}
		case class == 21 && rank == 3:
			err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(iif(fi_skill=34,dn_effective_skill_level,NULL)),0)<coalesce(max(iif(fi_skill=69,dn_effective_skill_level,NULL)),0) FROM trel_character_x_skill WHERE fi_character=?`, id).Scan(&alternate)
		case class == 6 && rank == 4:
			err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_people JOIN tkey_character ON id_people=fi_people WHERE id_character=? AND fi_civilization IN (2,5))`, id).Scan(&alternate)
		}
		if err != nil {
			return names, err
		}
		if alternate {
			field = "ds_alternative_titulation"
			if female && class != 6 {
				field = "ds_alternative2_titulation"
			}
		}
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(`+field+`),''),coalesce(max(`+field+`_german),'') FROM trel_character_class_titulation WHERE fi_character_class=? AND fi_character_class_level=?`, class, rank).Scan(&title[0], &title[1])
		if err != nil {
			return names, err
		}
	}
	for i := range names {
		var parts []string
		if prefix {
			parts = append(parts, appellation)
		}
		if useTitle && titlePrefix {
			parts = append(parts, title[i])
		}
		parts = append(parts, first)
		if !prefix {
			parts = append(parts, appellation)
		}
		parts = append(parts, last)
		if place := origin[i]; place != "" {
			if of.Valid {
				word := of.String
				if strings.TrimSpace(word) == "" {
					word = [2]string{"of", "von"}[i]
				}
				if suffix, ok := strings.CutPrefix(word, "-"); ok {
					place += suffix
				} else {
					place = word + " " + place
				}
			}
			parts = append(parts, place)
		}
		if useTitle && !titlePrefix {
			parts = append(parts, title[i])
		}
		names[i] = strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
		if names[i] == "" {
			names[i] = description[i]
		}
	}
	return names, nil
}
