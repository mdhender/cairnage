// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Location_Of (mstd_game_object:858). Characters with separated souls are
// rejected before group orders start, so the body fields apply.
func (s *simulation) groupLocationOf(ctx context.Context, p groupPlace) (groupPlace, error) {
	var query string
	switch p.kind {
	case restCharacter:
		query = `SELECT 0,fi_body_map,fi_body_x_coord,fi_body_y_coord,fi_habitation,fi_building,fi_dungeon,fi_dungeon_level,fi_group,0 FROM tkey_character WHERE id_character=?`
	case restGroup:
		query = `SELECT fi_parent_group,fi_map,fi_x_coord,fi_y_coord,fi_habitation,fi_building,fi_dungeon,fi_dungeon_level,0,0 FROM tkey_group WHERE id_group=?`
	case groupBuilding:
		query = `SELECT 0,fi_map,fi_x_coord,fi_y_coord,fi_habitation,0,0,0,0,fi_estate FROM tkey_building WHERE id_building=?`
	case groupDungeon:
		query = `SELECT 0,fi_map,fi_x_coord,fi_y_coord,fi_habitation,fi_building,0,0,0,0 FROM tkey_dungeon WHERE id_dungeon=?`
	case groupHabitation:
		query = `SELECT 0,fi_map,fi_x_coord,fi_y_coord,0,0,0,0,0,0 FROM tkey_habitation WHERE id_habitation=?`
	case groupEstate:
		query = `SELECT 0,fi_map,fi_x_coord,fi_y_coord,0,0,0,0,0,0 FROM tkey_estate WHERE id_estate=?`
	case groupArea:
		return groupPlace{kind: groupMap, id: p.id}, nil
	default:
		return groupPlace{}, nil
	}
	var parent, world, x, y, town, building, dungeon, level, group, estate sql.NullInt64
	err := s.db.QueryRowContext(ctx, query, p.id).Scan(&parent, &world, &x, &y, &town, &building, &dungeon, &level, &group, &estate)
	if errors.Is(err, sql.ErrNoRows) {
		return groupPlace{}, nil
	}
	if err != nil {
		return groupPlace{}, err
	}
	switch {
	case parent.Int64 > 0:
		return groupPlace{kind: restGroup, id: int(parent.Int64)}, nil
	case world.Int64 > 0:
		return groupPlace{kind: groupArea, id: int(world.Int64), id2: int(x.Int64), id3: int(y.Int64)}, nil
	case town.Int64 > 0:
		return groupPlace{kind: groupHabitation, id: int(town.Int64)}, nil
	case building.Int64 > 0:
		return groupPlace{kind: groupBuilding, id: int(building.Int64)}, nil
	case dungeon.Int64 > 0:
		return groupPlace{kind: groupDungeon, id: int(dungeon.Int64), id2: int(level.Int64)}, nil
	case group.Int64 > 0:
		return groupPlace{kind: restGroup, id: int(group.Int64)}, nil
	case estate.Int64 > 0:
		return groupPlace{kind: groupEstate, id: int(estate.Int64)}, nil
	}
	return groupPlace{}, nil
}

// groupCycle stops on a parent group cycle, where the source loops forever
// (#102).
func groupCycle(seen map[groupPlace]bool, p groupPlace) {
	if p.kind != restGroup {
		return
	}
	if seen[p] {
		panic("group location cycle")
	}
	seen[p] = true
}

// Location_Of_Until (mstd_game_object:1039) includes the start object and
// stops at a map or a missing location.
func (s *simulation) groupLocationUntil(ctx context.Context, p groupPlace, kinds ...int) (groupPlace, error) {
	seen := map[groupPlace]bool{}
	for p.kind != 0 && p.kind != groupMap && !slices.Contains(kinds, p.kind) {
		groupCycle(seen, p)
		next, err := s.groupLocationOf(ctx, p)
		if err != nil {
			return groupPlace{}, err
		}
		p = next
	}
	return p, nil
}

