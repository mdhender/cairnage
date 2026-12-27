// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"math"
	"strings"
)

var findTables = map[int]string{gobHabitation: "habitation", gobBuilding: "building", gobDungeon: "dungeon", restGroup: "group", restCharacter: "character", restSoldier: "soldier_unit", gobEstate: "estate"}

type searchScope struct{ towns, dungeons, buildings bool }

func (scope searchScope) includes(kind int) bool {
	switch kind {
	case gobHabitation:
		return scope.towns
	case gobDungeon:
		return scope.dungeons
	case gobBuilding:
		return scope.buildings
	}
	return true
}

// Check_Trivial_Cases (msim_find:353–383). Check the searcher's location
// before excluding interiors. A missing location never reaches a map (#102).
func (s *simulation) trivialCaseReaches(ctx context.Context, sought, from gameObject, scope searchScope) (bool, error) {
	seen := map[gameObject]bool{}
	for p := sought; ; {
		locationCycle(seen, p)
		next, err := s.locationOf(ctx, p)
		if err != nil {
			return false, err
		}
		switch {
		case next == from:
			return true, nil
		case next.kind == gobNone:
			panic("group without location")
		case next.kind == gobMap || !scope.includes(next.kind):
			return false, nil
		}
		p = next
	}
}

type search struct {
	*simulation
	actor, location, site gameObject
	position              int
	people                []restMember
	scope                 searchScope
	spirit                bool
}

type searchCase int

const (
	ordinary searchCase = iota
	alreadyFound
	impossible
	knownImpossible
	parentKnown
)

// Check_Trivial_Cases (:231). Knowledge belongs to the searcher or to
// souls in the group and its immediate subgroups, never the whole position.
func (f *search) simple(ctx context.Context, target gameObject) (searchCase, int, error) {
	if target == f.location {
		return alreadyFound, 0, nil
	}
	var owner int
	var err error
	switch target.kind {
	case restCharacter, restGroup, restSoldier:
		owner, err = f.restOwner(ctx, executor{kind: target.kind, id: target.id})
	case gobHabitation, gobBuilding, gobEstate:
		table := findTables[target.kind]
		err = f.db.QueryRowContext(ctx, `SELECT coalesce(max(cf_ordering_game_position),0) FROM tkey_`+table+` WHERE id_`+table+`=?`, target.id).Scan(&owner)
	}
	if err != nil {
		return ordinary, 0, err
	}
	if owner != 0 && owner == f.position {
		return alreadyFound, 0, nil
	}
	if target.kind == gobHabitation || target.kind == gobDungeon || target.kind == gobBuilding {
		table := findTables[target.kind]
		var visited, coords int
		var parent bool
		err := f.db.QueryRowContext(ctx, `WITH members(id) AS (
 SELECT ?1 WHERE ?2=6 UNION ALL SELECT id_character FROM tkey_character JOIN tkey_group ON id_group=fi_soul_in_group
 WHERE ?2=12 AND (id_group=?1 OR fi_parent_group=?1))
 SELECT coalesce(min(fi_character) FILTER (WHERE db_has_actually_been_there),0),
 coalesce(min(fi_character) FILTER (WHERE db_also_knows_coordinates),0),
 count(*)>0 AND (max(coalesce(db_also_knows_parent_place,0)) OR EXISTS(SELECT 1 FROM trel_character_x_story JOIN tkey_story ON fi_story=id_story
 WHERE fi_character IN members AND NOT db_momentarily_forgotten AND fi_find_hidden_`+table+`=?3))
 FROM trel_character_knows_hidden_place WHERE fi_character IN members AND fi_`+table+`=?3`, f.actor.id, f.actor.kind, target.id).Scan(&visited, &coords, &parent)
		if err != nil {
			return ordinary, 0, err
		}
		if visited > 0 {
			a, err := f.locationOfUntil(ctx, f.site, gobArea)
			if err != nil {
				return ordinary, 0, err
			}
			b, err := f.locationOfUntil(ctx, target, gobArea)
			if err != nil {
				return ordinary, 0, err
			}
			if a == b {
				return alreadyFound, visited, nil
			}
			return knownImpossible, visited, nil
		}
		if coords > 0 {
			ok, err := f.trivialCaseReaches(ctx, target, f.location, searchScope{true, true, true})
			if err != nil || !ok {
				return knownImpossible, coords, err
			}
		}
		if parent {
			return parentKnown, 0, nil
		}
	}
	ok, err := f.trivialCaseReaches(ctx, target, f.site, f.scope)
	if !ok {
		return impossible, 0, err
	}
	return ordinary, 0, err
}

