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

// Game object types from mstd_global_constants:54–84. Characters, groups
// and soldier units use restCharacter, restGroup and restSoldier.
const (
	gobNone       = 0
	gobArea       = 4 // id map, id2 x, id3 y
	gobBuilding   = 5
	gobDungeon    = 8 // id2 level
	gobDuty       = 9
	gobEstate     = 10
	gobHabitation = 13
	gobMap        = 15
	gobPlane      = 18
)

// gameObject is the VBA Game_Object.
type gameObject struct{ kind, id, id2, id3 int }

// Location_Of (mstd_game_object:797) with b_use_character_soul: a character
// with a separated soul is where the soul is. A missing record or a
// record without a location gives no object; the warnings are omitted.
func (s *simulation) locationOf(ctx context.Context, g gameObject) (gameObject, error) {
	var query string
	switch g.kind {
	case restCharacter:
		query = `SELECT 0,iif(db_separated_soul,fi_soul_map,fi_body_map),iif(db_separated_soul,fi_soul_x_coord,fi_body_x_coord),
 iif(db_separated_soul,fi_soul_y_coord,fi_body_y_coord),iif(db_separated_soul,fi_soul_in_habitation,fi_habitation),
 iif(db_separated_soul,fi_soul_in_building,fi_building),iif(db_separated_soul,fi_soul_in_dungeon,fi_dungeon),
 iif(db_separated_soul,fi_soul_in_dungeon_level,fi_dungeon_level),iif(db_separated_soul,fi_soul_in_group,fi_group),0
 FROM tkey_character WHERE id_character=?`
	case restGroup:
		query = `SELECT fi_parent_group,fi_map,fi_x_coord,fi_y_coord,fi_habitation,fi_building,fi_dungeon,fi_dungeon_level,0,0 FROM tkey_group WHERE id_group=?`
	case gobBuilding:
		query = `SELECT 0,fi_map,fi_x_coord,fi_y_coord,fi_habitation,0,0,0,0,fi_estate FROM tkey_building WHERE id_building=?`
	case gobDungeon:
		query = `SELECT 0,fi_map,fi_x_coord,fi_y_coord,fi_habitation,fi_building,0,0,0,0 FROM tkey_dungeon WHERE id_dungeon=?`
	case gobEstate:
		query = `SELECT 0,fi_map,fi_x_coord,fi_y_coord,0,0,0,0,0,0 FROM tkey_estate WHERE id_estate=?`
	case gobHabitation:
		query = `SELECT 0,fi_map,fi_x_coord,fi_y_coord,0,0,0,0,0,0 FROM tkey_habitation WHERE id_habitation=?`
	case restSoldier:
		query = `SELECT 0,0,0,0,0,0,0,0,fi_group,0 FROM tkey_soldier_unit WHERE id_soldier_unit=?`
	case gobArea:
		if g.id > 0 {
			return gameObject{kind: gobMap, id: g.id}, nil
		}
		return gameObject{}, nil
	case gobMap:
		var plane sql.NullInt64
		err := s.db.QueryRowContext(ctx, `SELECT fi_plane FROM tkey_map WHERE id_map=?`, g.id).Scan(&plane)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return gameObject{}, err
		}
		if plane.Int64 > 0 {
			return gameObject{kind: gobPlane, id: int(plane.Int64)}, nil
		}
		return gameObject{}, nil
	default:
		return gameObject{}, nil
	}
	var parent, world, x, y, town, building, dungeon, level, group, estate sql.NullInt64
	err := s.db.QueryRowContext(ctx, query, g.id).Scan(&parent, &world, &x, &y, &town, &building, &dungeon, &level, &group, &estate)
	if errors.Is(err, sql.ErrNoRows) {
		return gameObject{}, nil
	}
	if err != nil {
		return gameObject{}, err
	}
	// Groups test their parent first; characters test their group last.
	switch {
	case parent.Int64 > 0:
		return gameObject{kind: restGroup, id: int(parent.Int64)}, nil
	case world.Int64 > 0:
		return gameObject{kind: gobArea, id: int(world.Int64), id2: int(x.Int64), id3: int(y.Int64)}, nil
	case town.Int64 > 0:
		return gameObject{kind: gobHabitation, id: int(town.Int64)}, nil
	case building.Int64 > 0:
		return gameObject{kind: gobBuilding, id: int(building.Int64)}, nil
	case dungeon.Int64 > 0:
		return gameObject{kind: gobDungeon, id: int(dungeon.Int64), id2: int(level.Int64)}, nil
	case group.Int64 > 0:
		return gameObject{kind: restGroup, id: int(group.Int64)}, nil
	case estate.Int64 > 0:
		return gameObject{kind: gobEstate, id: int(estate.Int64)}, nil
	}
	return gameObject{}, nil
}

