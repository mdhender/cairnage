// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
)

type walkingParty struct {
	races   []int
	members []partyWalker
	persons int
}

type partyWalker struct {
	group, race, home                                                      int
	leader, nocturnal, vision, scouting                                    bool
	guide                                                                  int // position in the combined guide/scout list; zero if absent
	ability, hindrance, bonus, capacity, carried, passengerWeight, stealth float64
	scout, chart, oratory, tactics                                         walkingSkill
}

type walkingSkill struct {
	level    float64
	physical bool
}

func (s walkingSkill) effective(w partyWalker, enc float64) float64 {
	level := s.level * w.ability
	if s.physical {
		level *= enc * w.hindrance
	}
	return level
}

// Make_Travel_Group and Load_Group_Complex_Data (msim_movement:2789,3204).
// Transportation_Effect zeroes every Group_transport_weight before adding
// members' loads. Ordinary group stacks therefore never slow a party down (#129).
func (j *walkJourney) loadParty(ctx context.Context, people []restMember) (string, string, error) {
	const unsupported = "Party travel supports walkers in travel equipment only, without mounts, mobile items, mutations, skill utensils or other travel modes."
	const unsupportedDe = "Gruppenreisen sind nur zu Fuß in Reiseausrüstung ohne Reittiere, bewegliche Gegenstände, Mutationen, Fertigkeitswerkzeuge oder andere Fortbewegungsarten möglich."
	var leader int
	var stealth, duty, flux float64
	var blocked bool
	// Speed_Modifier_from_Current_Duties queries group #1 literally at
	// every level, including the parent of a subgroup (msim_movement:2416, #130).
	err := j.db.QueryRowContext(ctx, `WITH groups AS (SELECT id_group FROM tkey_group WHERE id_group=?1 OR fi_parent_group=?1),
 items AS (SELECT fi_item FROM trel_group_x_item WHERE fi_group IN groups UNION ALL
 SELECT fi_item FROM trel_character_x_item JOIN tkey_character ON id_character=fi_character WHERE fi_group IN groups)
 SELECT coalesce(fi_leading_character,0),coalesce(dn_applying_stealth,0),
 coalesce((SELECT dn_magic_flux FROM tkey_area WHERE fi_map=?2 AND id_x_coord=?3 AND id_y_coord=?4),0),
 coalesce((SELECT di_speed_bonus FROM tdta_group_duty JOIN tfix_duty_type ON id_duty_type=fi_duty_type WHERE fi_group=1),0),
 EXISTS(SELECT 1 FROM items JOIN tkey_item ON id_item=fi_item WHERE fi_travel_mode>0)
 OR EXISTS(SELECT 1 FROM items JOIN trel_skill_utensil USING(fi_item) WHERE fi_skill IN (7,18,37,43) AND fi_location_restriction IN (0,4,12))
 OR EXISTS(SELECT 1 FROM tkey_character WHERE fi_group IN groups AND fi_soul_in_group IS NOT fi_group)
 FROM tkey_group WHERE id_group=?1`, j.id, j.world, j.area.x, j.area.y).Scan(&leader, &stealth, &flux, &duty, &blocked)
	if err != nil {
		return "", "", err
	}
	if blocked {
		return unsupported, unsupportedDe, nil
	}
	p := &walkingParty{}
	for _, m := range people {
		p.persons += m.amount
	}
	guides, err := j.partyGuides(ctx, p.persons, leader)
	if err != nil {
		return "", "", err
	}
	for _, m := range people {
		w := partyWalker{leader: m.kind == restCharacter && m.id == leader}
		if p.persons <= 1 && m.kind == restCharacter {
			w.guide = 1
		} else {
			for i, g := range guides {
				if g.kind == m.kind && g.id == m.id {
					if w.guide == 0 {
						w.guide = i + 1
					}
					w.scouting = w.scouting || g.scouting
				}
			}
		}
		if m.kind == restCharacter {
			err = j.partyCharacter(ctx, &w, m.id, p.persons)
		} else {
			err = j.partySoldiers(ctx, &w, m)
		}
		if errors.Is(err, sql.ErrNoRows) {
			return unsupported, unsupportedDe, nil
		}
		if err != nil {
			return "", "", err
		}
		var applied float64
		var other bool
		err = j.db.QueryRowContext(ctx, `SELECT coalesce(dn_applying_stealth,0),
 EXISTS(SELECT 1 FROM trel_race_travel_speed WHERE fi_race=?1 AND fi_travel_mode<>1)
 FROM tkey_group WHERE id_group=?2`, w.race, w.group).Scan(&applied, &other)
		if err != nil {
			return "", "", err
		}
		if other {
			return unsupported, unsupportedDe, nil
		}
		w.vision = j.hasSpecialAbility(ctx, &recoveryMember{id: m.id, race: w.race, soldier: m.kind == restSoldier}, 6, flux)
		if !slices.Contains(p.races, w.race) {
			p.races = append(p.races, w.race)
		}
		if w.group != j.id {
			w.bonus += duty
		}
		if m.kind == restCharacter {
			if w.stealth < 0 || w.group == j.id {
				applied = w.stealth
			} else {
				applied = max(applied, w.stealth)
			}
		}
		if applied >= 0 {
			applied = max(applied, stealth)
		}
		w.bonus += duty - 2*min(1, math.Abs(applied)) + walkLog(max(w.ability, walkZero)) + walkLog(max(w.hindrance, walkZero))
		p.members = append(p.members, w)
		// An area may be recorded before the first speed calculation.
		j.chart = max(j.chart, w.chart.effective(w, 0))
	}
	j.party = p
	return "", "", nil
}

