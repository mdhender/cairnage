// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

// Recalculate_Positional_Fields (msim_day_end:3213). Each routine has
// its own warning exit. Earlier statements survive a later rejection.
func (s *simulation) recalculatePositions(ctx context.Context) {
	if err := s.storePositions(ctx); err != nil {
		s.record(ctx, true, "morg_player_report_generate_all: Store_Game_Position_Belonging_To", err.Error())
	}
	if _, err := s.db.ExecContext(ctx, physicalGames); err != nil {
		s.record(ctx, true, "msim_day_end: Store_Physical_Game_Belonging", err.Error())
	}
	if err := s.storeOrderingGames(ctx); err != nil {
		s.record(ctx, true, "msim_day_end: Store_Game_Belonging", err.Error())
	}
}

// The reset is global and deliberately omits habitations (#43). Only
// the seed query is scenario-scoped. Inactive positions participate too.
func (s *simulation) storePositions(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tkey_character SET cf_ordering_game_position=0;
	UPDATE tkey_building SET cf_ordering_game_position=0;
	UPDATE tkey_group SET cf_ordering_game_position=0;
	UPDATE tkey_title SET cf_ordering_game_position=0;
	UPDATE tkey_estate SET cf_ordering_game_position=0;
	UPDATE tkey_character SET cf_ordering_game_position=p.position FROM (
	 SELECT fi_main_character,min(id_position) AS position FROM tkey_Mystic_Realms_position
	 WHERE fi_game IN (SELECT fi_game FROM trel_Mystic_Realms_module_in_scenario WHERE fi_scenario=?)
	 GROUP BY fi_main_character) p WHERE id_character=p.fi_main_character AND id_character>0`, s.scenario)
	if err != nil {
		return err
	}
	// gci_MAX_CHARACTER_CONTROL_TREE_DEPTH. Each UPDATE FROM reads the
	// previous pass, including when a main character has a controller.
	for range 2 {
		_, err := s.db.ExecContext(ctx, `UPDATE tkey_character AS c SET cf_ordering_game_position=p.cf_ordering_game_position
		 FROM tkey_character p WHERE p.id_character=c.fi_controlling_character AND p.id_character>0
		 AND c.id_character>0 AND p.cf_ordering_game_position>0`)
		if err != nil {
			return err
		}
	}
	for _, link := range []struct{ target, source, field string }{
		{"title", "character", "fi_title_holder"},
		{"estate", "title", "fi_current_ruler"},
		{"habitation", "title", "fi_current_ruler"},
		{"group", "character", "fi_leading_character"},
		{"building", "character", "fi_personal_possession"},
		{"building", "title", "fi_titular_possession"},
	} {
		_, err := s.db.ExecContext(ctx, `UPDATE tkey_`+link.target+` AS t SET cf_ordering_game_position=p.cf_ordering_game_position
		 FROM tkey_`+link.source+` p WHERE t.`+link.field+`=p.id_`+link.source+` AND t.`+link.field+`>0
		 AND t.id_`+link.target+`>0 AND p.cf_ordering_game_position>0`)
		if err != nil {
			return err
		}
	}
	return nil
}

// Store_Physical_Game_Belonging (msim_day_end:3075) follows the soul,
// not the body, and copies parent group locations exactly once.
const physicalGames = `
UPDATE tkey_character SET cf_physical_game=0;
UPDATE tkey_building SET cf_physical_game=0;
UPDATE tkey_dungeon SET cf_physical_game=0;
UPDATE tkey_group SET cf_physical_game=0;

UPDATE tkey_building AS b SET cf_physical_game=m.fi_game FROM tkey_map m WHERE b.fi_map=m.id_map AND b.fi_map>0;
UPDATE tkey_building AS b SET cf_physical_game=m.fi_game FROM tkey_estate e JOIN tkey_map m ON e.fi_map=m.id_map WHERE b.fi_estate=e.id_estate AND b.fi_estate>0;
UPDATE tkey_building AS b SET cf_physical_game=m.fi_game FROM tkey_habitation h JOIN tkey_map m ON h.fi_map=m.id_map WHERE b.fi_habitation=h.id_habitation AND b.fi_habitation>0;

UPDATE tkey_dungeon AS d SET cf_physical_game=m.fi_game FROM tkey_map m WHERE d.fi_map=m.id_map AND d.fi_map>0;
UPDATE tkey_dungeon AS d SET cf_physical_game=b.cf_physical_game FROM tkey_building b WHERE d.fi_building=b.id_building AND d.fi_building>0;
UPDATE tkey_dungeon AS d SET cf_physical_game=m.fi_game FROM tkey_habitation h JOIN tkey_map m ON h.fi_map=m.id_map WHERE d.fi_habitation=h.id_habitation AND d.fi_habitation>0;

UPDATE tkey_group AS g SET cf_physical_game=m.fi_game FROM tkey_map m WHERE g.fi_map=m.id_map AND g.fi_map>0;
UPDATE tkey_group AS g SET cf_physical_game=d.cf_physical_game FROM tkey_dungeon d WHERE g.fi_dungeon=d.id_dungeon AND g.fi_dungeon>0;
UPDATE tkey_group AS g SET cf_physical_game=m.fi_game FROM tkey_habitation h JOIN tkey_map m ON h.fi_map=m.id_map WHERE g.fi_habitation=h.id_habitation AND g.fi_habitation>0;
UPDATE tkey_group AS g SET cf_physical_game=b.cf_physical_game FROM tkey_building b WHERE g.fi_building=b.id_building AND g.fi_building>0;
UPDATE tkey_group AS g SET cf_physical_game=p.cf_physical_game FROM tkey_group p WHERE g.fi_parent_group=p.id_group AND g.fi_parent_group>0;

UPDATE tkey_character AS c SET cf_physical_game=m.fi_game FROM tkey_map m WHERE c.fi_soul_map=m.id_map AND c.fi_soul_map>0;
UPDATE tkey_character AS c SET cf_physical_game=b.cf_physical_game FROM tkey_building b WHERE c.fi_soul_in_building=b.id_building AND c.fi_soul_in_building>0;
UPDATE tkey_character AS c SET cf_physical_game=m.fi_game FROM tkey_habitation h JOIN tkey_map m ON h.fi_map=m.id_map WHERE c.fi_soul_in_habitation=h.id_habitation AND c.fi_soul_in_habitation>0;
UPDATE tkey_character AS c SET cf_physical_game=d.cf_physical_game FROM tkey_dungeon d WHERE c.fi_soul_in_dungeon=d.id_dungeon AND c.fi_soul_in_dungeon>0;
UPDATE tkey_character AS c SET cf_physical_game=g.cf_physical_game FROM tkey_group g WHERE c.fi_soul_in_group=g.id_group AND c.fi_soul_in_group>0;`

func (s *simulation) storeOrderingGames(ctx context.Context) error {
	for _, stmt := range []string{
		` SET cf_ordering_game=0`,
		` SET cf_ordering_game=p.fi_game FROM tkey_Mystic_Realms_position p WHERE cf_ordering_game_position=p.id_position AND p.id_position>0`,
	} {
		for _, table := range []string{"habitation", "estate", "group", "building", "character"} {
			if _, err := s.db.ExecContext(ctx, `UPDATE tkey_`+table+stmt); err != nil {
				return err
			}
		}
	}
	return nil
}
