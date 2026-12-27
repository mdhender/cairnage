// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"math"
)

// Game object types from mstd_global_constants:54–80.
const (
	chatArea      = 4
	chatBuilding  = 5
	chatDungeon   = 8
	chatEstate    = 10
	chatHabitat   = 13
	chatMap       = 15
	chatNoGOB     = 0
	chatFindFound = 7
	chatFindFail  = 5
)

// chatPlace is a Game_Object. For dungeons x holds the level (id2).
type chatPlace struct{ kind, id, x, y int }

// Location_Of (mstd_game_object), using the soul of a separated character.
// A map's parent (its plane) ends every walk, so it returns no object.
func (s *simulation) chatLocationOf(ctx context.Context, g chatPlace) (chatPlace, error) {
	var query string
	switch g.kind {
	case restCharacter:
		query = `SELECT iif(db_separated_soul,fi_soul_map,fi_body_map),iif(db_separated_soul,fi_soul_x_coord,fi_body_x_coord),
 iif(db_separated_soul,fi_soul_y_coord,fi_body_y_coord),iif(db_separated_soul,fi_soul_in_habitation,fi_habitation),
 iif(db_separated_soul,fi_soul_in_building,fi_building),iif(db_separated_soul,fi_soul_in_dungeon,fi_dungeon),
 iif(db_separated_soul,fi_soul_in_dungeon_level,fi_dungeon_level),iif(db_separated_soul,fi_soul_in_group,fi_group),0,0
 FROM tkey_character WHERE id_character=?`
	case restGroup:
		query = `SELECT fi_map,fi_x_coord,fi_y_coord,fi_habitation,fi_building,fi_dungeon,fi_dungeon_level,0,0,fi_parent_group FROM tkey_group WHERE id_group=?`
	case chatBuilding:
		query = `SELECT fi_map,fi_x_coord,fi_y_coord,fi_habitation,0,0,0,0,fi_estate,0 FROM tkey_building WHERE id_building=?`
	case chatDungeon:
		query = `SELECT fi_map,fi_x_coord,fi_y_coord,fi_habitation,fi_building,0,0,0,0,0 FROM tkey_dungeon WHERE id_dungeon=?`
	case chatEstate:
		query = `SELECT fi_map,fi_x_coord,fi_y_coord,0,0,0,0,0,0,0 FROM tkey_estate WHERE id_estate=?`
	case chatHabitat:
		query = `SELECT fi_map,fi_x_coord,fi_y_coord,0,0,0,0,0,0,0 FROM tkey_habitation WHERE id_habitation=?`
	case chatArea:
		return chatPlace{kind: chatMap, id: g.id}, nil
	default:
		return chatPlace{}, nil
	}
	var m, x, y, town, building, dungeon, level, group, estate, parent sql.NullInt64
	err := s.db.QueryRowContext(ctx, query, g.id).Scan(&m, &x, &y, &town, &building, &dungeon, &level, &group, &estate, &parent)
	if errors.Is(err, sql.ErrNoRows) {
		return chatPlace{}, nil
	}
	if err != nil {
		return chatPlace{}, err
	}
	// Groups check their parent first; characters check their group last.
	switch {
	case parent.Int64 > 0:
		return chatPlace{kind: restGroup, id: int(parent.Int64)}, nil
	case m.Int64 > 0:
		return chatPlace{kind: chatArea, id: int(m.Int64), x: int(x.Int64), y: int(y.Int64)}, nil
	case town.Int64 > 0:
		return chatPlace{kind: chatHabitat, id: int(town.Int64)}, nil
	case building.Int64 > 0:
		return chatPlace{kind: chatBuilding, id: int(building.Int64)}, nil
	case dungeon.Int64 > 0:
		return chatPlace{kind: chatDungeon, id: int(dungeon.Int64), x: int(level.Int64)}, nil
	case group.Int64 > 0:
		return chatPlace{kind: restGroup, id: int(group.Int64)}, nil
	case estate.Int64 > 0:
		return chatPlace{kind: chatEstate, id: int(estate.Int64)}, nil
	}
	return chatPlace{}, nil
}

func chatPhysical(kind int) bool {
	return kind == chatArea || kind == chatHabitat || kind == chatBuilding || kind == chatDungeon
}

