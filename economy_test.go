// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"path/filepath"
	"testing"
)

const cycleFixture = `
UPDATE tkey_Mystic_Realms_game SET dl_scenario_date_start=5,dl_production_cycle=3;
INSERT INTO tkey_plane(id_plane) VALUES(1);
INSERT INTO tkey_map(id_map,fi_game,fi_plane,ds_key_code_german) VALUES(1,7,1,'A'),(2,7,1,'B'),(3,8,1,'C');
INSERT INTO tkey_region(id_region,cf_map,db_wilderness) VALUES(10,1,1),(20,2,1);
INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord,fi_region) VALUES(1,3,4,10),(2,3,4,20);
INSERT INTO tkey_habitation(id_habitation,fi_map,fi_x_coord,fi_y_coord,fi_region) VALUES(5,1,3,4,0),(6,2,3,4,0);
CREATE TABLE cycles(day INT);
CREATE TRIGGER observe_cycle AFTER UPDATE OF dl_last_production_module_date ON tkey_Mystic_Realms_game
 BEGIN INSERT INTO cycles VALUES(new.dl_last_production_module_date); END;`

func TestProductionCycles(t *testing.T) {
	db := simulationDB(t, cycleFixture)
	s := simulation{db: db, game: 7, scenario: 4, simulationDay: simulationDay{random: rand.New(rand.NewPCG(1, 2))}}
	for _, tc := range []struct {
		date  int
		dates string
	}{{6, ""}, {7, "7"}, {14, "7,10,13"}, {15, "7,10,13"}} {
		s.date = tc.date
		if err := s.executeEconomy(t.Context()); err != nil {
			t.Fatal(err)
		}
		checkValue(t, db, `SELECT coalesce(group_concat(day ORDER BY rowid),'') FROM cycles`, tc.dates)
	}
	checkValue(t, db, `SELECT coalesce(group_concat(ds_entry_text),'') FROM tdta_simulation_log WHERE db_error`, "")
	checkValue(t, db, `SELECT group_concat(fi_region ORDER BY id_habitation) FROM tkey_habitation`, "10,20")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE ds_entry_text LIKE 'Successful economic simulation%'`, "6")
}

func TestRunThroughPaymentsAfterFailedMap(t *testing.T) {
	db := simulationDB(t, moveFixture+`
	INSERT INTO tkey_Mystic_Realms_module(id_module) VALUES(1);
	INSERT INTO trel_Mystic_Realms_module_in_scenario VALUES(4,1,7);
	UPDATE tkey_Mystic_Realms_position SET fi_main_character=21 WHERE id_position=11;
	INSERT INTO tkey_plane(id_plane) VALUES(1);
	INSERT INTO tkey_map(id_map,fi_plane,fi_game) VALUES(1,1,7);
	INSERT INTO tkey_character(id_character,fi_body_map,fi_soul_map,dn_monthly_pay,dn_payments_made,dd_current_health)
	 VALUES(21,1,1,30,5,0);`)
	if err := RunThroughPayments(t.Context(), db, 7, t.TempDir(), filepath.Join(t.TempDir(), "save")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error AND ds_procedure='msim_day_end: Execute_Economy'`, "1")
	checkValue(t, db, `SELECT dl_current_module_date FROM tkey_Mystic_Realms_game WHERE dl_last_production_module_date=0 AND db_current_module_date_updated=0 AND fi_simulation_status=0`, "13")
	checkValue(t, db, `SELECT dn_payments_made FROM tkey_character WHERE cf_ordering_game=7`, "4")
}
