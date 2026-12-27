// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"
)

// groupRandom makes every Rnd return the same value.
type groupRandom float64

func (r groupRandom) Uint64() uint64 { return uint64(float64(r) * (1 << 53)) }

// Character 24 (Mara) stands in Ashford, character 26 (Wren) is the only
// member of the Lamps there; both belong to position 11. The Lanterns in
// Ashford and the Far group in Bree belong to position 12 (Tamsin).
const groupFixture = `
INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
(8301,'<#1+POSSESSIVE> group was inside a dungeon. That is why <#2> could not leave it.','<#1+POSSESSIVE> Gruppe befand sich in einem Verließ. Daher durfte <#2> sie nicht verlassen.'),
(8302,'<#1> left the <#2>.','<#1> blieb dann auch keine weitere Minute in der <#2>, sondern ging von nun an eigene Wege.'),
(8303,'<#1> already belongs to a group. Your order was thus a litte late.','<#1> gehörte bereits der <#2> an. Da kam Euer Befehl wohl etwas spät.'),
(8304,'Thereby your order was fulfilled.','Damit war Euer Befehl ausgeführt.'),
(8305,'<#1> had no time to decide whether <#2> should leave the group or not.','<#1> hatte leider keine Zeit um sich zu entscheiden, ob <#2> die Gruppe verlassen solll oder nicht.'),
(8306,'<#1> had no time to decide, whether <#2> should join a new group or not.','<#1> hatte keine Zeit um sich zu entscheiden, ob <#2> sich einer neuen Gruppe anschließen sollte oder nicht.'),
(8307,'<#1> does not allow any character transfers.','<#1> erlaubt keine Charaktertransfers.'),
(8309,'Somehow <#1> could not leave the group.','Irgendwie konnte <#1> nicht die Gruppe verlassen.'),
(8310,'Thus the last character left the group.','Damit hatte der letzte Charakter die Gruppe verlassen.'),
(8323,'On <#1> <#2> received the order to join another group.','Am <#1> erhielt <#2> den Befehl, sich einer Gruppe anzuschließen.'),
(8325,'However, the order was unclear, since it was directed at a group in which there was no such <#1>.','Aber der Befehl war unklar, da er sich auf eine Gruppe berief, in der sich <#1> gar nicht befand.'),
(8326,'On <#1> <#2> received the order to leave <#3> group.','Am <#1> erhielt <#2> den Befehl, <#3> Gruppe zu verlassen.'),
(8329,'Since the <#1> was empty at this point, <#2> was declared as being a group alone.','Da die <#1> zu diesem Zeitpunkt leer war, erklärte <#2> sich vorerst alleine zur Gruppe.'),
(8330,'The members of <#1> immediately took in <#2> as a new member. ','Die Mitglieder der <#1> nahmen <#2> auch sofort als neues Mitglied auf.'),
(8693,'On <#1> <#2> was to be appointed as the new leader of <#3>. But this order was obsolete, because <#2> was already in this position.','Am <#1> sollte <#2> zum neuen Anführer der <#3> ernannt werden. Doch dieser Befehl war längst überholt, denn <#2> füllte diese Positions bereits aus.'),
(8698,'By thou order on <#1> one created a group called ''<#3>'' <#4+ID> <#2> to be led by <#5>.','Wie von Euch befohlen, wurde am <#1> <#2> eine neue Gruppe unter der Führung von <#5> mit dem Namen ''<#3>'' <#4+ID> gegründet.'),
(8699,'On <#1> by your command <#2> created a new group by the name of "<#3>" and <#4> to be led by <#5>.','Am <#1> wurde auf Euer Geheiß hin <#2> eine neue Gruppe mit dem Namen "<#3>" und der <#4> unter der Führung von <#5> ins Leben gerufen.');
INSERT OR IGNORE INTO tkey_area(fi_map,id_x_coord,id_y_coord) VALUES(0,0,0),(1,3,8),(1,5,5);
INSERT INTO tkey_habitation(id_habitation,fi_map,fi_x_coord,fi_y_coord,ds_habitation_name) VALUES(0,1,0,0,NULL),(1,1,3,8,'Ashford'),(2,1,5,5,'Bree');
INSERT INTO tkey_building(id_building,fi_map,fi_creation_origin,fi_location_in_habitation) VALUES(0,1,NULL,NULL);
INSERT INTO tkey_dungeon(id_dungeon,fi_map,fi_habitation) VALUES(0,1,0),(1,0,1);
INSERT INTO tkey_dungeon_level(fi_dungeon,id_dungeon_level) VALUES(0,0),(1,1);
INSERT INTO tfix_group_tactic(id_group_tactic) VALUES(0);
INSERT INTO tfix_operational_feint(id_operational_feint) VALUES(0);
INSERT INTO tfix_group_strategy(id_strategy) VALUES(0),(1);
INSERT OR IGNORE INTO tfix_travel_mode(id_travel_mode) VALUES(0);
UPDATE tkey_Mystic_Realms_game SET dl_group_creation_start_id=90000 WHERE id_game=7;
UPDATE tkey_Mystic_Realms_position SET fi_main_character=25 WHERE id_position=12;
UPDATE tkey_race SET dn_maturity_age=15,dn_intelligence=3,dn_beauty=3 WHERE id_race=1;
INSERT INTO tkey_group(id_group,fi_map) VALUES(0,1);
INSERT INTO tkey_group(id_group,fi_habitation,fi_leading_character,ds_group_name,ds_group_name_german,db_allow_character_transfer) VALUES
 (33,1,25,'Lanterns','Laternen',0),(34,1,22,'Lamps','Lampen',1),(35,2,25,'Far','Fern',1);
INSERT INTO tkey_character(id_character,fi_race,fi_sex,fi_controlling_character,ds_first_name,fi_habitation,fi_soul_in_habitation,fi_group,fi_soul_in_group,
 dd_age,dd_current_health,dd_current_freshness,dn_time_left,dn_morality,dn_beauty,dn_intelligence) VALUES
 (24,1,2,21,'Mara',1,1,0,0,30,1,1,1,3,3,3),(25,1,2,0,'Tamsin',1,1,0,0,30,1,1,1,3,3,3),(26,1,1,21,'Wren',0,0,34,34,30,1,1,1,3,4,3);
INSERT INTO trel_character_dislike(fi_disliking_character,fi_disliked_character,dn_amount_of_dislike) VALUES(24,26,1),(26,24,2);`