type partyGuide struct {
	kind, id int
	scouting bool
}

// Doing_Duty_For expands groups before individuals. Choose ID order within
// each source; the last candidate determines sighting skill, not speed (#131).
func (j *walkJourney) partyGuides(ctx context.Context, persons, leader int) ([]partyGuide, error) {
	if persons <= 1 {
		return nil, nil
	}
	duties, err := j.tradeRows(ctx, func(rows *sql.Rows, g *partyGuide) error { return rows.Scan(&g.kind, &g.id, &g.scouting) }, `SELECT 12,fi_group,fi_duty_type=2 FROM tdta_group_duty WHERE fi_target_group=?1 AND fi_group>0 AND fi_duty_type IN (2,3)
 UNION ALL SELECT 6,fi_character,fi_duty_type=2 FROM tdta_character_duty WHERE fi_target_group=?1 AND fi_character>0 AND fi_duty_type IN (2,3) ORDER BY 3,1 DESC,2`, j.id)
	if err != nil {
		return nil, err
	}
	var list []partyGuide
	for _, d := range duties {
		if d.kind == restCharacter {
			list = append(list, d)
			continue
		}
		people, err := j.restMembers(ctx, executor{kind: restGroup, id: d.id})
		if err != nil {
			return nil, err
		}
		for _, m := range people {
			list = append(list, partyGuide{m.kind, m.id, d.scouting})
		}
	}
	if len(list) == 0 && leader > 0 {
		list = append(list, partyGuide{restCharacter, leader, false})
	}
	return list, nil
}

func (j *walkJourney) partyCharacter(ctx context.Context, w *partyWalker, id, persons int) error {
	var equipment int
	var con, standard, body float64
	err := j.db.QueryRowContext(ctx, `SELECT c.fi_group,c.fi_race,coalesce(r.db_nocturnal,0),coalesce(c.dn_applying_stealth,0),
 coalesce(c.fi_current_equipment,0),c.dn_constitution,coalesce(r.dn_constitution,3),7*c.dn_strength,
 iif(c.fi_origin_habitation>0,-coalesce(h.fi_region,0),coalesce(c.fi_origin_region,0)),
 coalesce((SELECT di_speed_bonus FROM tdta_character_duty JOIN tfix_duty_type ON id_duty_type=fi_duty_type WHERE fi_character=?1),0),
 c.dn_weight
 FROM tkey_character c JOIN tkey_race r ON id_race=c.fi_race LEFT JOIN tkey_habitation h ON id_habitation=c.fi_origin_habitation
 WHERE id_character=?1 AND NOT (c.db_separated_soul OR c.db_soul_materializing) AND c.fi_group=c.fi_soul_in_group
 AND coalesce(c.fi_current_equipment,0)=coalesce(c.fi_travel_equipment,0) AND c.dn_constitution>0 AND coalesce(r.dn_constitution,3)>0
 AND NOT EXISTS(SELECT 1 FROM trel_character_x_mutation WHERE fi_character=?1 OR fi_possessing_character=?1)`, id).Scan(&w.group, &w.race, &w.nocturnal, &w.stealth, &equipment, &con, &standard, &w.capacity, &w.home, &w.bonus, &body)
	if err != nil {
		return err
	}
	w.bonus += walkLog(con / standard)
	if w.ability, err = j.currentAbleness(ctx, id, true, true, false); err != nil {
		return err
	}
	if w.hindrance, err = j.currentHindranceFactor(ctx, id, equipment); err != nil {
		return err
	}
	if w.carried, w.passengerWeight, err = j.walkCarried(ctx, id); err != nil {
		return err
	}
	w.passengerWeight += body
	for _, skill := range []struct {
		id    int
		value *walkingSkill
	}{{7, &w.chart}, {37, &w.scout}, {18, &w.oratory}, {43, &w.tactics}} {
		if skill.id == 37 && w.guide == 0 || (skill.id == 18 || skill.id == 43) && (!w.leader || persons <= 1) {
			continue
		}
		if skill.value.level, err = j.walkSkill(ctx, id, skill.id); err != nil {
			return err
		}
		if err = j.db.QueryRowContext(ctx, `SELECT coalesce((SELECT NOT db_ignore_physical_handicap FROM tfix_skill WHERE id_skill=?),1)`, skill.id).Scan(&skill.value.physical); err != nil {
			return err
		}
	}
	return nil
}

