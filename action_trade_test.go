// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// marketFixture puts group 31 (leader D'Arcy, character 21 of position
// 11) inside Tarn (habitation 900) with a market. Price curves are the
// constant dn_pf_variable_d x 0.8 x dn_price (exponent 0): 8 for an axe,
// 0.8 for salt. Items belong to no supply category, so Item_Supply_Level
// _Average is 1. D'Arcy's trading level is 3: Trading_Skill_Price_Factor
// is 0.7+3*0.1*Random_Variation(0.15,0.5) = 1. Every random roll is 0.5.
const marketFixture = `
 DELETE FROM tkey_soldier_unit; DELETE FROM tkey_character WHERE id_character>21; DELETE FROM tkey_group WHERE id_group=32;
 UPDATE tkey_Mystic_Realms_game SET dl_production_cycle=5 WHERE id_game=7;
 INSERT INTO tkey_habitation(id_habitation,fi_map,fi_region,fi_x_coord,fi_y_coord,ds_habitation_name) VALUES(900,1,4,3,8,'Tarn'),(901,1,4,4,8,'Fell');
 UPDATE tkey_group SET fi_map=0,fi_habitation=900,fi_x_coord=0,fi_y_coord=0 WHERE id_group=31;
 UPDATE tkey_character SET fi_sex=2,dd_current_freshness=1,dd_current_health=1,dn_time_left=1 WHERE id_character=21;
 INSERT INTO tkey_market(fi_habitation,dd_trade_account,dd_storehouse_capacity) VALUES(900,100,10);
 INSERT INTO tkey_item(id_item,ds_item_name,ds_plural_name,ds_item_name_german,ds_plural_name_german,dn_price,dn_bulk,db_money,dn_money_value,db_divisible,dn_pf_variable_e,dn_weight) VALUES
 (1,'shilling','shillings','Schilling','Schillinge',1,0,1,1,1,0,.01),(5,'Axe','Axes','Axt','Äxte',10,2,0,0,0,0,2),(6,'Salt','Salt','Salz','Salz',1,1,0,0,1,0,1);
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_consumption,dd_buy_price,dd_sale_price) VALUES(900,5,5,0,12,8);
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount,dn_fraction) VALUES(21,1,100,0),(21,5,4,0);
 INSERT INTO tfix_skill(id_skill,db_ignore_physical_handicap,db_allow_amateur_level,db_acquire_by_doing,dn_difficulty) VALUES(44,1,1,1,1);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dd_experience_points,dn_effective_skill_level) VALUES(21,44,900,3);
 INSERT INTO tfix_profession_category(id_profession_category,dn_food_consumption) VALUES(8,1);
 INSERT INTO trel_people_x_profession_category(fi_people,fi_profession_category) VALUES(1,8);
 INSERT INTO tkey_urban_pop_group(id_urban_pop_group,fi_habitation,dn_grown_males) VALUES(1,900,1);
 INSERT INTO trel_urban_pop_subgroup(fi_urban_pop_group,fi_profession_category,dl_number_of_individuals) VALUES(1,8,5);
 INSERT INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(14,'i');
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES
 (2209,'Not in <#1>','Nicht in <#1>'),(2210,'Nowhere','Nirgends'),(2211,'Empty','Leer'),(2217,'<#1> travels','<#1> reist'),(8190,'Jail','Haft'),(8197,'Slave','Sklave'),
 (600,'Buy0 <#2> <#3> <#4>','Kauf0 <#2>'),(601,'Buy1 <#2> <#3> <#4>','Kauf1 <#2>'),(602,'Buy2 <#2> <#3> <#4>','Kauf2 <#2>'),
 (605,'No stock in <#1> for <#2>','Kein Lager'),(606,'<#1> bought <#2>','<#1> kaufte <#2>'),(607,'<#1> goes shopping','<#1> geht einkaufen'),
 (608,'too high','zu hoch'),(609,'<#2>: <#3> too dear','<#2>: <#3> zu teuer'),(611,'<#1> for <#2>','<#1> für <#2>'),(613,'not enough stored','nicht genug'),
 (616,'money ran out','Geld alle'),(617,'<#2> could not afford <#3>','<#2> konnte <#3> nicht bezahlen'),(621,'<#3> missing','<#3> fehlt'),(623,'<#2> has no money','kein Geld'),
 (625,'<#1> lacks time','keine Zeit'),(648,'Repeated','Wiederholt'),(684,'<#2> is money','<#2> ist Geld'),(697,'<#1> also bought <#2>','<#1> kaufte auch <#2>'),
 (614,'<#1> spent <#2>','<#1> verbrachte <#2>'),(620,'<#1> lacks time to sell','keine Zeit'),(622,'Sell1 <#2> <#3>','Verkauf1 <#2> <#3>'),(627,'Sell0 <#2> <#3>','Verkauf0 <#2> <#3>'),
 (632,'No market in <#1> for <#2>','Kein Markt in <#1>'),(633,'<#1> goes to market','<#1> geht zum Markt'),(634,'<#1> sold <#2>','<#1> verkaufte <#2>'),
 (635,'<#1> filled the stores with <#2>','<#1> füllte <#2>'),(636,'<#1> filled the storehouse with <#2>','<#1> füllte <#2>'),(637,'No room for <#1>','Kein Platz für <#1>'),(638,'No room either for <#1>','Auch kein Platz für <#1>'),
 (639,'<#1> too cheap for <#2>','<#1> zu billig'),(640,'<#1> too cheap as well','<#1> auch zu billig'),(641,'<#1> sold cheap <#2>','<#1> verkaufte billig <#2>'),(642,'<#1> then sold cheap <#2>','<#1> verkaufte dann billig <#2>'),
 (643,'<#1> went into <#2> purse','<#1> gingen in <#2>'),(644,'<#1> earned nothing','<#1> verdiente nichts'),(645,'<#1> not owned by <#2>','<#1> nicht im Besitz'),(646,'<#1> not owned either','<#1> auch nicht'),
 (647,'<#1> ran out of time','keine Zeit mehr'),(685,'<#2> is money','<#2> ist Geld'),(686,'<#1> bankrupted them with <#2>','<#1> <#2>'),(687,'<#1> then bankrupted them with <#2>','<#1> <#2>'),
 (699,'Only food','Nur Nahrung'),(688,'No money for <#1>','Kein Geld für <#1>'),(689,'No money either for <#1>','Auch kein Geld für <#1>');`

