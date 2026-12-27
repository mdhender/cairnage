// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
)

// Apply_Health_And_Fatigue_Loss_By_Ailments (msim_day_begin:891). The
// character health branch is not scoped by game. Both calculated writes
// and the duration increment are commented out in February (#35). Still
// evaluate the arithmetic: NULL stops day-begin processing before pruning.
func (s *simulation) applyAilments(ctx context.Context) error {
	for _, pass := range []struct{ query, update string }{
		{`SELECT x.fi_character,x.fi_ailment,c.dd_current_freshness-a.dn_fatigue_reduction,
			c.dd_current_health-a.dn_health_loss*x.di_multiple_application
			FROM trel_character_x_ailment x JOIN tkey_character c ON c.id_character=x.fi_character
			JOIN tfix_ailment a ON a.id_ailment=x.fi_ailment
			WHERE x.db_momentarily_ineffective=0 AND ((c.cf_physical_game=? AND a.dn_fatigue_reduction>0)
			OR a.dn_health_loss*x.di_multiple_application>0) ORDER BY 1,2`,
			`UPDATE trel_character_x_ailment SET dl_ailment_duration=dl_ailment_duration WHERE fi_character=? AND fi_ailment=?`},
		{`SELECT x.fi_soldier_unit,x.fi_ailment,u.dn_freshness-a.dn_fatigue_reduction,u.dn_unwounded-a.dn_health_loss
			FROM trel_soldier_unit_x_ailment x JOIN tkey_soldier_unit u ON u.id_soldier_unit=x.fi_soldier_unit
			JOIN tkey_group g ON g.id_group=u.fi_group JOIN tfix_ailment a ON a.id_ailment=x.fi_ailment
			WHERE g.cf_physical_game=? AND x.db_momentarily_ineffective=0
			AND (a.dn_fatigue_reduction>0 OR a.dn_health_loss>0) ORDER BY 1,2`,
			`UPDATE trel_soldier_unit_x_ailment SET dl_ailment_duration=dl_ailment_duration WHERE fi_soldier_unit=? AND fi_ailment=?`},
	} {
		rows, err := s.db.QueryContext(ctx, pass.query, s.game)
		if err != nil {
			return err
		}
		var keys [][2]int
		for rows.Next() {
			var key [2]int
			var freshness, health float64
			if err = rows.Scan(&key[0], &key[1], &freshness, &health); err != nil {
				break
			}
			keys = append(keys, key)
		}
		rows.Close()
		for _, key := range keys {
			if _, err := s.db.ExecContext(ctx, pass.update, key[0], key[1]); err != nil {
				return err
			}
		}
		if err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	return nil
}

// Beginning_of_Simulation_Day_Resets (msim_day_begin:75). The original
// deletion checks position existence across all games, not activity.
func (s *simulation) startDay(ctx context.Context) error {
	const procedure = "msim_day_begin: Beginning_of_Simulation_Day_Resets"
	s.record(ctx, false, procedure, "Beginning_of_Simulation_Day_Resets")
	if err := s.applyAilments(ctx); err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM tdta_order_to_be_executed WHERE fi_position NOT IN
		(SELECT id_position FROM tkey_Mystic_Realms_position)`)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if n > 0 {
		s.record(ctx, false, procedure, fmt.Sprintf("Deleted %d orders for missing positions", n))
	}
	if err != nil {
		return err
	}
	if err := s.recoverDay(ctx); err != nil {
		return err
	}
	if err := s.subtractDuties(ctx); err != nil {
		s.record(ctx, true, "msim_day_begin: Subtract_Time_For_Duties", err.Error())
	}
	return ctx.Err()
}
