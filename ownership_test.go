// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

func TestRecalculatePositions(t *testing.T) {
	s := restSimulation(t, `
	INSERT INTO tkey_map(id_map,fi_game,ds_key_code_german) VALUES(2,8,'B');
	INSERT INTO tkey_character(id_character,fi_body_map,fi_soul_map) VALUES(0,1,1);
	INSERT INTO tkey_character(id_character,fi_controlling_character,fi_body_map,fi_soul_map,db_separated_soul,cf_ordering_game_position,cf_ordering_game)
	 VALUES(24,23,1,2,1,77,77);
	INSERT INTO tkey_title(id_title,fi_title_holder) VALUES(9,23);
	INSERT INTO tkey_estate(id_estate,fi_map,fi_x_coord,fi_y_coord,fi_current_ruler) VALUES(3,2,1,1,9);
	INSERT INTO tkey_habitation(id_habitation,fi_map,fi_current_ruler) VALUES(4,2,9);
	INSERT INTO tkey_building(id_building,fi_estate,fi_titular_possession,fi_bookkeeping,fi_location_in_habitation,fi_creation_origin)
	 VALUES(5,3,9,NULL,NULL,NULL);
	INSERT INTO tkey_dungeon(id_dungeon,fi_building) VALUES(6,5);`)
	s.recalculatePositions(t.Context())
	checkValue(t, s.db, `SELECT coalesce(group_concat(ds_entry_text),'') FROM tdta_simulation_log WHERE db_error`, "")
	checkValue(t, s.db, `SELECT group_concat(printf('%d/%d/%d',cf_ordering_game_position,cf_ordering_game,cf_physical_game) ORDER BY id_character) FROM tkey_character WHERE id_character>0`, "11/7/7,11/7/7,11/7/7,0/0/8")
	checkValue(t, s.db, `SELECT count(*) FROM tkey_group WHERE cf_ordering_game_position=11 AND cf_physical_game=7`, "2")
	checkValue(t, s.db, `SELECT count(*) FROM tkey_building WHERE cf_ordering_game=7 AND cf_physical_game=8 AND fi_bookkeeping IS NULL`, "1")
	checkValue(t, s.db, `SELECT cf_physical_game FROM tkey_dungeon`, "8")
	checkValue(t, s.db, `SELECT cf_ordering_game_position FROM tkey_estate`, "11")
	if _, err := s.db.Exec(`UPDATE tkey_character SET fi_controlling_character=0 WHERE id_character=22`); err != nil {
		t.Fatal(err)
	}
	s.recalculatePositions(t.Context())
	checkValue(t, s.db, `SELECT count(*) FROM tkey_character WHERE cf_ordering_game>0`, "1")
	checkValue(t, s.db, `SELECT cf_ordering_game FROM tkey_group WHERE id_group=32`, "0")
	checkValue(t, s.db, `SELECT cf_ordering_game FROM tkey_estate`, "0")
	checkValue(t, s.db, `SELECT cf_ordering_game FROM tkey_building`, "0")
	// Habitations retain stale ownership after the ruler loses control (#43).
	checkValue(t, s.db, `SELECT cf_ordering_game FROM tkey_habitation`, "7")
}