func marketSimulation(t *testing.T, extra string) *simulation {
	t.Helper()
	s := restSimulation(t, marketFixture+extra)
	s.random = rand.New(tradeMidpoint)
	return s
}

func TestActionBuy(t *testing.T) {
	s := marketSimulation(t, "")
	r, err := s.executeAction(t.Context(), executionOrder{code: "BUY", position: 11, line: `myr_BUY('D''Arcy',3,'axe',20)`})
	if err != nil || r.status != 7 || r.actor.kind != restCharacter || r.actor.id != 21 {
		t.Fatalf("buy: %+v %v", r, err)
	}
	// Buy_Kernel: price 12 x 1, one transaction of three (limit 100/10).
	// Buying lowers the stock to 2; the saved buy price is the constant
	// sale price 8 x FF_Pricefactor(1, 12) = 12.190549.
	checkValue(t, s.db, `SELECT group_concat(printf('%d:%g',fi_item,dl_amount+dn_fraction) ORDER BY fi_item) FROM trel_character_x_item WHERE fi_character=21`, "1:64,5:7")
	checkValue(t, s.db, `SELECT printf('%g/%.6f/%g/%g',dd_amount_stored,dd_buy_price,dd_sale_price,dn_item_condition) FROM trel_market_x_item WHERE fi_item=5`, "2/12.190549/8/1")
	checkValue(t, s.db, `SELECT dd_trade_account FROM tkey_market`, "136")
	// 20 minutes / level 3 = 16 game minutes of a 1440-minute day.
	checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.988889")
	// Experience: 2 x 0.2/3 x test 1 / curve 3 / 4 (no class relation).
	checkValue(t, s.db, `SELECT printf('%.6f/%.6f',dd_experience_points,dn_effective_skill_level) FROM trel_character_x_skill`, "900.011111/3.000019")
	if got := marketReportOf(t, s, r, 11, "character"); got != "Buy1 D'Arcy 1 3 Axes\nhe goes shopping\nhe bought 3 Axes at 36 shillings\n16 minutes for D'Arcy" {
		t.Fatalf("report: %q", got)
	}
}