// Get_Challenge_level (:662). Group concealment overlaps that of the
// person inside it. Other enclosing places add their own difficulty.
func (f *search) challenge(ctx context.Context, target gameObject, how searchCase) (float64, error) {
	if target == f.site || target.kind == gobMap || target.kind == gobNone {
		return 0, nil
	}
	var level float64
	var err error
	if how == ordinary || how == parentKnown {
		switch target.kind {
		case gobHabitation, gobDungeon, gobBuilding:
			table := findTables[target.kind]
			err = f.db.QueryRowContext(ctx, `SELECT coalesce(dn_hiddeness,0) FROM tkey_`+table+` WHERE id_`+table+`=?`, target.id).Scan(&level)
		case restCharacter, restGroup, restSoldier:
			level, err = f.hiddenness(ctx, target)
		}
		if err != nil {
			return 0, err
		}
		if how == parentKnown {
			level *= .333
		}
	}
	up, err := f.locationOf(ctx, target)
	if err != nil || up == f.site || up.kind == gobMap || up.kind == gobNone {
		return level, err
	}
	parent, _, err := f.simple(ctx, up)
	if err != nil {
		return 0, err
	}
	rest, err := f.challenge(ctx, up, parent)
	if up.kind == restGroup {
		return max(level, rest), err
	}
	return level + rest, err
}

const chatFindFound = 7

type searchResult struct {
	*search
	target                             gameObject
	targetSpirit                       bool
	how                                searchCase
	status, witness                    int
	level, modifier, probability, left float64
}

// Find_Main (:897). CHAT checks whether it can handle the conversation
// before committing the report, time and experience from this search.
func (f *search) resolve(ctx context.Context, target gameObject, days float64) (searchResult, error) {
	r := searchResult{search: f, target: target, status: 5, modifier: 1, left: days - groupFindTime}
	var err error
	f.location, err = f.locationOf(ctx, f.actor)
	if err != nil {
		return r, err
	}
	f.site, err = f.physicalLocationOf(ctx, f.actor, true)
	if err != nil {
		return r, err
	}
	if target.kind == restCharacter || target.kind == restGroup || target.kind == restSoldier {
		a := executor{kind: target.kind, id: target.id}
		outer, err := f.restArea(ctx, &a)
		if err != nil {
			return r, err
		}
		r.targetSpirit, err = f.restSpirit(ctx, a, outer)
		if err != nil {
			return r, err
		}
		if r.targetSpirit && !f.spirit {
			r.how = knownImpossible
			return r, nil
		}
	}
	r.how, r.witness, err = f.simple(ctx, target)
	if err != nil {
		return r, err
	}
	switch r.how {
	case alreadyFound:
		r.status = 7
		return r, nil
	case knownImpossible:
		return r, nil
	}
	r.level, err = f.challenge(ctx, target, r.how)
	if err != nil {
		return r, err
	}
	if target.kind == restCharacter {
		var jailed bool
		if err := f.db.QueryRowContext(ctx, `SELECT db_imprisoned FROM tkey_character WHERE id_character=?`, target.id).Scan(&jailed); err != nil {
			return r, err
		}
		if jailed {
			r.level++
		}
	}
	if f.spirit && !r.targetSpirit {
		r.level *= 5
	}
	if r.level > 0 {
		r.modifier, err = f.timeModifier(ctx, target, days)
		if err != nil {
			return r, err
		}
	}
	if r.how == impossible {
		r.left = 0
		return r, nil
	}
	if r.level <= 0 {
		r.status = 7
		return r, nil
	}
	skill, err := r.detection(ctx)
	if err != nil {
		return r, err
	}
	test := r.level
	if target.kind == restCharacter || target.kind == restGroup || target.kind == restSoldier {
		test++
	}
	r.probability = chatUnopposed(skill, test) * r.modifier * skill / r.level
	r.left = 0
	if (&supplyPerson{simulation: f.simulation}).luck(ctx, false) <= r.probability {
		r.status = 7
		// This is the time LEFT, even when the modifier is very large.
		if r.modifier > 1 {
			r.left = days / r.modifier
		}
	}
	return r, nil
}

