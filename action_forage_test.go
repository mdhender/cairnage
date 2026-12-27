// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"testing"
)

// Group 31 hunts on plains at (3,8) on map 1: fertility 1, timber 1.5 (game
// 2^0.75), growth 0.8 squared to 0.64 in season 5 (day 13 of a 30-day
// year). The region has a ruler, so it is not wilderness. Character 21 has
// foraging level 2. All rolls are 0.5.
const forageFixture = `
 UPDATE tfix_month SET di_number_of_days=30,ds_month_name='Frost',ds_month_name_german='Frost';
 UPDATE tkey_Mystic_Realms_scenario SET dl_scenario_starting_day=1,dl_scenario_starting_year=500;
 INSERT INTO tfix_order(id_order_code,ds_order_name,ds_basic_routine) VALUES('FOR','forage','myr_FORage');
 INSERT INTO tkey_title(id_title) VALUES(5);
 INSERT INTO tkey_region(id_region,fi_current_ruler,db_wilderness) VALUES(1,5,0);
 INSERT INTO tfix_climate_zone(id_climate_zone) VALUES(2);
 INSERT INTO tfix_season(id_season) VALUES(5);
 INSERT INTO trel_climate_zone_x_season(fi_climate_zone,fi_season,dn_growth_factor) VALUES(2,5,.8);
 INSERT INTO tfix_terrain_type(id_terrain_type,fi_terrain_type_category,ds_terrain_type_name,ds_terrain_type_name_german) VALUES(2,1,'plains','Ebene'),(12,2,'lake','See');
 INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord,fi_terrain_type,fi_region,fi_climate_zone,dn_fertility,dd_timber) VALUES(1,3,8,2,1,2,1,1.5);
 INSERT INTO tfix_skill(id_skill,db_allow_amateur_level,db_acquire_by_doing,dn_difficulty) VALUES(13,1,1,.75);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dd_experience_points,dn_effective_skill_level) VALUES(21,13,400,2);
 INSERT INTO tkey_item(id_item,ds_item_name,ds_plural_name,dn_weight) VALUES(2,'food','food',1);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (810,'<#2> hunted <#1>: <#3> on <#4>.','<#2> jagte.'),(811,'<#2> hunted successful for <#1>: <#3> on <#4>.','<#2> jagte erfolgreich: <#3>.'),
 (827,'Game was scarce.','Wild war selten.'),(828,'Game was shy.','Wild war scheu.'),(831,'Wrong season.','Falsche Jahreszeit.'),
 (826,'<#1> found nothing on the <#2>.','<#1> fand nichts.'),(832,'<#1> found nothing; <#3> starved.','<#1> fand nichts.'),
 (829,'<#1> is too close to town.','<#1> ist zu nah an der Stadt.'),(807,'<#2>: <#1> is too large.','<#1> ist zu groß.'),
 (898,'No fields.','Keine Felder.'),(899,'No fields here.','Keine Felder hier.'),
 (2209,'Not in <#1>.','Nicht in <#1>.'),(2211,'<#1> is empty.','<#1> ist leer.'),(8185,'Unable: <#1>.','Unfähig.'),(8187,'Too young: <#1>.','Zu jung.'),
 (319,'<#1> refused <#2>, <#3>.','<#1> weigerte sich.');`

func forageSimulation(t *testing.T, extra string) *simulation {
	t.Helper()
	s := restSimulation(t, forageFixture+extra)
	s.random = rand.New(schedulerMidpoint{})
	return s
}

const forageExperienceQuery = `SELECT group_concat(fi_character||':'||printf('%.6f:%.6f',dd_experience_points,dn_effective_skill_level),' ' ORDER BY fi_character) FROM trel_character_x_skill`