// Location_Of_Until_Not(gob, gci_GROUP) (mstd_game_object:7262).
func (s *simulation) groupLocationUntilNot(ctx context.Context, p groupPlace) (groupPlace, error) {
	seen := map[groupPlace]bool{}
	for {
		next, err := s.groupLocationOf(ctx, p)
		if err != nil || next.kind != restGroup {
			return next, err
		}
		groupCycle(seen, next)
		p = next
	}
}

func (s *simulation) groupInDungeon(ctx context.Context, p groupPlace) (bool, error) {
	at, err := s.groupLocationUntil(ctx, p, groupDungeon)
	return at.kind == groupDungeon, err
}

// Check_Trivial_Cases (msim_find:353–378) without searching inside
// habitations, dungeons or buildings. A missing location never reaches a
// map, so the source loops forever (#102).
func (s *simulation) groupReachable(ctx context.Context, me, target groupPlace) (bool, error) {
	start, err := s.groupLocationUntil(ctx, me, groupArea, groupHabitation, groupBuilding, groupDungeon)
	if err != nil {
		return false, err
	}
	seen := map[groupPlace]bool{}
	for p := target; ; {
		groupCycle(seen, p)
		next, err := s.groupLocationOf(ctx, p)
		if err != nil {
			return false, err
		}
		switch {
		case next == start:
			return true, nil
		case next.kind == 0:
			panic("group without location")
		case next.kind == groupMap || next.kind == groupHabitation || next.kind == groupDungeon || next.kind == groupBuilding:
			return false, nil
		}
		p = next
	}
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
func (s *simulation) groupSamePosition(ctx context.Context, a, b groupPlace) (bool, error) {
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

type groupSubarea struct {
	half  int
	point float64
	fleet bool
	owner groupPlace
}

// Subarea_Location_In (mstd_terrain_and_area:817).
func (s *simulation) groupSubareaIn(ctx context.Context, p groupPlace) (groupSubarea, error) {
	seen := map[groupPlace]bool{}
	for {
		switch p.kind {
		case restCharacter, restGroup:
		case 0:
			return groupSubarea{owner: p}, nil
		default:
			return groupSubarea{half: 1, owner: p}, nil // Subarea_Center
		}
		location, err := s.groupLocationOf(ctx, p)
		if err != nil {
			return groupSubarea{}, err
		}
		if location.kind != groupArea {
			groupCycle(seen, p)
			p = location
			continue
		}
		query := `SELECT coalesce(dy_half_axis,0),coalesce(dd_traverse_point,0),coalesce(db_is_fleet,0) FROM tkey_character WHERE id_character=?`
		if p.kind == restGroup {
			query = `SELECT coalesce(dy_half_axis,0),coalesce(dd_traverse_point,0),coalesce(db_is_fleet,0) FROM tkey_group WHERE id_group=?`
		}
		sub := groupSubarea{owner: p}
		err = s.db.QueryRowContext(ctx, query, p.id).Scan(&sub.half, &sub.point, &sub.fleet)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return sub, err
	}
}

// Is_Same_Subarea_Location (mstd_terrain_and_area:746) for p and other.
// Invalid values compare unequal. A fleet's edge flag needs the water
// terrain test, so fleets only match themselves (#103).
func (s *simulation) groupSameSubarea(ctx context.Context, p groupPlace, other groupSubarea) (bool, error) {
	mine, err := s.groupSubareaIn(ctx, p)
	if err != nil {
		return false, err
	}
	for _, sub := range []groupSubarea{mine, other} {
		if sub.half < 1 || sub.half > 8 || sub.point < 0 || sub.point > 1 {
			s.record(ctx, true, "mstd_terrain_and_area: Is_Same_Subarea_Location", fmt.Sprintf("Invalid half axis #%d given", sub.half))
			return false, nil
		}
	}
	const near = .001 // gcd_NEGLIGIBLE_TRAVERSE_POINT_DISTANCE
	switch {
	case mine.owner == other.owner:
		return true, nil
	case mine.fleet || other.fleet:
		return false, nil
	}
	return mine.point <= near && other.point <= near || mine.half == other.half && math.Abs(mine.point-other.point) <= near, nil
}

// Name_Of for the locations Create_Group reports. A habitation without a
// name would need Habitation_Size_Description.
func (s *simulation) groupPlaceName(ctx context.Context, p groupPlace) (string, string, bool, error) {
	var en, de string
	var err error
	switch p.kind {
	case groupArea: // Area_Name with the map name
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_map_name),''),coalesce(max(ds_map_name_german),'') FROM tkey_map WHERE id_map=?`, p.id).Scan(&en, &de)
		coords := fmt.Sprintf(" (%d/%d)", p.id2, p.id3)
		return en + coords, de + coords, true, err
	case groupHabitation:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_habitation_name),'') FROM tkey_habitation WHERE id_habitation=?`, p.id).Scan(&en)
		return en, en, en != "", err
	case groupBuilding:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_building_name),''),coalesce(max(ds_building_name_german),'') FROM tkey_building WHERE id_building=?`, p.id).Scan(&en, &de)
	case groupDungeon:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_dungeon_name),''),coalesce(max(ds_dungeon_name_german),'') FROM tkey_dungeon WHERE id_dungeon=?`, p.id).Scan(&en, &de)
	}
	return en, de, true, err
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
	ok, err := s.groupRelocate(ctx, character, groupPlace{kind: restGroup, id: group}, groupSubarea{half: 1}, 1)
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
	target, err := s.groupLocationUntilNot(ctx, groupPlace{kind: restCharacter, id: character})
	if err != nil {
		return false, err
	}
	ok, err := s.groupRelocate(ctx, character, target, groupSubarea{half: int(half.Int64), point: point.Float64, fleet: fleet.Bool}, int(direction.Int64))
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
func (s *simulation) groupRelocate(ctx context.Context, character int, target groupPlace, sub groupSubarea, direction int) (bool, error) {
	if sub.half < 1 || sub.half > 8 {
		s.record(ctx, true, "mstd_terrain_and_area: Cvt_Subarea_Location", fmt.Sprintf("Invalid half axis #%d given", sub.half))
		sub.half = 1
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
	known := slices.Contains([]int{groupArea, groupBuilding, groupDungeon, restGroup, groupHabitation}, target.kind)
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
		target.kind, target.id, target.id2, target.id3, direction, sub.half, sub.point, sub.fleet, character)
	return known && err == nil, err
}

