// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

//go:build legacy_undefined

package cairnage

import (
	"math/rand/v2"
	"testing"
)

func TestPopulationDestinationTies(t *testing.T) {
	// #45: groups sharing a habitation have the same sine key. Visit
	// ascending group IDs, then wrap around for the last two arrivals.
	db := simulationDB(t, `INSERT INTO tkey_urban_pop_group(id_urban_pop_group,fi_habitation) VALUES(20,2),(10,2);
		INSERT INTO tfix_profession_category(id_profession_category) VALUES(5);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{random: rand.New(populationZero{})}}
	if err := s.resettlePopulation(t.Context(), 1, 1, 5, 12); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(dl_number_of_individuals,',' ORDER BY fi_urban_pop_group) FROM trel_urban_pop_subgroup`, "7,5")
}
