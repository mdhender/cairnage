// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func tavernEventFixture(t *testing.T, extra string) *tavernVisit {
	t.Helper()
	s := chatSimulation(t, `UPDATE tkey_character SET dd_current_freshness=1,fi_race=1,dd_age=25,dd_body_age=25 WHERE id_character=21;
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) WITH RECURSIVE texts(n) AS (VALUES(2627) UNION ALL SELECT n+1 FROM texts WHERE n<2660)
 SELECT n,CASE WHEN n<2642 THEN 'Entrance' WHEN n<2655 THEN '<#1>: <#2> <#3>' WHEN n<2657 THEN 'None' WHEN n<2659 THEN 'Few' ELSE 'Many' END,
 CASE WHEN n<2642 THEN 'Eingang' WHEN n<2655 THEN '<#1>: <#2> <#3>' ELSE 'Ende' END FROM texts;`+extra)
	r := orderResult{actor: executor{kind: restCharacter, id: 21, worldMap: 1}}
	people, err := s.restMembers(t.Context(), r.actor)
	if err != nil {
		t.Fatal(err)
	}
	return &tavernVisit{simulation: s, o: executionOrder{position: 11, code: "VTAV"}, r: &r, visitors: people}
}

func TestTavernEventsShortVisit(t *testing.T) {
	for _, soldiers := range []bool{false, true} {
		v := tavernEventFixture(t, "")
		want := "Few" // post-tested, even with a zero maximum (#160)
		if soldiers {
			v.visitors = []restMember{{kind: restSoldier, id: 51, amount: 5}}
			want = "None"
		}
		if err := v.tavernEvents(t.Context(), v.o, v.r, v.visitors, gameObject{kind: gobHabitation, id: 1}, 0, .04, 0, 0); err != nil {
			t.Fatal(err)
		}
		checkValue(t, v.db, `SELECT substr(dm_text,1,8) FROM tdta_report WHERE fi_player_position=11`, "Entrance")
		checkValue(t, v.db, `SELECT substr(dm_text,instr(dm_text,char(10))+1) LIKE '%`+want+`' FROM tdta_report WHERE fi_player_position=11`, "1")
	}
}

