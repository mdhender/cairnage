// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

// Leading_Sentence_For_User_Error (morg_player_order_execution:2130)
// returns the arguments of text 90 (cl_TEXT_ORDER_RESULTED_IN_USER_ERROR):
// the date and the action description. An empty action uses the executing
// order's description from tfix_order. The executor and target fill its
// markers, and a dungeon, building, habitation, estate or area location
// adds its name.
func (s *simulation) leadingSentence(ctx context.Context, o executionOrder, location gameObject, executor, target, place, action [2]string) ([]any, []any, error) {
	en, de := action[0], action[1]
	if en == "" && de == "" {
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_order_description,''),coalesce(ds_order_description_german,'') FROM tfix_order WHERE id_order_code=?`, o.code).Scan(&en, &de)
		if errors.Is(err, sql.ErrNoRows) {
			s.record(ctx, true, "morg_player_order_execution: Leading_Sentence_For_User_Error", "Missing description of current action")
			en, de = "<#1> was trying to do something, but couldn't remember what it was", "<#1> irgendetwas etwas machen wollte, sich aber nicht mehr daran erinnen konnte, was"
		} else if err != nil {
			return nil, nil, err
		}
	}
	en = s.fillTemplate(ctx, en, false, []any{executor[0], target[0]})
	de = s.fillTemplate(ctx, de, true, []any{executor[1], target[1]})
	if slices.Contains([]int{gobDungeon, gobBuilding, gobHabitation, gobEstate, gobArea}, location.kind) {
		en = s.fillTemplate(ctx, "<#1> in <#2>", false, []any{en, place[0]})
		de = s.fillTemplate(ctx, "in <#2> <#1>", true, []any{de, place[1]})
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return nil, nil, err
	}
	return []any{date, en}, []any{datum, de}, nil
}
