// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (s *simulation) groupInDungeon(ctx context.Context, p gameObject) (bool, error) {
	at, err := s.locationOfUntil(ctx, p, gobDungeon)
	return at.kind == gobDungeon, err
}

// groupMaybeHidden reports whether Get_Challenge_level could be positive.
// Hiddeness_Of_GOL is only positive with applied stealth or an incognito
// member, since possessions only reduce it; an empty group hides as a
// cache. The port does not compute the search test itself (#103).
func (s *simulation) groupMaybeHidden(ctx context.Context, group int) (bool, error) {
	var hidden bool
	err := s.db.QueryRowContext(ctx, `WITH RECURSIVE up(id,depth) AS (SELECT ?1,0 UNION SELECT fi_parent_group,depth+1 FROM tkey_group JOIN up ON id_group=id WHERE fi_parent_group>0 AND depth<64),
 tree(id,depth) AS (SELECT id,0 FROM (SELECT id FROM up ORDER BY depth DESC LIMIT 1)
 UNION SELECT id_group,depth+1 FROM tkey_group JOIN tree ON fi_parent_group=tree.id WHERE depth<64)
 SELECT EXISTS(SELECT 1 FROM tkey_group g WHERE id_group IN (SELECT id FROM tree) AND (coalesce(dn_applying_stealth,0)>0 OR coalesce(dn_hiddeness_as_cache,0)>0
 AND NOT EXISTS(SELECT 1 FROM tkey_character c JOIN tkey_group s ON c.fi_soul_in_group=s.id_group WHERE s.id_group=g.id_group OR s.fi_parent_group=g.id_group)
 AND coalesce((SELECT sum(dl_amount) FROM tkey_soldier_unit u JOIN tkey_group s ON u.fi_group=s.id_group WHERE s.id_group=g.id_group OR s.fi_parent_group=g.id_group),0)=0))
 OR EXISTS(SELECT 1 FROM tkey_character WHERE (fi_soul_in_group IN (SELECT id FROM tree) OR fi_group IN (SELECT id FROM tree)) AND db_traveling_incognito AND NOT db_imprisoned)`, group).Scan(&hidden)
	return hidden, err
}

// Group_Inside_Spirit_Space through the shared Is_GOB_Available check.
func (s *simulation) groupInSpiritSpace(ctx context.Context, group int) (bool, error) {
	a := executor{kind: restGroup, id: group}
	outer, err := s.restArea(ctx, &a)
	if err != nil {
		return false, err
	}
	return s.restSpirit(ctx, a, outer)
}

// Belongs_to_Same_Game_Position (mstd_game_object:3418).
func (s *simulation) groupSamePosition(ctx context.Context, a, b gameObject) (bool, error) {
	if a == b {
		return true, nil
	}
	first, err := s.restOwner(ctx, executor{kind: a.kind, id: a.id})
	if err != nil {
		return false, err
	}
	second, err := s.restOwner(ctx, executor{kind: b.kind, id: b.id})
	return first != 0 && first == second, err
}

// Group_Size_Alt (mstd_group:229): souls and soldiers.
func (s *simulation) groupSizeAlt(ctx context.Context, group int, subgroups bool) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM tkey_character JOIN tkey_group ON fi_soul_in_group=id_group WHERE id_group=?1 OR ?2 AND fi_parent_group=?1)
 + coalesce((SELECT sum(dl_amount) FROM tkey_soldier_unit JOIN tkey_group ON fi_group=id_group WHERE id_group=?1 OR ?2 AND fi_parent_group=?1),0)`, group, subgroups).Scan(&n)
	return n, err
}

// GOB_by_Name restricted to gci_GROUP. Without a type prefix the group
// letters are added, so a number names a group, not a character.
func (s *simulation) groupLookup(ctx context.Context, o executionOrder, name string) (int, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, nil
	}
	if !strings.Contains(name, "#") {
		var letters string
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_input_letters),'') FROM tfix_game_object WHERE id_game_object=12`).Scan(&letters)
		if err != nil {
			return 0, err
		}
		name = letters + "#" + name
	}
	// REST accepts groups, so Search_GOB_By_Name considers them.
	a, err := s.lookupActor(ctx, executionOrder{code: "REST", position: o.position}, []argument{{text: name}})
	if err != nil || a.kind != restGroup {
		return 0, err
	}
	return a.id, nil
}

