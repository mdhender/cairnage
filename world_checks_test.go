// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

const worldCheckFixture = `
 INSERT INTO tfix_Mystic_Realms_simulation_status VALUES(4,'checks');
 INSERT INTO tkey_map(id_map,fi_game,ds_key_code_german) VALUES(1,7,'A'),(2,8,'B');
 INSERT INTO tkey_race(id_race,dn_life_span) VALUES(1,50);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(73,'Old <#1>','Alt <#1>'),(74,'Old <#1>','Alt <#1>'),(75,'Left <#2>','Aus <#2>'),(76,'Left <#2>','Aus <#2>');`

func TestWorldChecks(t *testing.T) {
	s := paymentSimulation(t, worldCheckFixture+`
 CREATE TABLE statuses(status INT);
 CREATE TRIGGER observe AFTER UPDATE OF fi_simulation_status ON tkey_Mystic_Realms_game BEGIN INSERT INTO statuses VALUES(new.fi_simulation_status); END;
 INSERT INTO tkey_character(id_character,cf_ordering_game,cf_physical_game,fi_body_map,fi_soul_map,dd_age,dd_current_health,dd_current_freshness,cf_wealth,ds_first_name,cf_name_presented,cf_name_presented_german,fi_character_class) VALUES
 (2,7,8,1,1,50,1,NULL,10,'Leo','old','alt',1),(3,7,7,1,1,60,.5,.4,10,'A',NULL,NULL,0),(4,7,7,1,1,60,0,1,10,NULL,NULL,NULL,0),(5,8,7,1,1,60,1,1,10,NULL,NULL,NULL,0);
 INSERT INTO tkey_mutation(id_mutation,db_undead) VALUES(1,1);
 INSERT INTO trel_character_x_mutation(fi_character,fi_mutation,dy_counter,db_momentarily_ineffective) VALUES(2,1,1,1),(3,1,1,0);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dd_experience_points) VALUES(2,1,200),(2,2,999);
 INSERT INTO trel_skill_x_character_class(fi_character_class,fi_skill,fi_skill_class_relation) VALUES(1,1,2),(1,2,1);
 INSERT INTO trel_character_class_titulation(fi_character_class,fi_character_class_level,ds_titulation,ds_titulation_german) VALUES(1,1,'Knight','Ritter');
 INSERT INTO trel_character_x_item VALUES(2,2,2,.5,.5),(3,1,0,.5,1);
 UPDATE tkey_group SET fi_leading_character=2 WHERE id_group=1;
 INSERT INTO trel_group_x_item VALUES(1,1,5,0,1);
 INSERT INTO tkey_soldier_unit(id_soldier_unit,fi_soldier_type,fi_group,dl_amount,dn_freshness) VALUES(1,1,1,2,.3);
 INSERT INTO ttmp_soldier_unit_day_end(id_soldier_unit,dn_freshness) VALUES(1,1);
 INSERT INTO ttmp_character_day_end(id_character) VALUES(5);
 INSERT INTO tkey_habitation(id_habitation,fi_map,cf_inhabitants) VALUES(3,1,8),(4,2,8),(5,1,8);
 INSERT INTO tkey_urban_pop_group(id_urban_pop_group,fi_habitation) VALUES(1,3),(2,3);
 INSERT INTO trel_urban_pop_subgroup(fi_urban_pop_group,fi_profession_category,dl_number_of_individuals) VALUES(1,1,100),(2,2,20);`)
	if err := s.worldChecks(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT coalesce(group_concat(ds_entry_text),'') FROM tdta_simulation_log WHERE db_error`, "")
	checkValue(t, s.db, `SELECT group_concat(status ORDER BY rowid) FROM statuses`, "4,1")
	checkValue(t, s.db, `SELECT group_concat(fi_gobject_type ORDER BY fi_gobject_type) FROM tdta_organizational_threads WHERE db_finished AND db_being_executed AND fi_Mystic_Realms_simulation_status=4`, "6,13,25")
	checkValue(t, s.db, `SELECT (SELECT count(*) FROM ttmp_character_day_end)+count(*) FROM ttmp_soldier_unit_day_end`, "0")
	checkValue(t, s.db, `SELECT dn_freshness=.3 FROM tkey_soldier_unit`, "1")
	checkValue(t, s.db, `SELECT group_concat(cf_inhabitants ORDER BY id_habitation) FROM tkey_habitation`, "120,8,0")
	checkValue(t, s.db, `SELECT dd_age=50+1.0/361 AND dd_current_freshness=1 AND dd_current_health=0 AND dn_class_level=1 AND cf_wealth=17.5 AND cf_name_presented='Knight Leo' AND cf_name_presented_german='Ritter Leo' FROM tkey_character WHERE id_character=2`, "1")
	checkValue(t, s.db, `SELECT dd_age>60 AND dd_current_health=.5 AND cf_wealth IS NULL AND cf_name_presented IS NULL FROM tkey_character WHERE id_character=3`, "1")
	checkValue(t, s.db, `SELECT count(*) FROM tkey_character WHERE id_character IN (4,5) AND dd_age=60 AND cf_wealth=10`, "2")
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report JOIN trel_report_x_character ON id_report=fi_report WHERE fi_character=2 AND fi_player_position=0`, "Old Knight Leo")
}

