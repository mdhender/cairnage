// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

func TestVisitEffectsFlags(t *testing.T) {
	s := restSimulation(t, `
 INSERT INTO tfix_building_type(id_building_type,db_religious_practice,db_entertainment,db_serve_food) VALUES(5,1,0,0),(15,0,1,0),(16,0,1,1),(30,1,0,0),(59,1,0,0);
 INSERT INTO tkey_building(id_building,fi_building_type,fi_habitation,fi_creation_origin,fi_location_in_habitation,fi_consecration,dn_condition)
 SELECT id_building_type,id_building_type,5,NULL,NULL,7,.5 FROM tfix_building_type WHERE id_building_type>0;
 UPDATE tkey_character SET fi_faith=7 WHERE id_character=21;
 INSERT INTO tkey_text(id_text,dm_text) VALUES(2951,'closed'),(2952,'garden'),(2953,'garden'),(2958,'show'),(2959,'show'),(2962,'nothing'),(2963,'nothing');`)
	r := orderResult{actor: executor{kind: restGroup, id: 31, worldMap: 1}}
	people, err := s.restMembers(t.Context(), r.actor)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		building, offset, n, status int
		left                        float64
	}{
		{5, 1, 3, 5, 0},  // all wrong faith
		{5, 0, 4, 6, 0},  // one of four entries succeeds
		{5, 0, 2, 7, 0},  // a tie counts as full success
		{59, 1, 1, 7, 0}, // special type takes precedence
		{16, 0, 4, 7, 1}, // food suppresses entertainment, zero attempts succeed
		{15, 0, 4, 7, 0},
		{30, 0, 4, 7, 0},
	} {
		days := 1.
		status, err := s.visitEffects(t.Context(), executionOrder{position: 11}, &r, people[tc.offset:tc.offset+tc.n], tc.building, &days, 0)
		if err != nil || status != tc.status || days != tc.left {
			t.Fatalf("%+v: status %d days %g err %v", tc, status, days, err)
		}
	}
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report>0`, "closed\nnothing\nshow\ngarden")
	checkValue(t, s.db, `SELECT dd_morale FROM tkey_group WHERE id_group=31`, "3")
	// Constitution 6, 1.5 garden days, condition .5 twice (#156).
	checkValue(t, s.db, `SELECT printf('%.6f',dn_freshness) FROM tkey_soldier_unit WHERE id_soldier_unit=51`, "0.994377")
}

func TestVisitEffectsBaths(t *testing.T) {
	for _, tc := range []struct{ health, want, report string }{
		{".9", "0.942188", "0"},  // bath: .25 day
		{".05", "0.151250", "1"}, // unit of five outweighs three healthy characters; .6 hospital day
	} {
		s := restSimulation(t, `
 INSERT INTO tfix_building_type(id_building_type,db_hospitalization) VALUES(21,1);
 INSERT INTO tkey_building(id_building,fi_building_type,fi_habitation,fi_creation_origin,fi_location_in_habitation) VALUES(21,21,5,NULL,NULL);
 INSERT INTO tkey_text(id_text,dm_text) VALUES(2960,'aid'),(2961,'aid');
 UPDATE tkey_soldier_unit SET dn_unwounded=`+tc.health+` WHERE id_soldier_unit=51;`)
		r := orderResult{actor: executor{kind: restGroup, id: 31, worldMap: 1}}
		people, err := s.restMembers(t.Context(), r.actor)
		if err != nil {
			t.Fatal(err)
		}
		days := 1.
		status, err := s.visitEffects(t.Context(), executionOrder{position: 11}, &r, people, 21, &days, 0)
		if err != nil || status != 7 || days != 0 {
			t.Fatalf("%+v: status %d days %g err %v", tc, status, days, err)
		}
		checkValue(t, s.db, `SELECT printf('%.6f',dn_unwounded) FROM tkey_soldier_unit WHERE id_soldier_unit=51`, tc.want)
		checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE dm_text='aid'`, tc.report)
		checkValue(t, s.db, `SELECT count(*) FROM tkey_character WHERE db_hospitalized`, "0")
		if tc.report == "1" {
			checkValue(t, s.db, `SELECT dn_freshness FROM tkey_soldier_unit WHERE id_soldier_unit=51`, "0")
		} // building 1 missing (#156)
	}
}