// Get_Free_GOB_Id (morg_generate_game_data:485) for groups, with
// Conflict_With_Player_Object_ID for original databases.
func (s *simulation) groupFreeID(ctx context.Context) (int, error) {
	var start int
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(dl_group_creation_start_id),0) FROM tkey_Mystic_Realms_game WHERE id_game=?`, s.game).Scan(&start)
	if err != nil {
		return 0, err
	}
	if start <= 0 {
		start = 1 // cl_GET_FREE_GOB_DEFAULT_START_ID
	}
	taken := func(id int, conflict bool) (bool, error) {
		var used bool
		err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_group WHERE id_group=?1) OR ?2 AND EXISTS(SELECT 1 FROM tfix_database_parameters p
 JOIN trel_Mystic_Realms_module_in_scenario m ON m.fi_scenario=p.fi_scenario JOIN trel_remap_id_group r ON r.fi_game=m.fi_game
 WHERE p.ds_database_name LIKE '%orig%' AND r.fi_group_original=?1)`, id, conflict).Scan(&used)
		return used, err
	}
	attempts := 0
	for attempts <= 100 {
		var id int
		for {
			id = int(s.random.Float64()*30000 + float64(start))
			attempts++
			used, err := taken(id, false)
			if err != nil {
				return 0, err
			}
			if !used || attempts > 100 {
				break
			}
		}
		if attempts > 100 {
			break
		}
		conflict, err := taken(id, true)
		if err != nil || !conflict {
			return id, err
		}
	}
	s.record(ctx, true, "morg_generate_game_data: Get_Free_GOB_Id", fmt.Sprintf("Exceeded maximum number of random find attempts for a group (start=%d, distance=30000, max. attempts=100), now getting first free id.", start))
	for id := start; ; id++ {
		used, err := taken(id, true)
		if err != nil || !used {
			return id, err
		}
	}
}

// Add_Character_To_Group (mstd_group:1347). A refused relocation still
// changes morale and returns True (#100).
func (s *simulation) groupAddCharacter(ctx context.Context, character, group int) error {
	change := s.groupPopularity(ctx, character, group) * groupMoraleConstant
	ok, err := s.groupRelocate(ctx, character, gameObject{kind: restGroup, id: group}, subareaLocation{axis: 1}, 1)
	if err != nil {
		return err
	}
	if !ok {
		s.record(ctx, true, "msim_organizational_actions: Add_Character_To_Group  ", "relocation of character unsuccessful")
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_group SET dd_interpersonal_morale=dd_interpersonal_morale+?1,dd_morale=dd_morale+?1 WHERE id_group=?2`, change, group)
	if err != nil {
		return err
	}
	return s.groupLeaderBonus(ctx, group)
}

// Remove_Character_From_Group (mstd_group:1399). The character keeps the
// group's subarea location and direction.
func (s *simulation) groupRemoveCharacter(ctx context.Context, character, group int) (bool, error) {
	change := s.groupPopularity(ctx, character, group) * groupMoraleConstant
	var half, direction sql.NullInt64
	var point sql.NullFloat64
	var fleet sql.NullBool
	err := s.db.QueryRowContext(ctx, `SELECT dy_half_axis,dd_traverse_point,db_is_fleet,dy_move_direction FROM tkey_group WHERE id_group=?`, group).Scan(&half, &point, &fleet, &direction)
	if err != nil {
		return false, err
	}
	if !half.Valid || !point.Valid || !fleet.Valid || !direction.Valid {
		s.record(ctx, true, "mstd_group: Remove_Character_From_Group", "Invalid use of Null")
		return false, nil
	}
	target, err := s.locationOfUntilNot(ctx, gameObject{kind: restCharacter, id: character}, restGroup)
	if err != nil {
		return false, err
	}
	ok, err := s.groupRelocate(ctx, character, target, subareaLocation{axis: int(half.Int64), point: point.Float64, edge: fleet.Bool}, int(direction.Int64))
	if err != nil {
		return false, err
	}
	if !ok {
		s.record(ctx, true, "msim_organizational_actions: Remove_Character_From_Group", "relocation unsuccessful")
		return false, nil
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_group SET dd_interpersonal_morale=dd_interpersonal_morale-?1,dd_morale=dd_morale-?1 WHERE id_group=?2`, change, group)
	if err != nil {
		return false, err
	}
	if err := s.groupLeaderBonus(ctx, group); err != nil {
		return false, err
	}
	size, err := s.groupSizeAlt(ctx, group, false)
	if err != nil {
		return false, err
	}
	if size == 0 {
		_, err = s.db.ExecContext(ctx, `UPDATE tkey_group SET dd_morale=3,dd_interpersonal_morale=0 WHERE id_group=?`, group)
	}
	return err == nil, err
}