func groupSimulation(t *testing.T, extra string) *simulation {
	t.Helper()
	s := restSimulation(t, groupFixture+extra)
	s.random = rand.New(schedulerMidpoint{})
	return s
}

func groupRun(t *testing.T, s *simulation, position int, code, line string) orderResult {
	t.Helper()
	r, err := s.executeAction(t.Context(), executionOrder{code: code, position: position, line: line})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestActionGroupCreate(t *testing.T) {
	s := groupSimulation(t, "")
	r := groupRun(t, s, 11, "CGRP", `myr_CReate_GRoup('c#24','Rangers')`)
	if r.status != 7 || r.report == 0 {
		t.Fatalf("create: %+v", r)
	}
	// Int(.5 * 30000 + 90000). Create_GOB copies the English name (#98).
	checkValue(t, s.db, `SELECT printf('%s/%s/%d/%d/%d/%d/%d',ds_group_name,ds_group_name_german,fi_leading_character,fi_habitation,fi_map,fi_parent_group,db_allow_character_transfer)
	 FROM tkey_group WHERE id_group=105000`, "Rangers/Rangers/24/1/0/0/1")
	// Morale 3 + 0 popularity, then the leader bonus Eff_Skill_Level - 1 = -1.
	checkValue(t, s.db, `SELECT printf('%g/%g/%g',dd_morale,dd_interpersonal_morale,dd_leader_bonus_to_morale) FROM tkey_group WHERE id_group=105000`, "2/0/-1")
	checkValue(t, s.db, `SELECT printf('%d/%d/%d/%d/%d/%g/%d',fi_group,fi_soul_in_group,fi_habitation,fi_soul_in_habitation,dy_half_axis,dd_traverse_point,dy_move_direction)
	 FROM tkey_character WHERE id_character=24`, "105000/105000/0/0/1/0/1")
	// Creation 5/600, find 5/1440 and joining 120/36000 days.
	checkValue(t, s.db, `SELECT printf('%.7f',dn_time_left) FROM tkey_character WHERE id_character=24`, "0.9848611")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=24 AND fi_player_position=11 AND fi_report_type=4
	 AND dm_text LIKE '%one created a group called ''Rangers'' <#4+ID> in the town by the name of Ashford to be led by Mara.%'
	 AND dm_text LIKE '%Mara received the order to join another group.%'
	 AND dm_text LIKE '%Since the group by the name of ''Rangers'' was empty at this point, Mara was declared as being a group alone.%'
	 AND dm_text LIKE '%Mara was to be appointed as the new leader of group by the name of ''Rangers''. But this order was obsolete%'
	 AND dm_text LIKE '%Thereby your order was fulfilled.'
	 AND dm_text_german LIKE '%in der Stadt mit dem Namen Ashford eine neue Gruppe unter der Führung von Mara mit dem Namen ''Rangers'' <#4+ID> gegründet.%'`, "1")
	// The +ID insertion is the formatted id, so CLng fails (#99).
	checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error AND ds_entry_text='Type mismatch'`, "2")
}

