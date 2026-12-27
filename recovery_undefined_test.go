//go:build legacy_undefined

// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

// The original orders ranges only by lower bound (#22) and checks the
// first group food stack without specifying an order (#34).
func TestRecoveryTies(t *testing.T) {
	db := simulationDB(t, recoveryFixture+`
	INSERT INTO tkey_character(id_character,cf_ordering_game,cf_physical_game,fi_body_map,fi_soul_map,dn_time_left) VALUES(4,7,7,1,1,0);
	INSERT INTO tkey_item(id_item,dn_weight,db_edible) VALUES(2,1,1),(1,1,1);
	INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount) VALUES(1,2,7),(1,1,5);`)
	s := simulation{db: db, game: 7, scenario: 4, simulationDay: simulationDay{date: 13}}
	if err := s.recoverDay(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(ds_entry_text ORDER BY id_simulation_log_entry) FROM tdta_simulation_log WHERE ds_procedure='msim_day_begin: Execute_Single_Parallel_Thread'`, "Do character check for range 4 to 4,Do soldier check for range 4 to 6")
	checkValue(t, db, `SELECT printf('%g',dn_unwounded) FROM tkey_soldier_unit WHERE id_soldier_unit=4`, "0.500547")
}