func TestWorldChecksWarnings(t *testing.T) {
	s := paymentSimulation(t, worldCheckFixture+`
 INSERT INTO tkey_character(id_character,fi_body_map,fi_soul_map,cf_ordering_game,ds_first_name,ds_family_name,db_use_family_name,cf_name_presented)
 VALUES(2,1,1,7,printf('%050d',1),printf('%050d',2),1,'old');
 CREATE TRIGGER fail_flush BEFORE UPDATE OF cf_wealth ON tkey_character BEGIN SELECT RAISE(ABORT,'flush'); END;
 INSERT INTO tkey_habitation(id_habitation,fi_map,cf_inhabitants) VALUES(1,1,4);
 INSERT INTO tkey_urban_pop_group(id_urban_pop_group,fi_habitation) VALUES(1,1);
 INSERT INTO trel_urban_pop_subgroup(fi_urban_pop_group,fi_profession_category,dl_number_of_individuals) VALUES(1,1,2147483647),(1,2,1);`)
	if err := s.worldChecks(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT group_concat(ds_procedure ORDER BY ds_procedure) FROM tdta_simulation_log WHERE db_error`, "msim_day_begin: Flush_Local_Tables_To_Main_Tables,msim_day_end: Character_Checks_Corrective_And_Program_Error_Checks,msim_day_end: Habitation_Checks_Corrective_And_Program_Error_Checks")
	checkValue(t, s.db, `SELECT dd_age>20 AND cf_name_presented='old' FROM ttmp_character_day_end`, "1")
	checkValue(t, s.db, `SELECT cf_inhabitants FROM tkey_habitation`, "4")
	checkValue(t, s.db, `SELECT fi_simulation_status FROM tkey_Mystic_Realms_game`, "1")
}

func TestWorldChecksRanges(t *testing.T) {
	s := paymentSimulation(t, worldCheckFixture+`
 WITH RECURSIVE ids(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM ids WHERE n<1002)
 INSERT INTO tkey_character(id_character,cf_ordering_game,fi_body_map,fi_soul_map,fi_race,dd_current_health)
 SELECT 2*n,7,1,1,iif(n=1002,2,1),0 FROM ids;`)
	if err := s.worldChecks(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT group_concat(printf('%d-%d',dl_lower_bound,dl_upper_bound) ORDER BY dl_lower_bound) FROM tdta_organizational_threads WHERE fi_gobject_type=6 AND db_finished`, "2-2002,2004-2004")
	// Only the missing race, not the range of dead characters, leaves an empty snapshot.
	checkValue(t, s.db, `SELECT group_concat(ds_entry_text) FROM tdta_simulation_log WHERE db_error`, "No characters found to update this day.")
}

