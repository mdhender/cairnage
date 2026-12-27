// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

const hireFixture = `
 INSERT INTO tkey_character(id_character,fi_body_map,fi_soul_map) VALUES(0,1,1);
 UPDATE tkey_Mystic_Realms_position SET fi_main_character=0 WHERE id_position=12;
 UPDATE tkey_character SET dd_current_freshness=1 WHERE id_character=21;
 INSERT INTO tfix_skill(id_skill,db_ignore_physical_handicap) VALUES(32,1);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dn_effective_skill_level,dd_experience_points) VALUES(21,32,20,100);
 INSERT INTO tkey_item(id_item,dn_weight,db_money,dn_money_value,db_divisible) VALUES(1,1,1,1,1);
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,1,10);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (2450,'<#2> tried <#1> <#3>','<#2> versuchte <#3> <#1>'),(2453,'Negotiated','Verhandelt'),(2455,'Heard offer','Angebot'),
 (2467,'Marginal','Knapp'),(2473,'Considered','Erwogen'),(2421,'<#1> agreed','<#1> stimmte zu'),(2423,'Agreed','Zugestimmt'),
 (2506,'Dismissed','Entlassen'),(2508,'Fired by <#2>','Entlassen von <#2>'),(2509,'Not your follower: <#1>','Nicht unterstellt'),
 (2496,'No wage for <#1>','Kein Lohn'),(2461,'Too difficult','Zu schwierig');`

const hireState = `SELECT printf('%d:%g:%g:%g:%d:%d',fi_controlling_character,dn_monthly_pay,dn_payments_made,dn_loyalty,fi_habitation,fi_soul_in_habitation) FROM tkey_character WHERE id_character=24`

func TestActionHireSyntax(t *testing.T) {
	hire, dismiss := playerActions["HIRE"].params, playerActions["DISM"].params
	args := []argument{{text: "Wren"}, {text: "1"}, {text: "True"}, {text: "1.5"}}
	if !hire(args) || !dismiss(args[:3]) || dismiss(nil) || dismiss(args) {
		t.Fatal("wrong HIRE/DISM arity")
	}
	args[3].text = "-1"
	if hire(args) {
		t.Fatal("negative wage accepted")
	}
	args[1].text = "-1"
	if dismiss(args[:3]) {
		t.Fatal("negative preparation time accepted")
	}
}

func TestActionHireNoMaterialBody(t *testing.T) {
	s := chatSimulation(t, hireFixture+`UPDATE tkey_character SET db_illusion=1 WHERE id_character=21;`)
	defer func() {
		if got := recover(); got != "Check_Constellation_Of_Spheres: no material body" {
			t.Fatalf("expected Stop (#108), got %v", got)
		}
	}()
	_, _ = s.executeAction(t.Context(), executionOrder{code: "HIRE", position: 11, line: `myr_HIRE(21,24,1,True,1)`})
}

