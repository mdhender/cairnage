// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

const recoveryFixture = `
INSERT INTO tkey_map(id_map,fi_plane,fi_game,ds_key_code_german) VALUES(1,1,7,'A'),(2,2,8,'B');
INSERT INTO tkey_plane(id_plane,db_material) VALUES(1,1),(2,0);
INSERT INTO tkey_area(fi_map,dn_magic_flux,fi_terrain_type) VALUES(1,2,5),(2,1,4);
INSERT INTO tfix_climate_zone(id_climate_zone) VALUES(2);
INSERT INTO trel_climate_zone_x_season(fi_climate_zone,fi_season,fi_temperature) VALUES(2,5,7);
INSERT INTO tkey_race(id_race,db_magical) VALUES(1,0),(2,1);
INSERT INTO tfix_celestial_rank(id_celestial_rank) VALUES(1);
INSERT INTO tkey_title(id_title) VALUES(0);
INSERT INTO tkey_people(id_people,fi_std_elite_soldier_type) VALUES(0,1);
INSERT INTO tkey_rural_pop_group(fi_estate) VALUES(0);
INSERT INTO tkey_urban_pop_group(id_urban_pop_group) VALUES(0);
INSERT INTO tfix_special_ability(id_special_ability,db_magical_if_by_character) VALUES(8,0),(9,0);
INSERT INTO tdta_equipment(id_equipment) VALUES(0),(1);
INSERT INTO tkey_group(id_group,fi_parent_group,fi_map,cf_physical_game,cf_ordering_game) VALUES(1,2,0,7,7),(2,0,1,7,7),(3,0,2,7,7);
INSERT INTO tkey_soldier_type(id_soldier_type) VALUES(1);
INSERT INTO tkey_soldier_unit(id_soldier_unit,fi_soldier_type,fi_group,dl_amount,dn_time_left,dn_unwounded,dn_freshness,db_prisoners)
VALUES(4,1,1,5,0,.5,.2,1),(5,1,3,2,0,1,1,0),(6,1,1,1,0,0,1,0);
INSERT INTO ttmp_character_day_begin(id_character) VALUES(99);
INSERT INTO ttmp_soldier_unit_day_begin(id_soldier_unit) VALUES(99);`

