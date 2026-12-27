// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"testing"
)

const estateFixture = townFixture + `
INSERT INTO tkey_map(id_map,fi_game,ds_key_code_german) VALUES(1,7,'A');
INSERT INTO tkey_area(fi_map,fi_region,fi_climate_zone,id_x_coord,id_y_coord) VALUES(1,5,2,1,1);
INSERT INTO tfix_social_class(id_social_class,fi_standard_rural_profession) VALUES(1,1);
INSERT INTO tfix_tillage_type(id_tillage_type,dn_hectars_workable,dn_yield_per_hectar,db_use_weather_factor,db_use_seasonal_productivity) VALUES(3,2,1,1,1);
INSERT INTO tkey_estate(id_estate,fi_tillage_type,dd_food_base,dn_arms,fi_x_coord,fi_y_coord) VALUES(9,3,100,1.25,1,1);
INSERT INTO tkey_rural_pop_group(fi_estate,fi_race,fi_people,dn_grown_females,dn_tax_rate) VALUES(9,1,1,1,.25);
INSERT INTO trel_rural_pop_subgroup(fi_estate,dl_number_of_individuals) VALUES(9,10);
INSERT INTO tkey_trap(id_trap,db_touch_trigger,fi_physical_attack) VALUES(0,1,1);
INSERT INTO tkey_building(id_building,fi_estate,fi_creation_origin,fi_location_in_habitation,cf_ordering_game_position) VALUES(34,9,NULL,NULL,1);
UPDATE tkey_item SET db_divisible=1 WHERE id_item=2;`