func TestActionForageCharacter(t *testing.T) {
	s := forageSimulation(t, "")
	r, err := s.executeAction(t.Context(), executionOrder{code: "FOR", position: 11, line: `myr_FORage('c#21',1)`})
	if err != nil || r.status != 7 || r.actor.id != 21 || r.report == 0 {
		t.Fatalf("result: %+v %v", r, err)
	}
	// Ableness sqrt(0.25) × level 2 gives skill 1, so the chance is 0.9166.
	// Food: 1 × 0.64 × 1.681793 × 1 × 1 day × 3 = 3.228043, times the luck
	// curve (8/3 × 0.125 + 1/3) = 2.152029, rounded to 2.15.
	checkValue(t, s.db, `SELECT group_concat(fi_character||':'||fi_item||':'||printf('%g:%g',dl_amount+dn_fraction,dn_item_condition)) FROM trel_character_x_item`, "21:2:2.15:1")
	checkValue(t, s.db, `SELECT printf('%.6f',dn_fertility) FROM tkey_area`, "0.999570")
	// Test level 1/1.0763475 = 0.929068: 2 × 0.929068 / curve 2 / difficulty
	// 0.75 / 4 (unrelated class) = 0.309689 experience.
	checkValue(t, s.db, forageExperienceQuery, "21:400.309689:2.000774")
	// Ratio 2.15 per person-day exceeds 1.0: successful. The wrapper charges
	// the requested day.
	checkValue(t, s.db, `SELECT group_concat(dn_time_left||':'||dn_loyalty ORDER BY id_character) FROM tkey_character`, "-0.875:3.0,1.0:3.0,1.0:3.0")
	// 2.15 has a fraction 0.1499… below 0.15: approximately.
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=21 AND fi_player_position=11 AND fi_report_type=4`,
		"D'Arcy hunted successful for one day: approximately 2 days on 13th of Frost 500.")
	checkValue(t, s.db, `SELECT dm_text_german FROM tdta_report WHERE id_report=1`, "D'Arcy jagte erfolgreich: ungefähr 2 Tage.")
}

func TestActionForageGroup(t *testing.T) {
	s := forageSimulation(t, "DELETE FROM tkey_soldier_unit;")
	r, err := s.executeAction(t.Context(), executionOrder{code: "FOR", position: 11, line: `myr_FORage('g#Watch',1)`})
	if err != nil || r.status != 6 || r.actor.kind != restGroup {
		t.Fatalf("result: %+v %v", r, err)
	}
	// Skills: 21 is 0.5 × 2, 22 has no freshness, 23 is sqrt(0.1) × amateur
	// 0.5; the average is 0.386038. Food 1.0763475 × 0.386038 × 3 days × 3
	// members × 0.666667 (Bell_Rnd 0.5) = 2.493 rounds to 2.49.
	checkValue(t, s.db, `SELECT group_concat(fi_group||':'||fi_item||':'||printf('%g:%g',dl_amount+dn_fraction,dn_item_condition)) FROM trel_group_x_item`, "31:2:2.49:1")
	checkValue(t, s.db, `SELECT count(*) FROM trel_character_x_item`, "0")
	checkValue(t, s.db, `SELECT printf('%.6f',dn_fertility) FROM tkey_area`, "0.999502")
	// Each member learns with factor 1/3. 22 and 23 acquire the skill.
	checkValue(t, s.db, forageExperienceQuery, "21:400.103230:2.000258 22:0.206460:0.000000 23:0.206460:0.000000")
	// The day is limited by the leader's 0.125 left.
	checkValue(t, s.db, `SELECT group_concat(dn_time_left ORDER BY id_character) FROM tkey_character`, "-0.875,0.0,0.0")
	// Ratio 0.83 per person-day: almost successful, text 828.
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report JOIN trel_report_x_group ON fi_report=id_report WHERE fi_group=31 AND fi_player_position=11 AND fi_report_type=7`,
		"Watch hunted almost succesful for one day: nearly 2 days on 13th of Frost 500. Game was shy.")
}

func TestActionForageSoldiers(t *testing.T) {
	const skilled = `INSERT INTO trel_soldier_type_x_skill(fi_soldier_type,fi_skill,dn_level_factor) VALUES(6,13,2);`
	for _, tt := range []struct {
		name, setup, food, fertility string
		status                       int
	}{
		// Five soldiers in the subgroup count as five people but contribute
		// 6 × 2 × sqrt(.25) × .5 = 3 just once (#132, #142).
		{"skilled", skilled, "8.95", "0.998210", 7},
		{"untrained", "", "2.49", "0.999502", 6},
		// Intelligence reduced to 1/6 gives a mental handicap factor of 1/4.
		{"impaired", skilled + `INSERT INTO tfix_ailment(id_ailment,dn_intelligence_factor) VALUES(1,1.0/6);
 INSERT INTO trel_soldier_unit_x_ailment(fi_soldier_unit,fi_ailment) VALUES(51,1);`, "4.11", "0.999178", 6},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := forageSimulation(t, `UPDATE tkey_soldier_unit SET dn_time_left=.5,dn_experience_level=6,dn_freshness=.25,dn_unwounded=.5;`+tt.setup)
			r, err := s.executeAction(t.Context(), executionOrder{code: "FOR", position: 11, line: `myr_FORage('g#Watch',1)`})
			if err != nil || r.status != tt.status {
				t.Fatalf("result: %+v %v", r, err)
			}
			checkValue(t, s.db, `SELECT printf('%g',dl_amount+dn_fraction) FROM trel_group_x_item WHERE fi_group=31 AND fi_item=2`, tt.food)
			checkValue(t, s.db, `SELECT count(*) FROM trel_character_x_item`, "0")
			checkValue(t, s.db, `SELECT printf('%.6f',dn_fertility) FROM tkey_area`, tt.fertility)
			checkValue(t, s.db, forageExperienceQuery, "21:400.038711:2.000097 22:0.077422:0.000000 23:0.077422:0.000000")
			checkValue(t, s.db, `SELECT group_concat(dn_time_left ORDER BY id_character) FROM tkey_character`, "-0.875,0.0,0.0")
			checkValue(t, s.db, `SELECT printf('%g:%g:%g:%g',dn_time_left,dd_experience_points,dn_experience_level,dn_freshness) FROM tkey_soldier_unit`, "-0.5:0:6:0.25")
		})
	}
}