// Relocate_GObject_with_Text for a character (mstd_game_object:2678):
// Cvt_Subarea_Location, Free_to_Relocate and Relocate_GOB_Kernel.
func (s *simulation) groupRelocate(ctx context.Context, character int, target gameObject, sub subareaLocation, direction int) (bool, error) {
	if sub.axis < 1 || sub.axis > 8 {
		s.record(ctx, true, "mstd_terrain_and_area: Cvt_Subarea_Location", fmt.Sprintf("Invalid half axis #%d given", sub.axis))
		sub.axis = 1
	} else if sub.point < 0 || sub.point > 1 {
		s.record(ctx, true, "mstd_terrain_and_area: Cvt_Subarea_Location", fmt.Sprintf("Invalid traverse point #%g given", sub.point))
		sub.point = 0
	}
	// Super-consciousness domains were rejected before the order started.
	var anchored bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_character_x_mutation x JOIN tkey_mutation m ON m.id_mutation=x.fi_mutation
 WHERE x.fi_character=? AND m.db_anchors_soul_to_current_location)`, character).Scan(&anchored)
	if err != nil || anchored {
		return false, err
	}
	if target.kind == 0 {
		s.record(ctx, true, "mstd_game_object: Relocate_GOB_Kernel", "Improper game object given as new location")
		return false, nil
	}
	known := slices.Contains([]int{gobArea, gobBuilding, gobDungeon, restGroup, gobHabitation}, target.kind)
	if !known {
		s.record(ctx, true, "mstd_game_object: Relocate_GOB_Kernel", fmt.Sprintf("Game object type of %d is an illegal location for characters, given", target.kind))
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_character SET
 fi_building=iif(?1=5,?2,0),fi_dungeon=iif(?1=8,?2,0),fi_dungeon_level=iif(?1=8,?3,0),fi_group=iif(?1=12,?2,0),fi_habitation=iif(?1=13,?2,0),
 fi_body_map=iif(?1=4,?2,0),fi_body_x_coord=iif(?1=4,?3,0),fi_body_y_coord=iif(?1=4,?4,0),
 dy_move_direction=?5,dy_half_axis=?6,dd_traverse_point=?7,db_is_fleet=?8,
 fi_soul_in_building=iif(?1=5,?2,0),fi_soul_in_dungeon=iif(?1=8,?2,0),fi_soul_in_dungeon_level=iif(?1=8,?3,0),fi_soul_in_group=iif(?1=12,?2,0),
 fi_soul_in_habitation=iif(?1=13,?2,0),fi_soul_map=iif(?1=4,?2,0),fi_soul_x_coord=iif(?1=4,?3,0),fi_soul_y_coord=iif(?1=4,?4,0),
 dy_soul_move_direction=?5,dy_soul_half_axis=?6,dd_soul_traverse_point=?7,db_soul_traversing_edge=?8 WHERE id_character=?9`,
		target.kind, target.id, target.id2, target.id3, direction, sub.axis, sub.point, sub.edge, character)
	return known && err == nil, err
}

// Update_Leader_Bonus (mstd_character:9195).
func (s *simulation) groupLeaderBonus(ctx context.Context, group int) error {
	_, err := s.groupLeaderBonusChange(ctx, group)
	return err
}

func (s *simulation) groupLeaderBonusChange(ctx context.Context, group int) (float64, error) {
	var leader int
	var previous float64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_leading_character,0),coalesce(dd_leader_bonus_to_morale,0) FROM tkey_group WHERE id_group=?`, group).Scan(&leader, &previous)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, "mstd_organizational_actions: Update_Leader_Bonus", " group id does not exist")
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	leadership, err := s.groupLeadership(ctx, leader)
	if err != nil {
		return 0, err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_group SET dd_morale=dd_morale-dd_leader_bonus_to_morale+?1-1,dd_leader_bonus_to_morale=?1-1 WHERE id_group=?2`, leadership, group)
	return leadership - 1 - previous, err
}

