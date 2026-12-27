// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Game object types from mstd_global_constants.
const (
	groupArea       = 4
	groupBuilding   = 5
	groupDungeon    = 8
	groupEstate     = 10
	groupHabitation = 13
	groupMap        = 15
)

const (
	groupTimeToLeave    = 120. / 36000 // cd_TIME_TO_LEAVE_GROUP = cd_TIME_TO_JOIN_GROUP
	groupCreationTime   = 5. / 600     // cn_GROUP_CREATION_TIME
	groupFindTime       = 5. / 1440    // cd_TIME_FOR_NEARLY_TRIVIAL_CASES (msim_find:62)
	groupMoraleConstant = -.1          // gcd_MORALE_BONUS_CONSTANT
)

func init() {
	playerActions["CGRP"] = playerAction{routine: "myr_CReate_GRoup", kinds: []int{restCharacter}, maxParams: 2,
		// Check_Parameters_Correctness accepts any optional string. The
		// location is resolved at execution.
		params: func(args []argument) bool { return len(args) <= 2 },
		run:    soloAction((*simulation).groupCreateOrder)}
	playerActions["JOGR"] = playerAction{routine: "myr_JOin_GRoup", kinds: []int{restCharacter}, maxParams: 3,
		params: func(args []argument) bool {
			return len(args) <= 3 && !optionalMissing(args, 0) && checkBool(args, 1, true) && checkBool(args, 2, true)
		},
		run: soloAction((*simulation).groupJoinOrder)}
	playerActions["LEGR"] = playerAction{routine: "myr_LEave_GRoup", kinds: []int{restCharacter}, maxParams: 2,
		params: func(args []argument) bool { return len(args) <= 2 && checkBool(args, 1, true) },
		run:    soloAction((*simulation).groupLeaveOrder)}
}

// groupPlace is a Game_Object: id2 is the x coordinate or dungeon level,
// id3 the y coordinate.
type groupPlace struct{ kind, id, id2, id3 int }

// groupOrder carries one execution of a group order.
type groupOrder struct {
	s    *simulation
	o    executionOrder
	r    *orderResult
	p    restMember
	days float64 // ByRef d_days
}

func (g *groupOrder) say(ctx context.Context, en, de string) error {
	return g.s.actionFeedback(ctx, g.o, g.r, en, de)
}

// reject refuses a variant whose routines are not ported (#103), before any
// state change and without charging time.
func (g *groupOrder) reject(ctx context.Context, en, de string) (orderResult, error) {
	g.r.status = 2
	err := g.say(ctx, en+" (not supported yet)", de+" (noch nicht unterstützt)")
	return *g.r, err
}

// finish is the common wrapper tail: Reduce_GOBs_Time_Left(gob_acting,
// d_current_day - d_days, d_current_day).
func (g *groupOrder) finish(ctx context.Context, status int) (orderResult, error) {
	g.r.status = status
	err := g.s.reduceTime(ctx, []restMember{g.p}, g.p.time-g.days, g.p.time, status)
	return *g.r, err
}

