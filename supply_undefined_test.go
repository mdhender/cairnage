// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

//go:build legacy_undefined

package cairnage

import "testing"

// #60: only the last mutation's deficit matters. Process mutations by ID.
func TestSupplyPeopleSpecialOrder(t *testing.T) {
	db := runSupplyPeople(t, `INSERT INTO tkey_character(id_character,fi_race,fi_body_map,fi_soul_map,cf_ordering_game,dn_time_left) VALUES(1,1,1,1,7,-1);
 INSERT INTO tkey_mutation(id_mutation,db_need_no_food,fi_special_supply) VALUES(2,1,3),(1,1,2);
 INSERT INTO trel_character_x_mutation(fi_character,fi_mutation,dy_counter) VALUES(1,2,1),(1,1,1);
 INSERT INTO trel_character_x_item VALUES(1,3,1,0,1);`)
	checkValue(t, db, `SELECT count(*) FROM trel_character_x_item`, "0")
	checkValue(t, db, `SELECT dd_current_health FROM tkey_character`, "1")
}
