// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
)

const dislikeProc = "mstd_game_object: Dislike_Level"

// Calc_Dislike (mstd_game_object:6241): logarithmic beyond ±3.
func calcDislike(x float64) float64 {
	if math.Abs(x) <= 3 {
		return x
	}
	return math.Copysign(math.Log(math.Abs(x)-3+1)/math.Log(9)+3, x)
}

// Calc_Dislike_Inverted (mstd_game_object:6251).
func calcDislikeInverted(x float64) float64 {
	if math.Abs(x) <= 3 {
		return x
	}
	return math.Copysign(math.Pow(9, math.Abs(x)-3)+3-1, x)
}

type dislikePerson struct {
	sex, race, faith, people, class, father, mother, married, heir, familiar, controller int
	primary, secondary, pretential, home, region                                         int
	fanatic, bastard                                                                     bool
	loyalty, morality, charisma, beauty                                                  float64
}

func (s *simulation) dislikePerson(ctx context.Context, id int) (dislikePerson, bool) {
	var p dislikePerson
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_sex,0),coalesce(fi_race,0),coalesce(fi_faith,0),coalesce(fi_people,0),coalesce(fi_social_class,0),
 coalesce(fi_father_of_character,0),coalesce(fi_mother_of_character,0),coalesce(fi_married_to,0),coalesce(fi_heir,0),coalesce(fi_familiar_to_character,0),
 coalesce(fi_controlling_character,0),coalesce(fi_primary_political_affiliation,0),coalesce(fi_secondary_political_affiliation,0),
 coalesce(fi_pretential_political_affiliation,0),coalesce(fi_origin_habitation,0),coalesce(fi_origin_region,0),coalesce(db_fanatic,0),coalesce(db_bastard,0),
 coalesce(dn_loyalty,0),coalesce(dn_morality,0),coalesce(dn_charisma,0),coalesce(dn_beauty,0) FROM tkey_character WHERE id_character=?`, id).
		Scan(&p.sex, &p.race, &p.faith, &p.people, &p.class, &p.father, &p.mother, &p.married, &p.heir, &p.familiar, &p.controller,
			&p.primary, &p.secondary, &p.pretential, &p.home, &p.region, &p.fanatic, &p.bastard, &p.loyalty, &p.morality, &p.charisma, &p.beauty)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			s.record(ctx, true, dislikeProc, err.Error())
		}
		return p, false
	}
	return p, true
}

// alliance is the first of pretential, primary and secondary affiliation.
func (p dislikePerson) alliance() int {
	switch {
	case p.pretential > 0:
		return p.pretential
	case p.primary > 0:
		return p.primary
	case p.secondary > 0:
		return p.secondary
	}
	return 0
}

// bastardsAcceptable is QDLookup("db_bastards_acceptable", "tkey_people",
// ...). valid is false when the lookup returns Null for a missing people
// or value.
func (s *simulation) bastardsAcceptable(ctx context.Context, people int) (accepted, valid bool) {
	var ok sql.NullBool
	err := s.db.QueryRowContext(ctx, `SELECT db_bastards_acceptable FROM tkey_people WHERE id_people=?`, people).Scan(&ok)
	return ok.Bool, err == nil && ok.Valid
}

func (s *simulation) dislikeCharacter(ctx context.Context, feeling, target int) float64 {
	return s.characterDislikeLevel(ctx, feeling, target, true)
}

// Dislike_Level (mstd_game_object:3958). An error leaves the partial sum
// unscaled, as the error handler returns it.
func (s *simulation) characterDislikeLevel(ctx context.Context, feeling, target int, firstImpression bool) float64 {
	if feeling == target {
		s.record(ctx, true, "mstd_special_type: Dislike_Level", fmt.Sprintf("Feeling character and target character #%d are the same person", feeling))
		return -6 // cn_DISLIKE_LEVEL_SELF
	}
	var explicit float64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(dn_amount_of_dislike,0) FROM trel_character_dislike WHERE fi_disliking_character=? AND fi_disliked_character=?`, feeling, target).Scan(&explicit)
	if err == nil {
		return explicit
	}
	a, ok := s.dislikePerson(ctx, feeling)
	if !ok {
		s.record(ctx, true, "mstd_special_type: Dislike_Level", fmt.Sprintf("Unknown character #%d given for feeling dislike", feeling))
		return 0
	}
	b, ok := s.dislikePerson(ctx, target)
	if !ok {
		s.record(ctx, true, "mstd_special_type: Dislike_Level", fmt.Sprintf("Unknown character #%d given for target of dislike", target))
		return 0
	}
	base := -currentAlignment(a.morality) * 1.5
	loyalty, charisma := attributeEffect(a.loyalty), attributeEffect(b.charisma)
	switch {
	case a.familiar == target:
		return calcDislike(base + calcDislikeInverted(-4)*loyalty*charisma)
	// The mother test reads the feeling character's own field (#101, #125).
	case b.father == feeling || a.mother == feeling:
		switch {
		case a.heir == target:
			return calcDislike(base + calcDislikeInverted(-4))
		case !b.bastard:
			return calcDislike(base + calcDislikeInverted(-3.5))
		}
		// If treats a Null lookup as False (#101).
		if accepted, _ := s.bastardsAcceptable(ctx, b.people); accepted {
			return calcDislike(base + calcDislikeInverted(-3.5))
		}
		return calcDislike(base + calcDislikeInverted(-3))
	case a.married == target:
		return calcDislike(base + calcDislikeInverted(-4.5)*math.Sqrt(loyalty))
	case a.father == target || a.mother == target:
		if b.heir == feeling {
			return calcDislike(base + calcDislikeInverted(-3.5)*math.Sqrt(loyalty))
		}
		return calcDislike(base + calcDislikeInverted(-3)*math.Sqrt(loyalty))
	case a.father > 0 && a.father == b.father && a.mother > 0 && a.mother == b.mother:
		return calcDislike(base + calcDislikeInverted(-2.5))
	case a.father > 0 && a.father == b.father || a.mother > 0 && a.mother == b.mother:
		return calcDislike(base + calcDislikeInverted(-2))
	case a.controller == target:
		if b.heir == feeling {
			return calcDislike(base + calcDislikeInverted(-3)*loyalty*charisma)
		}
		return calcDislike(base + calcDislikeInverted(-2.5)*loyalty*charisma)
	case b.heir == feeling:
		return calcDislike(base + calcDislikeInverted(-2)*math.Sqrt(loyalty)*math.Sqrt(charisma))
	}
	d := base
	if alliance := b.alliance(); alliance > 0 && a.alliance() == alliance {
		var tolerate bool
		var cooperation int
		err := s.db.QueryRowContext(ctx, `SELECT db_tolerate_minor_hostilities,db_economic_cooperation+db_military_cooperation+db_arcane_cooperation
 +db_information_cooperation+db_exclude_other_alliances+db_unanimous_votes+db_secretive FROM tkey_alliance WHERE id_alliance=?`, alliance).Scan(&tolerate, &cooperation)
		if err != nil {
			s.record(ctx, true, dislikeProc, err.Error())
			return d
		}
		if tolerate {
			d += -.7 * float64(cooperation)
		}
	}
	if a.home > 0 && a.home == b.home {
		d += -2
	} else if a.region > 0 && a.region == b.region {
		d += -1
	}
	const privileged, bonded = 5, 1
	switch {
	case a.class == privileged && b.class == privileged:
		d += -1
	case a.class == privileged && b.class == bonded:
		d += 1.5
	case a.people > 0 && a.people == b.people && a.class != b.class:
		d += .75
	}
	if !(a.people > 0 && a.people == b.people) && a.people > 0 && b.people > 0 {
		d += .5 * s.dislikePeople(ctx, a.people, b.people)
	}
	if !a.bastard && b.bastard {
		// CBool of a Null lookup raises Invalid use of Null (#101).
		accepted, ok := s.bastardsAcceptable(ctx, a.people)
		if !ok {
			s.record(ctx, true, dislikeProc, "Invalid use of Null")
			return d
		}
		if !accepted {
			d += .5
		}
	}
	if a.fanatic {
		d += .9 * s.dislikeFaith(ctx, a.faith, b.faith)
	} else {
		d += .5 * s.dislikeFaith(ctx, a.faith, b.faith)
	}
	if a.race == b.race {
		var average float64
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(dn_beauty,0) FROM tkey_race WHERE id_race=?`, a.race).Scan(&average)
		if err != nil {
			s.record(ctx, true, dislikeProc, err.Error())
			return d
		}
		beauty := min(b.beauty-average, 1.5) // cn_DISLIKE_LEVEL_MAX_BEAUTY_BONUS
		if a.sex == 1 && b.sex == 2 || a.sex == 2 && b.sex == 1 {
			if !firstImpression {
				beauty = (beauty + b.charisma - 3) / 2
			}
			d += -1 - beauty
		} else if firstImpression {
			d -= beauty * .333
		} else {
			d -= b.charisma - 3
		}
	} else {
		d += .8 * s.dislikeRace(ctx, a.race, b.race)
	}
	if !firstImpression {
		var same bool
		var category, other int
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(a.fi_character_class=b.fi_character_class,0),coalesce(x.fi_profession_category,0),coalesce(y.fi_profession_category,0)
 FROM tkey_character a JOIN tkey_character b ON b.id_character=?2 LEFT JOIN tfix_character_class x ON x.id_character_class=a.fi_character_class
 LEFT JOIN tfix_character_class y ON y.id_character_class=b.fi_character_class WHERE a.id_character=?1`, feeling, target).Scan(&same, &category, &other)
		if err != nil {
			s.record(ctx, true, dislikeProc, err.Error())
			return d
		}
		switch {
		case same:
			d--
		case category > 0:
			d -= .5 // The source compares the category with itself (#165).
		case other == 4:
			d += 1.25
		case other == 1:
			d += .5
		}
		d -= s.traitValue(ctx, target, 16) - 3
	}
	d -= s.traitValue(ctx, feeling, 16) - 3 // gci_TRAIT_ARROGANT
	return calcDislike(d)
}

