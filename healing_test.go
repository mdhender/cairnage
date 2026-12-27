// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"testing"
)

func TestSelfHealing(t *testing.T) {
	db := simulationDB(t, `
	INSERT INTO tkey_character(id_character,fi_body_map,fi_soul_map,dn_strength) VALUES(8,1,1,2);
	INSERT INTO tfix_ailment(id_ailment,dn_self_heal_probability,db_allow_multiple_applications,fi_ailment_already_included_by,dn_strength_factor)
	 VALUES(4,1,1,0,.5),(5,0,0,4,.25),(6,0,0,5,1.25),(7,0,0,0,1);
	INSERT INTO trel_character_x_ailment VALUES(8,4,5,2,0),(8,5,1,1,1),(8,6,1,1,0),(8,7,1,1,0);
	INSERT INTO tdta_spell_in_effect(id_spell_in_effect,fi_game_object,dl_game_object_id,db_permanent) VALUES(1,6,8,1),(2,6,9,1);
	INSERT INTO tdta_spell_in_effect_subeffect(fi_spell_in_effect,fi_game_object_cross_table,dl_table_index1) VALUES(1,3,4),(1,3,7),(2,3,4);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13, random: rand.New(rand.NewPCG(1, 2))}}
	if err := s.selfHealAilments(t.Context(), 8, 3); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT coalesce(group_concat(ds_entry_text),'') FROM tdta_simulation_log WHERE db_error`, "")
	checkValue(t, db, `SELECT group_concat(fi_ailment||'/'||di_multiple_application ORDER BY fi_ailment) FROM trel_character_x_ailment`, "4/1,7/1")
	checkValue(t, db, `SELECT dn_strength FROM tkey_character`, "3.2")
	checkValue(t, db, `SELECT group_concat(fi_spell_in_effect) FROM tdta_spell_in_effect_subeffect`, "2")
}

func TestDutyCosts(t *testing.T) {
	db := simulationDB(t, recoveryFixture+`
	INSERT INTO tkey_character(id_character,fi_group,fi_soul_in_group,cf_physical_game,dn_time_left) VALUES(8,1,1,7,.25),(9,1,1,7,1),(10,3,3,7,1),(11,1,1,8,1);
	INSERT INTO tfix_duty_type(id_duty_type,dn_daily_time_cost,db_character_on_duty,db_group_on_duty) VALUES(1,.25,1,0),(2,.5,0,1),(3,.125,0,1);
	INSERT INTO tdta_character_duty(fi_character,fi_duty_type,fi_map) VALUES(8,1,1),(9,1,1);
	INSERT INTO tdta_group_duty(fi_group,fi_duty_type,fi_map) VALUES(1,2,1),(2,3,1),(3,2,2);`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13}}
	if err := s.subtractDuties(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(printf('%g',dn_time_left) ORDER BY id_character) FROM tkey_character`, "-0.5,0.125,1,1")
	checkValue(t, db, `SELECT group_concat(printf('%g',dn_time_left) ORDER BY id_soldier_unit) FROM tkey_soldier_unit`, "-0.5,0,-0.5")
}
