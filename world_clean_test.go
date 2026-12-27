// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCleanWorld(t *testing.T) {
	// Position 11 controls 21, 22 and 22's follower 23, who is released and
	// leads group 33. Groups 31 and 32 (a subgroup) belong to the removed
	// characters. Texts 902 and equipment 72 are shared with resident 24.
	s := restSimulation(t, `
	INSERT INTO tfix_character_usage(id_current_usage) VALUES(1),(3),(4);
	INSERT INTO tfix_skill(id_skill) VALUES(18);
	INSERT INTO tfix_alignment(id_alignment) VALUES(0);
	INSERT INTO tkey_faith(id_faith,fi_alignment) VALUES(1,0);
	INSERT INTO tkey_character(id_character,fi_body_map,fi_soul_map) VALUES(0,1,1);
	INSERT INTO tkey_text(id_text) VALUES(0),(901),(902),(903);
	INSERT INTO tdta_equipment(id_equipment) VALUES(0),(71),(72);
	INSERT INTO trel_equipment_x_item_worn(fi_equipment,fi_item,fi_body_zone) VALUES(71,4,1);
	INSERT INTO tkey_group(id_group,fi_map,fi_x_coord,fi_y_coord,fi_leading_character) VALUES(0,1,0,0,1),(33,1,5,5,23);
	INSERT INTO tkey_habitation(id_habitation,fi_map) VALUES(0,1);
	INSERT INTO tkey_building(id_building,fi_map,fi_x_coord,fi_y_coord,fi_personal_possession,fi_bookkeeping,fi_location_in_habitation,fi_creation_origin)
	 VALUES(0,1,1,1,0,NULL,NULL,NULL),(61,1,3,8,22,NULL,NULL,NULL);
	INSERT INTO tkey_dungeon(id_dungeon,fi_map) VALUES(0,1);
	INSERT INTO tkey_dungeon_level(fi_dungeon,id_dungeon_level) VALUES(0,0);
	INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord) VALUES(1,3,8);
	UPDATE tkey_character SET fi_current_usage=4,fi_background_text=901,fi_travel_equipment=71,cf_ordering_game_position=11 WHERE id_character=21;
	UPDATE tkey_character SET fi_current_usage=3,fi_appearance_text=902,fi_travel_equipment=72,cf_ordering_game_position=11 WHERE id_character=22;
	UPDATE tkey_character SET fi_current_usage=3,cf_ordering_game_position=11 WHERE id_character=23;
	INSERT INTO tkey_character(id_character,fi_body_map,fi_body_x_coord,fi_body_y_coord,fi_soul_map,fi_soul_x_coord,fi_soul_y_coord,fi_appearance_text,fi_travel_equipment)
	 VALUES(24,1,3,8,1,3,8,902,72);
	UPDATE tkey_soldier_unit SET fi_group=33 WHERE id_soldier_unit=51;
	INSERT INTO tkey_soldier_unit(id_soldier_unit,fi_group,fi_soldier_type,fi_owning_character,dl_amount) VALUES(52,33,1,23,3);
	UPDATE tkey_group SET cf_ordering_game_position=11;
	INSERT INTO tdta_report(id_report,fi_game,fi_player_position) VALUES(5,7,11);
	INSERT INTO tdta_simulation_log(fi_game,dl_module_day,db_error,ds_procedure,ds_entry_text) VALUES(7,12,1,'old','warning');
	UPDATE tkey_Mystic_Realms_game SET dm_global_message='Use Special_Action',dm_global_message_german='Special_Action' WHERE id_game=7;`)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "clean.db")
	if _, err := CleanWorld(t.Context(), source, out, CleanPlan{Game: 7, Release: []int{24}}); err == nil {
		t.Fatal("released a character no position controls")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("failed run left %s: %v", out, err)
	}
	r, err := CleanWorld(t.Context(), source, out, CleanPlan{Game: 7, Release: []int{23}, KeepUnits: []int{51},
		Relocate: []GroupArea{{Group: 33, Map: 1, X: 3, Y: 8}}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Positions != 2 || r.Characters != 2 || r.Groups != 2 || r.Units != 1 || r.Texts != 1 || r.Equipment != 1 ||
		r.Released != 1 || r.Moved != 1 || r.Buildings != 1 || r.Cleared["tdta_report"] != 1 {
		t.Fatalf("report %+v", r)
	}
	db, err := OpenDatabase(t.Context(), out)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	checkValue(t, db, `SELECT group_concat(id_character) FROM tkey_character WHERE id_character>0`, "23,24")
	// The released follower leaves the removed subgroup for the area where
	// its top-level group stood.
	checkValue(t, db, `SELECT printf('%d/%d/%d/%d/%d/%d/%d',fi_controlling_character,fi_current_usage,fi_group,fi_soul_in_group,fi_body_map,fi_body_x_coord,fi_body_y_coord)
	 FROM tkey_character WHERE id_character=23`, "0/1/0/0/1/3/8")
	checkValue(t, db, `SELECT group_concat(id_group) FROM tkey_group WHERE id_group>0`, "33")
	checkValue(t, db, `SELECT printf('%d/%d/%d/%d',fi_map,fi_x_coord,fi_y_coord,cf_physical_game) FROM tkey_group WHERE id_group=33`, "1/3/8/7")
	checkValue(t, db, `SELECT group_concat(id_soldier_unit) FROM tkey_soldier_unit`, "51")
	checkValue(t, db, `SELECT fi_personal_possession FROM tkey_building WHERE id_building=61`, "0")
	checkValue(t, db, `SELECT group_concat(id_text) FROM tkey_text WHERE id_text BETWEEN 901 AND 903`, "902,903")
	checkValue(t, db, `SELECT group_concat(id_equipment) FROM tdta_equipment`, "0,72")
	checkValue(t, db, `SELECT count(*) FROM trel_equipment_x_item_worn`, "0")
	checkValue(t, db, `SELECT (SELECT count(*) FROM tkey_Mystic_Realms_position)+(SELECT count(*) FROM tkey_Spielteilnehmer)+(SELECT count(*) FROM tdta_simulation_log)`, "0")
	checkValue(t, db, `SELECT group_concat(id_report) FROM tdta_report`, "0")
	checkValue(t, db, `SELECT quote(dm_global_message)||quote(dm_global_message_german) FROM tkey_Mystic_Realms_game WHERE id_game=7`, "NULLNULL")
	checkValue(t, db, `SELECT (SELECT count(*) FROM tkey_character WHERE cf_ordering_game_position<>0)+(SELECT count(*) FROM tkey_group WHERE cf_ordering_game_position<>0)`, "0")
	checkValue(t, s.db, `SELECT count(*) FROM tkey_character WHERE id_character IN (21,22)`, "2")
}