// Dislike_Level between faiths (mstd_game_object:4250).
func (s *simulation) dislikeFaith(ctx context.Context, feeling, target int) float64 {
	type faith struct {
		fanatic, hierarchic bool
		theology            int
		exponent            float64
	}
	load := func(id int) (faith, bool) {
		var f faith
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(f.db_fanatic,0),coalesce(f.db_hierarchic_church,0),coalesce(f.fi_theological_type,0),coalesce(a.dn_exponent,0)
 FROM tkey_faith f JOIN tfix_alignment a ON a.id_alignment=f.fi_alignment WHERE f.id_faith=?`, id).Scan(&f.fanatic, &f.hierarchic, &f.theology, &f.exponent)
		return f, err == nil
	}
	a, ok := load(feeling)
	if !ok {
		s.record(ctx, true, "mstd_special_type: Dislike_Level", fmt.Sprintf("Unknown faith #%d given for feeling dislike", feeling))
		return 0
	}
	b, ok := load(target)
	if !ok {
		s.record(ctx, true, "mstd_special_type: Dislike_Level", fmt.Sprintf("Unknown faith #%d given for target of dislike", target))
		return 0
	}
	d := math.Abs(a.exponent - b.exponent)
	switch {
	case a.fanatic && b.fanatic:
		d *= 2
	case a.fanatic:
		d *= 1.5
	}
	if a.hierarchic != b.hierarchic {
		d += .5
	}
	if a.theology != b.theology {
		d++
	}
	return calcDislike(d)
}

// Dislike_Level between peoples (mstd_game_object:4500).
func (s *simulation) dislikePeople(ctx context.Context, feeling, target int) float64 {
	var explicit float64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(dn_amount_of_dislike,0) FROM trel_people_dislike WHERE fi_disliking_people=? AND fi_disliked_people=?`, feeling, target).Scan(&explicit)
	if err == nil {
		return explicit
	}
	if feeling == target {
		return 0 // cn_DISLIKE_LEVEL_PEOPLE_TO_SAME_PEOPLE
	}
	type people struct {
		race, faith, civilization, language int
		nomadic                             bool
	}
	load := func(id int) (people, bool) {
		var p people
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_dominant_race,0),coalesce(fi_dominant_faith,0),coalesce(fi_civilization,0),coalesce(fi_language,0),
 coalesce(db_nomadic,0) FROM tkey_people WHERE id_people=?`, id).Scan(&p.race, &p.faith, &p.civilization, &p.language, &p.nomadic)
		return p, err == nil
	}
	a, ok := load(feeling)
	if !ok {
		s.record(ctx, true, "mstd_special_type: Dislike_Level", fmt.Sprintf("Unknown people #%d given for feeling dislike", feeling))
		return 0
	}
	b, ok := load(target)
	if !ok {
		// The source tests rs.EOF again and then reads the empty rs2 (#101).
		s.record(ctx, true, dislikeProc, "No current record.")
		return 0
	}
	d := 0.
	if a.race > 0 && b.race > 0 && a.race != b.race {
		d += s.dislikeRace(ctx, a.race, b.race) * .5
	}
	if a.faith > 0 && b.faith > 0 && a.faith != b.faith {
		d += s.dislikeFaith(ctx, a.faith, b.faith) * .5
	}
	if a.civilization != b.civilization {
		d += 1.5
	}
	if a.nomadic != b.nomadic {
		d++
	}
	// A common language turns any affection into 0 (#101).
	if a.language > 0 && a.language == b.language && d < 0 {
		d = max(d-1, 0)
	}
	return calcDislike(d)
}

// Dislike_Level between races (mstd_game_object:4578).
func (s *simulation) dislikeRace(ctx context.Context, feeling, target int) float64 {
	var explicit float64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(dn_amount_of_dislike,0) FROM trel_racial_dislike WHERE fi_disliking_race=? AND fi_disliked_race=?`, feeling, target).Scan(&explicit)
	if err == nil {
		return explicit
	}
	if feeling == target {
		return 0 // cn_DISLIKE_LEVEL_RACE_TO_SAME_RACE
	}
	const attributes = "dn_charisma,dn_intelligence,dn_supernaturalism,dn_consistency,dn_agility,dn_beauty,dn_constitution,dn_quickness,dn_strength"
	type race struct {
		morality, size float64
		nocturnal      bool
		monster        bool
		values         [9]float64
	}
	load := func(id int) (race, bool) {
		var r race
		dest := []any{&r.morality, &r.size, &r.nocturnal, &r.monster}
		for i := range r.values {
			dest = append(dest, &r.values[i])
		}
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(dn_morality,0),coalesce(dn_size,0),coalesce(db_nocturnal,0),coalesce(db_monster_type OR db_artificial,0),`+
			attributes+` FROM tkey_race WHERE id_race=?`, id).Scan(dest...)
		return r, err == nil
	}
	a, ok := load(feeling)
	if !ok {
		s.record(ctx, true, "mstd_special_type: Dislike_Level", fmt.Sprintf("Unknown race #%d given for feeling dislike", feeling))
		return 0
	}
	b, ok := load(target)
	if !ok {
		s.record(ctx, true, "mstd_special_type: Dislike_Level", fmt.Sprintf("Unknown race #%d given for target of dislike", target))
		return 0
	}
	d := math.Abs(currentAlignment(a.morality) - currentAlignment(b.morality))
	if a.nocturnal != b.nocturnal {
		d++
	}
	switch {
	case !a.monster && b.monster && a.size <= b.size:
		d += 1.5
	case a.monster:
		d += 2
	default:
		sum := max(b.size-a.size, 0)
		for i := range a.values {
			sum += math.Abs(a.values[i] - b.values[i])
		}
		d += min(1.5, sum*.07)
	}
	return calcDislike(d)
}

type dislikeSoldier struct{ people, race, home int }

// The soldier record joins tkey_urban_pop_group, so units without an urban
// origin are unknown to Dislike_Level.
func (s *simulation) dislikeSoldier(ctx context.Context, unit int) (dislikeSoldier, bool) {
	var u dislikeSoldier
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(u.fi_origin_people,0),coalesce(t.fi_race,0),coalesce(p.fi_habitation,0)
 FROM tkey_soldier_unit u JOIN tkey_soldier_type t ON t.id_soldier_type=u.fi_soldier_type JOIN tkey_urban_pop_group p ON p.id_urban_pop_group=u.fi_origin_urban_pop_group
 WHERE u.id_soldier_unit=?`, unit).Scan(&u.people, &u.race, &u.home)
	return u, err == nil
}

