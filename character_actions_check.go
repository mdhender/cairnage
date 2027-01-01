// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ensureStates are the Check_All_Parameters states that must be false
// (gci_CHECK_MUST_BE_FALSE); the others don't matter.
type ensureStates struct {
	imprisoned, hospitalized, dead, enslaved, traveling bool
}

// ensureCall holds the arguments of one Ensure_Correct_Action_Parameters
// call that the wrapper doesn't already decide. The acting object has an
// allowed type and exists.
type ensureCall struct {
	acting, target ensureStates
	// hasTarget means the call passes allowed target types.
	hasTarget  bool
	targetGOB  gameObject
	emptyGroup bool // the acting group may not be empty
	age, able  float64
	// find leaves b_call_find_routine at its default without a hiddeness.
	find bool
	desc [2]string
}

// Ensure_Correct_Action_Parameters (mstd_character_actions_check:1164) for
// SETC, ADTY and RDTY. Each failure adds its text; the first also adds the
// leading sentence (text 90). Groups pass the status checks (#40).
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
			table := map[int]string{restCharacter: "character", restGroup: "group", gobBuilding: "building", gobHabitation: "habitation"}[t.kind]
			// Areas and estates aren't allowed target types here, so
			// Check_GOB_OK rejects them like a missing object.
			exists := false
			if table != "" {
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
	if c.hasTarget && c.targetGOB.kind == actor.kind && c.targetGOB.id == actor.id {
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
		// Check_Constellation_Of_Spheres tests the acting object for the
		// target too (#123), so only a materializing character whose ID
		// is the acting object's can differ, and the source stops there.
		spirit, err := s.restSpirit(ctx, r.actor, r.actor.id)
		if err != nil {
			return false, err
		}
		if spirit && c.targetGOB.kind == restCharacter {
			var materializing bool
			if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(db_soul_materializing),0) FROM tkey_character WHERE id_character=?`, actor.id).Scan(&materializing); err != nil {
				return false, err
			}
			if materializing {
				panic("Check_Constellation_Of_Spheres: spirit space") // #39
			}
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
	if ok && c.find && c.hasTarget && c.targetGOB.kind != gobNone {
		// Check_Same_Physical_Location converts the missing hiddeness and
		// fails with an empty text (#95).
		s.record(ctx, true, "mstd_character_actions_check: Check_Same_Physical_Location", "Type mismatch")
		return false, add("", "")
	}
	return ok, nil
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