// myr_CReate_GRoup (morg_player_order_code:5736) and Create_Group
// (mstd_group:918).
func (s *simulation) groupCreateOrder(ctx context.Context, o executionOrder, r orderResult, p restMember, args []argument) (orderResult, error) {
	g := &groupOrder{s: s, o: o, r: &r, p: p, days: p.time}
	// GOB_by_Name for areas, habitations, buildings and dungeons is not
	// ported (#103). Without it the leader's location is used.
	if !optionalMissing(args, 2) {
		return g.reject(ctx, "CGRP with an explicit location", "GRPE mit ausdrücklichem Ort")
	}
	if ok, err := g.preflight(ctx); err != nil || !ok {
		return *g.r, err
	}
	// Ensure_Correct_Action_Parameters without target and find routine.
	if ok, err := g.ensureActing(ctx); err != nil || !ok {
		return g.finish(ctx, 2)
	}
	leader := groupPlace{kind: restCharacter, id: p.id}
	// Translate is not ported; the player's name serves both languages (#103).
	name := optionalString(args, 1, "")
	en, de := name, name
	if name == "" {
		en, de = groupDefaultName(s.random.Float64(), p.en, p.de)
	}
	// Create_GOB stores the English name in both columns (#98).
	if len(en) > 70 {
		return g.reject(ctx, "Group names longer than 70 characters", "Gruppennamen mit mehr als 70 Zeichen")
	}
	location, err := s.groupLocationUntilNot(ctx, leader)
	if err != nil {
		return *g.r, err
	}
	direct, err := s.groupLocationOf(ctx, leader)
	if err != nil {
		return *g.r, err
	}
	var inEn, inDe string
	switch location.kind {
	case groupArea:
		inEn, inDe = "in the area ", "in der Gegend "
	case groupHabitation:
		inEn, inDe = "in the town ", "in der Stadt "
	case groupEstate:
		inEn, inDe = "in the estate ", "im Landgut "
	case groupBuilding:
		inEn, inDe = "in the building ", "im Gebäude "
	case groupDungeon:
		inEn, inDe = "in the dungeon ", "im Verlies "
	default:
		// Create_GOB rejects the location type and returns id 0.
		s.record(ctx, true, "morg_generate_game_data: Create_GOB", fmt.Sprintf("Incorrect location type of %d given for group.", location.kind))
		s.record(ctx, true, "mstd_group: Create_Group", fmt.Sprintf("Group not created for character #%d", p.id))
		return g.finish(ctx, 1)
	}
	placeEn, placeDe, ok, err := s.groupPlaceName(ctx, location)
	if err != nil {
		return *g.r, err
	}
	if !ok {
		return g.reject(ctx, "Creating a group in a nameless settlement", "Gruppengründung in einer namenlosen Siedlung")
	}
	joins := direct == location
	if joins && location.kind == groupArea {
		// Join_Group's find step walks to the new group's subarea center.
		same, err := s.groupSameSubarea(ctx, leader, groupSubarea{half: 1, owner: groupPlace{kind: restGroup}})
		if err != nil {
			return *g.r, err
		}
		if !same {
			return g.reject(ctx, "Creating a group away from the area center", "Gruppengründung abseits der Gebietsmitte")
		}
	}
	if joins {
		if held, err := s.groupUtensilHeld(ctx, p.id, 0); err != nil || held {
			if err != nil {
				return *g.r, err
			}
			return g.reject(ctx, "Leaders holding a leadership utensil", "Anführer mit Führungsutensil")
		}
	}
	id, err := s.groupFreeID(ctx)
	if err != nil {
		return *g.r, err
	}
	var habitation, building, dungeon, level, world, x, y int
	switch location.kind {
	case groupHabitation:
		habitation = location.id
	case groupBuilding:
		building = location.id
	case groupDungeon:
		dungeon, level = location.id, location.id2
	case groupArea:
		world, x, y = location.id, location.id2, location.id3
	}
	// Create_GOB's group branch; tkey_group defaults supply the rest.
	_, err = s.db.ExecContext(ctx, `INSERT INTO tkey_group(id_group,ds_group_name,ds_group_name_german,fi_leading_character,fi_habitation,fi_building,
 fi_dungeon,fi_dungeon_level,fi_map,fi_x_coord,fi_y_coord,fi_parent_group) VALUES(?,?,?,?,?,?,?,?,?,?,?,0)`,
		id, en, en, p.id, habitation, building, dungeon, level, world, x, y)
	if err != nil {
		return *g.r, err
	}
	g.days -= groupCreationTime
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return *g.r, err
	}
	text := []int{8699, 8698}[int(s.random.Float64()*2)]
	namedEn := []string{"named ", "by the name of "}[int(s.random.Float64()*2)]
	namedDe := []string{"namens ", "mit dem Namen "}[int(s.random.Float64()*2)]
	err = g.text(ctx, text,
		[]any{date, inEn + namedEn + placeEn, en, fmt.Sprintf("(#%d)", id), p.en},
		[]any{datum, inDe + namedDe + placeDe, de, fmt.Sprintf("(Nr. %d)", id), p.de})
	if err != nil {
		return *g.r, err
	}
	if !joins {
		return g.finish(ctx, 7)
	}
	status, rejected, err := g.join(ctx, id, true)
	if err != nil {
		return *g.r, err
	}
	if rejected {
		// The preflight above covers every rejection Join_Group can reach
		// for a new group of the same position.
		s.record(ctx, true, "mstd_group: Create_Group", fmt.Sprintf("Join_Group rejected for new group #%d", id))
	}
	if status == 7 {
		return g.finish(ctx, 7)
	}
	return g.finish(ctx, 6)
}