func TestActionForageSoldierBreaksTie(t *testing.T) {
	s := forageSimulation(t, `UPDATE tkey_soldier_unit SET dl_amount=1,dn_time_left=.5;
 UPDATE tkey_character SET dn_loyalty=.1 WHERE id_character IN (22,23);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(323,'<#1> fears danger','<#1> fürchtet Gefahr');`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "FOR", position: 11, line: `myr_FORage('g#Watch',1)`})
	if err != nil || r.status != 6 {
		t.Fatalf("result: %+v %v", r, err)
	}
	// Exactly half agree: the leader and the soldier. Yield uses two hunters
	// but all four count for skill and XP, even the refusers (#142).
	checkValue(t, s.db, `SELECT printf('%g',dl_amount+dn_fraction) FROM trel_group_x_item WHERE fi_group=31 AND fi_item=2`, "1.25")
	checkValue(t, s.db, forageExperienceQuery, "21:400.077422:2.000194 22:0.154845:0.000000 23:0.154845:0.000000")
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_soldier_unit`, "-0.5")
	checkValue(t, s.db, `SELECT group_concat(dn_time_left ORDER BY id_character) FROM tkey_character`, "-0.875,0.0,0.0")
	checkValue(t, s.db, `SELECT dm_text LIKE 'North refused%South refused%Watch hunted%' FROM tdta_report WHERE id_report=1`, "1")
}

func TestActionForageVariants(t *testing.T) {
	tests := []struct {
		name, line, setup string
		status            int
		food, fertility   string
		experience, text  string
	}{
		// Legal hunting on the ruler's land scales game by 0.75: food 1.61,
		// below 2, so text 810.
		{"legal", `'c#21',1,0,0,1`, "", 7, "21:2:1.61", "0.999678", "21:400.412919:2.001032",
			"D'Arcy hunted one day: nearly 2 days on 13th of Frost 500."},
		// Wilderness scales game by 1.5: food 3.23; danger 2 still passes.
		{"wilderness", `'c#21',1`, "UPDATE tkey_region SET db_wilderness=1;", 7, "21:2:3.23", "0.999354", "21:400.206460:2.000516",
			"D'Arcy hunted successful for one day: little more than 3 days on 13th of Frost 500."},
		// Without large rich fields the hunt goes on after text 899.
		{"fields", `'c#21',1,0,1`, "", 7, "21:2:2.15", "0.999570", "21:400.309689:2.000774",
			"No fields here. D'Arcy hunted successful for one day: approximately 2 days on 13th of Frost 500."},
		// An exhausted area yields nothing; the day is still spent.
		{"exhausted", `'c#21',1`, "UPDATE tkey_area SET dn_fertility=0;", 5, "", "0.000000", "21:400.000000:2.000000",
			"D'Arcy found nothing on the plains."},
		{"existing food", `'c#21',1`, "INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount,dn_fraction,dn_item_condition) VALUES(21,2,1,.9,.5);", 7,
			"21:2:4.05", "0.999570", "21:400.309689:2.000774", "D'Arcy hunted successful for one day: approximately 2 days on 13th of Frost 500."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := forageSimulation(t, tt.setup)
			r, err := s.executeAction(t.Context(), executionOrder{code: "FOR", position: 11, line: `myr_FORage(` + tt.line + `)`})
			if err != nil || r.status != tt.status {
				t.Fatalf("result: %+v %v", r, err)
			}
			checkValue(t, s.db, `SELECT coalesce(group_concat(fi_character||':'||fi_item||':'||printf('%g',dl_amount+dn_fraction)),'') FROM trel_character_x_item`, tt.food)
			checkValue(t, s.db, `SELECT printf('%.6f',dn_fertility) FROM tkey_area`, tt.fertility)
			checkValue(t, s.db, forageExperienceQuery, tt.experience)
			checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "-0.875")
			checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report=1`, tt.text)
		})
	}
}

