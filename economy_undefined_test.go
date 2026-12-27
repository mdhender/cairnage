//go:build legacy_undefined

// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"testing"
)

// #61: the source does not specify which map runs before a failure.
func TestFailedProductionMapOrder(t *testing.T) {
	db := simulationDB(t, cycleFixture+`
	UPDATE tkey_region SET cf_map=3 WHERE id_region=20;
	INSERT INTO tkey_map(id_map,fi_game,fi_plane,ds_key_code_german) VALUES(4,7,1,'D');`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(rand.NewPCG(1, 2))}}
	if err := s.executeEconomy(t.Context()); err == nil {
		t.Fatal("map without regions succeeded")
	}
	checkValue(t, db, `SELECT count(*) FROM cycles`, "0")
	checkValue(t, db, `SELECT fi_region FROM tkey_habitation WHERE id_habitation=5`, "10")
	checkValue(t, db, `SELECT count(*) FROM tdta_simulation_log WHERE ds_entry_text LIKE 'Starting economic simulation%'`, "2")
}