// myr_JOin_GRoup (morg_player_order_code:2200).
func (s *simulation) groupJoinOrder(ctx context.Context, o executionOrder, r orderResult, p restMember, args []argument) (orderResult, error) {
	g := &groupOrder{s: s, o: o, r: &r, p: p, days: p.time}
	if ok, err := g.preflight(ctx); err != nil || !ok {
		return *g.r, err
	}
	group, err := s.groupLookup(ctx, o, optionalString(args, 1, ""))
	if err != nil {
		return *g.r, err
	}
	// b_urgent only matters to Loyalty_Check, which these paths never reach.
	asLeader := optionalBool(args, 3, false)
	var leader int
	var named bool
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(fi_leading_character),0),coalesce(max(ds_group_name<>'' AND ds_group_name_german<>''),1)
 FROM tkey_group WHERE id_group=?`, group).Scan(&leader, &named)
	if err != nil {
		return *g.r, err
	}
	if asLeader && group > 0 && leader != p.id {
		return g.reject(ctx, "Joining as leader of a group with another leader", "Beitritt als Anführer einer Gruppe mit anderem Anführer")
	}
	if !named {
		return g.reject(ctx, "Groups without a name", "Gruppen ohne Namen")
	}
	// Unknown groups and groups without a location fail in the find step.
	place, err := s.groupLocationUntil(ctx, groupPlace{kind: restGroup, id: group}, groupArea, groupHabitation, groupBuilding, groupDungeon)
	if err != nil {
		return *g.r, err
	}
	if place.kind != 0 {
		if held, err := s.groupUtensilHeld(ctx, leader, group); err != nil || held {
			if err != nil {
				return *g.r, err
			}
			return g.reject(ctx, "Groups led by a holder of a leadership utensil", "Gruppen, deren Anführer ein Führungsutensil hält")
		}
		spirit, err := s.groupInSpiritSpace(ctx, group)
		if err != nil {
			return *g.r, err
		}
		if spirit {
			return g.reject(ctx, "Groups in spirit space", "Gruppen im Geisterraum")
		}
	}
	status, rejected, err := g.join(ctx, group, asLeader)
	if err != nil || rejected {
		return *g.r, err
	}
	return g.finish(ctx, status)
}

// myr_LEave_GRoup (morg_player_order_code:2323).
func (s *simulation) groupLeaveOrder(ctx context.Context, o executionOrder, r orderResult, p restMember, args []argument) (orderResult, error) {
	g := &groupOrder{s: s, o: o, r: &r, p: p, days: p.time}
	if ok, err := g.preflight(ctx); err != nil || !ok {
		return *g.r, err
	}
	// An unknown name yields id 0, which means the current group.
	var group int
	if name := optionalString(args, 1, ""); name != "" {
		var err error
		if group, err = s.groupLookup(ctx, o, name); err != nil {
			return *g.r, err
		}
	}
	location, err := s.groupLocationOf(ctx, groupPlace{kind: restCharacter, id: p.id})
	if err != nil {
		return *g.r, err
	}
	if location.kind == restGroup {
		var leader int
		var named bool
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(fi_leading_character,0),coalesce(ds_group_name<>'' AND ds_group_name_german<>'',0) FROM tkey_group WHERE id_group=?`, location.id).Scan(&leader, &named)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return *g.r, err
		}
		if !named {
			return g.reject(ctx, "Groups without a name", "Gruppen ohne Namen")
		}
		if held, err := s.groupUtensilHeld(ctx, leader, location.id); err != nil || held {
			if err != nil {
				return *g.r, err
			}
			return g.reject(ctx, "Groups led by a holder of a leadership utensil", "Gruppen, deren Anführer ein Führungsutensil hält")
		}
	}
	status, rejected, err := g.leave(ctx, location, group)
	if err != nil || rejected {
		return *g.r, err
	}
	return g.finish(ctx, status)
}