// Eff_Skill_Level(leader, gci_SKILL_LEADERSHIP_ORATORY) (mstd_character:2113).
// The skill ignores physical handicaps, so neither encumbrance nor
// hindrance applies.
func (s *simulation) groupLeadership(ctx context.Context, leader int) (float64, error) {
	ableness, err := s.currentAbleness(ctx, leader, true, true)
	if err != nil {
		return 0, err
	}
	level, err := s.skillLevel(ctx, leader, 18)
	if err != nil {
		return 0, err
	}
	// Leaders holding a utensil were rejected before the order started.
	utensils, _, err := s.skillUtensilFactor(ctx, leader, 18)
	return float64(float32(ableness * level * utensils)), err
}

// groupUtensilHeld reports whether Skill_Utensil_Factor could find a
// leadership utensil for the leader, directly, in the group or with a soul
// in either group. Break_Test is not ported (#103).
func (s *simulation) groupUtensilHeld(ctx context.Context, leader, group int) (bool, error) {
	location, err := s.locationOf(ctx, gameObject{kind: restCharacter, id: leader})
	if err != nil {
		return false, err
	}
	own := 0
	if location.kind == restGroup {
		own = location.id
	}
	var held bool
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_skill_utensil u WHERE u.fi_skill=18 AND (
 EXISTS(SELECT 1 FROM trel_character_x_item WHERE fi_character=?1 AND fi_item=u.fi_item)
 OR EXISTS(SELECT 1 FROM trel_group_x_item WHERE fi_group IN (?2,?3) AND fi_group>0 AND fi_item=u.fi_item AND dl_amount>0)
 OR EXISTS(SELECT 1 FROM trel_character_x_item i JOIN tkey_character c ON c.id_character=i.fi_character
 WHERE c.fi_soul_in_group IN (?2,?3) AND c.fi_soul_in_group>0 AND i.fi_item=u.fi_item AND i.dl_amount>0)))`, leader, own, group).Scan(&held)
	return held, err
}

// Get_Character_Popularity_In_Group (mstd_character:9241): the mean mutual
// dislike with each other body in the group, plus the soldiers of the group
// and its subgroups weighted by size over gcn_SOLDIER_DISLIKE_CONSTANT.
func (s *simulation) groupPopularity(ctx context.Context, character, group int) float64 {
	const proc = "mstd_character: Get_Character_Popularity_In_Group"
	var people, units []int
	var amounts []float64
	rows, err := s.db.QueryContext(ctx, `SELECT id_character FROM tkey_character JOIN tkey_group ON fi_group=id_group WHERE id_group=? ORDER BY id_character`, group)
	if err == nil {
		for rows.Next() {
			var id int
			if err = rows.Scan(&id); err != nil {
				break
			}
			people = append(people, id)
		}
		rows.Close()
	}
	if err == nil {
		rows, err = s.db.QueryContext(ctx, `SELECT id_soldier_unit,coalesce(dl_amount,0) FROM tkey_soldier_unit JOIN tkey_group ON fi_group=id_group
 WHERE id_group=?1 OR fi_parent_group=?1 ORDER BY id_soldier_unit`, group)
	}
	if err == nil {
		for rows.Next() {
			var id int
			var amount float64
			if err = rows.Scan(&id, &amount); err != nil {
				break
			}
			units = append(units, id)
			amounts = append(amounts, amount)
		}
		rows.Close()
	}
	if err != nil {
		s.record(ctx, true, proc, err.Error())
		return 0
	}
	var characters, soldiers float64
	for _, other := range people {
		if other != character {
			characters += (s.dislikeCharacter(ctx, character, other) + s.dislikeCharacter(ctx, other, character)) / 2
		}
	}
	for i, unit := range units {
		soldiers += (s.dislikeCharacterSoldier(ctx, character, unit) + s.dislikeSoldierCharacter(ctx, unit, character)) / 2 * amounts[i]
	}
	return characters + soldiers/2
}