func TestWorldChecksFees(t *testing.T) {
	s := paymentSimulation(t, worldCheckFixture+`
 INSERT INTO tkey_habitation(id_habitation,fi_map) VALUES(0,1);
 INSERT INTO tkey_dungeon_level(fi_dungeon,id_dungeon_level) VALUES(0,0);
 INSERT INTO tkey_area(fi_map) VALUES(1);
 INSERT INTO tkey_building(id_building,fi_map,fi_creation_origin,fi_location_in_habitation,dn_entry_fee,ds_building_name,ds_building_name_german) VALUES(0,1,NULL,NULL,0,NULL,NULL),(1,1,NULL,NULL,2,'Inn','Hof');
 INSERT INTO tkey_character(id_character,cf_ordering_game,cf_ordering_game_position,fi_building,fi_soul_in_building,db_separated_soul) VALUES(2,7,1,1,1,0),(3,7,1,1,1,0),(4,7,1,1,1,1),(5,7,0,1,1,0);
 INSERT INTO trel_character_x_item VALUES(2,1,5,0,1);`)
	if err := s.worldChecks(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT coalesce(group_concat(ds_entry_text),'') FROM tdta_simulation_log WHERE db_error`, "")
	checkValue(t, s.db, `SELECT cf_wealth=5 AND dl_amount=3 FROM tkey_character JOIN trel_character_x_item ON fi_character=id_character WHERE id_character=2`, "1")
	checkValue(t, s.db, `SELECT group_concat(printf('%d%d',fi_body_map,fi_soul_map) ORDER BY id_character) FROM tkey_character WHERE id_character>=2`, "00,11,01,00")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE dm_text='Left Inn' AND dm_text_german='Aus Hof'`, "2")
}

func TestWorldChecksProperty(t *testing.T) {
	s := paymentSimulation(t, worldCheckFixture+`
 INSERT INTO tkey_title(id_title,fi_title_holder) VALUES(0,0),(1,1);
 INSERT INTO tkey_habitation(id_habitation,fi_map,fi_current_ruler,dd_infrastructure) VALUES(0,1,0,1),(3,1,1,1);
 INSERT INTO tkey_estate(id_estate,fi_map,fi_current_ruler,dn_infrastructure,dn_food,dn_raw_materials,dn_manufactured_goods) VALUES(0,0,0,1,1,1,1),(4,0,1,1,.5,1,1);
 INSERT INTO tfix_profession_category(id_profession_category,dn_productivity) VALUES(1,1);
 INSERT INTO trel_people_x_profession_category(fi_people,fi_profession_category,dn_productivity_factor) VALUES(1,1,1);
 INSERT INTO tfix_social_class(id_social_class,fi_standard_rural_profession) VALUES(1,1);
 INSERT INTO tkey_rural_pop_group(fi_estate,fi_people,fi_race,dn_grown_males) VALUES(4,1,1,1);
 INSERT INTO trel_rural_pop_subgroup(fi_estate,fi_social_class,dl_number_of_individuals) VALUES(4,1,15);
 INSERT INTO tkey_urban_pop_group(id_urban_pop_group,fi_habitation,fi_people,fi_race,dn_grown_males) VALUES(2,3,1,1,1);
 INSERT INTO trel_urban_pop_subgroup(fi_urban_pop_group,fi_profession_category,dl_number_of_individuals) VALUES(2,1,10);
 INSERT INTO tfix_building_type(id_building_type,dd_standard_price) VALUES(1,100);
 INSERT INTO tkey_building(id_building,fi_building_type,fi_habitation,fi_personal_possession,fi_creation_origin,fi_location_in_habitation,dn_condition) VALUES(1,1,3,1,NULL,NULL,.5),(2,1,3,0,NULL,NULL,1);
 INSERT INTO trel_building_x_item(fi_building,fi_item,dl_amount) VALUES(2,1,8);`)
	value, err := s.characterWealth(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT coalesce(group_concat(ds_entry_text),'') FROM tdta_simulation_log WHERE db_error`, "")
	// Estate 15 rounds up to 20, town 50, direct 50, indirect (100+8)/4.
	if value != 147 {
		t.Fatalf("wealth = %g, want 147", value)
	}
}
