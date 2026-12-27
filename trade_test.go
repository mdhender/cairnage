// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"testing"
)

const tradeFixture = `
 INSERT INTO tkey_habitation(id_habitation,fi_map,fi_region,fi_x_coord) VALUES(11,1,4,1),(12,1,4,2),(13,2,5,3);
 INSERT INTO tkey_market(fi_habitation,dd_trade_account) VALUES(11,10),(12,20),(13,30);
 INSERT INTO tkey_item(id_item,dn_price,dn_weight,db_food_good,dn_food_supply_value) VALUES(2,2,1,1,1),(3,3,1,1,1);
 INSERT INTO tkey_race(id_race) VALUES(1);
 INSERT INTO tfix_profession_category(id_profession_category,dn_food_consumption) VALUES(8,1);
 INSERT INTO trel_people_x_profession_category(fi_people,fi_profession_category) VALUES(1,8);
 INSERT INTO tkey_urban_pop_group(id_urban_pop_group,fi_habitation,dn_grown_males) VALUES(1,11,1),(2,12,1);
 INSERT INTO trel_urban_pop_subgroup(fi_urban_pop_group,fi_profession_category,dl_number_of_individuals) VALUES(1,8,5),(2,8,5);`

type tradeRoll uint64

func (r tradeRoll) Uint64() uint64 { return uint64(r) }

const tradeMidpoint tradeRoll = 1 << 52

func TestTradeSettlement(t *testing.T) {
	db := simulationDB(t, tradeFixture+`
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dn_item_condition) VALUES(11,2,4,.5);
 INSERT INTO tkey_trade_route(id_trade_route,fi_importing_habitation,fi_exporting_habitation,dl_arrival_day,dn_trade_volume_max,db_departing_today)
 VALUES(1,11,13,13,100,1),(2,12,11,0,80,1),(3,11,12,14,50,1),(4,13,11,12,50,1);
 INSERT INTO trel_trade_route_x_item(fi_trade_route,fi_item,dn_current_trade_amount,dn_buy_price,dn_activation_profit)
 VALUES(1,2,4,3,.1),(1,3,2,4,.2),(2,2,2,5,.3),(2,3,0,10,.1),(3,2,5,1,0),(4,3,6,3,0);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(tradeRoll(0))}}
	for range 2 {
		if err := s.interregionalTrade(t.Context(), 1, 1); err != nil {
			t.Fatal(err)
		}
	}
	checkValue(t, db, `SELECT group_concat(dd_trade_account ORDER BY fi_habitation) FROM tkey_market`, "10.0,30.0,50.0")
	checkValue(t, db, `SELECT printf('%g/%g',dd_amount_stored,dn_item_condition) FROM trel_market_x_item WHERE fi_market=11 AND fi_item=2`, "8/0.75")
	checkValue(t, db, `SELECT printf('%g/%g/%g',dd_amount_stored,dd_buy_price,dd_sale_price) FROM trel_market_x_item WHERE fi_market=11 AND fi_item=3`, "2/3/2.4")
	checkValue(t, db, `SELECT group_concat(dn_activation_profit ORDER BY fi_item) FROM trel_trade_route_x_item WHERE fi_trade_route=2`, "0.6,0.1")
	checkValue(t, db, `SELECT dn_trade_volume_max FROM tkey_trade_route WHERE id_trade_route=2`, "40")
	checkValue(t, db, `SELECT sum(db_departing_today) FROM tkey_trade_route`, "0")
	checkValue(t, db, `SELECT sum(dn_current_trade_amount) FROM trel_trade_route_x_item`, "11")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error`, "0")
}

func TestTradeOrderAndDelivery(t *testing.T) {
	db := simulationDB(t, tradeFixture+`
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_consumption,dd_buy_price,dd_sale_price,dn_item_condition)
 VALUES(11,2,0,4,8,7,1),(12,2,20,1,2,1,.5);
 INSERT INTO tkey_trade_route(id_trade_route,fi_importing_habitation,fi_exporting_habitation,dl_departure_day,dn_standard_trip_time,dn_trade_volume_max)
 VALUES(1,11,12,13,10,20);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(tradeMidpoint)}}
	if err := s.tradeRoutes(t.Context(), 1, 1); err != nil {
		t.Fatal(err)
	}
	// #49: four requested units plus four to meet the minimum. Condition
	// halves delivered quantity, doubling its unit cost. Credit covers six.
	checkValue(t, db, `SELECT printf('%g/%g/%g/%d',dn_current_trade_amount,dn_buy_price,dn_activation_profit,di_priority) FROM trel_trade_route_x_item`, "4/4/40.05/1")
	checkValue(t, db, `SELECT printf('%d/%d/%d',dl_arrival_day,dl_departure_day,db_departing_today) FROM tkey_trade_route`, "15/17/0")
	checkValue(t, db, `SELECT group_concat(dd_trade_account ORDER BY fi_habitation) FROM tkey_market`, "-6.0,20.0,30.0")
	checkValue(t, db, `SELECT group_concat(dd_amount_stored ORDER BY fi_market) FROM trel_market_x_item`, "0.0,12.0")
	s.date = 15
	if err := s.tradeRoutes(t.Context(), 1, 1); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(dd_trade_account ORDER BY fi_habitation) FROM tkey_market`, "-6.0,36.0,30.0")
	checkValue(t, db, `SELECT dd_amount_stored FROM trel_market_x_item WHERE fi_market=11`, "4")
}