// locationCycle stops on a parent group cycle, where the source loops
// forever (#102).
func locationCycle(seen map[gameObject]bool, g gameObject) {
	if seen[g] {
		panic("group location cycle")
	}
	seen[g] = true
}

// Location_Of_Until (mstd_game_object:1039) includes the start object and
// stops at a map, a plane or a missing location.
func (s *simulation) locationOfUntil(ctx context.Context, g gameObject, ends ...int) (gameObject, error) {
	if g.kind == gobNone || len(ends) == 0 || slices.Contains(ends, g.kind) {
		return g, nil
	}
	seen := map[gameObject]bool{}
	for g.kind != gobMap && g.kind != gobPlane {
		locationCycle(seen, g)
		next, err := s.locationOf(ctx, g)
		if err != nil || next.kind == gobNone || next == g || slices.Contains(ends, next.kind) {
			return next, err
		}
		g = next
	}
	return g, nil
}

// Location_Of_Until_Not (mstd_game_object:7262): climb from g while the
// location is one of kinds.
func (s *simulation) locationOfUntilNot(ctx context.Context, g gameObject, kinds ...int) (gameObject, error) {
	seen := map[gameObject]bool{}
	for {
		next, err := s.locationOf(ctx, g)
		if err != nil || !slices.Contains(kinds, next.kind) {
			return next, err
		}
		locationCycle(seen, next)
		g = next
	}
}

// Physical_Location_Of (mstd_game_object:1106) with b_ignore_estates. With
// recurse (b_at_least_one_recursion_level) the climb starts at the
// location of g.
func (s *simulation) physicalLocationOf(ctx context.Context, g gameObject, recurse bool) (gameObject, error) {
	if recurse {
		var err error
		if g, err = s.locationOf(ctx, g); err != nil {
			return gameObject{}, err
		}
	}
	return s.locationOfUntil(ctx, g, gobArea, gobHabitation, gobBuilding, gobDungeon)
}

// Name_Of (mstd_game_object:398) for the locations of user-error texts:
// Area_Name with the map name (mstd_terrain_and_area:1368), or the name of
// the building, dungeon, estate or habitation. named is false for a
// habitation without a name, where Name_Of would add the unported
// Habitation_Size_Description.
func (s *simulation) locationName(ctx context.Context, g gameObject) (en, de string, named bool, err error) {
	switch g.kind {
	case gobArea:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_map_name),''),coalesce(max(ds_map_name_german),'') FROM tkey_map WHERE id_map=?`, g.id).Scan(&en, &de)
		coords := fmt.Sprintf(" (%d/%d)", g.id2, g.id3)
		return en + coords, de + coords, true, err
	case gobHabitation:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_habitation_name),'') FROM tkey_habitation WHERE id_habitation=?`, g.id).Scan(&en)
		return en, en, en != "", err
	case gobEstate:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_estate_name),'') FROM tkey_estate WHERE id_estate=?`, g.id).Scan(&en)
		return en, en, true, err
	case gobBuilding:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_building_name),''),coalesce(max(ds_building_name_german),'') FROM tkey_building WHERE id_building=?`, g.id).Scan(&en, &de)
	case gobDungeon:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_dungeon_name),''),coalesce(max(ds_dungeon_name_german),'') FROM tkey_dungeon WHERE id_dungeon=?`, g.id).Scan(&en, &de)
	}
	return en, de, true, err
}