func TestRecoveryDay(t *testing.T) {
	db := simulationDB(t, recoveryFixture+`
 INSERT INTO tkey_character(id_character,cf_ordering_game,cf_physical_game,fi_body_map,fi_soul_map,fi_race,dd_current_health,dd_current_freshness,dd_current_soul_health,dn_time_left,fi_travel_equipment,db_separated_soul) VALUES
 (0,7,7,1,1,1,1,0,1,0,1,0),(1,7,7,1,1,1,.5,.1,0,-.5,1,0),(2,7,7,1,1,1,.5,0,.999,1,0,0),
 (3,7,7,1,1,2,.5,0,1,0,0,0),(4,7,7,1,2,1,.5,0,-.5,-1,0,1),(5,7,8,1,1,1,1,0,1,0,0,0),
 (6,7,7,1,1,1,0,0,1,0,0,0),(7,7,7,1,1,1,.5,.8,1,1,0,0),(8,7,7,2,2,1,1,0,1,0,0,0);
 INSERT INTO tfix_character_trait(id_character_trait) VALUES(13);
 INSERT INTO trel_character_x_character_trait VALUES(1,13,1,0);
 INSERT INTO trel_character_x_special_ability VALUES(2,9,0),(7,8,0);
 INSERT INTO tfix_ailment(id_ailment,dn_constitution_factor) VALUES(1,.5),(2,3);
 INSERT INTO trel_soldier_unit_x_ailment VALUES(4,1,1,0),(4,2,1,1);
 CREATE TABLE statuses(status INT);
 CREATE TRIGGER observe AFTER UPDATE OF fi_simulation_status ON tkey_Mystic_Realms_game BEGIN INSERT INTO statuses VALUES(new.fi_simulation_status); END;`)
	s := simulation{db: db, game: 7, scenario: 4, simulationDay: simulationDay{date: 13}}
	if err := s.recoverDay(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT coalesce(group_concat(ds_entry_text),'') FROM tdta_simulation_log WHERE db_error`, "")
	checkValue(t, db, `SELECT group_concat(status ORDER BY rowid) FROM statuses`, "3,1")
	checkValue(t, db, `SELECT count(*) FROM tdta_organizational_threads WHERE db_being_executed AND db_finished`, "2")
	checkValue(t, db, `SELECT (SELECT count(*) FROM ttmp_character_day_begin)+count(*) FROM ttmp_soldier_unit_day_begin`, "0")
	checkValue(t, db, `SELECT group_concat(printf('%g/%g/%g/%d',dd_current_health,dd_current_freshness,dn_time_left,fi_current_equipment) ORDER BY id_character) FROM tkey_character`,
		"1/0/0/0,0.460156/0/1.16667/1,1/1/1/0,0.5/0.5/1/0,0.501563/1/0/0,1/0/0/0,0/0/0/0,0.53125/1/1/0,1/1/1/0")
	checkValue(t, db, `SELECT count(*) FROM tkey_character WHERE id_character=1 AND dd_current_soul_health BETWEEN .01128 AND .01130 OR id_character=2 AND dd_current_soul_health=1 OR id_character=4 AND dd_current_soul_health BETWEEN -.49 AND -.4`, "3")
	checkValue(t, db, `SELECT group_concat(printf('%g/%g/%g',dn_unwounded,dn_freshness,dn_time_left) ORDER BY id_soldier_unit) FROM tkey_soldier_unit`, "0.500176/0.45/1,1/1/0,0/1/0")
}

func TestRecoveryRangeBoundaries(t *testing.T) {
	db := simulationDB(t, recoveryFixture+`
 WITH RECURSIVE ids(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM ids WHERE n<1002)
 INSERT INTO tkey_character(id_character,cf_ordering_game,cf_physical_game,fi_body_map,fi_soul_map,dn_time_left)
 SELECT 2*n,7,CASE WHEN n IN (1,1001,1002) THEN 7 ELSE 8 END,1,1,0 FROM ids;
 CREATE TABLE staged(id INT PRIMARY KEY);
 CREATE TRIGGER count_stage AFTER INSERT ON ttmp_character_day_begin BEGIN INSERT INTO staged VALUES(new.id_character); END;`)
	s := simulation{db: db, game: 7, scenario: 4, simulationDay: simulationDay{date: 13}}
	if err := s.recoverDay(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(printf('%d-%d',dl_lower_bound,dl_upper_bound) ORDER BY dl_lower_bound) FROM tdta_organizational_threads WHERE fi_gobject_type=6 AND db_finished`, "2-2002,2004-2004")
	checkValue(t, db, `SELECT group_concat(id ORDER BY id) FROM staged`, "2,2002,2004")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error`, "0")
}

func TestRecoveryLocalWarnings(t *testing.T) {
	db := simulationDB(t, recoveryFixture+`
 INSERT INTO tkey_character(id_character,cf_ordering_game,cf_physical_game,fi_body_map,fi_soul_map,dn_time_left) VALUES(1,7,7,1,1,0);
 CREATE TRIGGER fail_stage BEFORE INSERT ON ttmp_character_day_begin BEGIN SELECT RAISE(ABORT,'stage'); END;
 CREATE TRIGGER fail_flush BEFORE UPDATE ON tkey_soldier_unit BEGIN SELECT RAISE(ABORT,'flush'); END;`)
	s := simulation{db: db, game: 7, scenario: 4, simulationDay: simulationDay{date: 13}}
	if err := s.recoverDay(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(ds_procedure ORDER BY id_simulation_log_entry) FROM tdta_simulation_log WHERE db_error`, "msim_day_begin: Do_Character_Checks,msim_day_begin: Flush_Local_Tables_To_Main_Tables")
	checkValue(t, db, `SELECT count(*) FROM tdta_organizational_threads WHERE db_finished`, "2")
	checkValue(t, db, `SELECT id_soldier_unit FROM ttmp_soldier_unit_day_begin`, "4")
	checkValue(t, db, `SELECT fi_simulation_status FROM tkey_Mystic_Realms_game WHERE id_game=7`, "1")
}

func TestRecoveryAreaCache(t *testing.T) {
	db := simulationDB(t, recoveryFixture+`
	INSERT INTO tkey_habitation(id_habitation,fi_map) VALUES(9,1);
	INSERT INTO tkey_item(id_item,dn_weight,db_money,dn_money_value) VALUES(1,1,1,2);
	INSERT INTO tkey_character(id_character,fi_habitation,fi_soul_in_habitation,cf_physical_game,fi_social_class,dd_current_health)
	 VALUES(1,9,9,7,2,.5),(2,9,9,7,2,.5);
	INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(1,1,1),(2,1,1);`)
	w := recoveryWorker{simulation: &simulation{db: db, game: 7, scenario: 4, simulationDay: simulationDay{date: 13}}, areas: make(map[recoveryLocation]recoveryArea)}
	w.calendar(t.Context())
	// Separate ranges force a known visit order. Only the cache hit retains
	// the habitation for the money check (#37).
	for _, id := range []int{2, 1} {
		if err := w.checkRange(t.Context(), 6, id, id); err != nil {
			t.Fatal(err)
		}
	}
	a := w.areas[recoveryLocation{town: 9}]
	if len(w.areas) != 1 || !a.habitation || a.terrain != 5 || a.temperature != 7 || a.flux != 2 {
		t.Fatalf("unexpected cache: %+v", w.areas)
	}
	checkValue(t, db, `SELECT group_concat(printf('%g',dd_current_health) ORDER BY id_character) FROM ttmp_character_day_begin WHERE id_character<3`, "0.5125,0.50625")
	checkValue(t, db, `SELECT count(*) FROM tkey_character WHERE dd_current_health=.5`, "2")
}