func estateRun(t *testing.T, extra string, wilderness bool, days float64) *simulation {
	t.Helper()
	s := &simulation{db: simulationDB(t, estateFixture+extra), game: 7, scenario: 4, simulationDay: simulationDay{date: 1, random: rand.New(schedulerMidpoint{})}}
	if err := s.produceEstates(t.Context(), 5, 1, wilderness, days); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT coalesce(group_concat(ds_entry_text),'') FROM tdta_simulation_log WHERE db_error`, "")
	return s
}

func TestEstateHarvestAndProduceTax(t *testing.T) {
	s := estateRun(t, `
 UPDATE tkey_estate SET fi_ruler_residence=34,fi_special_produce=4,dn_special_produce_percentage=.25,dd_special_produce_base=100,dd_food_storage=2;
 UPDATE tkey_area SET dn_harvest_weather=.5;
 UPDATE tkey_item SET db_agricultural_product=1,db_raw_material=1,dn_raw_material_supply_value=1 WHERE id_item=4;
 UPDATE tfix_profession_category SET dn_raw_material_consumption=.1;
 INSERT INTO trel_building_x_item(fi_building,fi_item,dl_amount,dn_fraction,dn_item_condition) VALUES(34,2,1,.75,.5);`, true, 2)
	// Two days yield 15 food, 3.75 tax. Net plus storage counts twice in
	// wilderness (#56). Specialty = (13.25/3)*2; one unit consumed.
	checkValue(t, s.db, `SELECT printf('%g/%g/%g/%g/%g',dn_food,dn_arms,dn_raw_materials,dd_food_storage,dd_special_produce_storage) FROM tkey_estate`, "1.325/1.25/0.5/0/5.625")
	checkValue(t, s.db, `SELECT group_concat(printf('%d:%g:%g',fi_item,dl_amount+dn_fraction,dn_item_condition) ORDER BY fi_item) FROM trel_building_x_item`, "2:5.5:0.840909,4:2.20833:1")
}

func TestEstateCashTaxAndSurplus(t *testing.T) {
	s := estateRun(t, `
 UPDATE tkey_estate SET fi_ruler_residence=34;
 UPDATE tkey_rural_pop_group SET db_pay_with_produce=0;
 UPDATE tkey_market SET dd_trade_account=100;
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_sale_price,dd_buy_price) VALUES(10,2,0,2,3);`, false, 1)
	// First five for taxes at 2*.8. Nonconsumed goods are quoted before
	// updating supply, so the next five sell at 1.6*.8 (empty stock => 1).
	checkValue(t, s.db, `SELECT fi_item=1 AND dl_amount=8 AND dn_fraction=0 FROM trel_building_x_item`, "1")
	checkValue(t, s.db, `SELECT printf('%g/%g',dd_trade_account,dn_food) FROM tkey_estate`, "6.4/1")
	checkValue(t, s.db, `SELECT printf('%g/%g/%g',dd_trade_account,dd_amount_stored,dd_sale_price) FROM tkey_market JOIN trel_market_x_item ON fi_market=fi_habitation`, "85.6/10/3.2")
}

func TestEstateShortageBuysAndCondition(t *testing.T) {
	s := estateRun(t, `
 UPDATE tkey_estate SET dd_food_base=0,dd_trade_account=2;
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_buy_price,dn_item_condition) VALUES(10,2,20,1,.5);`, false, 1)
	checkValue(t, s.db, `SELECT dd_trade_account=0 AND dn_food=.1 FROM tkey_estate`, "1")
	checkValue(t, s.db, `SELECT dd_trade_account=2 AND dd_amount_stored=18 AND dd_buy_price<>1 FROM tkey_market JOIN trel_market_x_item ON fi_market=fi_habitation`, "1")
}

func TestEstateWinterReserveAndResidence(t *testing.T) {
	s := estateRun(t, `
 UPDATE tfix_month SET di_number_of_days=120;
 INSERT INTO trel_climate_zone_x_season(fi_climate_zone,fi_season,dn_growth_factor) VALUES(2,1,.25),(2,2,1);
 UPDATE tkey_estate SET dd_food_storage=20,fi_ruler_residence=34;
 UPDATE tkey_building SET cf_ordering_game_position=0;`, false, 1)
	// All excess after this day's consumption goes to the winter reserve;
	// the NPC ruler consumes half the 1.25 tax.
	checkValue(t, s.db, `SELECT dn_food=1 AND dd_food_storage=13.75 FROM tkey_estate`, "1")
	checkValue(t, s.db, `SELECT dl_amount=0 AND dn_fraction=.625 FROM trel_building_x_item`, "1")
}

func TestEstateUnsoldTaxesAndStorage(t *testing.T) {
	s := estateRun(t, `
 UPDATE tkey_estate SET fi_ruler_residence=34,fi_special_produce=4,dn_special_produce_percentage=.4,dd_special_produce_base=10,dd_special_produce_storage=.5;
 UPDATE tkey_rural_pop_group SET db_pay_with_produce=0;
 UPDATE tkey_item SET db_raw_material=1,dn_raw_material_supply_value=1,dn_price=2 WHERE id_item=4;
 UPDATE tfix_profession_category SET dn_raw_material_consumption=.25;`, false, 1)
	// The town has no money. The ruler receives produce instead. Consuming
	// all specialty units leaves old storage untouched (#56).
	checkValue(t, s.db, `SELECT group_concat(printf('%d:%g',fi_item,dl_amount+dn_fraction) ORDER BY fi_item) FROM trel_building_x_item`, "2:3,4:0.275")
	checkValue(t, s.db, `SELECT printf('%g/%g/%g',dn_food,dn_raw_materials,dd_special_produce_storage) FROM tkey_estate`, "0.9/0.53/0.5")
}

func TestEstateWarnings(t *testing.T) {
	db := simulationDB(t, estateFixture+`
 INSERT INTO tkey_estate(id_estate,fi_tillage_type,fi_x_coord,fi_y_coord) VALUES(10,3,1,1);
 UPDATE tkey_area SET dn_harvest_weather=0;`)
	s := simulation{db: db, game: 7, scenario: 4, simulationDay: simulationDay{date: 1, random: rand.New(schedulerMidpoint{})}}
	if err := s.produceEstates(t.Context(), 5, 1, true, 1); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(ds_entry_text ORDER BY ds_entry_text) FROM tdta_simulation_log WHERE db_error`, "Division by zero,Estate #10 has no population!")
	checkValue(t, db, `SELECT group_concat(printf('%d:%g',id_estate,dn_food) ORDER BY id_estate) FROM tkey_estate`, "9:0,10:1")
}

func TestEstateEmptyMarket(t *testing.T) {
	db := simulationDB(t, estateFixture+`UPDATE tkey_market SET dd_trade_account=100;`)
	s := simulation{db: db, game: 7, scenario: 4, simulationDay: simulationDay{date: 1, random: rand.New(schedulerMidpoint{})}}
	if err := s.produceEstates(t.Context(), 5, 1, false, 1); err != nil {
		t.Fatal(err)
	}
	// Each of the three sale passes hits MoveFirst before AddNew (#55).
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error AND ds_procedure='msim_economy: Sell_Kernel'`, "3")
	checkValue(t, db, `SELECT count(*) FROM trel_market_x_item`, "0")
	checkValue(t, db, `SELECT dn_food=2 AND dd_trade_account=0 FROM tkey_estate`, "1")
}