// Position 12 leads Brenna (character 24) and her group Barge in Tarn.
const marketRival = `
 UPDATE tkey_Mystic_Realms_position SET fi_main_character=24 WHERE id_position=12;
 INSERT INTO tkey_group(id_group,fi_map,fi_habitation,fi_parent_group,fi_leading_character,ds_group_name) VALUES(33,0,900,0,24,'Barge');
 INSERT INTO tkey_character(id_character,fi_group,fi_soul_in_group,fi_controlling_character,ds_first_name,fi_sex,dd_current_freshness,dd_current_health,dn_time_left)
 VALUES(24,33,33,0,'Brenna',1,1,1,1);
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount,dn_fraction) VALUES(24,1,100,0);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dd_experience_points,dn_effective_skill_level) VALUES(24,44,900,3);`

// marketReportOf is the text of the order's report, linked to the position
// and the executor.
func marketReportOf(t *testing.T, s *simulation, r orderResult, position int, link string) string {
	t.Helper()
	var text string
	err := s.db.QueryRowContext(t.Context(), `SELECT dm_text FROM tdta_report JOIN trel_report_x_`+link+` ON fi_report=id_report
 WHERE id_report=? AND fi_player_position=? AND fi_`+link+`=?`, r.report, position, r.actor.id).Scan(&text)
	if err != nil {
		t.Fatalf("report %d: %v", r.report, err)
	}
	return text
}

// Two positions buy the same scarce stock on the same day: the first
// order takes three of five axes, the second finds only two.
func TestActionBuyCompeting(t *testing.T) {
	s := marketSimulation(t, marketRival)
	first, err := s.executeAction(t.Context(), executionOrder{code: "BUY", position: 11, line: `myr_BUY('D''Arcy',3,'Axe')`})
	if err != nil || first.status != 7 {
		t.Fatalf("first: %+v %v", first, err)
	}
	second, err := s.executeAction(t.Context(), executionOrder{code: "BUY", position: 12, line: `myr_BUY('Brenna',3,'Axe')`})
	if err != nil || second.status != 6 || second.actor.id != 24 {
		t.Fatalf("second: %+v %v", second, err)
	}
	// The saved buy price 12.190549 x 2 in stock; Get_Money_From takes
	// divisible money in cents. Running out of stock is reported as running
	// out of money (#87).
	checkValue(t, s.db, `SELECT group_concat(printf('%d:%d:%.6f',fi_character,fi_item,dl_amount+dn_fraction) ORDER BY fi_character,fi_item) FROM trel_character_x_item`,
		"21:1:64.000000,21:5:7.000000,24:1:75.620000,24:5:2.000000")
	checkValue(t, s.db, `SELECT printf('%g/%.6f/%g',dd_amount_stored,dd_buy_price,dd_sale_price) FROM trel_market_x_item WHERE fi_item=5`, "0/12.200661/8")
	checkValue(t, s.db, `SELECT printf('%.6f',dd_trade_account) FROM tkey_market`, "160.381099")
	checkValue(t, s.db, `SELECT group_concat(printf('%.6f',dn_time_left) ORDER BY id_character) FROM tkey_character`, "0.988889,0.988889")
	if got := marketReportOf(t, s, second, 12, "character"); got != "Buy1 Brenna 1 3 Axes\nshe goes shopping\nshe bought 2 Axes at 24 shillings\nmoney ran out\n16 minutes for Brenna" {
		t.Fatalf("report: %q", got)
	}
}

