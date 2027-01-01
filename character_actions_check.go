// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
)

// Check_Condition_OK conditions (mstd_character_actions_check:226) for the
// sphere checks, and the Check_Position and Check_Groups comparisons.
const (
	ensureAny       = 0
	ensureTrue      = 1 // gci_CHECK_MUST_BE_TRUE
	ensureFalse     = 2 // gci_CHECK_MUST_BE_FALSE
	ensureSame      = 3 // gci_CHECK_MUST_BE_SAME_AS_OTHER
	ensureDifferent = 2 // gci_CHECK_DIFFERENT_GAME_POSITION, gci_CHECK_DIFFERENT_GROUP
)

// ensureStates are the Check_All_Parameters states that must be false
// (gci_CHECK_MUST_BE_FALSE); the others don't matter. spirit and body are
// the Check_Constellation_Of_Spheres conditions.
type ensureStates struct {
	imprisoned, hospitalized, dead, enslaved, traveling bool
	spirit, body                                        int
}

// ensureCall holds the arguments of one Ensure_Correct_Action_Parameters
// call that the wrapper doesn't already decide. The acting object has an
// allowed type and exists.
type ensureCall struct {
	acting, target ensureStates
	// hasTarget means the call passes allowed target types.
	hasTarget bool
	targetGOB gameObject
	// targetKinds are the allowed target types; nil allows characters,
	// groups, buildings and habitations.
	targetKinds []int
	emptyGroup  bool // the acting group may not be empty
	age, able   float64
	// positions and groups compare the acting object with the target.
	positions, groups int
	// mayMatch is b_acting_and_target_must_differ=False.
	mayMatch bool
	// find leaves b_call_find_routine at its default without a hiddeness.
	find bool
	desc [2]string
}