// preflight rejects executors whose spirit-space and relocation branches
// are not ported (#103).
func (g *groupOrder) preflight(ctx context.Context) (bool, error) {
	// Every path walks the executor's location first; a parent cycle
	// stops here as the source would hang (#102).
	if _, err := g.s.groupLocationUntil(ctx, groupPlace{kind: restCharacter, id: g.p.id}, groupArea, groupHabitation, groupBuilding, groupDungeon); err != nil {
		return false, err
	}
	var separated, quirk bool
	err := g.s.db.QueryRowContext(ctx, `SELECT db_separated_soul OR db_soul_materializing,
 EXISTS(SELECT 1 FROM trel_super_consciousness_x_area WHERE fi_character=6) FROM tkey_character WHERE id_character=?`, g.p.id).Scan(&separated, &quirk)
	if err != nil {
		return false, err
	}
	spirit, err := g.s.restSpirit(ctx, g.r.actor, 0)
	if err != nil {
		return false, err
	}
	if separated || spirit {
		_, err = g.reject(ctx, "Group orders for separated souls or in spirit space", "Gruppenbefehle für getrennte Seelen oder im Geisterraum")
		return false, err
	}
	if quirk {
		// Free_to_Relocate checks fi_character against the type constant 6.
		_, err = g.reject(ctx, "Super-consciousness domains", "Domänen von Überbewusstseinen")
		return false, err
	}
	return true, nil
}

// The acting checks of Ensure_Correct_Action_Parameters for these orders:
// Cvt_Check_Parameter(must be false: imprisoned, dead, enslaved).
func (g *groupOrder) ensureActing(ctx context.Context) (bool, error) {
	var imprisoned bool
	if err := g.s.db.QueryRowContext(ctx, `SELECT db_imprisoned FROM tkey_character WHERE id_character=?`, g.p.id).Scan(&imprisoned); err != nil {
		return false, err
	}
	var en, de string
	switch {
	case imprisoned:
		en, de = " is imprisoned.", " ist gefangen."
	case g.p.dead:
		en, de = " is dead.", " ist tot."
	case g.p.slave:
		en, de = " is enslaved.", " ist versklavt."
	default:
		return true, nil
	}
	return false, g.say(ctx, g.p.en+en, g.p.de+de)
}

