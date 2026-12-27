// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

// Character_Checks_Passage_Of_Time. Death is staged, not immediate: a
// character who dies here can still be charged and evicted on this pass.
func (s *simulation) worldPassage(ctx context.Context, c *worldCharacter, loc recoveryLocation) error {
	c.age.Float64 += 1.0 / 361
	if c.age.Valid && c.age.Float64 > c.life {
		var undead bool
		err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_character_x_mutation JOIN tkey_mutation ON id_mutation=fi_mutation
 WHERE fi_character=? AND NOT db_momentarily_ineffective AND db_undead)`, c.id).Scan(&undead)
		if err != nil {
			s.record(ctx, true, "mstd_game_object: Is_Undead", err.Error())
		}
		if !undead {
			c.health = 0
			s.worldEvent(ctx, c, 73, [2]string{})
		}
	}
	if c.position <= 0 {
		return nil
	}
	if loc.dungeon > 0 {
		if err := s.db.QueryRowContext(ctx, `SELECT fi_building FROM tkey_dungeon WHERE id_dungeon=?`, loc.dungeon).Scan(&loc.building); err != nil {
			return err
		}
	}
	if loc.building <= 0 {
		return nil
	}
	var fee float64
	var building [2]string
	var estate int
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(dn_entry_fee,0),coalesce(ds_building_name,''),coalesce(ds_building_name_german,''),fi_map,fi_x_coord,fi_y_coord,fi_habitation,fi_estate FROM tkey_building WHERE id_building=?`, loc.building).Scan(&fee, &building[0], &building[1], &loc.world, &loc.x, &loc.y, &loc.town, &estate)
	if err != nil || fee <= 0 {
		return err
	}
	paid, err := s.getMoney(ctx, restCharacter, c.id, float64(float32(fee)))
	if err != nil {
		s.record(ctx, true, "msim_economy: Get_Money_From", err.Error())
	}
	if paid {
		return nil
	}
	s.worldEvent(ctx, c, 75, building)
	if err := s.worldEvict(ctx, c, loc, estate); err != nil {
		s.record(ctx, true, "mstd_game_object: Relocate_GOB_Kernel", err.Error())
	}
	return nil
}

func (s *simulation) worldEvent(ctx context.Context, c *worldCharacter, text int, building [2]string) {
	// Create_Report defaults to position zero. Link_Report identifies the recipient.
	p := supplyPerson{simulation: s, id: c.id}
	err := s.db.QueryRowContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,fi_player_position,dl_module_day,db_non_proportional_font)
 SELECT 4,?,0,?,db_use_non_proportional_font FROM tfix_report_type WHERE id_report_type=4 RETURNING id_report`, s.game, s.date).Scan(&p.report)
	if err != nil {
		s.record(ctx, true, "mstd_report: Create_Report", err.Error())
	} else if _, err := s.db.ExecContext(ctx, `INSERT INTO trel_report_x_character(fi_report,fi_character) VALUES(?,?)`, p.report, c.id); err != nil {
		s.record(ctx, true, "mstd_report: Link_Report", err.Error())
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		s.record(ctx, true, "mstd_date: Datenumber_to_Fancystring", err.Error())
	}
	name := [2]string{c.name.String, c.german.String}
	choice := text + int(s.random.Float64()*2)
	if text == 73 {
		p.supplyText(ctx, choice, "Died of old age.", "An Altersschwäche gestorben.", name, [2]string{date, datum})
	} else {
		p.supplyText(ctx, choice, "Cannot pay the building fee.", "Die Gebühr kann nicht bezahlt werden.", name, building, [2]string{date, datum})
	}
}

// Free_to_Relocate and Relocate_GOB_Kernel, character branch (#72).
func (s *simulation) worldEvict(ctx context.Context, c *worldCharacter, loc recoveryLocation, estate int) error {
	var anchored, domain bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_character_x_mutation JOIN tkey_mutation ON id_mutation=fi_mutation WHERE fi_character=? AND db_anchors_soul_to_current_location),
 EXISTS(SELECT 1 FROM trel_super_consciousness_x_area WHERE fi_character=6)`, c.id).Scan(&anchored, &domain)
	if err != nil {
		return err
	}
	if anchored {
		_, err := s.db.ExecContext(ctx, `UPDATE tkey_text SET dl_times_used=dl_times_used+1 WHERE id_text=?`, 54+int(s.random.Float64()*2))
		return err
	}
	if domain {
		s.record(ctx, true, "mstd_game_object: Free_to_Relocate", "FindFirst: area coordinates not in recordset")
		return nil
	}
	if estate > 0 {
		s.record(ctx, true, "mstd_game_object: Relocate_GOB_Kernel", "Game object type of estate is an illegal location for characters, given")
	}
	if loc.world == 0 {
		loc.x, loc.y = 0, 0
	}
	fields := `fi_soul_in_building=0,fi_soul_in_dungeon=0,fi_soul_in_dungeon_level=0,fi_soul_in_group=0,fi_soul_in_habitation=?1,
 fi_soul_map=?2,fi_soul_x_coord=?3,fi_soul_y_coord=?4,dy_soul_move_direction=1,dy_soul_half_axis=1,dd_soul_traverse_point=0,db_soul_traversing_edge=0`
	if !c.separated {
		fields += `,fi_building=0,fi_dungeon=0,fi_dungeon_level=0,fi_group=0,fi_habitation=?1,
 fi_body_map=?2,fi_body_x_coord=?3,fi_body_y_coord=?4,dy_move_direction=1,dy_half_axis=1,dd_traverse_point=0,db_is_fleet=0`
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_character SET `+fields+` WHERE id_character=?5`, loc.town, loc.world, loc.x, loc.y, c.id)
	return err
}