// Ensure_Correct_Action_Parameters (mstd_character_actions_check:1164). Each
// failure adds its text; the first also adds the leading sentence (text 90).
// Groups pass the status checks (#40).
func (s *simulation) ensureAction(ctx context.Context, o executionOrder, r *orderResult, people []restMember, c ensureCall) (bool, error) {
	actor := gameObject{kind: r.actor.kind, id: r.actor.id}
	execEn, execDe, err := s.checkGOBName(ctx, actor, o.position)
	if err != nil {
		return false, err
	}
	targetEn, targetDe := "something", "etwas"
	var found [2]string // Check_GOB_OK's combined error text
	var targetPeople []restMember
	if c.hasTarget {
		t := c.targetGOB
		if t.kind == gobNone {
			date, datum, err := s.restDate(ctx)
			if err != nil {
				return false, err
			}
			found[0], found[1] = s.filledText(ctx, 2204, []any{date}, []any{datum})
		} else {
			if targetEn, targetDe, err = s.checkGOBName(ctx, t, o.position); err != nil {
				return false, err
			}
			kinds := c.targetKinds
			if kinds == nil {
				kinds = []int{restCharacter, restGroup, gobBuilding, gobHabitation}
			}
			table := map[int]string{restCharacter: "character", restGroup: "group", gobBuilding: "building", gobHabitation: "habitation",
				gobDungeon: "dungeon", gobEstate: "estate"}[t.kind]
			// Check_GOB_OK rejects a type that isn't allowed like a
			// missing object.
			exists := false
			if table != "" && slices.Contains(kinds, t.kind) {
				if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_`+table+` WHERE id_`+table+`=?)`, t.id).Scan(&exists); err != nil {
					return false, err
				}
			}
			if !exists {
				found[0], found[1] = s.filledText(ctx, 1929, []any{targetEn}, []any{targetDe})
			} else if t.kind == restCharacter || t.kind == restGroup {
				if targetPeople, err = s.restMembers(ctx, executor{kind: t.kind, id: t.id}); err != nil {
					return false, err
				}
			}
		}
	}
	location, err := s.physicalLocationOf(ctx, actor, true)
	if err != nil {
		return false, err
	}
	placeEn, placeDe := "somewhere", "irgendwo"
	if location.kind != gobNone {
		if placeEn, placeDe, _, err = s.locationName(ctx, location); err != nil {
			return false, err
		}
	}
	ok := true
	lead := false
	add := func(en, de string) error {
		ok = false
		if !lead {
			lead = true
			leadEn, leadDe, err := s.leadingSentence(ctx, o, location, [2]string{execEn, execDe}, [2]string{targetEn, targetDe}, [2]string{placeEn, placeDe}, c.desc)
			if err != nil {
				return err
			}
			if err := s.orderText(ctx, o, r, 90, leadEn, leadDe); err != nil {
				return err
			}
		}
		if en == "" && de == "" {
			return nil
		}
		return s.actionFeedback(ctx, o, r, en, de)
	}
	if found != [2]string{} {
		return false, add(found[0], found[1])
	}
	if err := s.restLink(ctx, o, r, true); err != nil {
		return false, err
	}
	if c.hasTarget && !c.mayMatch && c.targetGOB.kind == actor.kind && c.targetGOB.id == actor.id {
		if err := add(s.filledText(ctx, 8110, []any{execEn}, []any{execDe})); err != nil {
			return false, err
		}
	}
	// The wrapper only runs with time left, so Check_Available_Time passes.
	if c.emptyGroup && actor.kind == restGroup {
		size := 0
		for _, p := range people {
			size += p.amount
		}
		if size == 0 {
			if err := add(s.filledText(ctx, 2211, []any{execEn}, []any{execDe})); err != nil {
				return false, err
			}
		}
	}
	if c.hasTarget && c.targetGOB.kind != gobNone {
		if err := s.ensureSpheres(ctx, r.actor, c); err != nil {
			return false, err
		}
	}
	type party struct {
		g      gameObject
		people []restMember
		check  ensureStates
		en, de string
	}
	parties := []party{{actor, people, c.acting, execEn, execDe}}
	if c.hasTarget {
		parties = append(parties, party{c.targetGOB, targetPeople, c.target, targetEn, targetDe})
	}
	// Have_Minimum_Age and Have_Minimum_Ableness need one qualifying
	// character each.
	for _, check := range []struct {
		minimum float64
		text    int
	}{{c.age, 8187}, {c.able, 8185}} {
		if check.minimum <= 0 {
			continue
		}
		for _, p := range parties {
			if p.g.kind != restCharacter && p.g.kind != restGroup {
				continue
			}
			passed := false
			for _, m := range p.people {
				if m.kind != restCharacter {
					continue
				}
				var v float64
				if check.text == 8187 {
					v, err = s.standardAge(ctx, m.id)
				} else {
					v, err = s.currentAbleness(ctx, m.id, true, true)
				}
				if err != nil {
					return false, err
				}
				if v >= check.minimum {
					passed = true
					break
				}
			}
			if !passed {
				if err := add(s.filledText(ctx, check.text, []any{p.en}, []any{p.de})); err != nil {
					return false, err
				}
			}
		}
	}
	for _, st := range parties {
		if st.g.kind != restCharacter || len(st.people) == 0 {
			continue
		}
		var imprisoned bool
		if err := s.db.QueryRowContext(ctx, `SELECT db_imprisoned FROM tkey_character WHERE id_character=?`, st.g.id).Scan(&imprisoned); err != nil {
			return false, err
		}
		traveling := false
		if st.check.traveling {
			if traveling, err = s.marketTraveling(ctx, st.g.id); err != nil {
				return false, err
			}
		}
		p := st.people[0]
		// Check_All_Parameters keeps only the last failing text.
		text := 0
		for _, f := range []struct {
			on bool
			id int
		}{{st.check.imprisoned && imprisoned, 8190}, {st.check.hospitalized && p.hospital, 8204}, {st.check.dead && p.dead, 8182},
			{st.check.enslaved && p.slave, 8197}, {traveling, 2217}} {
			if f.on {
				text = f.id
			}
		}
		if text > 0 {
			if err := add(s.filledText(ctx, text, []any{st.en}, []any{st.de})); err != nil {
				return false, err
			}
		}
	}
	// Check_Position and Check_Groups (:980,1055).
	if c.positions == ensureDifferent {
		same := actor == c.targetGOB
		if !same {
			mine, err := s.restOwner(ctx, executor{kind: actor.kind, id: actor.id})
			if err != nil {
				return false, err
			}
			theirs, err := s.restOwner(ctx, executor{kind: c.targetGOB.kind, id: c.targetGOB.id})
			if err != nil {
				return false, err
			}
			same = mine != 0 && mine == theirs
		}
		if same {
			if err := add(s.filledText(ctx, 8160, []any{execEn, targetEn}, []any{execDe, targetDe})); err != nil {
				return false, err
			}
		}
	}
	isParty := func(k int) bool { return k == restCharacter || k == restGroup }
	if c.groups == ensureDifferent && isParty(actor.kind) && isParty(c.targetGOB.kind) {
		// Belongs_To_Same_Parent_Group treats both IDs as characters.
		mine, err := s.parentGroupOf(ctx, actor.id)
		if err != nil {
			return false, err
		}
		theirs, err := s.parentGroupOf(ctx, c.targetGOB.id)
		if err != nil {
			return false, err
		}
		if mine != 0 && mine == theirs {
			if err := add(s.filledText(ctx, 8162, []any{execEn, targetEn}, []any{execDe, targetDe})); err != nil {
				return false, err
			}
		}
	}
	if ok && c.find && c.hasTarget && c.targetGOB.kind != gobNone {
		// Check_Same_Physical_Location converts the missing hiddeness and
		// fails with an empty text (#95).
		s.record(ctx, true, "mstd_character_actions_check: Check_Same_Physical_Location", "Type mismatch")
		return false, add("", "")
	}
	return ok, nil
}

// Check_Constellation_Of_Spheres (mstd_character_actions_check:479). Every
// failure reaches a Stop. The target's spirit space is the acting object's
// (#123), and the target's body condition tests the acting body (#108).
func (s *simulation) ensureSpheres(ctx context.Context, a executor, c ensureCall) error {
	act, tgt := c.acting, c.target
	if act.spirit == ensureAny && tgt.spirit == ensureAny && act.body == ensureAny && tgt.body == ensureAny {
		return nil
	}
	var separated, materializing, illusion bool
	if a.kind == restCharacter {
		err := s.db.QueryRowContext(ctx, `SELECT db_separated_soul,db_soul_materializing,db_illusion FROM tkey_character WHERE id_character=?`, a.id).Scan(&separated, &materializing, &illusion)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	var actSpirit, tgtSpirit bool
	if act.spirit != ensureAny || tgt.spirit == ensureSame || tgt.spirit != ensureAny || act.spirit == ensureSame {
		spirit, err := s.restSpirit(ctx, a, a.id)
		if err != nil {
			return err
		}
		if act.spirit != ensureAny || tgt.spirit == ensureSame {
			actSpirit = spirit
		}
		if tgt.spirit != ensureAny || act.spirit == ensureSame {
			tgtSpirit = spirit && !(c.targetGOB.kind == restCharacter && materializing)
		}
	}
	condition := func(check int, value, other bool) bool {
		switch check {
		case ensureTrue:
			return value
		case ensureFalse:
			return !value
		case ensureSame:
			return value == other
		}
		return true
	}
	if !condition(act.spirit, actSpirit, tgtSpirit) || !condition(tgt.spirit, tgtSpirit, actSpirit) {
		panic("Check_Constellation_Of_Spheres: spirit space") // #39
	}
	if act.body == ensureAny && tgt.body == ensureAny {
		return nil
	}
	actBody, tgtBody := true, true
	if act.body != ensureAny {
		actBody = !actSpirit && (a.kind != restCharacter || (!separated || materializing) && !illusion)
	}
	if tgt.body != ensureAny {
		tgtBody = !tgtSpirit
		if c.targetGOB.kind == restCharacter && tgtBody {
			err := s.db.QueryRowContext(ctx, `SELECT (NOT db_separated_soul OR db_soul_materializing) AND NOT db_illusion FROM tkey_character WHERE id_character=?`, c.targetGOB.id).Scan(&tgtBody)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
	}
	if !condition(act.body, actBody, tgtBody) || !condition(tgt.body, actBody, tgtBody) {
		panic("Check_Constellation_Of_Spheres: no material body")
	}
	return nil
}

// Parent_Group_Of (mstd_game_object:7188): the outermost group around the
// character, or zero.
func (s *simulation) parentGroupOf(ctx context.Context, id int) (int, error) {
	g := gameObject{kind: restCharacter, id: id}
	seen := map[gameObject]bool{}
	for {
		next, err := s.locationOf(ctx, g)
		if err != nil || next.kind != restGroup {
			if g.kind == restGroup {
				return g.id, err
			}
			return 0, err
		}
		locationCycle(seen, next)
		g = next
	}
}

// The naming part of Check_GOB_OK (mstd_character_actions_check:314).
// A missing object, or a character, group or building of another
// position, becomes "this <type>". Building ownership uses the cached
// cf_ordering_game_position instead of a fresh Game_Position_Of.
func (s *simulation) checkGOBName(ctx context.Context, g gameObject, position int) (string, string, error) {
	var en, de sql.NullString
	var owner int
	var query string
	switch g.kind {
	case 4:
		query = `SELECT ds_map_name,ds_map_name_german,0 FROM tkey_map WHERE id_map=?`
	case restCharacter:
		query = `SELECT coalesce(nullif(cf_name_presented,''),concat(ds_first_name,' ',ds_family_name)),
 coalesce(nullif(cf_name_presented_german,''),concat(ds_first_name,' ',ds_family_name)),0 FROM tkey_character WHERE id_character=?`
	case 5:
		query = `SELECT ds_building_name,ds_building_name_german,coalesce(cf_ordering_game_position,0) FROM tkey_building WHERE id_building=?`
	case 8:
		query = `SELECT ds_dungeon_name,ds_dungeon_name_german,0 FROM tkey_dungeon WHERE id_dungeon=?`
	case gobEstate:
		query = `SELECT ds_estate_name,ds_estate_name,0 FROM tkey_estate WHERE id_estate=?`
	case restGroup:
		query = `SELECT ds_group_name,ds_group_name_german,0 FROM tkey_group WHERE id_group=?`
	case 13:
		query = `SELECT ds_habitation_name,ds_habitation_name,0 FROM tkey_habitation WHERE id_habitation=?`
	}
	exists := false
	if query != "" {
		err := s.db.QueryRowContext(ctx, query, g.id).Scan(&en, &de, &owner)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", "", err
		}
		exists = err == nil
	}
	if exists && (g.kind == restCharacter || g.kind == restGroup) {
		var err error
		if owner, err = s.restOwner(ctx, executor{kind: g.kind, id: g.id}); err != nil {
			return "", "", err
		}
	}
	if !exists || (g.kind == restCharacter || g.kind == restGroup || g.kind == 5) && owner != position {
		var thing, sache string
		var gender int
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_game_object_name,'thing'),coalesce(ds_game_object_name_german,'Sache'),coalesce(fi_name_gender_german,1)
 FROM tfix_game_object WHERE id_game_object=?`, g.kind).Scan(&thing, &sache, &gender)
		if errors.Is(err, sql.ErrNoRows) {
			thing, sache, gender = "thing", "Sache", 1
		} else if err != nil {
			return "", "", err
		}
		// Demonstrative_Pronoun, nominative singular (mstd_grammar:178).
		return "this " + thing, map[int]string{1: "diese", 2: "dieser", 3: "dieses"}[gender] + " " + sache, nil
	}
	if g.kind == 4 {
		// Area_Name with the map name (mstd_terrain_and_area:1368).
		coords := fmt.Sprintf(" (%d/%d)", g.id2, g.id3)
		return en.String + coords, de.String + coords, nil
	}
	return en.String, de.String, nil
}