func TestActionGroupCreateLeadership(t *testing.T) {
	s := groupSimulation(t, `INSERT INTO tfix_skill(id_skill,db_allow_amateur_level) VALUES(18,0);
	 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dn_effective_skill_level) VALUES(24,18,2);
	 INSERT INTO tkey_item(id_item,dn_weight) VALUES(9,1);
	 INSERT INTO trel_skill_utensil(fi_skill,fi_item,dn_skill_factor_when_used,dn_skill_factor_when_not_used) VALUES(18,9,1,.5);`)
	if r := groupRun(t, s, 11, "CGRP", `myr_CReate_GRoup('c#24','Rangers')`); r.status != 7 {
		t.Fatalf("create: %+v", r)
	}
	// Leadership 2 times the unused utensil factor .5 gives a bonus of 0.
	checkValue(t, s.db, `SELECT printf('%g/%g',dd_morale,dd_leader_bonus_to_morale) FROM tkey_group WHERE id_group=105000`, "3/0")
}

func TestActionGroupCreateAway(t *testing.T) {
	s := groupSimulation(t, "")
	s.random = rand.New(groupRandom(.25))
	r := groupRun(t, s, 11, "CGRP", `myr_CReate_GRoup(21)`)
	if r.status != 7 {
		t.Fatalf("create: %+v", r)
	}
	// D'Arcy stays in the Watch; the default name is variant 4 of 15.
	checkValue(t, s.db, `SELECT printf('%s/%s/%d/%d/%d/%d',ds_group_name,ds_group_name_german,fi_map,fi_x_coord,fi_y_coord,fi_leading_character)
	 FROM tkey_group WHERE id_group=97500`, "supporters of D'Arcy/supporters of D'Arcy/1/3/8/21")
	checkValue(t, s.db, `SELECT printf('%d/%.7f',fi_group,dn_time_left) FROM tkey_character WHERE id_character=21`, "31/0.1166667")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE dm_text LIKE '%by your command in the area named  (3/8) created a new group by the name of "supporters of D''Arcy" and (#97500) to be led by D''Arcy.'
	 AND dm_text_german LIKE '%in der Gegend namens  (3/8) eine neue Gruppe mit dem Namen "Anhänger von D''Arcy" und der (Nr. 97500) unter der Führung von D''Arcy ins Leben gerufen.'`, "1")
}

// Original databases skip ids remapped for players. Every random draw hits
// 105000, so after 100 attempts Get_Free_GOB_Id takes the first free id.
func TestActionGroupCreateRemappedID(t *testing.T) {
	s := groupSimulation(t, `UPDATE tfix_database_parameters SET ds_database_name='Myr_NM_orig';
	 INSERT INTO trel_remap_id_group(fi_group_setup,fi_group_original,fi_game) VALUES(1,105000,7);`)
	if r := groupRun(t, s, 11, "CGRP", `myr_CReate_GRoup('c#24','Rangers')`); r.status != 7 {
		t.Fatalf("create: %+v", r)
	}
	checkValue(t, s.db, `SELECT group_concat(id_group) FROM tkey_group WHERE ds_group_name='Rangers'`, "90000")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error AND ds_entry_text LIKE 'Exceeded maximum number of random find attempts for a group%'`, "1")
}

func TestActionGroupCreateRejected(t *testing.T) {
	s := groupSimulation(t, "")
	r := groupRun(t, s, 11, "CGRP", `myr_CReate_GRoup('c#24','Rangers',13)`)
	if r.status != 2 {
		t.Fatalf("location: %+v", r)
	}
	checkValue(t, s.db, `SELECT count(*) FROM tkey_group WHERE id_group>35`, "0")
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=24`, "1")
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE id_report>0`, "CGRP with an explicit location (not supported yet)")
}