// Update_Leader_Bonus (mstd_character:9195).
func (s *simulation) groupLeaderBonus(ctx context.Context, group int) error {
	var leader int
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_leading_character,0) FROM tkey_group WHERE id_group=?`, group).Scan(&leader)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, "mstd_organizational_actions: Update_Leader_Bonus", " group id does not exist")
		return nil
	}
	if err != nil {
		return err
	}
	leadership, err := s.groupLeadership(ctx, leader)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_group SET dd_morale=dd_morale-dd_leader_bonus_to_morale+?1-1,dd_leader_bonus_to_morale=?1-1 WHERE id_group=?2`, leadership, group)
	return err
}

// Current_Ableness (mstd_character:1412) with physical immaturity ignored,
// and Age_Of(..., True), the age relative to a maturity age of 15.
func (s *simulation) groupAbleness(ctx context.Context, character int) (float64, float64, error) {
	var separated, materializing, possessing bool
	var fresh, health, soul, age, intelligence, maturity, standard float64
	err := s.db.QueryRowContext(ctx, `SELECT c.db_separated_soul,c.db_soul_materializing,coalesce(c.dd_current_freshness,0),coalesce(c.dd_current_health,0),
 coalesce(c.dd_current_soul_health,0),coalesce(c.dd_age,0),coalesce(c.dn_intelligence,0),coalesce(r.dn_maturity_age,0),coalesce(r.dn_intelligence,0),
 EXISTS(SELECT 1 FROM trel_character_x_mutation WHERE fi_possessing_character=c.id_character)
 FROM tkey_character c LEFT JOIN tkey_race r ON r.id_race=c.fi_race WHERE c.id_character=?`, character).
		Scan(&separated, &materializing, &fresh, &health, &soul, &age, &intelligence, &maturity, &standard, &possessing)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, "mstd_character: Current_Ableness", fmt.Sprintf(" Unknown character id# %d", character))
		return 1, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	years := age
	if maturity != 0 {
		years = age * 15 / maturity
	}
	if possessing || !separated && health <= 0 {
		return 0, years, nil
	}
	a := executor{kind: restCharacter, id: character}
	if _, err := s.restArea(ctx, &a); err != nil {
		return 0, 0, err
	}
	spirit, err := s.restSpirit(ctx, a, 0)
	if err != nil {
		return 0, 0, err
	}
	ableness := 1.
	if age < maturity {
		ableness *= age / maturity
	}
	if intelligence < standard/3 {
		ableness *= math.Pow(intelligence/(standard/3), 2)
	}
	if !spirit && !materializing {
		ableness *= math.Sqrt(fresh) * max(health, 0)
	} else {
		ableness *= math.Sqrt(fresh) * max(soul, 0)
	}
	return ableness, years, nil
}