// Poor credit: 20 shillings pay for one indivisible axe at 12, and
// Number_Description spells out numbers up to twelve.
func TestActionBuyPoorCredit(t *testing.T) {
	s := marketSimulation(t, `UPDATE trel_character_x_item SET dl_amount=20 WHERE fi_item=1;`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "BUY", position: 11, line: `myr_BUY('D''Arcy',3,'Axe')`})
	if err != nil || r.status != 6 {
		t.Fatalf("buy: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT group_concat(printf('%d:%g',fi_item,dl_amount+dn_fraction) ORDER BY fi_item) FROM trel_character_x_item`, "1:8,5:5")
	checkValue(t, s.db, `SELECT printf('%g/%g',dd_amount_stored,dd_trade_account) FROM trel_market_x_item,tkey_market WHERE fi_item=5`, "4/112")
	if got := marketReportOf(t, s, r, 11, "character"); got != "Buy1 D'Arcy 1 3 Axes\nhe goes shopping\nhe bought 1 Axe at twelve shillings\nmoney ran out\n16 minutes for D'Arcy" {
		t.Fatalf("report: %q", got)
	}
}

func TestActionBuyFailures(t *testing.T) {
	for _, tc := range []struct {
		name, setup, line string
		position, status  int
		report            string
		time              string
	}{
		{"wrong owner", "", `myr_BUY('c#21',1,'Axe')`, 12, 2, "Not yours: D'Arcy", "1.000000"},
		{"no money", `DELETE FROM trel_character_x_item WHERE fi_item=1;`, `myr_BUY('D''Arcy',1,'Axe')`, 11, 2, "Buy1 D'Arcy 1 1 Axe\nhe has no money", "1.000000"},
		{"no time", `UPDATE tkey_character SET dn_time_left=.01;`, `myr_BUY('D''Arcy',1,'Axe')`, 11, 2, "Buy1 D'Arcy 1 1 Axe\nhe lacks time", "0.010000"},
		{"no market", `UPDATE tkey_group SET fi_habitation=901;`, `myr_BUY('D''Arcy',1,'Axe')`, 11, 5, "Buy1 D'Arcy 1 1 Axe\nNo stock in Fell for D'Arcy", "1.000000"},
		{"area", `UPDATE tkey_group SET fi_habitation=0,fi_map=1;`, `myr_BUY('D''Arcy',1,'Axe')`, 11, 2, "Buy1 D'Arcy 1 1 Axe\nOnly food", "1.000000"},
		{"not traded", "", `myr_BUY('D''Arcy',2,'Salt')`, 11, 5, "Buy1 D'Arcy 1 2 Salt\nhe goes shopping\nSalt missing\n16 minutes for D'Arcy", "0.988889"},
		{"too dear", "", `myr_BUY('D''Arcy',1,'Axe',10)`, 11, 5, "Buy1 D'Arcy 1 1 Axe\nhe goes shopping\nhe: Axes too dear\n16 minutes for D'Arcy", "0.988889"},
		{"repeated", "", `myr_BUY('D''Arcy',1,'Axe',20,1,'Axe',20)`, 11, 2, "Repeated", "1.000000"},
		{"character item", "", `myr_BUY('D''Arcy',1,'c#21')`, 11, 2, "Only items can be traded: c#21.", "1.000000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := marketSimulation(t, tc.setup)
			r, err := s.executeAction(t.Context(), executionOrder{code: "BUY", position: tc.position, line: tc.line})
			if err != nil || r.status != tc.status {
				t.Fatalf("result: %+v %v", r, err)
			}
			checkValue(t, s.db, fmt.Sprintf(`SELECT dm_text FROM tdta_report WHERE id_report=%d`, r.report), tc.report)
			checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, tc.time)
			checkValue(t, s.db, `SELECT printf('%g/%g',dd_amount_stored,dd_trade_account) FROM trel_market_x_item,tkey_market WHERE fi_item=5`, "5/100")
			if tc.name != "no money" {
				checkValue(t, s.db, `SELECT group_concat(printf('%d:%g',fi_item,dl_amount+dn_fraction) ORDER BY fi_item) FROM trel_character_x_item`, "1:100,5:4")
			}
		})
	}
}