// Join_Group (msim_organizational_actions:318). It returns the status and
// whether an unported variant was rejected.
func (g *groupOrder) join(ctx context.Context, group int, asLeader bool) (int, bool, error) {
	s := g.s
	if ok, err := g.ensureActing(ctx); err != nil || !ok {
		return 2, false, err
	}
	found, rejected, err := g.find(ctx, group)
	if err != nil || rejected || !found {
		return 2, rejected, err
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return 0, false, err
	}
	if err := g.text(ctx, 8323, []any{date, g.p.en}, []any{datum, g.p.de}); err != nil {
		return 0, false, err
	}
	me := groupPlace{kind: restCharacter, id: g.p.id}
	location, err := s.groupLocationOf(ctx, me)
	if err != nil {
		return 0, false, err
	}
	if location.kind == restGroup {
		en, de, err := s.groupName(ctx, location.id)
		if err != nil {
			return 0, false, err
		}
		return 2, false, g.text(ctx, 8303, []any{g.p.en, en}, []any{g.p.de, de})
	}
	en, de, err := s.groupName(ctx, group)
	if err != nil {
		return 0, false, err
	}
	if inside, err := s.groupInDungeon(ctx, groupPlace{kind: restGroup, id: group}); err != nil || inside {
		if err != nil {
			return 0, false, err
		}
		return 2, false, g.text(ctx, 8301, []any{g.p.en, en}, []any{g.p.de, de})
	}
	allowed, err := g.consent(ctx, group)
	if err != nil {
		return 0, false, err
	}
	if !allowed {
		return 5, false, g.text(ctx, 8307, []any{en}, []any{de})
	}
	if g.days <= groupTimeToLeave {
		g.days = 0
		en, de := groupPronouns(ctx, s, g.p.id)
		return 5, false, g.text(ctx, 8306, []any{g.p.en, en.personal}, []any{g.p.de, de.personal})
	}
	// Join_Group subtracts the leaving constant (same value).
	g.days -= groupTimeToLeave
	size, err := s.groupSizeAlt(ctx, group, false)
	if err != nil {
		return 0, false, err
	}
	text := 8329
	if size > 0 {
		text = 8330
	}
	if err := g.text(ctx, text, []any{en, g.p.en}, []any{de, g.p.de}); err != nil {
		return 0, false, err
	}
	if err := s.groupAddCharacter(ctx, g.p.id, group); err != nil {
		return 0, false, err
	}
	// Join_Group refreshes txt_group_name, drawing another random variant.
	if _, _, err := s.groupName(ctx, group); err != nil {
		return 0, false, err
	}
	if asLeader {
		if err := g.appointSelf(ctx, group); err != nil {
			return 0, false, err
		}
	}
	return 7, false, g.text(ctx, 8304, nil, nil)
}