func TestTradeRegionalSale(t *testing.T) {
	db := simulationDB(t, tradeFixture+`
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_consumption,dd_buy_price,dd_sale_price)
 VALUES(11,2,10,5,2,1),(12,2,0,0,3,2);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(tradeMidpoint)}}
	if err := s.regionalTrade(t.Context(), 4, 1, s.tradeSeed(), 1); err != nil {
		t.Fatal(err)
	}
	// #47: both markets gain the five units. The skill factor is 0.9.
	checkValue(t, db, `SELECT group_concat(dd_amount_stored ORDER BY fi_market) FROM trel_market_x_item`, "15.0,5.0")
	checkValue(t, db, `SELECT group_concat(dd_trade_account ORDER BY fi_habitation) FROM tkey_market`, "19.0,11.0,30.0")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error`, "0")
}

func TestTradeRegionalPurchase(t *testing.T) {
	db := simulationDB(t, tradeFixture+`
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_consumption,dd_buy_price,dd_sale_price)
 VALUES(11,2,0,4,8,7),(12,2,5,2,2,1),(13,2,10,1,1,1);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(tradeMidpoint)}}
	if err := s.regionalTrade(t.Context(), 4, 1, s.tradeSeed(), 1); err != nil {
		t.Fatal(err)
	}
	// #47: 12 sells its three surplus units but 11 receives none. The
	// cheaper offer from region 5 is not eligible.
	checkValue(t, db, `SELECT group_concat(dd_amount_stored ORDER BY fi_market) FROM trel_market_x_item`, "0.0,2.0,10.0")
	checkValue(t, db, `SELECT group_concat(dd_trade_account ORDER BY fi_habitation) FROM tkey_market`, "4.0,26.0,30.0")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error`, "0")
}

func TestTradeRouteVolumePasses(t *testing.T) {
	db := simulationDB(t, tradeFixture+`
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_consumption,dd_buy_price,dd_sale_price)
 VALUES(11,3,0,2,8,7),(12,3,13,1,3,2);`)
	s := simulation{db: db, simulationDay: simulationDay{random: rand.New(tradeMidpoint)}}
	r := tradeRoute{id: 1, seller: 12, buyer: 11, volume: 100}
	for pass, want := range []float64{0, 5, 12} {
		cargo, err := s.tradeVolume(t.Context(), r, 2, 8, pass+1)
		if err != nil {
			t.Fatal(err)
		}
		// The first pass needs 20 extra units. The second needs five,
		// and greedy mode takes all 12, including the two needed units.
		if want == 0 && len(cargo) == 0 {
			continue
		}
		if len(cargo) != 2 || cargo[0].item != 2 || cargo[0].amount != 8 || cargo[1].item != 3 || cargo[1].amount != want {
			t.Fatalf("pass %d: cargo %+v, want %g filler units", pass+1, cargo, want)
		}
	}
}

func TestTradeMissingItemSnapshot(t *testing.T) {
	db := simulationDB(t, tradeFixture+`
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_consumption) VALUES(11,2,10,5),(12,3,0,0);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(tradeMidpoint)}}
	if err := s.regionalTrade(t.Context(), 4, 1, s.tradeSeed(), 1); err != nil {
		t.Fatal(err)
	}
	// #47: the target's stock update succeeds before the read-only
	// snapshot prevents its debit. The seller keeps the proceeds.
	checkValue(t, db, `SELECT dd_amount_stored FROM trel_market_x_item WHERE fi_market=12 AND fi_item=2`, "5")
	checkValue(t, db, `SELECT printf('%.2f',dd_trade_account) FROM tkey_market WHERE fi_habitation=11`, "17.20")
	checkValue(t, db, `SELECT dd_trade_account FROM tkey_market WHERE fi_habitation=12`, "20")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error AND ds_procedure='msim_economy: Sell_Kernel'`, "1")
}
