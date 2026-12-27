// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"testing"
)

type townRoll uint64

func (r townRoll) Uint64() uint64 { return uint64(r) }

const townFixture = `
INSERT INTO tkey_habitation(id_habitation,fi_region,fi_map) VALUES(10,5,1),(11,5,1);
INSERT INTO tkey_market(fi_habitation,dn_food,dn_arms,dn_manufactured_goods,dn_raw_materials) VALUES(10,1,1.2,2,2),(11,2,1,1,1);
INSERT INTO tfix_profession_category(id_profession_category,dn_food_consumption) VALUES(1,1);
INSERT INTO tkey_race(id_race) VALUES(1);
INSERT INTO tkey_urban_pop_group(id_urban_pop_group,fi_habitation,dn_grown_males,dn_tax_rate) VALUES(4,10,1,.25);
INSERT INTO trel_urban_pop_subgroup(fi_urban_pop_group,fi_profession_category,dl_number_of_individuals) VALUES(4,1,10);
INSERT INTO trel_people_x_profession_category(fi_people,fi_profession_category) VALUES(1,1);
INSERT INTO tkey_item(id_item,db_food_good,dn_food_supply_value,dn_price,dn_min_price_factor,db_money,dn_money_value,db_degradable,dn_weight,fi_name_gender_german) VALUES
 (1,0,0,1,.1,1,1,0,1,1),(2,1,1,2,.1,0,0,0,1,1),(3,1,2,10,.1,0,0,0,1,1),(4,0,0,3,.1,0,0,0,1,1);`

func TestTownProduction(t *testing.T) {
	db := simulationDB(t, townFixture+`
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_consumption,dd_production_capacity,dd_sale_price,dd_buy_price,dn_item_condition)
 VALUES(10,2,15,10,1,4,5,.4),(10,4,0,0,0,1,1,1);
 INSERT INTO trel_item_representation_for_standard_supply(fi_people,fi_item,dn_food_supply_percentage,dn_frequency_traditional) VALUES(1,3,.5,1);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(townRoll(1 << 52))}}
	for _, pair := range [][2]int{{5, 2}, {4, 1}, {5, 1}} {
		if err := s.produceTowns(t.Context(), pair[0], pair[1], s.tradeSeed(), 1); err != nil {
			t.Fatal(err)
		}
	}
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error=1`, "0")
	// Ten food consumed, one produced. Tax on three attempted units (#50).
	checkValue(t, db, `SELECT dd_amount_stored=6 AND dn_item_condition=.5 FROM trel_market_x_item WHERE fi_item=2`, "1")
	checkValue(t, db, `SELECT dn_food=1 AND dn_arms=1.2 AND dd_trade_account=3 FROM tkey_market WHERE fi_habitation=10`, "1")
	checkValue(t, db, `SELECT db_traditional=1 AND dd_consumption=2.375 AND dd_sale_price=10 FROM trel_market_x_item WHERE fi_item=3`, "1")
	checkValue(t, db, `SELECT count(*) FROM trel_market_x_item WHERE fi_item=4`, "0")
	checkValue(t, db, `SELECT dn_food=2 FROM tkey_market WHERE fi_habitation=11`, "1")
}

func TestTownRemainderAndTaxes(t *testing.T) {
	db := simulationDB(t, townFixture+`
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored) VALUES(10,2,25),(10,3,11);
 INSERT INTO trel_building_x_item(fi_building,fi_item,dl_amount,dn_fraction,dn_item_condition) VALUES(8,1,1,.75,.5);`)
	s := simulation{db: db, simulationDay: simulationDay{random: rand.New(townRoll(0))}}
	ctx := t.Context()
	items, err := s.townItems(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	m := townMarket{id: 10, residence: 8, days: 2, need: townValues{townFood: 20}}
	if err := s.townConsume(ctx, &m, items); err != nil {
		t.Fatal(err)
	}
	// Both items cover the original deficit, each supplying half (#52).
	if m.supply[townFood] != 1 {
		t.Fatal(m.supply)
	}
	checkValue(t, db, `SELECT sum(dd_amount_stored)=6 FROM trel_market_x_item`, "1")
	if err := s.townTaxes(ctx, m, 1.75); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT dl_amount=3 AND dn_fraction=.5 AND dn_item_condition=.75 FROM trel_building_x_item WHERE fi_building=8`, "1")
}

func TestTownPrices(t *testing.T) {
	db := simulationDB(t, townFixture+`
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_consumption,dn_local_price_factor) VALUES(10,1,2,0,1),(10,2,0,2,1),(10,3,20,0,1.5);`)
	s := simulation{db: db}
	if err := s.updatePrices(t.Context(), 10, 2); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT dd_sale_price=1 AND dd_buy_price=1 FROM trel_market_x_item WHERE fi_item=1`, "1")
	checkValue(t, db, `SELECT dd_sale_price=16.01 FROM trel_market_x_item WHERE fi_item=2`, "1")
	// Stock supplies twice the period need. Undemanded goods use that ratio.
	checkValue(t, db, `SELECT dd_sale_price=6 AND round(dd_buy_price,4)=8.0707 FROM trel_market_x_item WHERE fi_item=3`, "1")
}

func TestTownInvalidPriceStops(t *testing.T) {
	db := simulationDB(t, townFixture+`INSERT INTO trel_market_x_item(fi_market,fi_item,dd_consumption,dd_minimum_limit,dd_maximum_limit) VALUES(10,2,1,1,1);`)
	s := simulation{db: db}
	defer func() {
		if recover() != "Get_Sell_Price: invalid price curve" {
			t.Fatal("expected Get_Sell_Price Stop (#62)")
		}
	}()
	if err := s.updatePrices(t.Context(), 10, 2); err != nil {
		t.Fatal(err)
	}
}
