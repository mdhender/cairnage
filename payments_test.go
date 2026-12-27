// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"testing"
)

func paymentSimulation(t *testing.T, extra string) *simulation {
	t.Helper()
	db := simulationDB(t, `INSERT INTO tkey_item(id_item,dn_weight,db_money,dn_money_value,db_divisible)
	 VALUES(1,1,1,1,1),(2,1,1,10,0),(3,1,0,100,0);
	 INSERT INTO tkey_character(id_character,fi_body_map,fi_soul_map) VALUES(0,1,1),(1,1,1);
	 INSERT INTO tkey_group(id_group,cf_ordering_game,fi_map) VALUES(0,0,1),(1,7,1),(2,8,1);
	 INSERT INTO tfix_celestial_rank(id_celestial_rank) VALUES(1);
	 INSERT INTO tkey_soldier_type(id_soldier_type,fi_race,dn_loyalty,ds_soldier_type_name,ds_soldier_type_name_german) VALUES(1,1,100,'Guards','Wachen');
	 INSERT INTO tfix_report_type(id_report_type) VALUES(4),(10);
	 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(79,'Lost <#2>','Fort <#2>'),(80,'Lost <#2>','Fort <#2>');`+extra)
	return &simulation{db: db, game: 7, scenario: 4, simulationDay: simulationDay{date: 2, month: 1, dayOfMonth: 2, random: rand.New(rand.NewPCG(1, 2))}}
}