func TestTavernEventsLocalEncounter(t *testing.T) {
	v := tavernEventFixture(t, `INSERT INTO tkey_character(id_character,fi_habitation,fi_soul_in_habitation,fi_social_class,dd_current_health) VALUES(25,1,1,5,1),(26,1,1,1,1),(27,1,1,0,.4);
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(2666,'Saw <#1>','Sah <#1>'),(2668,'Met <#1>','Traf <#1>'),(2985,'Chat: <#2>','Plaudern: <#2>');`)
	if err := v.localVisitors(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(v.locals, []int{24}) {
		t.Fatalf("locals %v", v.locals)
	}
	used, err := v.meet(t.Context(), .02)
	if err != nil || used != .02 || len(v.locals) != 0 {
		t.Fatalf("meet %g, remaining %v: %v", used, v.locals, err)
	}
	checkValue(t, v.db, `SELECT instr(dm_text,'Saw Wren')>0 AND instr(dm_text,'Weather')>0 FROM tdta_report WHERE fi_player_position=11`, "1")
	checkValue(t, v.db, `SELECT instr(dm_text,'Met D''Arcy')>0 AND instr(dm_text,'Weather')>0 FROM tdta_report JOIN trel_report_x_character ON id_report=fi_report WHERE fi_character=24`, "1")
}

const tavernRumorFixture = `UPDATE tkey_habitation SET fi_region=8 WHERE id_habitation=1;
 INSERT INTO tfix_secrecy_level(id_secrecy_level) VALUES(0),(1),(2),(3),(4);
 INSERT INTO tkey_people(id_people,fi_language,fi_std_estate_ruler_title,fi_std_habitation_ruler_title,fi_std_elite_soldier_type) VALUES(8,1,NULL,NULL,NULL);
 INSERT INTO tkey_urban_pop_group(id_urban_pop_group,fi_people,fi_habitation) VALUES(8,8,1);
 INSERT INTO tfix_skill(id_skill,db_ignore_physical_handicap) VALUES(40,1);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dn_effective_skill_level) VALUES(21,40,3);
 INSERT INTO tfix_rumor_significance_level VALUES(1,'local','lokal'),(2,'regional','regional');
 INSERT INTO tdta_rumor(id_rumor,fi_rumor_text,fi_significance_level,db_public,db_true) VALUES(1,7001,1,1,1),(2,7002,1,0,0),(3,7003,2,1,1),(4,7003,1,1,1),(5,7003,1,1,1);
 INSERT INTO trel_region_x_rumor(fi_region,fi_rumor,dl_arrival_date) VALUES(8,1,13),(8,2,12),(8,3,11),(8,4,14),(9,5,10);
 INSERT INTO trel_character_x_rumor VALUES(24,1,4,1);`

func TestTavernEventsRumors(t *testing.T) {
	v := tavernEventFixture(t, tavernRumorFixture)
	v.visitors = append(v.visitors, restMember{kind: restCharacter, id: 24, amount: 1}, restMember{kind: restSoldier, id: 51, amount: 5})
	if err := v.listen(t.Context(), gameObject{kind: gobHabitation, id: 1}, 6, 1); err != nil {
		t.Fatal(err)
	}
	if len(v.rumors) != 2 {
		t.Fatalf("eligible rumors: %+v", v.rumors)
	}
	for len(v.rumors) > 0 {
		if err := v.tell(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	checkValue(t, v.db, `SELECT group_concat(fi_character||':'||fi_rumor||':'||fi_secrecy_level||':'||db_momentarily_forgotten ORDER BY fi_character,fi_rumor) FROM trel_character_x_rumor`, "21:1:1:0,21:2:3:0,24:1:4:1,24:2:3:0")
	checkValue(t, v.db, `SELECT instr(dm_text,'Hail: local false')>0 AND instr(dm_text_german,'die Brücke: lokal wahr')>0 FROM tdta_report WHERE fi_player_position=11`, "1")
}

func TestTavernEventsListeningTime(t *testing.T) {
	v := tavernEventFixture(t, tavernRumorFixture)
	// 40% of 3 days at skill 3 gives .6 public and .12 private.
	if err := v.tavernEvents(t.Context(), v.o, v.r, v.visitors, gameObject{kind: gobHabitation, id: 1}, 0, 3, 0, 1); err != nil {
		t.Fatal(err)
	}
	checkValue(t, v.db, `SELECT group_concat(fi_rumor) FROM trel_character_x_rumor WHERE fi_character=21`, "1")
	checkValue(t, v.db, `SELECT instr(dm_text,'the bridge: local true')>0 FROM tdta_report WHERE fi_player_position=11`, "1")
}

func TestTavernEventsContest(t *testing.T) {
	v := tavernEventFixture(t, `INSERT INTO tkey_text(id_text,dm_text) VALUES(2740,'Contest: <#1>'),(2743,'Others: <#1>'),(2764,'Round: <#1>'),(2776,'OK'),(2762,'All OK'),(2753,'Out'),(2772,'Draw');`)
	if err := v.contest(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, v.db, `SELECT printf('%.5f',dd_current_freshness) FROM tkey_character WHERE id_character=21`, "0.32768")
	checkValue(t, v.db, `SELECT dl_times_used FROM tkey_text WHERE id_text=2764`, "5")
}

func TestTavernEventsGambling(t *testing.T) {
	v := tavernEventFixture(t, `INSERT INTO tkey_item(id_item,dn_weight,dn_price,db_money,dn_money_value,db_divisible) VALUES(1,1,1,1,1,1);
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,1,10);
 INSERT INTO tkey_text(id_text,dm_text) VALUES(2723,'<#1> <#7 "won","lost"> <#6>');`)
	if err := v.gamble(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, v.db, `SELECT dl_amount+dn_fraction>10 FROM trel_character_x_item WHERE fi_character=21`, "1")
	checkValue(t, v.db, `SELECT dm_text LIKE 'D''Arcy won %' FROM tdta_report WHERE fi_player_position=11`, "1")
}

func TestTavernEventsDeparture(t *testing.T) {
	v := tavernEventFixture(t, `UPDATE tkey_character SET fi_sex=1,dn_strength=4 WHERE id_character=21;
 INSERT INTO tfix_ailment(id_ailment,dn_strength_factor) VALUES(49,.75);
 INSERT INTO tkey_text(id_text,dm_text) VALUES(2719,'Event: <#1>'),(2476,'Pregnant'),(2484,'Infected');`)
	v.kind = 5
	if err := v.event(t.Context(), 9); err != nil {
		t.Fatal(err)
	}
	checkValue(t, v.db, `SELECT db_pregnant FROM tkey_character WHERE id_character=21`, "0")
	v.random = rand.New(groupRandom(.1))
	if err := v.afterSeduction(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, v.db, `SELECT db_pregnant||':'||dl_conception_date||':'||fi_conception_father FROM tkey_character WHERE id_character=21`, "1:13:-1")
	checkValue(t, v.db, `SELECT fi_ailment FROM trel_character_x_ailment WHERE fi_character=21`, "49")
	checkValue(t, v.db, `SELECT dn_strength FROM tkey_character WHERE id_character=21`, "3")
}