// Soldier_Unit_People (mstd_soldier:799). The rural lookup filters
// fi_estate by the pop group id, as written.
func (s *simulation) soldierUnitPeople(ctx context.Context, unit int) int {
	var people int
	err := s.db.QueryRowContext(ctx, `SELECT CASE WHEN fi_origin_rural_pop_group>0 THEN coalesce((SELECT fi_people FROM tkey_rural_pop_group WHERE fi_estate=u.fi_origin_rural_pop_group),0)
 WHEN fi_origin_urban_pop_group>0 THEN coalesce((SELECT fi_people FROM tkey_urban_pop_group WHERE id_urban_pop_group=u.fi_origin_urban_pop_group),0)
 WHEN fi_origin_people>0 THEN fi_origin_people ELSE 0 END FROM tkey_soldier_unit u WHERE id_soldier_unit=?`, unit).Scan(&people)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, "mstd_soldier: Soldier_Unit_People", err.Error())
	}
	return people
}

// Dislike_Level from a character to a soldier unit (mstd_game_object:4222).
func (s *simulation) dislikeCharacterSoldier(ctx context.Context, character, unit int) float64 {
	a, ok := s.dislikePerson(ctx, character)
	if !ok {
		s.record(ctx, true, "mstd_special_type: Dislike_Level", fmt.Sprintf("Unknown character #%d given for feeling dislike", unit))
		return 0
	}
	b, ok := s.dislikeSoldier(ctx, unit)
	if !ok {
		s.record(ctx, true, "mstd_special_type: Dislike_Level", fmt.Sprintf("Unknown soldier unit #%d given for target of dislike", character))
		return 0
	}
	d := 0.
	if a.home > 0 && a.home == b.home {
		d += -2
	}
	if a.race > 0 && b.race > 0 {
		d += .8 * s.dislikeRace(ctx, a.race, b.race)
	}
	people := b.people
	if people <= 0 {
		people = s.soldierUnitPeople(ctx, unit)
	}
	if a.people > 0 && people > 0 {
		d += .5 * s.dislikePeople(ctx, a.people, people)
	}
	return calcDislike(d)
}

