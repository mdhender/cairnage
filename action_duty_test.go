// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"strconv"
	"testing"
)

// Character 21 guards group 32; group 31 guards character 22. Everyone is
// adult and able enough.
const dutyFixture = `
 INSERT INTO tfix_duty_type(id_duty_type,ds_duty_name,ds_duty_name_german,db_character_on_duty,db_group_on_duty,db_target_character,db_target_group) VALUES
 (0,'not a duty type','kein Pflichttyp',1,1,0,0),(2,'to scout','zu kundschaften',1,1,0,0),(4,'to guard','zu wachen',1,1,1,0);
 INSERT INTO tdta_character_duty(fi_character,fi_duty_type,fi_target_group) VALUES(21,4,32);
 INSERT INTO tdta_group_duty(fi_group,fi_duty_type,fi_target_character) VALUES(31,4,22);
 INSERT INTO tkey_group(id_group,fi_map) VALUES(0,1);
 INSERT INTO tkey_habitation(id_habitation,fi_map) VALUES(0,1);
 INSERT INTO tkey_building(id_building,fi_map,fi_creation_origin,fi_location_in_habitation) VALUES(0,1,NULL,NULL);
 INSERT OR IGNORE INTO tkey_area(fi_map,id_x_coord,id_y_coord) VALUES(0,0,0);
 INSERT INTO tkey_character(id_character,fi_body_map,fi_soul_map) VALUES(0,1,1);
 UPDATE tkey_race SET dn_maturity_age=15;
 UPDATE tkey_character SET fi_race=1,dd_age=30,dd_current_freshness=1,cf_name_presented=ds_first_name,cf_name_presented_german=ds_first_name;
 UPDATE tfix_month SET ds_month_name='Thaw',ds_month_name_german='Tauwetter',di_number_of_days=30;
 UPDATE tkey_Mystic_Realms_scenario SET dl_scenario_starting_day=1,dl_scenario_starting_year=1021;
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (2204,'No target.','Kein Ziel.'),(1929,'<#1> cannot be a target.','<#1> ist kein Ziel.'),
 (9583,'On <#1> <#2> stopped; <#3> took a break.','Allerdings wurde niemand verurteilt.'),
 (9584,'On <#1> <#2> had no duty; <#3> was idle.','Am <#1> hatte <#2> nichts zu tun.'),
 (9018,'On <#1> <#2> was not doing "<#3>".','Am <#1> tat <#2> nicht "<#3>".');`

func dutySimulation(t *testing.T, extra string) *simulation {
	t.Helper()
	return setSimulation(t, dutyFixture+extra)
}

// Every ADTY with a target stops at the find routine (#95), so no duty
// changes and no time is used.
func TestAssignDuty(t *testing.T) {
	for _, tc := range []struct{ name, line, text, warning string }{
		{"target", `myr_Assign_DuTY(Null,0,'c#21','g#32','to guard',False)`, "Error", "mstd_character_actions_check: Check_Same_Physical_Location"},
		{"no target", `myr_Assign_DuTY(Null,0,'c#21','','to guard')`, "Error\nNo target.", ""},
		{"missing target", `myr_Assign_DuTY(Null,0,'c#21','c#99','to guard')`, "Error\nThis thing cannot be a target.", ""},
		{"no duty", `myr_Assign_DuTY(Null,0,'c#21','g#32')`, "", "msim_duty: Assign_Duty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := dutySimulation(t, "")
			r := setRun(t, s, "ADTY", tc.line, 2)
			if r.status != 2 || r.actor.id != 21 || !r.executed {
				t.Fatalf("result %+v", r)
			}
			checkValue(t, s.db, `SELECT coalesce(dm_text,'') FROM tdta_report WHERE id_report=`+strconv.Itoa(r.report), tc.text)
			if tc.warning != "" {
				setWarnings(t, s, tc.warning, "1")
			}
			checkValue(t, s.db, `SELECT fi_duty_type||'/'||fi_target_group FROM tdta_character_duty WHERE fi_character=21`, "4/32")
			checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0.125")
		})
	}
}

// RDTY clears a character's duty. The pronoun is empty because the gender
// is read before it is set (#198).
func TestRelieveDuty(t *testing.T) {
	s := dutySimulation(t, "")
	r := setRun(t, s, "RDTY", `myr_Relieve_DuTY(Null,0,'c#21','to guard')`, 2)
	if r.status != 7 || r.actor.id != 21 {
		t.Fatalf("result %+v", r)
	}
	checkValue(t, s.db, `SELECT fi_duty_type||'/'||fi_target_group||'/'||db_follow_target FROM tdta_character_duty WHERE fi_character=21`, "0/0/0")
	setReport(t, s, r, "On 13th of Thaw 1021 D'Arcy stopped;  took a break.", "Allerdings wurde niemand verurteilt.")
	setWarnings(t, s, "morg_player_order_execution: Reduce_GOBs_Time_Left", "1")
	// With the duty gone there is nothing left to relieve.
	o := executionOrder{code: "RDTY", position: 11, runtime: 2, line: `myr_Relieve_DuTY(Null,0,'c#21','to guard')`}
	if r, err := s.executeAction(t.Context(), o); err != nil || r.status != 2 {
		t.Fatalf("again %+v: %v", r, err)
	}
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report WHERE dm_text LIKE 'On 13th of Thaw 1021 D''Arcy had no duty;  was idle.'`, "1")
}

func TestRelieveDutyFailures(t *testing.T) {
	s := dutySimulation(t, "")
	// Another duty than the current one is refused.
	r := setRun(t, s, "RDTY", `myr_Relieve_DuTY(Null,0,'c#21','to scout')`, 2)
	if r.status != 2 {
		t.Fatalf("wrong duty %+v", r)
	}
	setReport(t, s, r, `On 13th of Thaw 1021 D'Arcy was not doing "to scout".`, `Am 13. Tauwetter 1021 tat D'Arcy nicht "zu kundschaften".`)
	// A group duty must stay above zero, so the update fails (#199).
	r = setRun(t, s, "RDTY", `myr_Relieve_DuTY(Null,0,'g#Watch','to guard')`, 2)
	if r.status != 1 || !r.executed {
		t.Fatalf("group %+v", r)
	}
	setWarnings(t, s, "msim_duty: Relieve_Duty", "1")
	checkValue(t, s.db, `SELECT fi_duty_type FROM tdta_group_duty WHERE fi_group=31`, "4")
	// An omitted duty is out of range in the wrapper (#197).
	if r = setRun(t, s, "RDTY", `myr_Relieve_DuTY(Null,0,'c#21')`, 2); r.executed {
		t.Fatalf("omitted %+v", r)
	}
	setWarnings(t, s, "morg_player_order_code: myr_Relieve_DuTY", "1")
	checkValue(t, s.db, `SELECT fi_duty_type FROM tdta_character_duty WHERE fi_character=21`, "4")
	// An enslaved character fails Ensure_Correct_Action_Parameters.
	s = dutySimulation(t, `UPDATE tkey_character SET db_enslaved=1 WHERE id_character=21; INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(8197,'Enslaved','Versklavt');`)
	if r = setRun(t, s, "RDTY", `myr_Relieve_DuTY(Null,0,'c#21','to guard')`, 2); r.status != 2 {
		t.Fatalf("enslaved %+v", r)
	}
	setReport(t, s, r, "Error\nEnslaved", "")
}
