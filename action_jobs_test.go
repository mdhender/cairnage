// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"testing"
)

func oddJobSimulation(t *testing.T, extra string) *simulation {
	t.Helper()
	s := restSimulation(t, `INSERT INTO tkey_item(id_item,dn_weight,dn_price,db_money,dn_money_value,db_divisible) VALUES(1,1,1,1,1,1);
 INSERT INTO tkey_habitation(id_habitation,fi_map,cf_inhabitants,db_harbor_open,cf_ordering_game_position) VALUES(1,1,10000,0,NULL);
 INSERT INTO tfix_character_class(id_character_class,dn_odd_job_income_base) VALUES(17,2),(28,4);
 UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_habitation=1,fi_soul_in_habitation=1,
 fi_character_class=17,dn_class_level=2,dn_time_left=.5 WHERE id_character=21;`+extra)
	s.random = rand.New(schedulerMidpoint{})
	return s
}

func TestActionOddJobsPreparation(t *testing.T) {
	s := oddJobSimulation(t, "")
	o := executionOrder{code: "ODDJ", position: 11, line: `myr_ODD_Jobs('c#21')`}
	r, err := s.executeAction(t.Context(), o)
	if err != nil || r.status != 4 || r.preparation != .5 || r.report != 0 || !r.executed {
		t.Fatalf("preparation: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT dn_time_left=0 FROM tkey_character WHERE id_character=21`, "1")
	checkValue(t, s.db, `SELECT count(*) FROM trel_character_x_item`, "0")
	if _, err := s.db.ExecContext(t.Context(), `UPDATE tkey_character SET dn_time_left=.75 WHERE id_character=21`); err != nil {
		t.Fatal(err)
	}
	o.preparation = r.preparation
	r, err = s.executeAction(t.Context(), o)
	if err != nil || r.status != 7 || r.preparation != 1.25 || r.report == 0 {
		t.Fatalf("completion: %+v %v", r, err)
	}
	// The full 1.25 days earn 1.25 * 2 * 2 * 1.2 + .5, not one day's pay.
	checkValue(t, s.db, `SELECT dl_amount+dn_fraction FROM trel_character_x_item WHERE fi_character=21 AND fi_item=1`, "6.5")
	checkValue(t, s.db, `SELECT dn_time_left=0 AND dd_current_freshness=.25 FROM tkey_character WHERE id_character=21`, "1")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_report JOIN trel_report_x_character ON fi_report=id_report WHERE fi_character=21 AND fi_player_position=11 AND dm_text LIKE '%6.5%' AND dm_text_german LIKE '%6.5%'`, "1")
}

func TestActionOddJobsMerchant(t *testing.T) {
	s := oddJobSimulation(t, `UPDATE tkey_habitation SET db_harbor_open=1;
 INSERT INTO tkey_market(fi_habitation,dn_food) VALUES(1,3.5);
 UPDATE tkey_character SET dn_time_left=.75 WHERE id_character=21;`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "ODDJ", position: 11, line: `myr_ODD_Jobs(21,.75)`})
	if err != nil || r.status != 7 {
		t.Fatalf("merchant: %+v %v", r, err)
	}
	// Merchant supply is squared after the root. Round only the report.
	checkValue(t, s.db, `SELECT printf('%.2f',dl_amount+dn_fraction) FROM trel_character_x_item WHERE fi_character=21`, "10.58")
	checkValue(t, s.db, `SELECT dm_text LIKE '%earned 11 %' FROM tdta_report WHERE fi_player_position=11`, "1")
}

func TestActionOddJobsWealth(t *testing.T) {
	s := oddJobSimulation(t, `INSERT INTO tfix_karmic_sign(id_karmic_sign,di_numerological_number) VALUES(9,7);
 INSERT INTO trel_character_x_karmic_sign(fi_character,fi_karmic_sign) VALUES(21,9);
 UPDATE tkey_character SET dn_time_left=1,dn_charisma=6,cf_numerological_number=7 WHERE id_character=21;`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "ODDJ", position: 11, line: `myr_ODD_Jobs(21)`})
	if err != nil || r.status != 7 {
		t.Fatalf("wealth: %+v %v", r, err)
	}
	// Both charisma and the wealth indicator multiply subsistence too.
	checkValue(t, s.db, `SELECT printf('%.2f',dl_amount+dn_fraction) FROM trel_character_x_item WHERE fi_character=21`, "23.85")
}

func TestActionOddJobsStops(t *testing.T) {
	for _, tc := range []struct{ name, setup, want string }{
		{"spirit", `UPDATE tkey_plane SET db_material=0;`, "Check_Constellation_Of_Spheres: spirit space"},
		{"illusion", `UPDATE tkey_character SET db_illusion=1 WHERE id_character=21;`, "Check_Constellation_Of_Spheres: no material body"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := oddJobSimulation(t, tc.setup)
			defer func() {
				if got := recover(); got != tc.want {
					t.Errorf("got %v, want Stop: %s", got, tc.want)
				}
			}()
			_, err := s.executeAction(t.Context(), executionOrder{code: "ODDJ", position: 11, line: `myr_ODD_Jobs(21,.5)`})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestActionOddJobsFailures(t *testing.T) {
	for _, tc := range []struct {
		name, setup string
		status      int
	}{
		{"half-day", "", 2},
		{"population", `UPDATE tkey_habitation SET cf_inhabitants=19;`, 5},
		{"young", `UPDATE tkey_character SET dd_age=4 WHERE id_character=21;`, 2},
		{"outside", `UPDATE tkey_character SET fi_habitation=0,fi_soul_in_habitation=0,fi_body_map=1,fi_soul_map=1 WHERE id_character=21;`, 2},
		{"unwanted", `UPDATE tkey_habitation SET db_watch_for_foreigners=1;`, 5},
		{"criminal", `UPDATE tkey_character SET fi_character_class=28 WHERE id_character=21;`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := oddJobSimulation(t, tc.setup)
			o := executionOrder{code: "ODDJ", position: 11, line: `myr_ODD_Jobs(21,.5)`}
			if tc.name != "half-day" {
				o.preparation = .5
			}
			r, err := s.executeAction(t.Context(), o)
			if err != nil || r.status != tc.status || r.preparation != o.preparation+.5 || r.report == 0 {
				t.Fatalf("failure: %+v %v", r, err)
			}
			checkValue(t, s.db, `SELECT dn_time_left FROM tkey_character WHERE id_character=21`, "0.5")
			checkValue(t, s.db, `SELECT count(*) FROM trel_character_x_item`, "0")
		})
	}
}