// Physical_Location_Of(gob, True) (mstd_game_object:1106) and
// Location_Of_Until (:1039): start at the location and stop at a map.
func (s *simulation) chatPhysicalOf(ctx context.Context, g chatPlace) (chatPlace, error) {
	loc, err := s.chatLocationOf(ctx, g)
	for err == nil && !chatPhysical(loc.kind) && loc.kind != chatMap && loc.kind != chatNoGOB {
		loc, err = s.chatLocationOf(ctx, loc)
	}
	return loc, err
}

// chatFind is what Find_Main (msim_find:897) does for a character target.
type chatFind struct {
	status      int    // 7 found, 5 not found
	all         bool   // d_days = 0 instead of the five-minute trivial charge
	region      bool   // add "searched the whole region" (cl_TEXT_DIDNT_FOUND_THOUGH_SEARCH_PARTS_OF_IT)
	unsupported string // a search with a positive challenge level
}

// Find_Main for CHAT's call from Check_Same_Physical_Location
// (mstd_character_actions_check:880) with all b_search_inside_* False.
// Only cases decided without the searching skill, search time and luck
// rolls are ported. Positive challenge levels are reported as unsupported.
func (s *simulation) chatFindTarget(ctx context.Context, actor, target chatPerson, position int) (chatFind, error) {
	phys, err := s.chatPhysicalOf(ctx, chatPlace{kind: restCharacter, id: actor.id})
	if err != nil {
		return chatFind{}, err
	}
	// Check_Trivial_Cases (msim_find:231). The searcher is never inside
	// spirit space here: Check_Constellation_Of_Spheres stopped first.
	spirit, err := s.restSpirit(ctx, target.exec, 0)
	if err != nil {
		return chatFind{}, err
	}
	if spirit {
		return chatFind{status: chatFindFail}, nil // ci_SIMPLE_CASE_KNOWN_IMPOSSIBLE
	}
	if position != 0 && position == target.position {
		return chatFind{status: chatFindFound}, nil // ci_SIMPLE_CASE_FOUND
	}
	reached, err := s.chatReaches(ctx, chatPlace{kind: restCharacter, id: target.id}, phys)
	if err != nil {
		return chatFind{}, err
	}
	level, known, err := s.chatChallenge(ctx, actor, position, chatPlace{kind: restCharacter, id: target.id}, phys)
	if err != nil {
		return chatFind{}, err
	}
	if target.imprisoned {
		level++ // cd_AMOUNT_OF_HIDDENESS_ADDED_BY_IMPRISONMENT
	}
	if !known || level > 0 {
		return chatFind{unsupported: "hidden"}, nil
	}
	if !reached {
		// ci_SIMPLE_CASE_IMPOSSIBLE with no hiddenness: d_time_modifier stays 1.
		return chatFind{status: chatFindFail, all: true, region: true}, nil
	}
	return chatFind{status: chatFindFound}, nil
}

// The last loop of Check_Trivial_Cases (msim_find:356–383): climb from the
// sought object to the searcher's physical location without entering
// habitations, dungeons or buildings.
func (s *simulation) chatReaches(ctx context.Context, sought, phys chatPlace) (bool, error) {
	loc := sought
	for {
		var err error
		if loc, err = s.chatLocationOf(ctx, loc); err != nil {
			return false, err
		}
		switch {
		case loc == phys:
			return true, nil
		case loc.kind == chatMap || loc.kind == chatHabitat || loc.kind == chatDungeon || loc.kind == chatBuilding:
			return false, nil
		case loc.kind == chatNoGOB:
			// Location_Of returns no object forever; the VBA loop never ends.
			panic("Check_Trivial_Cases: location chain without a map")
		}
	}
}

