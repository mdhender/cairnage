// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"path/filepath"
	"testing"
)

const appointFixture = `
UPDATE tkey_group SET fi_leading_character=26 WHERE id_group=34;
INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
(8692,'Appoint <#4> to <#3>','Ernenne <#4> <#5> <#3>'),
(8691,'Appoint <#2> to <#3>','Ernenne <#2> für <#3>'),
(8690,'<#2> refused','<#2> weigerte sich'),
(8689,'<#2> accepted <#3>','<#2> akzeptierte <#3>'),
(8688,'Kept <#1> over <#2>','Behielt <#1> statt <#2>'),
(8687,'The group agreed','Die Gruppe stimmte zu'),
(8686,'<#2> quit and left','<#2> ging'),
(8685,'<#2> quit','<#2> kündigte'),
(8684,'<#1> left','<#1> ging'),
(8683,'<#1> finally accepted <#3>','<#1> akzeptierte <#3>'),
(8682,'<#1> took command<#2>','<#1> übernahm<#2>');`

const appointValuables = `
INSERT INTO tkey_character(id_character,fi_body_map,fi_soul_map) VALUES(0,1,1);
INSERT INTO tkey_item(id_item,db_money,dn_money_value,dn_price,dn_weight) VALUES(9,1,12,0,1);
INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount,dn_fraction) VALUES(34,9,1,.5);`

func TestActionAppoint(t *testing.T) {
	s := groupSimulation(t, appointFixture+`UPDATE tkey_character SET fi_habitation=2,fi_soul_in_habitation=2 WHERE id_character=25;
 INSERT INTO tfix_skill(id_skill,db_allow_amateur_level) VALUES(18,0);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dn_effective_skill_level) VALUES(25,18,2);`)
	// The nominee need not belong to the position or be anywhere near the group.
	r := groupRun(t, s, 11, "APLD", `myr_Appoint_LeaDer('g#34','Tamsin')`)
	if r.status != 7 || r.report == 0 || r.actor.kind != restGroup {
		t.Fatalf("appointment: %+v", r)
	}
	checkValue(t, s.db, `SELECT printf('%d/%g/%g',fi_leading_character,dd_morale,dd_leader_bonus_to_morale) FROM tkey_group WHERE id_group=34`, "25/4/1")
	checkValue(t, s.db, `SELECT printf('%.7f',dn_time_left) FROM tkey_character WHERE id_character=26`, "0.9919892")
	checkValue(t, s.db, `SELECT printf('%d/%d/%g',fi_group,fi_habitation,dn_time_left) FROM tkey_character WHERE id_character=25`, "0/2/1")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report JOIN trel_report_x_group ON id_report=fi_report JOIN trel_report_x_character USING(fi_report)
 WHERE fi_group=34 AND fi_character=25 AND fi_player_position=11 AND fi_report_type=7 AND dm_text LIKE 'Appoint Tamsin%Wren accepted Tamsin%Tamsin took command%positivly'
 AND dm_text_german LIKE '%Wren akzeptierte Tamsin%Tamsin übernahm%'`, "1")
	if r := groupRun(t, s, 11, "APLD", `myr_Appoint_LeaDer('Lamps',26)`); r.status != 2 {
		t.Fatalf("stale owner: %+v", r)
	}
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE dm_text='Not yours: Lamps'`, "1")
	if r := groupRun(t, s, 12, "APLD", `myr_Appoint_LeaDer('Lamps',25)`); r.status != 2 {
		t.Fatalf("already leader: %+v", r)
	}
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE fi_player_position=12 AND dm_text LIKE '%obsolete%'`, "1")
}

func TestActionAppointContest(t *testing.T) {
	for _, tc := range []struct {
		name, setup, line, result, old, text string
		status                               int
	}{
		{"refused", "", `myr_Appoint_LeaDer(34,24,0)`, "26", "21/34/1", "%Wren refused%Kept Wren over Mara", 5},
		// The vote can retain a leader who has left and ceased to follow (#162).
		{"departed", `INSERT INTO tdta_order_to_be_executed(id_order_to_be_executed,db_default_urgency) VALUES(0,1);`, `myr_Appoint_LeaDer(34,24)`, "26", "0/0/1", "%Wren quit and left%Wren refused%Kept Wren over Mara", 5},
		{"half", `DELETE FROM trel_character_dislike;`, `myr_Appoint_LeaDer(34,24,1)`, "24", "0/0/1", "%Wren quit and left%The group agreed%Mara took command%", 6},
		{"second refusal", `DELETE FROM trel_character_dislike;`, `myr_Appoint_LeaDer(34,24,0)`, "24", "21/34/0.9919892", "%Wren refused%The group agreed%Wren finally accepted Mara%Mara took command%", 7},
		{"too young", `UPDATE tkey_character SET dd_age=5 WHERE id_character=24;`, `myr_Appoint_LeaDer(34,24)`, "26", "21/34/1", "%Mara could not take the lead.%", 2},
		{"unknown", "", `myr_Appoint_LeaDer(34,94)`, "26", "21/34/1", "%unknown.%", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := groupSimulation(t, appointFixture+appointValuables+tc.setup)
			r := groupRun(t, s, 11, "APLD", tc.line)
			if r.status != tc.status {
				t.Fatalf("appointment: %+v", r)
			}
			checkValue(t, s.db, `SELECT fi_leading_character FROM tkey_group WHERE id_group=34`, tc.result)
			checkValue(t, s.db, `SELECT printf('%d/%d/%.7g',fi_controlling_character,fi_group,dn_time_left) FROM tkey_character WHERE id_character=26`, tc.old)
			checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE fi_player_position=11 AND dm_text LIKE '`+tc.text+`'`, "1")
		})
	}
}