// Leave_Group (msim_organizational_actions:143). location is the
// character's Location_Of, which Ensure_Correct_Action_Parameters uses as
// the target and requires to be a group.
func (g *groupOrder) leave(ctx context.Context, location groupPlace, group int) (int, bool, error) {
	s := g.s
	if location.kind != restGroup {
		return 2, false, g.say(ctx, g.p.en+" is not in a group.", g.p.de+" ist in keiner Gruppe.")
	}
	if ok, err := g.ensureActing(ctx); err != nil || !ok {
		return 2, false, err
	}
	found, rejected, err := g.find(ctx, location.id)
	if err != nil || rejected || !found {
		return 2, rejected, err
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return 0, false, err
	}
	en, de := groupPronouns(ctx, s, g.p.id)
	if err := g.text(ctx, 8326, []any{date, g.p.en, en.possessive}, []any{datum, g.p.de, de.possessive}); err != nil {
		return 0, false, err
	}
	if group > 0 && group != location.id {
		return 2, false, g.text(ctx, 8325, []any{g.p.en}, []any{g.p.de})
	}
	group = location.id
	nameEn, nameDe, err := s.groupName(ctx, group)
	if err != nil {
		return 0, false, err
	}
	if inside, err := s.groupInDungeon(ctx, location); err != nil || inside {
		if err != nil {
			return 0, false, err
		}
		return 2, false, g.text(ctx, 8301, []any{g.p.en, nameEn}, []any{g.p.de, nameDe})
	}
	if g.days <= groupTimeToLeave {
		g.days = 0
		g.r.userError = 1 // gci_EXE_USER_ERROR_NOT_ENOUGH_TIME
		return 2, false, g.text(ctx, 8305, []any{g.p.en, en.personal}, []any{g.p.de, de.personal})
	}
	g.days -= groupTimeToLeave
	// Group_Size counts the leaving character's own soul, so the loyalty
	// check guarded by Not Group_Size(l_group) > 0 never runs (#97).
	ok, err := s.groupRemoveCharacter(ctx, g.p.id, group)
	if err != nil {
		return 0, false, err
	}
	if !ok {
		return 5, false, g.text(ctx, 8309, []any{g.p.en}, []any{g.p.de})
	}
	if err := s.groupLeaderBonus(ctx, group); err != nil {
		return 0, false, err
	}
	if err := g.text(ctx, 8302, []any{g.p.en, nameEn}, []any{g.p.de, nameDe}); err != nil {
		return 0, false, err
	}
	var left int
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM tkey_character JOIN tkey_group ON fi_soul_in_group=id_group WHERE id_group=?1 OR fi_parent_group=?1`, group).Scan(&left)
	if err != nil {
		return 0, false, err
	}
	if left <= 0 {
		if err := g.text(ctx, 8310, nil, nil); err != nil {
			return 0, false, err
		}
	}
	return 7, false, nil
}

// Belongs_to_Same_Alliance(character, leader, gcl_ALLIANCE_TYPE_MILITARY)
// or Belongs_to_Same_Game_Position, else db_allow_character_transfer.
func (g *groupOrder) consent(ctx context.Context, group int) (bool, error) {
	s := g.s
	var leader int
	var leaderExists, allied, allow bool
	err := s.db.QueryRowContext(ctx, `SELECT g.fi_leading_character,EXISTS(SELECT 1 FROM tkey_character WHERE id_character=g.fi_leading_character),
 EXISTS(SELECT 1 FROM tkey_character a JOIN tkey_character b ON b.id_character=g.fi_leading_character
 JOIN tkey_alliance x ON x.id_alliance>0 AND x.db_military_cooperation
 AND x.id_alliance IN (a.fi_primary_political_affiliation,a.fi_secondary_political_affiliation)
 AND x.id_alliance IN (b.fi_primary_political_affiliation,b.fi_secondary_political_affiliation) WHERE a.id_character=?1),
 coalesce(g.db_allow_character_transfer,0) FROM tkey_group g WHERE g.id_group=?2`, g.p.id, group).Scan(&leader, &leaderExists, &allied, &allow)
	if err != nil {
		return false, err
	}
	if !leaderExists {
		s.record(ctx, true, "mstd_alliance: Belongs_to_Same_Alliance", fmt.Sprintf("Invalid character #%d", leader))
	}
	if allied {
		return true, nil
	}
	same, err := s.groupSamePosition(ctx, groupPlace{kind: restCharacter, id: g.p.id}, groupPlace{kind: restGroup, id: group})
	return same || allow, err
}

// Appoint_Leader (mstd_group:1085) when the joining character already leads
// the group: Ensure_Correct_Action_Parameters, then text 8693. A different
// leader was rejected before the order started (#103).
func (g *groupOrder) appointSelf(ctx context.Context, group int) error {
	s := g.s
	var imprisoned bool
	err := s.db.QueryRowContext(ctx, `SELECT db_imprisoned FROM tkey_character WHERE id_character=?`, g.p.id).Scan(&imprisoned)
	if err != nil {
		return err
	}
	// cd_APPOINT_LEADER_MINIMUM_ABLENESS and _AGE apply to the new leader
	// and to the group: Have_Minimum_Age needs one old enough soul.
	ableness, age, err := s.groupAbleness(ctx, g.p.id)
	if err != nil {
		return err
	}
	able, old := ableness >= .05, age >= 6
	var ableMembers, oldMembers int
	rows, err := s.db.QueryContext(ctx, `SELECT id_character FROM tkey_character JOIN tkey_group ON fi_soul_in_group=id_group WHERE id_group=?1 OR fi_parent_group=?1`, group)
	if err != nil {
		return err
	}
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		a, years, err := s.groupAbleness(ctx, id)
		if err != nil {
			return err
		}
		if a >= .05 {
			ableMembers++
		}
		if years >= 6 {
			oldMembers++
		}
	}
	var soldiers bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_soldier_unit JOIN tkey_group ON fi_group=id_group WHERE (id_group=?1 OR fi_parent_group=?1) AND dl_amount>0)`, group).Scan(&soldiers); err != nil {
		return err
	}
	groupOK := oldMembers > 0 && (soldiers || ableMembers > 0)
	if imprisoned || g.p.hospital || g.p.dead || g.p.slave || !able || !old || !groupOK || g.days <= 0 {
		return g.say(ctx, "There was a problem when appointing a new group leader: "+g.p.en+" could not take the lead.",
			"Beim Ernennen eines neuen Gruppenführers gab es ein Problem: "+g.p.de+" konnte die Führung nicht übernehmen.")
	}
	en, de, err := s.groupName(ctx, group)
	if err != nil {
		return err
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return err
	}
	return g.text(ctx, 8693, []any{date, g.p.en, en}, []any{datum, g.p.de, de})
}