// Get_Challenge_level (msim_find:662) for the objects between the target
// and the searcher's physical location. known is false when Hiddeness_Of
// might be positive; a value only proven nonpositive is returned as zero.
func (s *simulation) chatChallenge(ctx context.Context, actor chatPerson, position int, sought, phys chatPlace) (float64, bool, error) {
	if sought == phys || sought.kind == chatMap || sought.kind == chatNoGOB {
		return 0, true, nil
	}
	sub, err := s.chatLocationOf(ctx, sought)
	if err != nil {
		return 0, false, err
	}
	var level float64
	known := true
	switch sought.kind {
	case chatHabitat, chatBuilding, chatDungeon:
		// Trivial cases for places use trel_character_knows_hidden_place,
		// stories and Game_Position_Of for places, which are not ported.
		// They only matter if the place is hidden at all.
		var h float64
		table := map[int]string{chatHabitat: "habitation", chatBuilding: "building", chatDungeon: "dungeon"}[sought.kind]
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(dn_hiddeness),0) FROM tkey_`+table+` WHERE id_`+table+`=?`, sought.id).Scan(&h)
		if err != nil {
			return 0, false, err
		}
		known = h <= 0
	case restCharacter, restGroup:
		found := actor.loc == sought
		if !found && position != 0 {
			owner, err := s.restOwner(ctx, executor{kind: sought.kind, id: sought.id})
			if err != nil {
				return 0, false, err
			}
			found = owner == position
		}
		reached, err := s.chatReaches(ctx, sought, phys)
		if err != nil {
			return 0, false, err
		}
		if !found && reached { // ci_SIMPLE_CASE_NOT_GIVEN
			level, known, err = s.chatHiddenness(ctx, sought)
			if err != nil {
				return 0, false, err
			}
		}
	}
	// Areas reach the map and estates cannot hide: both contribute zero.
	rest, ok, err := s.chatChallenge(ctx, actor, position, sub, phys)
	if err != nil {
		return 0, false, err
	}
	if sub.kind == restGroup {
		level = max(level, rest)
	} else {
		level += rest
	}
	return level, known && ok, nil
}

// Hiddeness_Of (msim_find:1225) for characters and groups. Without
// applying stealth or incognito travel, every member's hiding value is at
// most the (nonpositive) possessions bonus, so the result is not positive.
func (s *simulation) chatHiddenness(ctx context.Context, g chatPlace) (float64, bool, error) {
	if g.kind == restCharacter {
		var imprisoned, incognito bool
		var stealth float64
		err := s.db.QueryRowContext(ctx, `SELECT c.db_imprisoned,c.db_traveling_incognito,max(coalesce(c.dn_applying_stealth,0),coalesce(g.dn_applying_stealth,0),coalesce(p.dn_applying_stealth,0))
 FROM tkey_character c LEFT JOIN tkey_group g ON g.id_group=iif(c.db_separated_soul,c.fi_soul_in_group,c.fi_group) LEFT JOIN tkey_group p ON p.id_group=g.fi_parent_group
 WHERE c.id_character=?`, g.id).Scan(&imprisoned, &incognito, &stealth)
		if err != nil {
			return 0, false, err
		}
		// Hiddeness_Of_GOL skips imprisoned characters entirely: exactly zero.
		return 0, imprisoned || stealth <= 0 && !incognito, nil
	}
	var size, parent int
	var stealth, cache float64
	var incognito bool
	err := s.db.QueryRowContext(ctx, `WITH members AS (SELECT id_group FROM tkey_group WHERE id_group=?1 OR fi_parent_group=?1)
 SELECT (SELECT count(*) FROM tkey_character WHERE fi_soul_in_group IN members)+(SELECT coalesce(sum(dl_amount),0) FROM tkey_soldier_unit WHERE fi_group IN members),
 coalesce(g.fi_parent_group,0),max(coalesce(g.dn_applying_stealth,0),coalesce(p.dn_applying_stealth,0)),coalesce(g.dn_hiddeness_as_cache,0),
 EXISTS(SELECT 1 FROM tkey_character WHERE fi_soul_in_group IN members AND db_traveling_incognito AND NOT db_imprisoned)
 FROM tkey_group g LEFT JOIN tkey_group p ON p.id_group=g.fi_parent_group WHERE g.id_group=?1`, g.id).Scan(&size, &parent, &stealth, &cache, &incognito)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, true, nil
	}
	if err != nil {
		return 0, false, err
	}
	level, known := 0., stealth <= 0 && !incognito
	if size == 0 {
		level, known = max(0, cache), true // the group is only a cache
	}
	if parent != 0 {
		up, ok, err := s.chatHiddenness(ctx, chatPlace{kind: restGroup, id: parent})
		if err != nil {
			return 0, false, err
		}
		level, known = max(level, up), known && ok
	}
	return level, known, nil
}

type chatSubareaLocation struct {
	axis  int
	point float64
	fleet bool
}

// Subarea_Location_In (mstd_terrain_and_area:817) for a character, using
// the group it travels in. Other locations use Subarea_Center.
func (s *simulation) chatSubarea(ctx context.Context, g chatPlace) (chatSubareaLocation, error) {
	loc, err := s.chatLocationOf(ctx, g)
	if err != nil || loc.kind != chatArea && loc.kind != chatNoGOB {
		if err == nil && (loc.kind == restCharacter || loc.kind == restGroup) {
			return s.chatSubarea(ctx, loc)
		}
		return chatSubareaLocation{axis: 1}, err
	}
	query := `SELECT coalesce(iif(db_separated_soul,dy_soul_half_axis,dy_half_axis),0),coalesce(iif(db_separated_soul,dd_soul_traverse_point,dd_traverse_point),0),db_is_fleet FROM tkey_character WHERE id_character=?`
	if g.kind == restGroup {
		query = `SELECT coalesce(dy_half_axis,0),coalesce(dd_traverse_point,0),db_is_fleet FROM tkey_group WHERE id_group=?`
	}
	var sal chatSubareaLocation
	err = s.db.QueryRowContext(ctx, query, g.id).Scan(&sal.axis, &sal.point, &sal.fleet)
	return sal, err
}

// Is_Same_Subarea_Location (mstd_terrain_and_area) off the edge, with
// gcd_NEGLIGIBLE_TRAVERSE_POINT_DISTANCE. An invalid half axis or traverse
// point compares unequal.
func chatSameSubarea(a, b chatSubareaLocation) bool {
	const near = .001
	for _, p := range []chatSubareaLocation{a, b} {
		if p.axis < 1 || p.axis > 8 || p.point < 0 || p.point > 1 {
			return false
		}
	}
	if a.point <= near && b.point <= near {
		return true
	}
	return a.axis == b.axis && math.Abs(a.point-b.point) <= near
}

// Understand_Others_Level_GOL (mstd_game_object) for two characters, with
// Understand_Language_Level and Knowing_A_Related_Language (mstd_language:146)
// for speech. Ties keep the lowest language ID.
func (s *simulation) chatUnderstanding(ctx context.Context, actor, target chatPerson) (float64, error) {
	if actor.imprisoned || actor.hospitalized {
		return 0, nil // Check_For_Ableness removes the only listener
	}
	rows, err := s.db.QueryContext(ctx, `WITH known(c,l,f) AS (SELECT fi_character,fi_language,iif(db_fluent,1,.8) FROM trel_character_x_language WHERE NOT db_momentarily_forgotten),
 level(c,l,v) AS (SELECT k.c,k.l,k.f FROM known k
  UNION ALL SELECT k.c,t.fi_parent_language,k.f*t.dn_similarity_percentage FROM known k JOIN trel_language_tree t ON t.fi_language=k.l
  UNION ALL SELECT k.c,t.fi_language,k.f*t.dn_similarity_percentage FROM known k JOIN trel_language_tree t ON t.fi_parent_language=k.l
  UNION ALL SELECT k.c,u.fi_language,k.f*t.dn_similarity_percentage*u.dn_similarity_percentage FROM known k
   JOIN trel_language_tree t ON t.fi_language=k.l JOIN trel_language_tree u ON u.fi_parent_language=t.fi_parent_language),
 best(c,l,v) AS (SELECT c,l,iif(EXISTS(SELECT 1 FROM known WHERE known.c=level.c AND known.l=level.l),
  (SELECT f FROM known WHERE known.c=level.c AND known.l=level.l),max(v)) FROM level GROUP BY c,l)
 SELECT coalesce(a.v,0)*coalesce(b.v,0) FROM tkey_language
 LEFT JOIN best a ON a.c=?1 AND a.l=id_language LEFT JOIN best b ON b.c=?2 AND b.l=id_language
 WHERE id_language>0 ORDER BY id_language`, actor.id, target.id)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	best := 0.
	for rows.Next() {
		var v float64
		if err := rows.Scan(&v); err != nil {
			return 0, err
		}
		best = max(best, v)
	}
	return best, rows.Err()
}