// Eff_Skill_Level(leader, gci_SKILL_LEADERSHIP_ORATORY) (mstd_character:2113).
// The skill ignores physical handicaps, so neither encumbrance nor
// hindrance applies. Leaders holding a utensil were rejected before the
// order started, so every applicable utensil contributes its unused factor.
func (s *simulation) groupLeadership(ctx context.Context, leader int) (float64, error) {
	ableness, _, err := s.groupAbleness(ctx, leader)
	if err != nil {
		return 0, err
	}
	// Skill_Level and Amateur_Skill_Level, as in supplyPerson.skill.
	const attributes = "charisma intelligence supernaturalism willpower morality consistency agility beauty constitution quickness strength perception size"
	var trained float64
	var amateur bool
	var values, exponents [13]float64
	dest := []any{&trained, &amateur}
	columns := ""
	for i, a := range strings.Fields(attributes) {
		columns += ",coalesce(c.dn_" + a + ",0),coalesce(s.dn_" + a + "_factor_exponent,0)"
		dest = append(dest, &values[i], &exponents[i])
	}
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(dn_effective_skill_level,0),coalesce(db_allow_amateur_level,0)`+columns+`
 FROM tkey_character c JOIN tfix_skill s ON id_skill=18 LEFT JOIN trel_character_x_skill ON fi_character=id_character AND fi_skill=id_skill AND NOT db_momentarily_forgotten
 WHERE id_character=?1 AND (fi_special_ability_needed=0 OR db_special_ability_only_for_spellcasting OR EXISTS(
 SELECT 1 FROM trel_character_x_special_ability WHERE fi_character=?1 AND fi_special_ability=fi_special_ability_needed AND NOT db_momentarily_ineffective))`, leader).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	factor := 1.
	for i, v := range values {
		factor *= math.Pow(attributeEffect(v), exponents[i])
	}
	factor = math.Sqrt(factor)
	if amateur {
		trained = max(trained, min(1, factor/2))
	}
	// Skill_Utensil_Factor (mstd_character:2178).
	with, err := s.groupLocationOf(ctx, groupPlace{kind: restCharacter, id: leader})
	if err != nil {
		return 0, err
	}
	without := with
	if without.kind == restGroup {
		if without, err = s.groupLocationUntilNot(ctx, groupPlace{kind: restCharacter, id: leader}); err != nil {
			return 0, err
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT coalesce(fi_location_restriction,0),coalesce(db_ignore_groups_as_location,0),coalesce(dn_skill_factor_when_not_used,1)
 FROM trel_skill_utensil WHERE fi_skill=18 ORDER BY fi_item`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	utensils := 1.
	for rows.Next() {
		var restriction int
		var ignoreGroups bool
		var unused float64
		if err := rows.Scan(&restriction, &ignoreGroups, &unused); err != nil {
			return 0, err
		}
		used := with
		if ignoreGroups {
			used = without
		}
		if restriction == 0 || used.kind == restriction {
			utensils *= unused
		}
	}
	return ableness * trained * factor * utensils, rows.Err()
}

// groupUtensilHeld reports whether Skill_Utensil_Factor could find a
// leadership utensil for the leader, directly, in the group or with a soul
// in either group. Break_Test is not ported (#103).
func (s *simulation) groupUtensilHeld(ctx context.Context, leader, group int) (bool, error) {
	location, err := s.groupLocationOf(ctx, groupPlace{kind: restCharacter, id: leader})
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
