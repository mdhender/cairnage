// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

// Subtract_Time_For_Duties (msim_day_begin:948). Recheck remaining
// time after each pass: a duty may take it below zero, but not further.
func (s *simulation) subtractDuties(ctx context.Context) error {
	w := recoveryWorker{simulation: s}
	const character = `SELECT id_character,db_separated_soul,0,dn_daily_time_cost FROM tkey_character c `
	for i, q := range []string{
		character + `JOIN tdta_character_duty d ON d.fi_character=c.id_character`,
		character + `JOIN tdta_group_duty d ON d.fi_group=c.fi_soul_in_group AND d.fi_group>0`,
		`SELECT id_soldier_unit,0,u.fi_group,dn_daily_time_cost FROM tkey_soldier_unit u
		 JOIN tkey_group c ON c.id_group=u.fi_group JOIN tdta_group_duty d ON d.fi_group=c.id_group AND d.fi_group>0`,
		character + `JOIN tkey_group g ON g.id_group=c.fi_soul_in_group AND g.id_group>0
		 JOIN tdta_group_duty d ON d.fi_group=g.fi_parent_group AND d.fi_group>0`,
	} {
		id, table := "id_character", "tkey_character"
		if i == 2 {
			id, table = "id_soldier_unit", "tkey_soldier_unit"
		}
		rows, err := s.db.QueryContext(ctx, q+` JOIN tfix_duty_type ON id_duty_type=d.fi_duty_type
		 WHERE c.cf_physical_game=? AND id_duty_type>0 AND dn_daily_time_cost>0 AND `+id+`>0 ORDER BY 1`, s.game)
		if err != nil {
			return err
		}
		type duty struct {
			member recoveryMember
			cost   float64
		}
		var duties []duty
		for rows.Next() {
			var d duty
			d.member.soldier = i == 2
			if err := rows.Scan(&d.member.id, &d.member.separated, &d.member.group, &d.cost); err != nil {
				rows.Close()
				return err
			}
			duties = append(duties, d)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, d := range duties {
			loc, _, err := w.mapLocation(ctx, w.location(ctx, d.member))
			var game int
			if err == nil {
				err = s.db.QueryRowContext(ctx, `SELECT fi_game FROM tkey_map WHERE id_map=?`, loc.world).Scan(&game)
			}
			if err != nil {
				s.record(ctx, true, "mstd_game_object: Game_Of", err.Error())
				continue
			}
			if game != s.game {
				continue
			}
			if _, err := s.db.ExecContext(ctx, `UPDATE `+table+` SET dn_time_left=dn_time_left-? WHERE `+id+`=? AND dn_time_left>=0`, d.cost, d.member.id); err != nil {
				return err
			}
		}
	}
	return nil
}
