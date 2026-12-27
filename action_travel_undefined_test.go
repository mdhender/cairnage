// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

//go:build legacy_undefined

package cairnage

import "testing"

// Current_Hindrance_Factor weights body zone 2^i with the i-th row of a
// query without ORDER BY (#115). Ascending IDs give armor .5 on
// zone 2 a factor of .25*1 + .75*.5 = .625.
func TestTravelHindranceZoneOrder(t *testing.T) {
	s := restSimulation(t, walkingFixture+`
 INSERT INTO tfix_armor_type(id_armor_type,dn_hindrance_factor) VALUES(1,.5);
 INSERT INTO tfix_body_zone(id_body_zone,dn_hindrance_weighting) VALUES(2,.75),(1,.25);
 INSERT INTO tkey_item(id_item,dn_weight,db_equip,fi_body_zone,fi_armor_hindrance_type) VALUES(900,2,1,2,1);
 INSERT INTO tdta_equipment(id_equipment) VALUES(1);
 INSERT INTO trel_equipment_x_item_worn(fi_equipment,fi_item,fi_body_zone,dl_amount) VALUES(1,900,2,1);
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,900,1);
 UPDATE tkey_character SET fi_travel_equipment=1,fi_current_equipment=1 WHERE id_character=21;`)
	h, err := s.currentHindranceFactor(t.Context(), 21, 1)
	if err != nil || h != .625 {
		t.Fatalf("hindrance %g: %v", h, err)
	}
}
