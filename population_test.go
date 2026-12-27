// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"testing"
)

type populationZero struct{}

func (populationZero) Uint64() uint64 { return 0 }

func TestPopulationFood(t *testing.T) {
	db := simulationDB(t, `INSERT INTO tkey_habitation(id_habitation,fi_map,cf_ordering_game) VALUES(1,1,7),(2,1,0),(3,1,8);
		INSERT INTO tkey_market(fi_habitation,dn_food) VALUES(1,.99);
		INSERT INTO tkey_urban_pop_group(id_urban_pop_group,fi_habitation,fi_people,dn_morale) VALUES(10,1,1,3),(20,2,1,4),(30,3,2,5);
		INSERT INTO tfix_profession_category(id_profession_category) VALUES(5),(8);
		INSERT INTO trel_urban_pop_subgroup(fi_urban_pop_group,fi_profession_category,dl_number_of_individuals,dn_wealth) VALUES(10,5,100,4),(10,8,1,1),(20,5,2,7);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(populationZero{})}}
	if err := s.supplyPopulation(t.Context()); err != nil {
		t.Fatal(err)
	}
	// 70 of 100 removed even at 99% supply, 49 arrive in packets of 5.
	checkValue(t, db, `SELECT group_concat(printf('%d:%d:%d:%g',fi_urban_pop_group,fi_profession_category,dl_number_of_individuals,dn_wealth),',' ORDER BY fi_urban_pop_group,fi_profession_category) FROM trel_urban_pop_subgroup`, "10:5:30:4,20:5:51:7,20:8:1:0")
	checkValue(t, db, `SELECT group_concat(printf('%.5f',dn_morale),',' ORDER BY id_urban_pop_group) FROM tkey_urban_pop_group`, "2.99654,4.00000,5.00000")
	checkValue(t, db, `SELECT count(*) FROM tdta_report`, "0")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log`, "0")
}

func TestPopulationSupplyReports(t *testing.T) {
	db := simulationDB(t, `INSERT INTO tkey_estate(id_estate,fi_map,cf_ordering_game,cf_ordering_game_position,dn_food) VALUES(5,0,7,3,0);
		INSERT INTO tkey_rural_pop_group(fi_estate) VALUES(5);
		INSERT INTO tkey_habitation(id_habitation,fi_map,cf_ordering_game,cf_ordering_game_position,ds_habitation_name,dn_militia) VALUES(1,1,7,3,'Town',.7),(2,1,7,3,'Port',.4),(3,1,7,4,'Full',.5),(4,1,0,5,'NPC',.5);
		INSERT INTO tkey_market(fi_habitation,dn_arms,dn_luxury_goods) VALUES(1,0,0),(3,1,1);
		INSERT INTO tkey_urban_pop_group(id_urban_pop_group,fi_habitation,fi_people,dn_morale) VALUES(1,1,1,3),(2,2,2,3);
		INSERT INTO trel_urban_pop_subgroup(fi_urban_pop_group,fi_profession_category,dl_number_of_individuals) VALUES(1,5,100),(1,8,100),(1,9,100);
		INSERT INTO tfix_report_type(id_report_type,fi_output_group,db_use_non_proportional_font) VALUES(10,NULL,1);
		INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(98,'Summary','Bericht'),(690,'In <#1>:','In <#1>:'),(691,'<#1 "<#R "arms","weapons">","estate">','Waffen'),(692,'food','Essen'),(694,'goods','Waren'),(695,'raw','Stoff'),(696,'luxury','Luxus');`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(schedulerMidpoint{})}}
	if err := s.supplyPopulation(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT count(*) FROM tdta_report`, "0")
	s.random = rand.New(populationZero{})
	if err := s.supplyPopulation(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT dn_morale FROM tkey_rural_pop_group`, "3")
	checkValue(t, db, `SELECT group_concat(printf('%.4f',dn_morale),',' ORDER BY id_urban_pop_group) FROM tkey_urban_pop_group`, "2.9713,2.8180")
	checkValue(t, db, `SELECT group_concat(dl_number_of_individuals,',' ORDER BY fi_profession_category) FROM trel_urban_pop_subgroup`, "98,100,98")
	checkValue(t, db, `SELECT printf('%g/%g',dn_militia,dd_infrastructure) FROM tkey_habitation WHERE id_habitation=1`, "0.7/1")
	checkValue(t, db, `SELECT count(*) FROM tdta_report`, "1")
	checkValue(t, db, `SELECT instr(dm_text,'In Town: arms luxury')>0 AND instr(dm_text,'In Port: food arms goods raw luxury')>0 AND instr(dm_text_german,'In Port: Essen Waffen Waren Stoff Luxus')>0 FROM tdta_report WHERE fi_report_type=10 AND fi_game=7 AND fi_player_position=3 AND dl_module_day=13 AND db_non_proportional_font=1`, "1")
	checkValue(t, db, `SELECT dl_times_used FROM tkey_text WHERE id_text=98`, "1")
	checkValue(t, db, `SELECT dl_times_used FROM tkey_text WHERE id_text=690`, "2")
	checkValue(t, db, `SELECT fi_output_group IS NULL FROM tfix_report_type WHERE id_report_type=10`, "1")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log`, "0")
}

func TestPopulationEmigrationWarning(t *testing.T) {
	// Missing profession parent rejects the arrival, not the earlier departure.
	db := simulationDB(t, `INSERT INTO tkey_habitation(id_habitation,fi_map,cf_ordering_game) VALUES(1,1,7);
		INSERT INTO tkey_market(fi_habitation,dn_food) VALUES(1,0);
		INSERT INTO tkey_urban_pop_group(id_urban_pop_group,fi_habitation) VALUES(10,1),(20,2);
		INSERT INTO trel_urban_pop_subgroup(fi_urban_pop_group,fi_profession_category,dl_number_of_individuals) VALUES(10,5,100);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(populationZero{})}}
	if err := s.supplyPopulation(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT sum(dl_number_of_individuals) FROM trel_urban_pop_subgroup`, "30")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error=1 AND ds_procedure LIKE '%Emigration_From_Habitation'`, "1")
}

func TestPopulationKernelStop(t *testing.T) {
	db := simulationDB(t, `INSERT INTO tkey_estate(id_estate,fi_map,cf_ordering_game,dn_food) VALUES(1,0,7,NULL);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{random: rand.New(populationZero{})}}
	defer func() {
		if recover() == nil {
			t.Fatal("expected kernel Stop on NULL supply (#54)")
		}
	}()
	if err := s.supplyPopulation(t.Context()); err != nil {
		t.Fatal(err)
	}
}