func TestPayHiresBalances(t *testing.T) {
	s := paymentSimulation(t, `INSERT INTO tkey_character(id_character,cf_ordering_game,dn_monthly_pay,dn_payments_made,fi_body_map,fi_soul_map)
	 VALUES(2,7,30,0,1,1),(3,7,-15,1,1,1),(4,7,0,-2,1,1),(5,8,30,4,1,1),(6,7,60,0,1,1);
	 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(2,1,4),(6,1,1);
	 INSERT INTO tkey_soldier_unit(id_soldier_unit,fi_soldier_type,fi_group,dl_amount,dn_daily_pay) VALUES(1,1,1,8,1.25),(2,1,2,8,1);
	 INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount) VALUES(1,1,5);`)
	for range 2 {
		if err := s.payHires(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	// The second successful debit collects both days again (#57). Insufficient
	// funds leave the stack untouched; negative pay consumes the full credit.
	checkValue(t, s.db, `SELECT group_concat(printf('%g',dn_payments_made) ORDER BY id_character) FROM tkey_character WHERE id_character>=2`, "-2,0,-2,4,-4")
	checkValue(t, s.db, `SELECT group_concat(printf('%d:%g',fi_character,dl_amount+dn_fraction) ORDER BY fi_character) FROM trel_character_x_item`, "2:1,3:2,6:1")
	checkValue(t, s.db, `SELECT group_concat(printf('%g',dn_payments_made) ORDER BY id_soldier_unit) FROM tkey_soldier_unit`, "-2.5,0")
	checkValue(t, s.db, `SELECT dl_amount+dn_fraction FROM trel_group_x_item`, "1.25")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log`, "0")
}

func TestPayHiresOverdue(t *testing.T) {
	s := paymentSimulation(t, `INSERT INTO tkey_character(id_character,cf_ordering_game,dn_monthly_pay,dn_payments_made,fi_controlling_character,dn_loyalty,fi_body_map,fi_soul_map)
	 VALUES(2,7,30,-29,1,1,1,1);
	 INSERT INTO tkey_text(id_text) VALUES(310),(311);
	 INSERT INTO tkey_soldier_unit(id_soldier_unit,fi_soldier_type,fi_group,dl_amount,dn_daily_pay,dn_payments_made) VALUES(1,1,1,8,1,-29);`)
	if err := s.payHires(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT dn_loyalty FROM tkey_character WHERE id_character=2`, "1")
	checkValue(t, s.db, `SELECT fi_group FROM tkey_soldier_unit`, "1")
	if err := s.payHires(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT dn_loyalty>1 AND fi_controlling_character=1 AND dn_payments_made=-31 FROM tkey_character WHERE id_character=2`, "1")
	checkValue(t, s.db, `SELECT sum(dl_times_used) FROM tkey_text WHERE id_text IN (310,311)`, "1")
	checkValue(t, s.db, `SELECT fi_group=0 AND dn_payments_made=-31 FROM tkey_soldier_unit`, "1")
	checkValue(t, s.db, `SELECT dm_text||'/'||dm_text_german FROM tdta_report JOIN trel_report_x_group ON fi_report=id_report WHERE fi_group=1 AND fi_report_type=10 AND fi_game=7 AND dl_module_day=2`, "Lost 8 Guards/Fort 8 Wachen")
}

func TestPayHiresZeroLoyalty(t *testing.T) {
	s := paymentSimulation(t, `INSERT INTO tkey_character(id_character,cf_ordering_game,dn_monthly_pay,dn_payments_made,fi_controlling_character,dn_loyalty,cf_name_presented,fi_body_map,fi_soul_map)
	 VALUES(2,7,30,-30,1,0,'Rook',1,1);
	 UPDATE tkey_character SET fi_sex=2 WHERE id_character=2;
	 UPDATE tkey_text SET dm_text='Lost <#2>: <#3 "she","he","it"> quit' WHERE id_text IN (79,80);
	 INSERT INTO tkey_text(id_text,dm_text) VALUES(315,'Quit'),(316,'Quit'),(317,'Quit'),(318,'No'),(319,'No'),(320,'No'),(321,'Unknown'),(336,'<#1> left');`)
	if err := s.payHires(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT dn_loyalty=3 AND fi_controlling_character=0 AND dn_payments_made=-31 FROM tkey_character WHERE id_character=2`, "1")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE ds_procedure='mstd_character: Calc_New_Loyalty' AND db_error`, "1")
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=1 AND fi_report_type=4`, "Rook left\nNo Quit")
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=2 AND fi_report_type=10`, "Lost Rook: he quit")
}

func TestPaymentCoins(t *testing.T) {
	s := paymentSimulation(t, `INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(1,3,1);`)
	ctx := t.Context()
	for _, amount := range []float64{20.75, .5} {
		if ok, err := s.giveMoney(ctx, 6, 1, amount); err != nil || !ok {
			t.Fatalf("credit %g: %v %v", amount, ok, err)
		}
	}
	const purse = `SELECT group_concat(printf('%d:%g',fi_item,dl_amount+dn_fraction) ORDER BY fi_item) FROM trel_character_x_item`
	for _, amount := range []float64{0, 21.26} {
		if ok, err := s.getMoney(ctx, 6, 1, amount); err != nil || ok {
			t.Fatalf("unexpected debit %g: %v %v", amount, ok, err)
		}
	}
	checkValue(t, s.db, purse, "1:1.25,2:2,3:1")
	if ok, err := s.getMoney(ctx, 6, 1, 12.5); err != nil || !ok {
		t.Fatalf("break coin: %v %v", ok, err)
	}
	checkValue(t, s.db, purse, "1:8.75,3:1")
	if ok, err := s.getMoney(ctx, 6, 1, 8.75); err != nil || !ok {
		t.Fatalf("exact debit: %v %v", ok, err)
	}
	checkValue(t, s.db, purse, "3:1")
}

func TestPaymentHabitation(t *testing.T) {
	s := paymentSimulation(t, `INSERT INTO tkey_habitation(id_habitation,fi_map,fi_ruler_residence,fi_current_ruler) VALUES(1,1,2,3);
	 INSERT INTO tkey_title(id_title,fi_title_holder) VALUES(3,1);
	 INSERT INTO trel_building_x_item(fi_building,fi_item,dl_amount) VALUES(2,1,4);
	 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(1,1,8);`)
	for _, step := range []struct {
		amount           float64
		residence, ruler string
	}{{1, "3", "8"}, {4, "3", "4"}, {6, "0", "1"}} {
		if ok, err := s.getMoney(t.Context(), 13, 1, step.amount); err != nil || !ok {
			t.Fatalf("debit %g: %v %v", step.amount, ok, err)
		}
		checkValue(t, s.db, `SELECT coalesce(sum(dl_amount),0) FROM trel_building_x_item`, step.residence)
		checkValue(t, s.db, `SELECT dl_amount FROM trel_character_x_item`, step.ruler)
	}
	checkValue(t, s.db, `SELECT count(*) FROM trel_building_x_item`, "0")
}