func TestActionForageRefused(t *testing.T) {
	s := forageSimulation(t, "DELETE FROM tkey_soldier_unit; UPDATE tkey_character SET dn_loyalty=.1 WHERE id_character IN (22,23);"+
		" INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(323,'<#1> fears danger','<#1> fürchtet Gefahr');")
	r, err := s.executeAction(t.Context(), executionOrder{code: "FOR", position: 11, line: `myr_FORage('g#Watch',1)`})
	if err != nil || r.status != 5 {
		t.Fatalf("result: %+v %v", r, err)
	}
	// Danger 1/max(0.386,0.5) = 2 gives a test of 1.40009 against 0.0794:
	// both followers refuse, so one of three is willing.
	checkValue(t, s.db, `SELECT count(*) FROM trel_group_x_item`, "0")
	checkValue(t, s.db, `SELECT dn_fertility FROM tkey_area`, "1")
	checkValue(t, s.db, `SELECT count(*) FROM trel_character_x_skill`, "1")
	checkValue(t, s.db, `SELECT group_concat(dn_time_left||':'||dn_loyalty ORDER BY id_character) FROM tkey_character`, "-0.875:3.0,0.0:0.1,0.0:0.1")
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report=1`,
		"North refused to go hunting here, he fears danger. South refused to go hunting here, he fears danger.")
}

func TestActionForageRejected(t *testing.T) {
	tests := []struct {
		name, line, setup string
		status            int
		time, text        string
	}{
		{"no time", `'c#21',0`, "", 2, "0.125", "Error\nTime"},
		{"too young", `'c#21',1`, "UPDATE tkey_character SET dd_age=5 WHERE id_character=21;", 2, "0.125", "Error\nToo young: D'Arcy."},
		{"unable", `'c#21',1`, "UPDATE tkey_character SET dd_current_freshness=0 WHERE id_character=21;", 2, "0.125", "Error\nUnable: D'Arcy."},
		{"in town", `'c#21',1`, "INSERT INTO tkey_habitation(id_habitation,ds_habitation_name,fi_map,fi_x_coord,fi_y_coord,fi_region) VALUES(40,'Fell',1,3,8,1); UPDATE tkey_group SET fi_habitation=40,fi_map=0,fi_x_coord=0,fi_y_coord=0 WHERE id_group=31;",
			2, "0.125", "Error\nNot in Fell."}, // Check_GOB_OK names the location with Name_Of
		{"near town", `'c#21',1`, "INSERT INTO tkey_habitation(id_habitation,fi_map,fi_x_coord,fi_y_coord,fi_region,dn_size) VALUES(40,1,3,8,1,.9);",
			2, "0.125", "D'Arcy is too close to town."},
		{"water", `'c#21',1`, "UPDATE tkey_area SET fi_terrain_type=12;", 2, "0.125", "FOR cannot yet forage on water."},
		{"too many soldiers", `'g#Watch',1`, "UPDATE tkey_soldier_unit SET dl_amount=98;", 2, "0.125", "13th of Frost 500: Watch is too large."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := forageSimulation(t, tt.setup)
			r, err := s.executeAction(t.Context(), executionOrder{code: "FOR", position: 11, line: `myr_FORage(` + tt.line + `)`})
			if err != nil || r.status != tt.status {
				t.Fatalf("result: %+v %v", r, err)
			}
			checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, tt.time)
			checkValue(t, s.db, `SELECT dn_time_left FROM tkey_soldier_unit`, "1")
			checkValue(t, s.db, `SELECT count(*) FROM trel_group_x_item`, "0")
			checkValue(t, s.db, `SELECT count(*) FROM trel_character_x_item`, "0")
			checkValue(t, s.db, `SELECT dn_fertility FROM tkey_area`, "1")
			checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE fi_report_type<>0`, tt.text)
		})
	}
}

func TestActionForageWrongOwner(t *testing.T) {
	s := forageSimulation(t, "")
	r, err := s.executeAction(t.Context(), executionOrder{code: "FOR", position: 12, line: `myr_FORage('c#21',1)`})
	if err != nil || r.status != 2 {
		t.Fatalf("result: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE fi_player_position=12`, "Not yours: D'Arcy")
	checkValue(t, s.db, `SELECT count(*) FROM trel_report_x_character`, "0")
	checkValue(t, s.db, `SELECT count(*) FROM trel_character_x_item`, "0")
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0.125")
}