func TestActionHireAndDismiss(t *testing.T) {
	s := chatSimulation(t, hireFixture)
	ctx := t.Context()
	r, err := s.executeAction(ctx, executionOrder{code: "HIRE", position: 11, line: `myr_HIRE('c#21','Wren',1,True,1)`})
	if err != nil || r.status != 7 || r.preparation != 1 {
		t.Fatalf("hire: %+v %v", r, err)
	}
	// The one-shilling offer caps the gift. The advance at Rnd=.5 is
	// another 1.5, and only the advance goes into the recruit's purse.
	checkValue(t, s.db, hireState, "21:1:1.5:3:1:1")
	checkValue(t, s.db, `SELECT group_concat(printf('%d:%g',fi_character,dl_amount+dn_fraction) ORDER BY fi_character) FROM trel_character_x_item`, "21:7.5,24:1.5")
	checkValue(t, s.db, `SELECT printf('%.7f',dn_time_left) FROM tkey_character WHERE id_character=21`, "-0.0104167")
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=24`, "1")
	checkValue(t, s.db, `SELECT dd_experience_points>100 FROM trel_character_x_skill WHERE fi_character=21 AND fi_skill=32`, "1")
	checkValue(t, s.db, chatActorReport, "D'Arcy tried to hire Wren\nNegotiated\nMarginal\nWren agreed")
	checkValue(t, s.db, chatOtherReport, "Heard offer\nConsidered\nAgreed")
	if r, err := s.executeAction(ctx, executionOrder{code: "REST", position: 12, line: `myr_REST(24,0.1)`}); err != nil || r.status != 2 {
		t.Fatalf("foreign position: %+v %v", r, err)
	}
	next := executionOrder{code: "REST", position: 11, line: `myr_REST(24,0.1)`}
	if r, err := s.executeAction(ctx, next); err != nil || r.status != 7 {
		t.Fatalf("new follower: %+v %v", r, err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE tkey_character SET dn_time_left=1 WHERE id_character=21`); err != nil {
		t.Fatal(err)
	}
	r, err = s.executeAction(ctx, executionOrder{code: "DISM", position: 11, line: `myr_DISMiss(21,24)`})
	if err != nil || r.status != 7 {
		t.Fatalf("dismiss: %+v %v", r, err)
	}
	checkValue(t, s.db, hireState, "0:1:1.5:3:1:1")
	checkValue(t, s.db, chatOtherReport+` ORDER BY id_report DESC LIMIT 1`, "Fired by D'Arcy")
	checkValue(t, s.db, `SELECT printf('%.7f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.9965278")
	if r, err := s.executeAction(ctx, next); err != nil || r.status != 2 {
		t.Fatalf("dismissed follower: %+v %v", r, err)
	}
}

func TestActionHireRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, code, line, extra string
		status                  int
		report                  string
	}{
		{"no offer", "HIRE", `myr_HIRE(21,24)`, "", 2, "No wage for Wren"},
		{"not mine", "DISM", `myr_DISMiss(21,24)`, "", 2, "Not your follower: Wren"},
		{"prudent", "HIRE", `myr_HIRE(21,24,1,False,15)`, `DELETE FROM trel_character_x_skill;`, 5, "D'Arcy tried to hire Wren\nNegotiated\nToo difficult"},
		{"zero offer #163", "HIRE", `myr_HIRE(21,24,1,True,0)`, "", 0, "D'Arcy tried to hire Wren\nNegotiated\nMarginal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := chatSimulation(t, hireFixture+tc.extra)
			r, err := s.executeAction(t.Context(), executionOrder{code: tc.code, position: 11, line: tc.line})
			if err != nil || r.status != tc.status {
				t.Fatalf("result: %+v %v", r, err)
			}
			checkValue(t, s.db, hireState, "0:0:0:3:1:1")
			checkValue(t, s.db, chatActorReport, tc.report)
		})
	}
}

func TestActionHireUrgentRejection(t *testing.T) {
	// Urgency forces the roll even when success is unlikely.
	s := chatSimulation(t, hireFixture+`DELETE FROM trel_character_x_skill;
 INSERT INTO tfix_creation_origin(id_creation_origin) VALUES(4);
 INSERT INTO trel_character_dislike(fi_disliking_character,fi_disliked_character,dn_amount_of_dislike) VALUES(24,21,1);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(2429,'Rejected <#1>','Abgelehnt: <#1>'),(2435,'Lucky','Glück'),(2437,'Forgiven','Vergeben');`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "HIRE", position: 11, line: `myr_HIRE(21,24,1,True,15)`})
	if err != nil || r.status != 5 {
		t.Fatalf("rejection: %+v %v", r, err)
	}
	checkValue(t, s.db, hireState, "0:0:0:3:1:1")
	checkValue(t, s.db, `SELECT dm_text FROM trel_character_dislike JOIN tkey_text ON id_text=fi_background_text WHERE fi_disliking_character=24 AND fi_disliked_character=21 AND dn_amount_of_dislike>1`, "Rejected D'Arcy")
	checkValue(t, s.db, chatOtherReport, "Heard offer\nConsidered\nForgiven")
}

func TestActionHireControlledTarget(t *testing.T) {
	// #163: the DAO error happens after paying the gift, before any
	// loyalty check, even with more than a month of outstanding wages.
	s := chatSimulation(t, hireFixture+`UPDATE tkey_character SET fi_controlling_character=22,dn_monthly_pay=4,dn_payments_made=-9 WHERE id_character=24;`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "HIRE", position: 11, line: `myr_HIRE(21,24,1,True,1)`})
	if err != nil || r.status != 0 || !r.executed {
		t.Fatalf("controlled target: %+v %v", r, err)
	}
	checkValue(t, s.db, hireState, "22:4:-9:3:1:1")
	checkValue(t, s.db, `SELECT dl_amount FROM trel_character_x_item WHERE fi_character=21`, "9")
	checkValue(t, s.db, `SELECT printf('%.7f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.9965278")
}

func TestActionHirePreparationAndUnsupported(t *testing.T) {
	s := chatSimulation(t, hireFixture)
	for _, line := range []string{`myr_HIRE(21)`, `myr_HIRE(21,Null,1,True,1,17,2)`, `myr_HIRE(21,24,1,True,1,17)`} {
		r, err := s.executeAction(t.Context(), executionOrder{code: "HIRE", position: 11, line: line})
		if err != nil || r.status != 2 || r.preparation != 0 || r.report == 0 {
			t.Fatalf("%s: %+v %v", line, r, err)
		}
	}
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "1")
	r, err := s.executeAction(t.Context(), executionOrder{code: "HIRE", position: 11, line: `myr_HIRE(21,24,2,True,1)`})
	if err != nil || r.status != 4 || r.preparation != 1 || r.report != 0 {
		t.Fatalf("preparing: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0")
	checkValue(t, s.db, hireState, "0:0:0:3:1:1")
}
