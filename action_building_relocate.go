// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Relocate_GObject_with_Text and Free_to_Relocate (mstd_game_object:
// 2678,3087). A group carries its members by moving only its own row. at
// and direction are the subarea location and move direction to store.
func (s *simulation) relocateWithText(ctx context.Context, o executionOrder, r *orderResult, people []restMember, target gameObject, at subareaLocation, direction int) (bool, error) {
	var en, de string
	var size, blocked int
	for _, p := range people {
		size += p.amount
		var mutation, mutationDe string
		var anchored bool
		// #158: use the lowest mutation ID for the unordered first match.
		query := `SELECT 1,coalesce(ds_mutation_name,''),coalesce(ds_mutation_name_german,'') FROM trel_character_x_mutation
 JOIN tkey_mutation ON id_mutation=fi_mutation WHERE fi_character=? AND db_anchors_soul_to_current_location ORDER BY id_mutation LIMIT 1`
		if p.kind == restSoldier {
			query = `SELECT id_mutation>0 AND db_anchors_soul_to_current_location,coalesce(iif(dl_amount>1,ds_mutation_name_plural,ds_mutation_name),''),
 coalesce(iif(dl_amount>1,ds_mutation_name_plural_german,ds_mutation_name_german),'') FROM tkey_soldier_unit
 JOIN tkey_soldier_type ON id_soldier_type=fi_soldier_type JOIN tkey_mutation ON id_mutation=fi_mutation WHERE id_soldier_unit=?`
		}
		err := s.db.QueryRowContext(ctx, query, p.id).Scan(&anchored, &mutation, &mutationDe)
		if errors.Is(err, sql.ErrNoRows) {
			if p.kind == restSoldier {
				s.record(ctx, true, "mstd_game_object: Free_to_Relocate", fmt.Sprintf("Unknown soldier unit #%d given", p.id))
				blocked += p.amount
				continue
			}
			// The VBA compares fi_character to the object TYPE. Its FindFirst
			// then references fields missing from the projection (#158).
			var domain bool
			if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_super_consciousness_x_area WHERE fi_character=6)`).Scan(&domain); err != nil {
				return false, err
			}
			if domain {
				s.record(ctx, true, "mstd_game_object: Free_to_Relocate", "Item not found in this collection")
				blocked++
			}
			continue
		}
		if err != nil {
			return false, err
		}
		if anchored {
			blocked += p.amount
			text := 54
			if p.amount > 1 {
				text = 58
			}
			a, b := s.filledText(ctx, s.randomSelect(text, 2), []any{p.en, mutation}, []any{p.de, mutationDe})
			en, de = habitationConcat(en, a), habitationConcat(de, b)
		}
	}
	if blocked > 0 {
		if r.actor.kind == restGroup {
			var limit float64
			if err := s.db.QueryRowContext(ctx, `SELECT coalesce(dn_max_leave_behind,0) FROM tkey_group WHERE id_group=?`, r.actor.id).Scan(&limit); err != nil {
				return false, err
			}
			if float64(blocked)/float64(size) <= limit {
				// Duplicate_Group gets a zero ID, not its -1 default (#158).
				// The world already contains group zero. If absent, the clone
				// succeeds but neither the blocked members nor the group move.
				name, err := s.marketNames(ctx, r.actor, people)
				if err != nil {
					return false, err
				}
				a, b := s.filledText(ctx, s.randomSelect(60, 2), []any{name.en}, []any{name.de})
				result, err := s.db.ExecContext(ctx, `INSERT INTO tkey_group SELECT 0,fi_leading_character,fi_strategy,fi_default_strategy,fi_tactic,fi_parent_group,
 fi_habitation,fi_building,fi_dungeon,fi_dungeon_level,fi_map,fi_x_coord,fi_y_coord,fi_travel_mode,fi_operational_feint,?,?,dn_applying_stealth,
 dl_minimum_size,dl_maximum_size,db_accept_honor_duel,dd_morale,dy_half_axis,dd_traverse_point,db_currently_moving,dy_move_direction,di_speed_selected,
 db_allow_character_transfer,db_allow_item_transfer,db_allow_soldier_transfer,dn_max_leave_behind,db_on_higher_ground,db_on_narrow_ground,db_is_fleet,
 dn_hiddeness_as_cache,dd_interpersonal_morale,dd_leader_bonus_to_morale,cf_ordering_game_position,cf_ordering_game,cf_physical_game,db_force_update
 FROM tkey_group WHERE id_group=? ON CONFLICT(id_group) DO NOTHING`, a, b, r.actor.id)
				if err != nil {
					return false, err
				}
				if count, err := result.RowsAffected(); err != nil || count > 0 {
					return count > 0, err
				}
			}
		}
		return false, s.actionFeedback(ctx, o, r, en, de)
	}
	// Relocate_GOB_Kernel: neither actor accepts estates. The location
	// constraint rejects rs.Update after the illegal target warning (#155).
	if target.kind != gobArea && target.kind != gobHabitation && target.kind != gobBuilding && !(target.kind == restGroup && r.actor.kind == restGroup && target.id > 0) {
		s.record(ctx, true, "mstd_game_object: Relocate_GOB_Kernel", fmt.Sprintf("Illegal location type %d", target.kind))
		return false, nil
	}
	if r.actor.kind == restGroup {
		// The kernel sets True before rs.Update. A rejected parent write
		// warns but leaves that result intact (#164).
		if target.kind == restGroup {
			var valid bool
			if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_group WHERE id_group=? AND id_group<>?)`, target.id, r.actor.id).Scan(&valid); err != nil {
				return false, err
			}
			if !valid {
				s.record(ctx, true, "mstd_game_object: Relocate_GOB_Kernel", "Invalid parent group")
				return true, nil
			}
		}
		_, err := s.db.ExecContext(ctx, `UPDATE tkey_group SET fi_parent_group=iif(?1=12,?2,0),fi_dungeon=0,fi_dungeon_level=0,fi_building=iif(?1=5,?2,0),
 fi_habitation=iif(?1=13,?2,0),fi_map=iif(?1=4,?2,0),fi_x_coord=iif(?1=4,?3,0),fi_y_coord=iif(?1=4,?4,0),
 dy_move_direction=?6,dy_half_axis=?7,dd_traverse_point=?8,db_is_fleet=?9 WHERE id_group=?5`, target.kind, target.id, target.id2, target.id3, r.actor.id, direction, at.axis, at.point, at.edge)
		return err == nil, err
	}
	var separated bool
	if err := s.db.QueryRowContext(ctx, `SELECT db_separated_soul FROM tkey_character WHERE id_character=?`, r.actor.id).Scan(&separated); err != nil {
		return false, err
	}
	if !separated {
		return s.groupRelocate(ctx, r.actor.id, target, at, direction)
	}
	_, err := s.db.ExecContext(ctx, `UPDATE tkey_character SET fi_soul_in_group=0,fi_soul_in_dungeon=0,fi_soul_in_dungeon_level=0,
 fi_soul_in_building=iif(?1=5,?2,0),fi_soul_in_habitation=iif(?1=13,?2,0),fi_soul_map=iif(?1=4,?2,0),
 fi_soul_x_coord=iif(?1=4,?3,0),fi_soul_y_coord=iif(?1=4,?4,0),dy_soul_move_direction=?6,dy_soul_half_axis=?7,
 dd_soul_traverse_point=?8,db_soul_traversing_edge=?9 WHERE id_character=?5`, target.kind, target.id, target.id2, target.id3, r.actor.id, direction, at.axis, at.point, at.edge)
	return err == nil, err
}