// Check_Same_Physical_Location (mstd_character_actions_check:880) with the
// trivial cases of Find_Main (msim_find:897) and Check_Trivial_Cases (:231).
// Find_Main runs its own Ensure_Correct_Action_Parameters, which also
// refuses hospitalized searchers and unknown targets.
func (g *groupOrder) find(ctx context.Context, group int) (found, rejected bool, err error) {
	s := g.s
	notFound := func() (bool, bool, error) {
		return false, false, g.say(ctx, g.p.en+" could not find the group.", g.p.de+" konnte die Gruppe nicht finden.")
	}
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_group WHERE id_group=? AND id_group>0)`, group).Scan(&exists); err != nil {
		return false, false, err
	}
	if g.p.hospital {
		if err := g.say(ctx, g.p.en+" is hospitalized.", g.p.de+" liegt im Krankenhaus."); err != nil {
			return false, false, err
		}
		return notFound()
	}
	if !exists {
		return notFound()
	}
	me := groupPlace{kind: restCharacter, id: g.p.id}
	target := groupPlace{kind: restGroup, id: group}
	location, err := s.groupLocationOf(ctx, me)
	if err != nil {
		return false, false, err
	}
	trivial := location == target
	if !trivial {
		if trivial, err = s.groupSamePosition(ctx, me, target); err != nil {
			return false, false, err
		}
	}
	if !trivial {
		reachable, err := s.groupReachable(ctx, me, target)
		if err != nil {
			return false, false, err
		}
		if !reachable {
			// ci_SIMPLE_CASE_IMPOSSIBLE takes all the remaining time.
			g.days = 0
			if err := g.say(ctx, g.p.en+" searched the whole region in vain.", g.p.de+" durchsuchte vergeblich die ganze Gegend."); err != nil {
				return false, false, err
			}
			return notFound()
		}
		hidden, err := s.groupMaybeHidden(ctx, group)
		if err != nil {
			return false, false, err
		}
		if hidden {
			_, err := g.reject(ctx, "Searching for a hidden group", "Suche nach einer versteckten Gruppe")
			return false, true, err
		}
	}
	g.days -= groupFindTime
	mine, err := s.groupLocationUntil(ctx, location, groupArea, groupHabitation, groupBuilding, groupDungeon)
	if err != nil {
		return false, false, err
	}
	above, err := s.groupLocationOf(ctx, target)
	if err != nil {
		return false, false, err
	}
	theirs, err := s.groupLocationUntil(ctx, above, groupArea, groupHabitation, groupBuilding, groupDungeon)
	if err != nil {
		return false, false, err
	}
	if mine != theirs && mine != target {
		return notFound()
	}
	if above.kind == groupArea {
		sub, err := s.groupSubareaIn(ctx, target)
		if err != nil {
			return false, false, err
		}
		same, err := s.groupSameSubarea(ctx, me, sub)
		if err != nil {
			return false, false, err
		}
		if !same {
			// Movement_Main would walk to the target's subarea.
			_, err := g.reject(ctx, "Joining a group in another part of the area", "Beitritt zu einer Gruppe in einem anderen Teil des Gebiets")
			return false, true, err
		}
	}
	return true, false, nil
}

// text is Get_Text and Fill_Template_Text_List. Create_Group passes a
// formatted string to +ID, so CLng fails and the tag stays (#99).
func (g *groupOrder) text(ctx context.Context, id int, en, de []any) error {
	s := g.s
	var text, german string
	err := s.db.QueryRowContext(ctx, `UPDATE tkey_text SET dl_times_used=dl_times_used+1 WHERE id_text=? RETURNING coalesce(dm_text,''),coalesce(dm_text_german,'')`, id).Scan(&text, &german)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, "mstd_string_and_text: Get_Text", fmt.Sprintf("Unknown text #%d", id))
		return nil
	}
	if err != nil {
		return err
	}
	return g.say(ctx, s.fillTemplate(ctx, text, false, en), s.fillTemplate(ctx, german, true, de))
}

// Group_Default_Name (mstd_group:852) picks the same variant in both
// languages.
func groupDefaultName(rnd float64, en, de string) (string, string) {
	english := []string{"followers of " + en, "friends of " + en, "retinue of " + en, "supporters of " + en, "posse of " + en,
		"troops led by " + en, "patrol led by " + en}
	german := []string{"Gefolgsleute von " + de, "Freunde von " + de, "Gefolge von " + de, "Anhänger von " + de, "Rollkommando von " + de,
		"Truppe von " + de, "Patrouille von " + de}
	for _, w := range []string{"followers", "friends", "retinue", "supporters", "posse", "troops", "patrol"} {
		english = append(english, possessiveNoun(en, false)+" "+w)
	}
	for _, w := range []string{"Gefolgsleute", "Freunde", "Gefolge", "Anhänger", "Rollkommando", "Truppe", "Patrouille"} {
		german = append(german, possessiveNoun(de, true)+" "+w)
	}
	english = append(english, "command group '"+en+"'")
	german = append(german, "Kommando '"+de+"'")
	i := int(rnd * float64(len(english)))
	return english[i], german[i]
}

// Group_Name (mstd_group:376). Unnamed groups were rejected before the
// order started, because Name_Of would call Group_Size_Description.
func (s *simulation) groupName(ctx context.Context, group int) (string, string, error) {
	rnd := s.random.Float64()
	var en, de string
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_group_name,''),coalesce(ds_group_name_german,'') FROM tkey_group WHERE id_group=?`, group).Scan(&en, &de)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", "", err
	}
	pick := int(rnd * 2)
	if strings.HasPrefix(en, "a ") || strings.HasPrefix(en, "an ") {
		en = strings.TrimLeft(en[2:], " ")
	} else {
		en = []string{"group named '", "group by the name of '"}[pick] + en + "'"
	}
	if strings.HasPrefix(de, "ein ") || strings.HasPrefix(de, "eine ") {
		de = strings.TrimLeft(de[4:], " ")
	}
	de = []string{"Gruppe namens '", "Gruppe mit dem Namen '"}[pick] + de + "'"
	return en, de, nil
}

type groupPronoun struct{ personal, possessive string }

// Personal_Pronoun (nominative) and Possessive_Pronoun (accusative; in
// German for the feminine "Gruppe") by tkey_character.fi_sex.
func groupPronouns(ctx context.Context, s *simulation, character int) (groupPronoun, groupPronoun) {
	var sex int
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_sex,0) FROM tkey_character WHERE id_character=?`, character).Scan(&sex); err != nil {
		s.record(ctx, true, "mstd_grammar: Get_Gramatical_Gender", err.Error())
	}
	switch sex {
	case 1:
		return groupPronoun{"she", "her"}, groupPronoun{"sie", "ihre"}
	case 2:
		return groupPronoun{"he", "his"}, groupPronoun{"er", "seine"}
	}
	return groupPronoun{"it", "its"}, groupPronoun{"es", "seine"}
}