// Buy_Err resumes at the failing line forever; Go panics (#86).
func TestActionBuyStops(t *testing.T) {
	for _, tc := range []struct{ name, setup, line, want string }{
		{"no slots", "", `myr_BUY('D''Arcy')`, "Buy: subscript out of range in Buy_Err resume loop"},
		{"no market row", `DELETE FROM tkey_market;`, `myr_BUY('D''Arcy',1,'Axe')`, "Buy: no tkey_market row in Buy_Err resume loop"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := marketSimulation(t, tc.setup)
			defer func() {
				if got := recover(); got != tc.want {
					t.Fatalf("panic: %v", got)
				}
			}()
			_, _ = s.executeAction(t.Context(), executionOrder{code: "BUY", position: 11, line: tc.line})
		})
	}
}

func TestActionSell(t *testing.T) {
	s := marketSimulation(t, "")
	r, err := s.executeAction(t.Context(), executionOrder{code: "SELL", position: 11, line: `myr_SELL('D''Arcy',3,'Axe',5)`})
	// Everything is sold, yet the status is half successful (#90).
	if err != nil || r.status != 6 || r.actor.id != 21 || r.preparation != 1 {
		t.Fatalf("sell: %+v %v", r, err)
	}
	// Three axes at 8 x Trading_Skill_Price_Factor 1, within the credit of
	// 100 + 5 merchants x 500 x d_days 1 (the item condition, #88).
	checkValue(t, s.db, `SELECT group_concat(printf('%d:%g',fi_item,dl_amount+dn_fraction) ORDER BY fi_item) FROM trel_character_x_item`, "1:124,5:1")
	checkValue(t, s.db, `SELECT printf('%g/%.6f/%g/%g',dd_amount_stored,dd_buy_price,dd_sale_price,dn_item_condition) FROM trel_market_x_item WHERE fi_item=5`, "8/11.935028/8/1")
	checkValue(t, s.db, `SELECT dd_trade_account FROM tkey_market`, "76")
	// 20 work minutes / level 3 of a 600-minute work day.
	checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.988889")
	// The experience goes to group #21, which does not exist (#91).
	checkValue(t, s.db, `SELECT dd_experience_points FROM trel_character_x_skill`, "900")
	if got := marketReportOf(t, s, r, 11, "character"); got != "Sell1 D'Arcy his\nhe goes to market\nhe sold 3 Axes for 24 shillings\nD'Arcy spent 7 minutes\n24 shillings went into his purse" {
		t.Fatalf("report: %q", got)
	}
}