func TestVisitEffectsFirstAid(t *testing.T) {
	s := restSimulation(t, `
 INSERT INTO tfix_building_type(id_building_type,db_hospitalization,db_religious_practice) VALUES(9,1,1);
 INSERT INTO tkey_building(id_building,fi_building_type,fi_habitation,fi_creation_origin,fi_location_in_habitation,fi_consecration) VALUES(9,9,5,NULL,NULL,7);
 INSERT INTO tkey_text(id_text,dm_text) VALUES(2960,'aid'),(2961,'aid');
 UPDATE tkey_character SET dd_current_health=.6,fi_race=1 WHERE id_character=21;`)
	s.chaos = -1
	r := orderResult{actor: executor{kind: restCharacter, id: 21, worldMap: 1}}
	people, err := s.restMembers(t.Context(), r.actor)
	if err != nil {
		t.Fatal(err)
	}
	// A half day rounds to building zero. Four successful checks heal
	// the character but do not offset the failed prayer (#156).
	days := 1.
	status, err := s.visitEffects(t.Context(), executionOrder{position: 11}, &r, people, 9, &days, 0)
	if err != nil || status != 5 || days != 0 {
		t.Fatalf("status %d days %g err %v", status, days, err)
	}
	checkValue(t, s.db, `SELECT printf('%.2f/%d',dd_current_health,db_hospitalized) FROM tkey_character WHERE id_character=21`, "0.80/0")
}

func TestVisitEffectsKnowledge(t *testing.T) {
	s := restSimulation(t, `
 INSERT INTO tfix_building_type(id_building_type,db_knowledge_gain) VALUES(10,1),(11,0),(27,0);
 INSERT INTO tkey_building(id_building,fi_building_type,fi_habitation,fi_creation_origin,fi_location_in_habitation)
 SELECT id_building_type,id_building_type,5,NULL,NULL FROM tfix_building_type WHERE id_building_type>0;
 INSERT INTO trel_building_type_as_guild VALUES(11,0);
 INSERT INTO tkey_language(id_language) VALUES(1);
 INSERT INTO trel_character_x_language(fi_character,fi_language,db_literate) VALUES(21,1,1);
 INSERT INTO tkey_story(id_story,fi_full_text,fi_find_hidden_building) VALUES(1,3001,NULL);
 INSERT INTO trel_building_x_story(fi_building,fi_story,db_written,fi_revelation_text) VALUES(10,1,0,3000),(11,1,1,3000);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(2966,'Story','Geschichte'),(2967,'Story','Geschichte'),(2972,'<#1> <#2>','<#1> <#2>'),(2973,'<#1> <#2>','<#1> <#2>'),(3000,'Listen','Hör'),(3001,'House','Haus'),(2977,'<#1>','<#1>'),(2978,'<#1>','<#1>');
 UPDATE tkey_race SET db_monster_type=1,fi_appearance_picture=9,ds_race_name='Bear',dn_attack_value=2,dn_min_combat_skill=1 WHERE id_race=1;`)
	s.chaos = -1 // Personal_Luck()=.5, exactly the stranger threshold
	r := orderResult{actor: executor{kind: restCharacter, id: 21, worldMap: 1}}
	people, err := s.restMembers(t.Context(), r.actor)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ building, status int }{{10, 7}, {11, 5}, {27, 7}} {
		days := .25
		status, err := s.visitEffects(t.Context(), executionOrder{position: 11}, &r, people, tc.building, &days, 0)
		if err != nil || status != tc.status || days != 0 {
			t.Fatalf("%+v: status %d days %g err %v", tc, status, days, err)
		}
	}
	// Literacy in language 1 cannot reveal the written guild story (#157).
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report>0`, "Story\nListen Haus\n(Picture #9, a dangerous Bear)\na dangerous Bear")
	checkValue(t, s.db, `SELECT fi_picture FROM trel_report_x_picture`, "9")
}