func (r searchResult) finish(ctx context.Context, report int, direct bool) error {
	say := func(id int, en, de string) error { return r.chatSay(ctx, report, id, 2, []any{en}, []any{de}) }
	if r.how == knownImpossible && r.witness > 0 {
		en, de, err := r.checkGOBName(ctx, gameObject{kind: restCharacter, id: r.witness}, r.position)
		if err != nil {
			return err
		}
		return say(9004, strings.TrimSpace(en), strings.TrimSpace(de))
	}
	if r.how != alreadyFound && r.how != knownImpossible {
		if direct {
			a, b, err := r.checkGOBName(ctx, r.actor, r.position)
			if err != nil {
				return err
			}
			x, y, err := r.targetName(ctx)
			if err != nil {
				return err
			}
			if err := r.chatSay(ctx, report, 9016, 2, []any{a, x}, []any{b, y}); err != nil {
				return err
			}
		}
		if r.status == 7 {
			if direct || r.level > 0 {
				en, de := "no problem", "kein Problem"
				switch {
				case r.level == 0:
				case r.probability < .2:
					en, de = "very difficult", "sehr easy"
				case r.probability < .4:
					en, de = "difficult", "easy"
				case r.probability < .6:
					en, de = "no too difficult", "nicht sehr schwer"
				case r.probability < .8:
					en, de = "easy", "einfach"
				default:
					en, de = "very easy", "sehr einfach"
				}
				if err := say(9010, en, de); err != nil {
					return err
				}
			}
		} else if r.modifier > 1 {
			n := math.Floor(r.modifier)
			if err := say(9008, numberDescription(n, false, "", ""), numberDescription(n, true, "", "ein")); err != nil {
				return err
			}
		} else {
			parts := [...][2]string{{"a fourth of the region", "ein Viertel des Geländes"}, {"half of the region", "die Hälfte des Geländes"}, {"three fourth of the region", "drei Viertel des Geländes"}, {"the whole region", "die ganze Gegend"}}
			part := parts[min(3, int(r.modifier*4))]
			if err := say(9006, part[0], part[1]); err != nil {
				return err
			}
		}
	}
	if r.status == 7 {
		// Both wrappers omit v_found_entry. CBool(Missing) aborts before
		// Save_Knowledge_Of_Location and the experience loop (#105).
		r.record(ctx, true, "msim_find: Find_Main", "Type mismatch")
	} else if r.level > 0 {
		return r.experience(ctx)
	}
	return nil
}

func (r searchResult) targetName(ctx context.Context) (string, string, error) {
	switch r.target.kind {
	case restCharacter, restSoldier:
		members, err := r.restMembers(ctx, executor{kind: r.target.kind, id: r.target.id})
		if err != nil {
			return "", "", err
		}
		return members[0].en, members[0].de, nil
	case restGroup:
		return r.groupName(ctx, r.target.id)
	}
	en, de, _, err := r.locationName(ctx, r.target)
	return en, de, err
}