func TestActionSellGroup(t *testing.T) {
	s := marketSimulation(t, `INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount,dn_fraction) VALUES(31,5,3,0);`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "SELL", position: 11, line: `myr_SELL('g#Watch',-1,'axe',0,2,'salt')`})
	if err != nil || r.status != 6 || r.actor.kind != restGroup {
		t.Fatalf("sell: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT group_concat(printf('%d:%g',fi_item,dl_amount+dn_fraction) ORDER BY fi_item) FROM trel_group_x_item`, "1:24")
	checkValue(t, s.db, `SELECT printf('%g/%g',dd_amount_stored,dd_trade_account) FROM trel_market_x_item,tkey_market WHERE fi_item=5`, "8/76")
	// Unowned salt takes no time.
	checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.988889")
	// sqrt(2 slots) x 0.2/3 x test 1.5 / curve 3 / 4 for the only member.
	checkValue(t, s.db, `SELECT printf('%.6f/%.6f',dd_experience_points,dn_effective_skill_level) FROM trel_character_x_skill`, "900.023570/3.000039")
	if got := marketReportOf(t, s, r, 11, "group"); got != "Sell1 the Watch their\nthe group goes to market\nthe group sold 3 Axes for 24 shillings\nSalt not owned either\nthe Watch spent 7 minutes\n24 shillings went into the group's purse" {
		t.Fatalf("report: %q", got)
	}
}

func TestActionSellLimits(t *testing.T) {
	const start = "Sell1 D'Arcy his\nhe goes to market\n"
	for _, tc := range []struct {
		name, setup, line string
		position, status  int
		report            string
		owned, market     string // seller's shillings and axes; market axes and account
		time              string
	}{
		// Capacity 0.022 m3 holds 11 axes, but the first ten deduct 20 from
		// the cubic metres (#55).
		{"capacity", `UPDATE tkey_market SET dd_storehouse_capacity=.0064; UPDATE trel_character_x_item SET dl_amount=15 WHERE fi_item=5;`, `myr_SELL('D''Arcy',15,'Axe')`, 11, 6,
			start + "he filled the storehouse with 10 Axes for 80 shillings\nD'Arcy spent 7 minutes\n80 shillings went into his purse", "1:180,5:5", "15/20", "0.988889"},
		// One axe fits: the market takes it and pays, the seller keeps it (#112).
		{"capacity first", `UPDATE tkey_market SET dd_storehouse_capacity=.0025;`, `myr_SELL('D''Arcy',3,'Axe')`, 11, 6,
			start + "No room for Axes\nD'Arcy spent 7 minutes\neight shillings went into his purse", "1:108,5:4", "6/92", "0.988889"},
		{"too cheap", "", `myr_SELL('D''Arcy',3,'Axe',9)`, 11, 5,
			start + "Axes too cheap for he\nD'Arcy spent 7 minutes\nhe earned nothing", "1:100,5:4", "5/100", "0.988889"},
		// The minimum price of a repeated item goes to the last slot (#92).
		{"repeated", "", `myr_SELL('D''Arcy',1,'Axe',9,2,'Salt',0,1,'Axe',0)`, 11, 5,
			start + "Axes too cheap for he\nSalt not owned by he\nD'Arcy spent 7 minutes\nhe earned nothing", "1:100,5:4", "5/100", "0.988889"},
		{"bankrupt market", `UPDATE tkey_market SET dd_trade_account=-3000;`, `myr_SELL('D''Arcy',3,'Axe')`, 11, 5,
			start + "No money for Axes\nD'Arcy spent 7 minutes\nhe earned nothing", "1:100,5:4", "5/-3000", "0.988889"},
		// Ten shillings of credit buy one axe; Sell then fails (#89).
		{"poor market", `UPDATE tkey_market SET dd_trade_account=-2490;`, `myr_SELL('D''Arcy',3,'Axe')`, 11, 0,
			start[:len(start)-1], "1:100,5:4", "6/-2498", "1.000000"},
		{"money", "", `myr_SELL('D''Arcy',5,'shilling')`, 11, 5,
			start + "shillings is money\nD'Arcy spent 7 minutes\nhe earned nothing", "1:100,5:4", "5/100", "0.988889"},
		{"no time", `UPDATE tkey_character SET dn_time_left=.01;`, `myr_SELL('D''Arcy',3,'Axe')`, 11, 2,
			start + "he lacks time to sell", "1:100,5:4", "5/100", "0.010000"},
		{"no market", `UPDATE tkey_group SET fi_habitation=901;`, `myr_SELL('D''Arcy',3,'Axe')`, 11, 5,
			"Sell1 D'Arcy his\nNo market in Fell for he", "1:100,5:4", "5/100", "1.000000"},
		{"no slots", "", `myr_SELL('D''Arcy',3)`, 11, 0, "Sell1 D'Arcy his", "1:100,5:4", "5/100", "1.000000"},
		{"area", `UPDATE tkey_group SET fi_habitation=0,fi_map=1,fi_x_coord=3,fi_y_coord=8;`, `myr_SELL('D''Arcy',3,'Axe')`, 11, 2,
			"Error\nNot in the area (3,8)", "1:100,5:4", "5/100", "1.000000"},
		{"traveling", `UPDATE tkey_group SET db_currently_moving=1;`, `myr_SELL('D''Arcy',3,'Axe')`, 11, 2,
			"Error\nD'Arcy travels", "1:100,5:4", "5/100", "1.000000"},
		{"wrong owner", "", `myr_SELL('c#21',3,'Axe')`, 12, 2, "Not yours: D'Arcy", "1:100,5:4", "5/100", "1.000000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := marketSimulation(t, tc.setup)
			r, err := s.executeAction(t.Context(), executionOrder{code: "SELL", position: tc.position, line: tc.line})
			if err != nil || r.status != tc.status {
				t.Fatalf("result: %+v %v", r, err)
			}
			checkValue(t, s.db, fmt.Sprintf(`SELECT dm_text FROM tdta_report WHERE id_report=%d`, r.report), tc.report)
			checkValue(t, s.db, `SELECT group_concat(printf('%d:%g',fi_item,dl_amount+dn_fraction) ORDER BY fi_item) FROM trel_character_x_item`, tc.owned)
			checkValue(t, s.db, `SELECT printf('%g/%g',dd_amount_stored,dd_trade_account) FROM trel_market_x_item,tkey_market WHERE fi_item=5`, tc.market)
			checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, tc.time)
		})
	}
}

