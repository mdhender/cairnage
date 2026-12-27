// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"math"
)

// Calc_Dislike (mstd_game_object:6241): logarithmic above three.
func transferCalcDislike(x float64) float64 {
	if math.Abs(x) <= 3 {
		return x
	}
	return forageSign(x) * (math.Log(math.Abs(x)-3+1)/math.Log(9) + 3)
}

// Calc_Dislike_Inverted (mstd_game_object:6251).
func transferInvertDislike(x float64) float64 {
	if math.Abs(x) <= 3 {
		return x
	}
	return forageSign(x) * (math.Pow(9, math.Abs(x)-3) + 3 - 1)
}

type transferPerson struct {
	sex, race, faith, people, class, father, mother, married, heir, familiar, controller int
	pretential, primary, secondary, habitation, region                                   int
	fanatic, bastard                                                                     bool
	loyalty, morality, charisma, beauty                                                  float64
}

func (s *simulation) transferPersonData(ctx context.Context, id int) (transferPerson, error) {
	var p transferPerson
	err := s.db.QueryRowContext(ctx, `SELECT fi_sex,fi_race,fi_faith,fi_people,fi_social_class,fi_father_of_character,fi_mother_of_character,fi_married_to,fi_heir,
 fi_familiar_to_character,fi_controlling_character,fi_pretential_political_affiliation,fi_primary_political_affiliation,fi_secondary_political_affiliation,
 fi_origin_habitation,fi_origin_region,db_fanatic,db_bastard,dn_loyalty,dn_morality,dn_charisma,dn_beauty FROM tkey_character WHERE id_character=?`, id).
		Scan(&p.sex, &p.race, &p.faith, &p.people, &p.class, &p.father, &p.mother, &p.married, &p.heir, &p.familiar, &p.controller,
			&p.pretential, &p.primary, &p.secondary, &p.habitation, &p.region, &p.fanatic, &p.bastard, &p.loyalty, &p.morality, &p.charisma, &p.beauty)
	return p, err
}

func (p transferPerson) alliance() int {
	switch {
	case p.pretential > 0:
		return p.pretential
	case p.primary > 0:
		return p.primary
	}
	return p.secondary
}