// Soldier_Unit_Ableness, Soldier_Unit_Hindrance and Soldier_Unit_Skill_Level
// (mstd_soldier:22,889,378). The skill query joins on the category and the
// final assignment does not use the computed attribute factor (#132).
func (j *walkJourney) partySoldiers(ctx context.Context, w *partyWalker, m restMember) error {
	var typ int
	var intel, health, body, weapons float64
	err := j.db.QueryRowContext(ctx, `SELECT u.fi_group,t.fi_race,t.id_soldier_type,coalesce(r.db_nocturnal,0),t.di_foot_speed_bonus,
 r.dn_intelligence,u.dn_unwounded,r.dn_weight,7*r.dn_strength,coalesce(u.dn_experience_level*k.dn_level_factor,0),
 iif(u.fi_origin_rural_pop_group>0,coalesce(a.fi_region,0),-coalesce(h.fi_region,0)),
 coalesce(c.dn_weight+b.dn_weight+s.dn_weight+d.dn_weight,0)
 FROM tkey_soldier_unit u JOIN tkey_soldier_type t ON id_soldier_type=u.fi_soldier_type JOIN tkey_race r ON id_race=t.fi_race
 LEFT JOIN trel_soldier_type_x_skill k ON k.fi_soldier_type=t.fi_soldier_type_category AND k.fi_skill=37
 LEFT JOIN tkey_estate e ON e.id_estate=u.fi_origin_rural_pop_group
 LEFT JOIN tkey_area a ON (a.fi_map,a.id_x_coord,a.id_y_coord)=(e.fi_map,e.fi_x_coord,e.fi_y_coord)
 LEFT JOIN tkey_urban_pop_group p ON p.id_urban_pop_group=u.fi_origin_urban_pop_group AND p.id_urban_pop_group>0
 LEFT JOIN tkey_habitation h ON h.id_habitation=p.fi_habitation
 LEFT JOIN tkey_item c ON c.id_item=t.fi_clinch_weapon LEFT JOIN tkey_item b ON b.id_item=t.fi_melee_weapon
 LEFT JOIN tkey_item s ON s.id_item=t.fi_secondary_melee_weapon LEFT JOIN tkey_item d ON d.id_item=t.fi_ranged_weapon
 WHERE u.id_soldier_unit=? AND NOT (u.db_equipped AND t.fi_mount>0 OR t.fi_mutation OR t.db_separated_soul OR u.db_soul_materializing)`, m.id).
		Scan(&w.group, &w.race, &typ, &w.nocturnal, &w.bonus, &intel, &health, &body, &w.capacity, &w.scout.level, &w.home, &weapons)
	if err != nil {
		return err
	}
	if !w.scouting {
		w.home = 0 // Only scouting soldiers get the origin bonus.
	}
	factors, err := j.tradeRows(ctx, func(rows *sql.Rows, f *float64) error { return rows.Scan(f) }, `SELECT dn_intelligence_factor FROM trel_soldier_unit_x_ailment JOIN tfix_ailment ON id_ailment=fi_ailment WHERE fi_soldier_unit=? AND NOT db_momentarily_ineffective`, m.id)
	if err != nil {
		return err
	}
	current := intel
	for _, f := range factors {
		current *= f
	}
	w.ability = math.Sqrt(m.fresh) * health * mentalHandicap(current, intel)
	type worn struct {
		zone, amount   int
		weight, factor float64
		armor          bool
	}
	items, err := j.tradeRows(ctx, func(rows *sql.Rows, i *worn) error {
		return rows.Scan(&i.zone, &i.amount, &i.weight, &i.factor, &i.armor)
	}, `SELECT x.fi_body_zone,x.dl_amount,i.dn_weight,coalesce(a.dn_hindrance_factor,1),i.fi_armor_protection_type>0 AND i.fi_armor_hindrance_type>0
 FROM trel_soldier_type_x_item_worn x JOIN tkey_item i ON id_item=x.fi_item LEFT JOIN tfix_armor_type a ON id_armor_type=i.fi_armor_hindrance_type AND id_armor_type>0 WHERE x.fi_soldier_type=? ORDER BY x.fi_item,x.fi_body_zone`, typ)
	if err != nil {
		return err
	}
	var zones [20]float64
	for i := range zones {
		zones[i] = 1
	}
	weight, reduction := weapons, 0.
	for _, item := range items {
		weight += item.weight * float64(item.amount)
		if item.armor {
			reduction += .5 * item.weight * float64(item.amount)
		}
		for i := range zones {
			if item.zone&(1<<i) != 0 {
				zones[i] *= pow(item.factor, float64(item.amount))
			}
		}
	}
	w.capacity *= float64(m.amount)
	w.passengerWeight = (weight + body) * float64(m.amount)
	w.carried = (weight - reduction) * float64(m.amount)
	w.hindrance, err = j.weightedHindrance(ctx, zones)
	return err
}