// Dislike_Level from a soldier unit to a character (mstd_game_object:4640).
// The target people falls back to Soldier_Unit_People of the character's
// id, as written.
func (s *simulation) dislikeSoldierCharacter(ctx context.Context, unit, character int) float64 {
	a, ok := s.dislikeSoldier(ctx, unit)
	if !ok {
		s.record(ctx, true, "mstd_special_type: Dislike_Level", fmt.Sprintf("Unknown soldier unit #%d given for feeling dislike", unit))
		return 0
	}
	b, ok := s.dislikePerson(ctx, character)
	if !ok {
		s.record(ctx, true, "mstd_special_type: Dislike_Level", fmt.Sprintf("Unknown character #%d given for target of dislike", character))
		return 0
	}
	d := 0.
	if a.home > 0 && a.home == b.home {
		d += -2
	}
	if a.race > 0 && b.race > 0 {
		d += .8 * s.dislikeRace(ctx, a.race, b.race)
	}
	feeling, target := a.people, b.people
	if feeling <= 0 {
		feeling = s.soldierUnitPeople(ctx, unit)
	}
	if target <= 0 {
		target = s.soldierUnitPeople(ctx, character)
	}
	if feeling > 0 && target > 0 {
		d += .5 * s.dislikePeople(ctx, feeling, target)
	}
	return calcDislike(d)
}