// Dislike_Level (mstd_game_object:3917) for one character towards another
// with its default first-impression-only setting (lines 3985–4258).
func (s *simulation) transferDislike(ctx context.Context, feeling, target int) (float64, error) {
	if feeling == target {
		return -6, nil // cn_DISLIKE_LEVEL_SELF
	}
	var stored float64
	err := s.db.QueryRowContext(ctx, `SELECT dn_amount_of_dislike FROM trel_character_dislike WHERE fi_disliking_character=? AND fi_disliked_character=?`, feeling, target).Scan(&stored)
	if err == nil {
		return stored, nil // a personal relation overrides all else
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	a, err := s.transferPersonData(ctx, feeling)
	if err != nil {
		return 0, err
	}
	b, err := s.transferPersonData(ctx, target)
	if err != nil {
		return 0, err
	}
	base := -forageAlignment(a.morality) * 1.5
	bastards := func(people int) bool {
		var ok bool
		_ = s.db.QueryRowContext(ctx, `SELECT coalesce(max(db_bastards_acceptable),0) FROM tkey_people WHERE id_people=?`, people).Scan(&ok)
		return ok
	}
	switch {
	case a.familiar == target:
		return transferCalcDislike(base + transferInvertDislike(-4)*attributeEffect(a.loyalty)*attributeEffect(b.charisma)), nil
	// The second test reads the feeling character's own mother (#125).
	case b.father == feeling || a.mother == feeling:
		switch {
		case a.heir == target:
			return transferCalcDislike(base + transferInvertDislike(-4)), nil
		case !b.bastard || bastards(b.people):
			return transferCalcDislike(base + transferInvertDislike(-3.5)), nil
		}
		return transferCalcDislike(base + transferInvertDislike(-3)), nil
	case a.married == target:
		return transferCalcDislike(base + transferInvertDislike(-4.5)*math.Sqrt(attributeEffect(a.loyalty))), nil
	case a.father == target || a.mother == target:
		level := -3.
		if b.heir == feeling {
			level = -3.5
		}
		return transferCalcDislike(base + transferInvertDislike(level)*math.Sqrt(attributeEffect(a.loyalty))), nil
	case a.father > 0 && a.father == b.father && a.mother > 0 && a.mother == b.mother:
		return transferCalcDislike(base + transferInvertDislike(-2.5)), nil
	case a.father > 0 && a.father == b.father || a.mother > 0 && a.mother == b.mother:
		return transferCalcDislike(base + transferInvertDislike(-2)), nil
	case a.controller == target:
		level := -2.5
		if b.heir == feeling {
			level = -3
		}
		return transferCalcDislike(base + transferInvertDislike(level)*attributeEffect(a.loyalty)*attributeEffect(b.charisma)), nil
	case b.heir == feeling:
		return transferCalcDislike(base + transferInvertDislike(-2)*math.Sqrt(attributeEffect(a.loyalty))*math.Sqrt(attributeEffect(b.charisma))), nil
	}
	d := base
	if ally := b.alliance(); ally > 0 && a.alliance() == ally {
		var tolerate bool
		var cooperation int
		err := s.db.QueryRowContext(ctx, `SELECT db_tolerate_minor_hostilities,db_economic_cooperation+db_military_cooperation+db_arcane_cooperation+db_information_cooperation+
 db_exclude_other_alliances+db_unanimous_votes+db_secretive FROM tkey_alliance WHERE id_alliance=?`, ally).Scan(&tolerate, &cooperation)
		if err != nil {
			return 0, err
		}
		if tolerate {
			d += -.7 * float64(cooperation)
		}
	}
	if a.habitation > 0 && a.habitation == b.habitation {
		d += -2
	} else if a.region > 0 && a.region == b.region {
		d += -1
	}
	if a.people > 0 && a.people == b.people {
		switch {
		case a.class == 5 && b.class == 5:
			d += -1
		case a.class == 5 && b.class == 1:
			d += 1.5
		case a.class != b.class:
			d += .75
		}
	} else {
		if a.class == 5 && b.class == 5 {
			d += -1
		} else if a.class == 5 && b.class == 1 {
			d += 1.5
		}
		if a.people > 0 && b.people > 0 {
			people, err := s.transferPeopleDislike(ctx, a.people, b.people)
			if err != nil {
				return 0, err
			}
			d += .5 * people
		}
	}
	if !a.bastard && b.bastard && !bastards(a.people) {
		d += .5
	}
	faith, err := s.transferFaithDislike(ctx, a.faith, b.faith)
	if err != nil {
		return 0, err
	}
	if a.fanatic {
		d += .9 * faith
	} else {
		d += .5 * faith
	}
	if a.race == b.race {
		var beauty float64
		if err := s.db.QueryRowContext(ctx, `SELECT dn_beauty FROM tkey_race WHERE id_race=?`, a.race).Scan(&beauty); err != nil {
			return 0, err
		}
		if a.sex == 1 && b.sex == 2 || a.sex == 2 && b.sex == 1 {
			d += -1 - min(b.beauty-beauty, 1.5)
		} else {
			d -= min(b.beauty-beauty, 1.5) * .333
		}
	} else {
		race, err := s.transferRaceDislike(ctx, a.race, b.race)
		if err != nil {
			return 0, err
		}
		d += .8 * race
	}
	d -= s.traitValue(ctx, feeling, 16) - 3
	return transferCalcDislike(d), nil
}

// Dislike_Level for two faiths (mstd_game_object:4260–4300).
func (s *simulation) transferFaithDislike(ctx context.Context, x, y int) (float64, error) {
	type faith struct {
		fanatic, hierarchic bool
		theology            int
		exponent            float64
	}
	load := func(id int) (faith, bool, error) {
		var f faith
		err := s.db.QueryRowContext(ctx, `SELECT f.db_fanatic,f.db_hierarchic_church,f.fi_theological_type,a.dn_exponent FROM tkey_faith f JOIN tfix_alignment a ON a.id_alignment=f.fi_alignment WHERE f.id_faith=?`, id).
			Scan(&f.fanatic, &f.hierarchic, &f.theology, &f.exponent)
		if errors.Is(err, sql.ErrNoRows) {
			return f, false, nil
		}
		return f, err == nil, err
	}
	a, ok, err := load(x)
	if err != nil || !ok {
		return 0, err
	}
	b, ok, err := load(y)
	if err != nil || !ok {
		return 0, err
	}
	factor := 1.
	if a.fanatic && b.fanatic {
		factor = 2
	} else if a.fanatic {
		factor = 1.5
	}
	d := math.Abs(a.exponent-b.exponent) * factor
	if a.hierarchic != b.hierarchic {
		d += .5
	}
	if a.theology != b.theology {
		d += 1
	}
	return transferCalcDislike(d), nil
}

// Dislike_Level for two peoples (mstd_game_object:4497–4540).
func (s *simulation) transferPeopleDislike(ctx context.Context, x, y int) (float64, error) {
	var stored float64
	err := s.db.QueryRowContext(ctx, `SELECT dn_amount_of_dislike FROM trel_people_dislike WHERE fi_disliking_people=? AND fi_disliked_people=?`, x, y).Scan(&stored)
	if err == nil {
		return stored, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if x == y {
		return 0, nil
	}
	var race, faith, civilization, language [2]int
	var nomadic [2]bool
	for i, id := range []int{x, y} {
		err := s.db.QueryRowContext(ctx, `SELECT fi_dominant_race,fi_dominant_faith,fi_civilization,db_nomadic,fi_language FROM tkey_people WHERE id_people=?`, id).
			Scan(&race[i], &faith[i], &civilization[i], &nomadic[i], &language[i])
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil // EOF, or the handled error from reading the missing row
		}
		if err != nil {
			return 0, err
		}
	}
	d := 0.
	if race[0] > 0 && race[1] > 0 && race[0] != race[1] {
		r, err := s.transferRaceDislike(ctx, race[0], race[1])
		if err != nil {
			return 0, err
		}
		d += .5 * r
	}
	if faith[0] > 0 && faith[1] > 0 && faith[0] != faith[1] {
		f, err := s.transferFaithDislike(ctx, faith[0], faith[1])
		if err != nil {
			return 0, err
		}
		d += .5 * f
	}
	if civilization[0] != civilization[1] {
		d += 1.5
	}
	if nomadic[0] != nomadic[1] {
		d += 1
	}
	if language[0] > 0 && language[0] == language[1] && d < 0 {
		d = max(d-1, 0)
	}
	return transferCalcDislike(d), nil
}

// Dislike_Level for two races (mstd_game_object:4561–4626).
func (s *simulation) transferRaceDislike(ctx context.Context, x, y int) (float64, error) {
	var stored float64
	err := s.db.QueryRowContext(ctx, `SELECT dn_amount_of_dislike FROM trel_racial_dislike WHERE fi_disliking_race=? AND fi_disliked_race=?`, x, y).Scan(&stored)
	if err == nil {
		return stored, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if x == y {
		return 0, nil
	}
	type race struct {
		morality, size                                                                     float64
		cha, intel, super, consistency, agility, beauty, constitution, quickness, strength float64
		nocturnal, monster                                                                 bool
	}
	var r [2]race
	for i, id := range []int{x, y} {
		err := s.db.QueryRowContext(ctx, `SELECT dn_morality,dn_size,dn_charisma,dn_intelligence,dn_supernaturalism,dn_consistency,dn_agility,dn_beauty,dn_constitution,
 dn_quickness,dn_strength,db_nocturnal,db_monster_type OR db_artificial FROM tkey_race WHERE id_race=?`, id).
			Scan(&r[i].morality, &r[i].size, &r[i].cha, &r[i].intel, &r[i].super, &r[i].consistency, &r[i].agility, &r[i].beauty, &r[i].constitution,
				&r[i].quickness, &r[i].strength, &r[i].nocturnal, &r[i].monster)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		if err != nil {
			return 0, err
		}
	}
	a, b := r[0], r[1]
	d := math.Abs(forageAlignment(a.morality) - forageAlignment(b.morality))
	if a.nocturnal != b.nocturnal {
		d += 1
	}
	switch {
	case !a.monster && b.monster && a.size <= b.size:
		d += 1.5
	case a.monster:
		d += 2
	default:
		d += min(1.5, (max(b.size-a.size, 0)+math.Abs(a.cha-b.cha)+math.Abs(a.intel-b.intel)+math.Abs(a.super-b.super)+
			math.Abs(a.consistency-b.consistency)+math.Abs(a.agility-b.agility)+math.Abs(a.beauty-b.beauty)+
			math.Abs(a.constitution-b.constitution)+math.Abs(a.quickness-b.quickness)+math.Abs(a.strength-b.strength))*.07)
	}
	return transferCalcDislike(d), nil
}
