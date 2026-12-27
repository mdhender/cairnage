// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"database/sql"
	"math/rand/v2"
	"testing"
)

func runSupplyPeople(t *testing.T, fixture string) *sql.DB {
	t.Helper()
	db := simulationDB(t, `INSERT INTO tfix_report_type(id_report_type,fi_output_group,db_use_non_proportional_font) VALUES(10,NULL,1);
 INSERT INTO tkey_race(id_race) VALUES(1);
 INSERT INTO tkey_item(id_item,dn_weight,dn_price,db_money,dn_money_value,db_edible,db_divisible,dn_food_supply_value) VALUES(1,1,1,1,1,0,1,0),(2,1,1,0,0,1,1,1),(3,1,1,0,0,0,1,1),(4,1,1,0,0,1,0,1);
 INSERT INTO tfix_celestial_rank(id_celestial_rank) VALUES(1);`+fixture)
	s := simulation{db: db, game: 7, scenario: 4, simulationDay: simulationDay{date: 13, random: rand.New(schedulerMidpoint{})}}
	if err := s.supplyPeople(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT coalesce(group_concat(ds_entry_text),'') FROM tdta_simulation_log WHERE db_error`, "")
	return db
}

func TestSupplyPeopleOwnershipAndShortages(t *testing.T) {
	db := runSupplyPeople(t, `INSERT INTO tkey_group(id_group,fi_parent_group,fi_map,cf_ordering_game,cf_ordering_game_position) VALUES(1,0,1,7,3),(2,1,0,0,3),(3,1,0,0,4),(4,0,1,8,5);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(675,'<#1+POSSESSIVE> bags are empty.','<#1> hat nichts.');
 INSERT INTO tkey_character(id_character,fi_race,fi_group,fi_soul_in_group,cf_ordering_game) VALUES(2,1,1,1,0),(1,1,2,2,0),(3,1,4,4,7);
 INSERT INTO tkey_soldier_type(id_soldier_type,fi_race) VALUES(1,1);
 INSERT INTO tkey_soldier_unit(id_soldier_unit,fi_soldier_type,fi_group,dl_amount,dn_freshness,dn_unwounded) VALUES(2,1,1,2,1,1),(1,1,2,2,1,1),(3,1,3,2,.01,.01);
 INSERT INTO trel_group_x_item VALUES(1,2,5,0,1),(4,2,3,0,1);
 INSERT INTO trel_character_x_item VALUES(2,2,1,0,.5);`)
	checkValue(t, db, `SELECT group_concat(printf('%.5f/%.5f',dn_freshness,dn_unwounded) ORDER BY id_soldier_unit) FROM tkey_soldier_unit`, "0.99167/0.99167,1.00000/1.00000,0.00000/0.00000")
	checkValue(t, db, `SELECT group_concat(fi_group||':'||dl_amount) FROM trel_group_x_item`, "4:3")
	checkValue(t, db, `SELECT count(*) FROM trel_character_x_item`, "0")
	checkValue(t, db, `SELECT count(*) FROM tdta_report WHERE fi_report_type=10 AND fi_game=7 AND dl_module_day=13 AND db_non_proportional_font AND (fi_player_position=3 OR (fi_player_position=4 AND dm_text LIKE '%Died%'))`, "2")
	checkValue(t, db, `SELECT instr(dm_text,'Soldier unit #3''s bags are empty.')>0 FROM tdta_report WHERE fi_player_position=4`, "1")
	checkValue(t, db, `SELECT fi_output_group IS NULL FROM tfix_report_type`, "1")
}

func TestSupplyPeopleMutationAndDryZone(t *testing.T) {
	db := runSupplyPeople(t, `INSERT INTO tfix_terrain_type(id_terrain_type,db_water_shortage_in_dry_zone) VALUES(1,1);
 INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord,fi_terrain_type) VALUES(1,0,0,1);
 INSERT INTO tkey_character(id_character,fi_race,fi_body_map,fi_soul_map,cf_ordering_game,cf_ordering_game_position,dn_time_left) VALUES(1,1,1,1,7,5,-1),(2,1,1,1,7,5,-1),(3,1,1,1,7,5,-1),(4,1,1,1,7,5,-1);
 INSERT INTO tkey_mutation(id_mutation,db_need_no_food,fi_special_supply,fi_appearance_text) VALUES(1,1,3,NULL);
 INSERT INTO trel_character_x_mutation(fi_character,fi_mutation,dy_counter,db_momentarily_ineffective) VALUES(1,1,2,0),(2,1,2,1);
 INSERT INTO trel_character_x_item VALUES(1,2,1,0,1),(1,3,1,0,1),(3,2,0,.75,1),(4,4,3,0,1);`)
	checkValue(t, db, `SELECT group_concat(printf('%.2f',dd_current_health) ORDER BY id_character) FROM tkey_character`, "0.90,0.80,1.00,1.00")
	checkValue(t, db, `SELECT group_concat(printf('%d:%d:%g',fi_character,fi_item,dl_amount+dn_fraction) ORDER BY fi_character,fi_item) FROM trel_character_x_item`, "1:2:1,4:2:0.5,4:4:1")
	checkValue(t, db, `SELECT count(*) FROM tdta_report WHERE fi_player_position=5 AND dm_text LIKE '%#1%#2%#4%'`, "1")
	checkValue(t, db, `SELECT fi_appearance_text IS NULL FROM tkey_mutation`, "1")
}

func TestSupplyPeopleMarketGroupLoan(t *testing.T) {
	db := runSupplyPeople(t, `INSERT INTO tkey_habitation(id_habitation,fi_map) VALUES(1,1);
 INSERT INTO tkey_market(fi_habitation,dn_food,dd_trade_account) VALUES(1,1,0);
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_buy_price,dd_sale_price) VALUES(1,2,2,.7,.5);
 INSERT INTO tkey_group(id_group,fi_habitation,cf_ordering_game) VALUES(1,1,7);
 INSERT INTO tkey_character(id_character,fi_race,fi_group,fi_soul_in_group,cf_ordering_game_position,dn_time_left) VALUES(1,1,1,1,5,0);
 INSERT INTO trel_group_x_item VALUES(1,1,10,0,1);`)
	checkValue(t, db, `SELECT dl_amount FROM trel_group_x_item WHERE fi_item=1`, "8")
	checkValue(t, db, `SELECT dl_amount FROM trel_character_x_item WHERE fi_item=2`, "1")
	checkValue(t, db, `SELECT dd_amount_stored FROM trel_market_x_item`, "0")
	checkValue(t, db, `SELECT dd_trade_account FROM tkey_market`, "2")
	checkValue(t, db, `SELECT dd_current_health=1 AND dn_time_left<0 FROM tkey_character`, "1")
}

func TestSupplyPeopleOddJobsAndTavern(t *testing.T) {
	db := runSupplyPeople(t, `INSERT INTO tkey_habitation(id_habitation,fi_map,cf_inhabitants) VALUES(1,1,1000);
 INSERT INTO tkey_market(fi_habitation,dn_food,dd_trade_account) VALUES(1,1,0);
 INSERT INTO tfix_profession_category(id_profession_category) VALUES(5);
 INSERT INTO tkey_urban_pop_group(id_urban_pop_group,fi_habitation) VALUES(1,1);
 INSERT INTO trel_urban_pop_subgroup(fi_urban_pop_group,fi_profession_category,dl_number_of_individuals) VALUES(1,5,1000);
 INSERT INTO tkey_character(id_character,fi_race,fi_habitation,fi_soul_in_habitation,cf_ordering_game,cf_ordering_game_position,dn_time_left,dn_charisma) VALUES(1,1,1,1,7,5,1,3),(2,1,1,1,7,5,-1,3);
 INSERT INTO trel_character_x_item VALUES(1,2,1,0,1),(2,1,3,0,1);`)
	checkValue(t, db, `SELECT group_concat(printf('%g',dl_amount+dn_fraction) ORDER BY fi_character) FROM trel_character_x_item WHERE fi_item=1`, "0.5,1")
	checkValue(t, db, `SELECT count(*) FROM trel_report_x_character WHERE fi_character=1`, "1")
	checkValue(t, db, `SELECT abs(dn_time_left-1./24)<1e-8 FROM tkey_character WHERE id_character=1`, "1")
	checkValue(t, db, `SELECT dd_trade_account=2 AND dn_food=.999 FROM tkey_market`, "1")
}

func TestSupplyPeopleRuralMealAndLodging(t *testing.T) {
	db := runSupplyPeople(t, `INSERT INTO tkey_trap(id_trap,db_touch_trigger,fi_physical_attack) VALUES(0,1,1);
 INSERT INTO tfix_building_type(id_building_type,db_public,db_serve_food,dl_maximum_visitors) VALUES(1,1,1,20);
 INSERT INTO tkey_building(id_building,fi_building_type,fi_map,fi_creation_origin,fi_location_in_habitation,dn_entry_fee) VALUES(1,1,1,NULL,NULL,1);
 INSERT INTO trel_building_x_item(fi_building,fi_item,dl_amount,dn_item_condition) VALUES(1,2,1,.5);
 INSERT INTO tkey_character(id_character,fi_race,fi_building,fi_soul_in_building,cf_ordering_game,dn_time_left) VALUES(1,1,1,1,7,0);
 INSERT INTO trel_character_x_item VALUES(1,1,1,0,1),(1,2,1,0,1);
 INSERT INTO tkey_group(id_group,fi_map,cf_ordering_game,cf_ordering_game_position) VALUES(1,1,7,5);
 INSERT INTO trel_group_x_item VALUES(1,1,6,0,1);
 INSERT INTO tkey_soldier_type(id_soldier_type,fi_race) VALUES(1,1);
 INSERT INTO tkey_soldier_unit(id_soldier_unit,fi_soldier_type,fi_group,dl_amount,dn_freshness,dn_unwounded) VALUES(1,1,1,2,1,1);`)
	// #63: pay for both soldiers, even though the inn can only serve half a ration.
	checkValue(t, db, `SELECT count(*) FROM trel_group_x_item`, "0")
	checkValue(t, db, `SELECT group_concat(printf('%d:%g',fi_item,dl_amount+dn_fraction) ORDER BY fi_item) FROM trel_building_x_item`, "1:6,2:0.5")
	checkValue(t, db, `SELECT printf('%.3f',dn_unwounded) FROM tkey_soldier_unit`, "0.975")
	checkValue(t, db, `SELECT group_concat(fi_item) FROM trel_character_x_item`, "2")
}

func TestSupplyPeopleEstateLimitedFunds(t *testing.T) {
	db := runSupplyPeople(t, `INSERT INTO tkey_character(id_character,fi_race,fi_body_map,fi_soul_map,fi_body_x_coord,fi_body_y_coord,fi_soul_x_coord,fi_soul_y_coord,cf_ordering_game,cf_ordering_game_position,dn_time_left) VALUES(1,1,1,1,1,1,1,1,7,3,-1);
 INSERT INTO trel_character_x_item VALUES(1,1,2,0,1);
 INSERT INTO tkey_estate(id_estate,fi_map,fi_x_coord,fi_y_coord,dn_food,dd_food_storage,dd_trade_account) VALUES(1,1,1,1,1,20,0);
 INSERT INTO tkey_rural_pop_group(fi_estate,fi_race) VALUES(1,1);
 INSERT INTO trel_rural_pop_subgroup(fi_estate,dl_number_of_individuals) VALUES(1,200);`)
	checkValue(t, db, `SELECT printf('%.6f/%g',dd_food_storage,dd_trade_account) FROM tkey_estate`, "19.047619/2")
	checkValue(t, db, `SELECT count(*) FROM trel_character_x_item`, "0")
	checkValue(t, db, `SELECT printf('%.6f',dd_current_health) FROM tkey_character`, "0.998413")
}

func TestSupplyPeopleForage(t *testing.T) {
	db := runSupplyPeople(t, `INSERT INTO tkey_character(id_character,fi_race,fi_body_map,fi_soul_map,fi_body_x_coord,fi_body_y_coord,fi_soul_x_coord,fi_soul_y_coord,cf_ordering_game,cf_ordering_game_position) VALUES(1,1,1,1,1,1,1,1,7,3);
 INSERT INTO tfix_skill(id_skill) VALUES(13);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dn_effective_skill_level) VALUES(1,13,2);
 INSERT INTO tfix_terrain_type(id_terrain_type,fi_terrain_type_category) VALUES(1,1);
 INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord,fi_terrain_type,dd_timber) VALUES(1,1,1,1,.5);
 INSERT INTO trel_climate_zone_x_season(fi_climate_zone,fi_season,dn_growth_factor) VALUES(2,5,1);`)
	checkValue(t, db, `SELECT printf('%.2f',dl_amount+dn_fraction) FROM trel_character_x_item WHERE fi_item=2`, "3.25")
	checkValue(t, db, `SELECT abs(dn_time_left+10./24)<1e-8 AND dd_current_health=1 FROM tkey_character`, "1")
	checkValue(t, db, `SELECT printf('%.5f',dn_fertility) FROM tkey_area`, "0.99915")
}