func TestActionGroupJoin(t *testing.T) {
	for _, tc := range []struct{ name, setup, morale string }{
		// Popularity (1 + 2) / 2 times -.1 from the recorded dislikes.
		{"recorded", "", "1.85/-0.15/-1"},
		// Same race, opposite sex: -1 minus Wren's beauty bonus 1 gives -2
		// from Mara, -1 back; popularity -1.5.
		{"derived", `DELETE FROM trel_character_dislike;`, "2.15/0.15/-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := groupSimulation(t, tc.setup)
			r := groupRun(t, s, 11, "JOGR", `myr_JOin_GRoup('c#24','Lamps')`)
			if r.status != 7 {
				t.Fatalf("join: %+v", r)
			}
			checkValue(t, s.db, `SELECT printf('%.2f/%.2f/%g',dd_morale,dd_interpersonal_morale,dd_leader_bonus_to_morale) FROM tkey_group WHERE id_group=34`, tc.morale)
			checkValue(t, s.db, `SELECT printf('%d/%d/%d/%.7f',fi_group,fi_soul_in_group,fi_habitation,dn_time_left) FROM tkey_character WHERE id_character=24`, "34/34/0/0.9931944")
			checkValue(t, s.db, `SELECT count(*) FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=24 AND fi_player_position=11
			 AND dm_text LIKE '%Mara received the order to join another group.%The members of group by the name of ''Lamps'' immediately took in Mara as a new member. %Thereby your order was fulfilled.'
			 AND dm_text_german LIKE '%Die Mitglieder der Gruppe mit dem Namen ''Lampen'' nahmen Mara auch sofort als neues Mitglied auf.%'`, "1")
		})
	}
}