// Speed_Calculation (msim_movement:1828). Day wins ties. Explicit day-only
// travel is refused before loading the party (#114).
func (j *walkJourney) partySpeed(a walkingArea) walkSpeed {
	night := j.partyPeriod(a, true)
	if j.night != nil && *j.night {
		return night
	}
	day := j.partyPeriod(a, false)
	if !night.standstill && (day.standstill || night.total > day.total) {
		return night
	}
	return day
}

func (j *walkJourney) partyPeriod(a walkingArea, night bool) walkSpeed {
	// Transportation_Effect: each immediate group shares its own load in
	// proportion to capacity. A passenger contributes unreduced weight.
	type load struct{ weight, capacity float64 }
	loads := make(map[int]load)
	passenger := func(w partyWalker) bool { return w.ability < .01 || !night && w.nocturnal }
	walking := false
	for _, w := range j.party.members {
		l := loads[w.group]
		if passenger(w) {
			l.weight += w.passengerWeight
		} else {
			walking = true
			l.weight += w.carried
			l.capacity += w.capacity
		}
		loads[w.group] = l
	}
	if !walking {
		return walkSpeed{standstill: true, total: -15}
	}
	for _, l := range loads {
		if l.capacity == 0 && l.weight > 0 {
			return walkSpeed{standstill: true}
		}
	}
	sp := walkSpeed{guided: true}
	slowest, leadership, guide, last := math.Inf(1), .5, 0., 0
	for _, w := range j.party.members {
		enc := 0.
		if !passenger(w) {
			d := a.speeds[w.race] + w.bonus
			if night && !w.nocturnal && !w.vision {
				d -= 2
			}
			enc = 1
			if l := loads[w.group]; l.weight > 0 && w.capacity > 0 {
				rel := l.weight / l.capacity
				enc = currentEncumbranceFactorCalc(w.capacity, rel*w.capacity)
				d -= max(0, rel-1) * j.overload
			}
			slowest = min(slowest, d)
		}
		sp.chart = max(sp.chart, w.chart.effective(w, enc))
		if w.leader && w.ability > 0 {
			leadership += attributeEffect(w.oratory.effective(w, enc)) + attributeEffect(w.tactics.effective(w, enc))
		}
		if w.guide == 0 {
			continue
		}
		scout := w.scout.effective(w, enc)
		if a.region > 0 && w.home == a.region {
			scout += 2
		} else if a.region > 0 && -w.home == a.region {
			scout++
		}
		if !w.scouting {
			if a.wilderness {
				scout -= 1.5
			} else {
				scout -= .5
			}
		}
		// Speed_Modifier_from_Guides uses the best score for speed but
		// stores the last score for Area_Sightings (msim_movement:2379).
		if last == 0 || scout > guide {
			guide = scout
		}
		if w.guide > last {
			last, sp.scout = w.guide, scout
		}
	}
	sp.total = slowest + guide
	if j.party.persons > 1 {
		sp.total -= math.Log10(float64(j.party.persons)) / leadership
	}
	sp.standstill = sp.total < -14
	return sp
}