func TestActionAppointVote(t *testing.T) {
	s := groupSimulation(t, "")
	// At .5 every roll succeeds for the negative difference (#162),
	// while a positive difference requires 1-factor >= .5.
	for _, tc := range []struct {
		difference, factor float64
		keep               bool
	}{{-1, 1, true}, {-.25, 1, false}, {0, 1, true}, {.25, .5, true}, {.25, .6, false}, {1, .5, false}} {
		if s.keepLeader(tc.difference, tc.factor) != tc.keep {
			t.Errorf("difference %g, factor %g: want keep=%t", tc.difference, tc.factor, tc.keep)
		}
	}
}

func TestActionGroupJoinAsLeader(t *testing.T) {
	for _, tc := range []struct{ name, setup, leader, remaining, text string }{
		{"accepted", "", "24", "0.9851837", "%Wren accepted Mara%Mara took command%Thereby your order was fulfilled."},
		// The tie goes to the incumbent at Personal_Luck() = .5. Join_Group
		// ignores that result and only charges the find and join costs.
		{"refused", `UPDATE tkey_character SET cf_prestige=10 WHERE id_character=24;`, "26", "0.9931944", "%Wren refused%Kept Wren over Mara%Thereby your order was fulfilled."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := groupSimulation(t, appointFixture+tc.setup)
			r := groupRun(t, s, 11, "JOGR", `myr_JOin_GRoup('c#24','Lamps',0,1)`)
			if r.status != 7 {
				t.Fatalf("join: %+v", r)
			}
			checkValue(t, s.db, `SELECT fi_leading_character FROM tkey_group WHERE id_group=34`, tc.leader)
			checkValue(t, s.db, `SELECT printf('%.7f',dn_time_left) FROM tkey_character WHERE id_character=24 AND fi_group=34`, tc.remaining)
			checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=26`, "1")
			checkValue(t, s.db, `SELECT count(*) FROM tdta_report JOIN trel_report_x_character ON id_report=fi_report WHERE fi_character=24 AND dm_text LIKE '`+tc.text+`'`, "1")
		})
	}
}

func TestActionAppointThroughOrders(t *testing.T) {
	s := restSimulation(t, orderDayFixture+groupFixture+appointFixture+`
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter) VALUES('APLD','BEAN','appoint_leader','bestimme_Anführer','myr_Appoint_LeaDer',1,1,1,0,1);
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5),(6);`)
	inbox := writeMoves(t, map[string]string{"local.txt": `begin_Mys(7,11,pilot,31,Orchid)
appoint_leader("g#34","c#24")
end_Mys()`})
	if err := RunThroughOrders(t.Context(), s.db, 7, inbox, filepath.Join(t.TempDir(), "checkpoint")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT ds_order_line||':'||fi_order_execution_status FROM tdta_order_to_be_executed WHERE fi_order='APLD'`, "myr_Appoint_LeaDer('g#34','c#24'):7")
	checkValue(t, s.db, `SELECT fi_leading_character FROM tkey_group WHERE id_group=34`, "24")
}