func TestActionGroupJoinFailures(t *testing.T) {
	const find, join = "0.9965278", "0.9931944"
	for _, tc := range []struct {
		name, setup, line, time, text string
		status                        int
	}{
		{"member", "", `myr_JOin_GRoup('c#26','g#34')`, find, "%Wren already belongs to a group.%", 2},
		{"transfer", "", `myr_JOin_GRoup('c#24','Lanterns')`, find, "%Mara received the order%group by the name of 'Lanterns' does not allow any character transfers.", 5},
		{"alliance", `INSERT INTO tkey_alliance(id_alliance,db_military_cooperation) VALUES(1,1);
		 UPDATE tkey_character SET fi_primary_political_affiliation=1 WHERE id_character IN (24,25);`, `myr_JOin_GRoup('c#24','Lanterns')`, join, "%Thereby your order was fulfilled.", 7},
		{"elsewhere", "", `myr_JOin_GRoup('c#24','Far')`, "0.0000000", "Mara searched the whole region in vain.\nMara could not find the group.", 2},
		{"unknown", "", `myr_JOin_GRoup('c#24','g#99')`, "1.0000000", "Mara could not find the group.", 2},
		{"hidden", `UPDATE tkey_group SET dn_applying_stealth=1 WHERE id_group=33;`, `myr_JOin_GRoup('c#24','Lanterns')`, "1.0000000", "Searching for a hidden group (not supported yet)", 2},
		{"hospital", `UPDATE tkey_character SET db_hospitalized=1 WHERE id_character=24;`, `myr_JOin_GRoup('c#24','Lamps')`, "1.0000000", "Mara is hospitalized.\nMara could not find the group.", 2},
		{"imprisoned", `UPDATE tkey_character SET db_imprisoned=1 WHERE id_character=24;`, `myr_JOin_GRoup('c#24','Lamps')`, "1.0000000", "Mara is imprisoned.", 2},
		{"leader", "", `myr_JOin_GRoup('c#24','Lamps',0,1)`, "1.0000000", "Joining as leader of a group with another leader (not supported yet)", 2},
		{"time", `UPDATE tkey_character SET dn_time_left=.005 WHERE id_character=24;`, `myr_JOin_GRoup('c#24','Lamps')`, "0.0000000", "%Mara had no time to decide, whether he should join a new group or not.", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := groupSimulation(t, tc.setup)
			r := groupRun(t, s, 11, "JOGR", tc.line)
			if r.status != tc.status || r.report == 0 {
				t.Fatalf("status: %+v", r)
			}
			id := map[bool]string{true: "26", false: "24"}[tc.name == "member"]
			checkValue(t, s.db, `SELECT printf('%.7f',dn_time_left) FROM tkey_character WHERE id_character=`+id, tc.time)
			checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE dm_text LIKE '`+groupEscapeSQL(tc.text)+`'`, "1")
			want := "0/1"
			if tc.status == 7 {
				want = "33/0"
			} else if tc.name == "member" {
				want = "34/0"
			}
			checkValue(t, s.db, `SELECT printf('%d/%d',fi_group,fi_habitation) FROM tkey_character WHERE id_character=`+id, want)
		})
	}
}

func groupEscapeSQL(s string) string { return strings.ReplaceAll(s, "'", "''") }

// An anchoring mutation refuses the relocation, but Add_Character_To_Group
// still changes morale and Join_Group succeeds (#100).
func TestActionGroupJoinAnchored(t *testing.T) {
	s := groupSimulation(t, `INSERT INTO tkey_mutation(id_mutation,db_anchors_soul_to_current_location) VALUES(1,1);
	 INSERT INTO trel_character_x_mutation(fi_character,fi_mutation) VALUES(24,1);`)
	if r := groupRun(t, s, 11, "JOGR", `myr_JOin_GRoup('c#24','Lamps')`); r.status != 7 {
		t.Fatalf("join: %+v", r)
	}
	checkValue(t, s.db, `SELECT printf('%d/%d/%.7f',fi_group,fi_habitation,dn_time_left) FROM tkey_character WHERE id_character=24`, "0/1/0.9931944")
	checkValue(t, s.db, `SELECT printf('%.2f',dd_morale) FROM tkey_group WHERE id_group=34`, "1.85")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_simulation_log WHERE db_error AND ds_entry_text='relocation of character unsuccessful'`, "1")
}

func TestActionGroupJoinWrongOwner(t *testing.T) {
	s := groupSimulation(t, "")
	r := groupRun(t, s, 12, "JOGR", `myr_JOin_GRoup('c#24','Lanterns')`)
	if r.status != 2 {
		t.Fatalf("owner: %+v", r)
	}
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report WHERE fi_player_position=12`, "Not yours: Mara")
	checkValue(t, s.db, `SELECT count(*) FROM trel_report_x_character`, "0")
	checkValue(t, s.db, `SELECT printf('%d/%g',fi_group,dn_time_left) FROM tkey_character WHERE id_character=24`, "0/1")
}

func TestActionGroupLeave(t *testing.T) {
	s := groupSimulation(t, `UPDATE tkey_group SET dy_half_axis=3,dd_traverse_point=.5,dy_move_direction=3 WHERE id_group=34;`)
	r := groupRun(t, s, 11, "LEGR", `myr_LEave_GRoup('c#26')`)
	if r.status != 7 || r.report == 0 {
		t.Fatalf("leave: %+v", r)
	}
	checkValue(t, s.db, `SELECT printf('%d/%d/%d/%d/%d/%g/%d/%d/%.7f',fi_group,fi_soul_in_group,fi_habitation,fi_soul_in_habitation,dy_half_axis,dd_traverse_point,
	 dy_move_direction,dy_soul_half_axis,dn_time_left) FROM tkey_character WHERE id_character=26`, "0/0/1/1/3/0.5/3/3/0.9931944")
	// The empty group is reset to morale 3; the second Update_Leader_Bonus
	// leaves it there.
	checkValue(t, s.db, `SELECT printf('%g/%g/%g',dd_morale,dd_interpersonal_morale,dd_leader_bonus_to_morale) FROM tkey_group WHERE id_group=34`, "3/0/-1")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=26 AND fi_player_position=11
	 AND dm_text LIKE '%Wren received the order to leave her group.%Wren left the group by the name of ''Lamps''.%Thus the last character left the group.'
	 AND dm_text_german LIKE '%den Befehl, ihre Gruppe zu verlassen.%'`, "1")
}

