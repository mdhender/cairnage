// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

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
