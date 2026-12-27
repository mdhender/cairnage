// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"testing"
)

const tavernCoreFixture = `
 INSERT INTO tfix_order(id_order_code,ds_order_description) VALUES('VTAV','<#1> visited <#2>');
 INSERT INTO tkey_habitation(id_habitation,ds_habitation_name,fi_map,fi_x_coord,fi_y_coord,cf_inhabitants) VALUES(1,'Ashford',1,3,8,100);
 INSERT INTO tkey_market(fi_habitation) VALUES(1);
 INSERT INTO tfix_building_type(id_building_type,db_public,db_serve_intoxicants,db_entertainment,dl_maximum_visitors) VALUES(1,1,1,1,1);
 INSERT INTO tkey_building(id_building,fi_building_type,fi_habitation,ds_building_name,fi_creation_origin,fi_location_in_habitation) VALUES(9,1,1,'Inn',NULL,NULL);
 UPDATE tkey_race SET dn_maturity_age=15 WHERE id_race=1;
 UPDATE tkey_character SET fi_race=1,dd_age=20,dd_body_age=20,dd_current_freshness=1,fi_group=0,fi_soul_in_group=0,fi_habitation=1,fi_soul_in_habitation=1 WHERE id_character=21;
 INSERT INTO tfix_skill(id_skill,db_allow_amateur_level,db_acquire_by_doing,dn_difficulty) VALUES(2,1,1,1);
 INSERT INTO tkey_item(id_item,dn_weight,dn_price,db_money,dn_money_value,db_divisible) VALUES(1,1,1,1,1,1);
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,1,1);
 INSERT INTO tfix_ailment(id_ailment,dn_strength_factor) VALUES(51,.8);
 INSERT INTO tkey_text(id_text,dm_text) VALUES(2601,'outside'),(2603,'short: <#1>'),(2605,'small'),(2606,'missing'),(2608,'closed'),(2610,'full'),
 (2612,'nobody'),(2614,'tired'),(2622,'sick: <#1>'),(2624,'sick party'),(2662,'supply'),(2664,'shorter'),(2704,'young');`

func runTavernCore(t *testing.T, extra string, building int, days float64) (*simulation, int, float64) {
	t.Helper()
	s := restSimulation(t, tavernCoreFixture+extra)
	s.random = rand.New(schedulerMidpoint{})
	o := executionOrder{code: "VTAV", position: 11}
	r := orderResult{actor: executor{kind: restCharacter, id: 21, worldMap: 1}}
	if err := s.restLink(t.Context(), o, &r, true); err != nil {
		t.Fatal(err)
	}
	people, err := s.restMembers(t.Context(), r.actor)
	if err != nil {
		t.Fatal(err)
	}
	status, err := s.visitTaverns(t.Context(), o, &r, people, building, &days, false, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return s, status, days
}

func TestTavernAdmission(t *testing.T) {
	for _, tc := range []struct {
		name, extra string
		building    int
		days        float64
		status      int
		report      string
	}{
		{"short", "", 0, .03, 2, "short: time"},
		{"exact minimum", "", 0, tavernMinimum, 5, "short: money"},
		{"empty purse", `DELETE FROM trel_character_x_item;`, 0, 1, 5, "short: money"},
		{"no market", `DELETE FROM tkey_market;`, 0, 1, 2, "supply"},
		{"luxury threshold", `UPDATE tkey_market SET dn_luxury_goods=.2;`, 0, 1, 2, "supply"},
		{"village", `UPDATE tkey_habitation SET cf_inhabitants=99;`, 0, 1, 2, "small"},
		{"tired", `UPDATE tkey_character SET dd_current_freshness=.01;`, 0, 1, 5, "tired\nnobody"},
		{"young", `UPDATE tkey_character SET dd_age=14;`, 0, 1, 5, "young\nnobody"},
		{"missing", "", 8, 1, 2, "missing"},
		{"closed and full", `UPDATE tfix_building_type SET db_public=0,dl_maximum_visitors=0;`, 9, 1, 2, "closed\nfull"},
		{"inside chosen inn", `UPDATE tkey_character SET fi_habitation=0,fi_soul_in_habitation=0,fi_building=9,fi_soul_in_building=9 WHERE id_character=21;`, 9, 1, 2, "outside"},
		{"missing hiddenness", "", 9, 1, 2, "Error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, status, left := runTavernCore(t, tc.extra, tc.building, tc.days)
			if status != tc.status || left != tc.days {
				t.Fatalf("status %d, days left %g", status, left)
			}
			checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report>0`, tc.report)
			checkValue(t, s.db, `SELECT count(*) FROM trel_character_x_skill`, "0")
			if tc.name == "missing hiddenness" {
				checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE ds_procedure='mstd_character_actions_check: Check_Same_Physical_Location' AND ds_entry_text='Type mismatch'`, "1")
			}
		})
	}
}