func TestActionGroupLeaveFailures(t *testing.T) {
	const find = "0.9965278"
	for _, tc := range []struct {
		name, setup, line, time, text, where string
		status                               int
	}{
		{"outside", "", `myr_LEave_GRoup('c#24')`, "1.0000000", "Mara is not in a group.", "0/1", 2},
		{"other", "", `myr_LEave_GRoup('c#26','Lanterns')`, find, "%However, the order was unclear, since it was directed at a group in which there was no such Wren.", "34/0", 2},
		{"time", `UPDATE tkey_character SET dn_time_left=.005 WHERE id_character=26;`, `myr_LEave_GRoup('c#26')`, "0.0000000", "%Wren had no time to decide whether she should leave the group or not.", "34/0", 2},
		{"anchored", `INSERT INTO tkey_mutation(id_mutation,db_anchors_soul_to_current_location) VALUES(1,1);
		 INSERT INTO trel_character_x_mutation(fi_character,fi_mutation) VALUES(26,1);`, `myr_LEave_GRoup('c#26')`, "0.9931944", "%Somehow Wren could not leave the group.", "34/0", 5},
		{"dungeon", `UPDATE tkey_group SET fi_habitation=0,fi_dungeon=1,fi_dungeon_level=1 WHERE id_group=34;`, `myr_LEave_GRoup('c#26')`, find,
			"%Wren's group was inside a dungeon. That is why group by the name of 'Lamps' could not leave it.", "34/0", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := groupSimulation(t, tc.setup)
			r := groupRun(t, s, 11, "LEGR", tc.line)
			if r.status != tc.status || r.report == 0 || (r.userError == 1) != (tc.name == "time") {
				t.Fatalf("status: %+v", r)
			}
			id := map[bool]string{true: "24", false: "26"}[tc.name == "outside"]
			checkValue(t, s.db, `SELECT printf('%.7f',dn_time_left) FROM tkey_character WHERE id_character=`+id, tc.time)
			checkValue(t, s.db, `SELECT printf('%d/%d',fi_group,fi_habitation) FROM tkey_character WHERE id_character=`+id, tc.where)
			checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE dm_text LIKE '`+groupEscapeSQL(tc.text)+`'`, "1")
			checkValue(t, s.db, `SELECT printf('%g/%g',dd_morale,dd_leader_bonus_to_morale) FROM tkey_group WHERE id_group=34`, "3/0")
		})
	}
}

// Location walks loop forever in the source on these chains (#102).
func TestActionGroupLocationStops(t *testing.T) {
	for _, tc := range []struct{ name, setup, line, want string }{
		{"cycle", `INSERT INTO tkey_group(id_group,fi_parent_group,fi_leading_character,ds_group_name,ds_group_name_german) VALUES(36,37,21,'Ring','Ring'),(37,36,21,'Loop','Schleife');
		 UPDATE tkey_character SET fi_group=36,fi_soul_in_group=36 WHERE id_character=26;`, `myr_LEave_GRoup('c#26')`, "group location cycle"},
		{"orphan", `INSERT INTO tkey_group(id_group,fi_parent_group,fi_leading_character,ds_group_name,ds_group_name_german) VALUES(38,39,25,'Lost','Verloren');`,
			`myr_JOin_GRoup('c#24','g#38')`, "group without location"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := groupSimulation(t, tc.setup)
			defer func() {
				if got := recover(); got != tc.want {
					t.Errorf("got %v, want panic %q", got, tc.want)
				}
			}()
			code := map[bool]string{true: "LEGR", false: "JOGR"}[tc.name == "cycle"]
			groupRun(t, s, 11, code, tc.line)
		})
	}
}

const groupLeaveMove = `begin_Mys(7,11,pilot,31,Orchid)
leave_group("c#26")
end_Mys()`

func TestActionGroupThroughOrders(t *testing.T) {
	s := restSimulation(t, orderDayFixture+groupFixture+`
	 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
	 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter) VALUES('LEGR','VGRU','leave_group','verlasse_Gruppe','myr_LEave_GRoup',1,1,1,0,1);
	 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5);`)
	inbox := writeMoves(t, map[string]string{"local.txt": groupLeaveMove})
	if err := RunThroughOrders(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT ds_order_line||':'||fi_order_execution_status FROM tdta_order_to_be_executed WHERE fi_order='LEGR'`, "myr_LEave_GRoup('c#26'):7")
	checkValue(t, s.db, `SELECT printf('%d/%d',fi_group,fi_habitation) FROM tkey_character WHERE id_character=26`, "0/1")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_order_to_be_executed JOIN tdta_report ON id_report=fi_execution_report WHERE dm_text LIKE '%Wren left the group%'`, "1")
}