// A move file compiles BUY and SELL, and the offline cycle executes them.
func TestOfflineTrade(t *testing.T) {
	s := marketSimulation(t, offlineFixture+`
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution) VALUES
 ('BUY','KAUF','buy','kaufe','myr_BUY',1,1,1,1,1,0),('SELL','VERK','sell','verkaufe','myr_SELL',1,1,1,1,1,0);
 INSERT OR IGNORE INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5),(6),(7);
 UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=1,dl_move_cycle=1,dd_syntax_error_line_size=.1,dn_setup_location_knowledge_radius=0;
 UPDATE tkey_character SET cf_physical_game=7,cf_ordering_game=7 WHERE id_character=21;`)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	inbox := writeMoves(t, map[string]string{"trade.txt": "begin_Mys(7,11,pilot,31,Orchid)\nbuy(c#21,2,\"Axe\",20)\nsell(g#31,1,\"Axe\")\nend_Mys()"})
	out := filepath.Join(t.TempDir(), "out")
	if err := RunOffline(t.Context(), source, inbox, out, 7, 1); err != nil {
		t.Fatal(err)
	}
	db := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, db, `SELECT group_concat(fi_order||':'||fi_order_execution_status ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`, "BUY:7,SELL:5")
	// The cycle's own random stream varies the price 24 by the skill factor
	// 1/(0.7+0.3 x Random_Variation(0.15)): 22.97 to 25.13 shillings.
	checkValue(t, db, `SELECT group_concat(printf('%d:%d',fi_item,dl_amount+dn_fraction BETWEEN 74.87 AND 77.03 OR fi_item=5 AND dl_amount=6) ORDER BY fi_item) FROM trel_character_x_item WHERE fi_character=21`, "1:1,5:1")
	data, err := os.ReadFile(filepath.Join(out, "cycle-1/reports/position-11.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if report := string(data); !strings.Contains(report, "he bought 2 Axes at ") || !strings.Contains(report, "Axes not owned by the group") {
		t.Fatalf("report: %s", report)
	}
}