func TestTavernShortensForFundsNotBudget(t *testing.T) {
	// Random_Variation(3,.5)=2/3. One coin pays for .75 days at a
	// fully supplied market, despite a zero budget (#153).
	s, status, left := runTavernCore(t, "", 0, 1)
	if status != 7 || left != .25 {
		t.Fatalf("status %d, days left %g", status, left)
	}
	checkValue(t, s.db, `SELECT dl_times_used FROM tkey_text WHERE id_text=2664`, "1")
	checkValue(t, s.db, `SELECT dd_experience_points>0 FROM trel_character_x_skill WHERE fi_character=21 AND fi_skill=2`, "1")
	checkValue(t, s.db, `SELECT total(dl_amount+dn_fraction) FROM trel_character_x_item WHERE fi_character=21`, "0")
}

func TestTavernSubgroupFunds(t *testing.T) {
	s := restSimulation(t, tavernCoreFixture+`INSERT INTO tkey_group(id_group,fi_map) VALUES(12,1);
 UPDATE tkey_character SET fi_group=31,fi_soul_in_group=31,fi_habitation=0,fi_soul_in_habitation=0 WHERE id_character=21;
 INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount) VALUES(31,1,100),(32,1,100),(12,1,14);`)
	// Group 32's two characters and five soldiers share group 12's 14
	// coins, with no personal money added when there are soldiers (#153).
	funds, err := s.tavernFunds(t.Context(), executor{kind: restGroup, id: 31})
	if err != nil || funds != 2 {
		t.Fatalf("funds %g: %v", funds, err)
	}
}

func TestTavernGroupVisitors(t *testing.T) {
	s := restSimulation(t, tavernCoreFixture+`UPDATE tkey_character SET db_hospitalized=id_character=22,db_imprisoned=id_character=23;
 UPDATE tkey_soldier_unit SET dn_freshness=1;`)
	s.random = rand.New(schedulerMidpoint{})
	people, err := s.restMembers(t.Context(), executor{kind: restGroup, id: 32})
	if err != nil {
		t.Fatal(err)
	}
	able, err := s.tavernAble(t.Context(), people)
	if err != nil || len(able) != 1 || able[0].id != 51 {
		t.Fatalf("able: %+v, %v", able, err)
	}
	visitors, err := s.tavernVisitors(t.Context(), 0, 1, able, 1, false)
	if err != nil || len(visitors) != 1 || visitors[0].amount != 5 {
		t.Fatalf("visitors: %+v, %v", visitors, err)
	}
}

func TestTavernHangover(t *testing.T) {
	s := restSimulation(t, tavernCoreFixture+`UPDATE tkey_soldier_unit SET dn_freshness=1;`)
	s.random = rand.New(schedulerMidpoint{})
	visitors := []restMember{{kind: restCharacter, id: 21, amount: 1}, {kind: restSoldier, id: 51, amount: 5}}
	if err := s.tavernHangover(t.Context(), 0, 1, visitors, 2); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT di_multiple_application FROM trel_character_x_ailment WHERE fi_character=21 AND fi_ailment=51`, "1")
	checkValue(t, s.db, `SELECT printf('%.1f',dn_strength) FROM tkey_character WHERE id_character=21`, "2.4")
	checkValue(t, s.db, `SELECT count(*) FROM trel_soldier_unit_x_ailment WHERE fi_soldier_unit=51 AND fi_ailment=51`, "1")
	checkValue(t, s.db, `SELECT dl_times_used FROM tkey_text WHERE id_text=2624`, "1")
}

func TestTavernUnrelatedRaceImmunity(t *testing.T) {
	s := restSimulation(t, tavernCoreFixture+`INSERT INTO tkey_race(id_race) VALUES(2); INSERT INTO trel_race_immunity_vs_ailment(fi_race,fi_ailment) VALUES(2,51);`)
	s.random = rand.New(schedulerMidpoint{})
	if err := s.tavernHangover(t.Context(), 0, 1, []restMember{{kind: restCharacter, id: 21, amount: 1}}, 2); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT count(*) FROM trel_character_x_ailment`, "0")
	checkValue(t, s.db, `SELECT dl_times_used FROM tkey_text WHERE id_text=2622`, "1")
}
