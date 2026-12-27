// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

//go:build legacy_undefined

package cairnage

import (
	"math/rand/v2"
	"testing"
)

// #22: Execute_Parallel_Orders_Main does not specify worker order.
func TestSchedulerProcessOrder(t *testing.T) {
	db := simulationDB(t, schedulerFixture+`
	INSERT INTO tdta_order_to_be_executed(fi_game,fi_position,fi_order,fi_executing_game_object_type,dl_executing_game_object_id,ds_condition_line)
	 VALUES(7,11,'REST',12,43,'False'),(7,11,'REST',12,41,'False');
	CREATE TABLE claims(id INTEGER PRIMARY KEY, process INT);
	CREATE TRIGGER observe_claim AFTER UPDATE OF db_being_executed ON tdta_simulation_process
	 BEGIN INSERT INTO claims(process) VALUES(NEW.id_simulation_process); END;`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(schedulerMidpoint{})}}
	if err := s.executeOrders(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(process ORDER BY id) FROM claims`, "1,2")
}
