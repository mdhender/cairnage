// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
)

// Remove_Unused_Training_Records (msim_day_end:1168). The inner join
// deliberately leaves orphaned rows and orders belonging to other games.
func (s *simulation) removeTraining(ctx context.Context) error {
	const proc = "msim_day_end: Remove_Unused_Training_Records"
	for _, table := range []string{"tdta_teach", "tdta_train"} {
		ids, err := s.tradeRows(ctx, tradeID, `SELECT id_order_to_be_executed FROM tdta_order_to_be_executed
		 JOIN `+table+` ON fi_order_to_be_executed=id_order_to_be_executed WHERE fi_game=? AND NOT `+restActive+` ORDER BY id_order_to_be_executed`, s.game)
		if err != nil {
			return err
		}
		for _, id := range ids {
			s.record(ctx, false, proc, fmt.Sprintf("Removing a record from %s which is no longer used. (Order:%d)", table, id))
			if _, err := s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE fi_order_to_be_executed=?`, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// Remove_Item_Records_Of_Zero_Amount (msim_day_end:1213) spans games.
// Markets retain empty rows for pricing, and active dungeons retain loot.
func (s *simulation) removeEmptyItems(ctx context.Context) error {
	for _, owner := range []string{"character", "building", "group", "rural_pop_group", "urban_pop_group"} {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM trel_`+owner+`_x_item WHERE dl_amount+dn_fraction<=0`); err != nil {
			return err
		}
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM trel_dungeon_level_x_item WHERE dl_amount+dn_fraction<=0
	 AND fi_dungeon NOT IN (SELECT fi_dungeon FROM tdta_dungeon_adventure)`)
	return err
}

// Set_Speed_Status (msim_day_end:3222). Despite the comment in the source,
// the moving child writes to its parent. Lowest child ID wins ties (#23).
func (s *simulation) setSpeedStatus(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
	UPDATE tkey_group SET db_currently_moving=0 WHERE db_currently_moving AND id_group NOT IN (SELECT fi_group FROM tdta_movement);
	UPDATE tkey_character SET db_currently_moving=0,db_soul_currently_moving=0
	 WHERE db_currently_moving AND NOT db_separated_soul AND id_character NOT IN (SELECT fi_character FROM tdta_movement);
	UPDATE tkey_character SET db_soul_currently_moving=0
	 WHERE db_soul_currently_moving AND db_separated_soul AND id_character NOT IN (SELECT fi_character FROM tdta_movement);
	UPDATE tkey_group AS parent SET db_currently_moving=c.db_currently_moving,dy_move_direction=c.dy_move_direction,di_speed_selected=c.di_speed_selected
	 FROM tkey_group c JOIN (SELECT fi_parent_group,min(id_group) child FROM tkey_group JOIN tdta_movement ON fi_group=id_group
	 WHERE id_group>0 AND fi_parent_group>0 GROUP BY fi_parent_group) m ON c.id_group=m.child WHERE parent.id_group=m.fi_parent_group;
	UPDATE tkey_character AS c SET db_currently_moving=g.db_currently_moving,dy_move_direction=g.dy_move_direction,di_speed_selected=g.di_speed_selected,
	 db_soul_currently_moving=g.db_currently_moving,dy_soul_move_direction=g.dy_move_direction,di_soul_speed_selected=g.di_speed_selected
	 FROM tkey_group g JOIN tdta_movement m ON g.id_group=m.fi_group
	 WHERE c.fi_group=g.id_group AND g.id_group>0 AND c.id_character>0 AND NOT c.db_separated_soul;
	UPDATE tkey_character AS c SET db_soul_currently_moving=g.db_currently_moving,dy_soul_move_direction=g.dy_move_direction,di_soul_speed_selected=g.di_speed_selected
	 FROM tkey_group g JOIN tdta_movement m ON g.id_group=m.fi_group
	 WHERE c.fi_soul_in_group=g.id_group AND g.id_group>0 AND c.id_character>0 AND c.db_separated_soul;`)
	return err
}
