// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const offlineFixture = orderDayFixture + reportFixture + `
 INSERT INTO tfix_Mystic_Realms_simulation_status VALUES(4,'day end');
 INSERT INTO tfix_report_type(id_report_type) VALUES(10),(11);
 INSERT INTO tkey_stp_conf_game(id_game) VALUES(7);
 INSERT INTO tkey_text(id_text) VALUES(0);
 INSERT INTO tfix_coastal_form(id_coastal_form) VALUES(0);
 INSERT INTO tfix_climate_zone(id_climate_zone) VALUES(2);
 INSERT INTO tfix_terrain_type(id_terrain_type,ds_terrain_type_name) VALUES(0,'Heath');
 INSERT INTO tkey_region(id_region,cf_map,db_wilderness) VALUES(0,1,1);
 INSERT INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(13,'h');
 INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord) VALUES(1,4,8),(1,4,9);
 INSERT INTO tkey_habitation(id_habitation,fi_map,fi_x_coord,fi_y_coord,dn_hiddeness,ds_habitation_name)
 VALUES(1,1,4,8,1,'Border'),(2,1,4,9,0,'Outside'),(3,1,3,8,2,'Secret');
 UPDATE tkey_Mystic_Realms_position SET db_active=0 WHERE id_position=12;
 UPDATE tkey_Mystic_Realms_game SET dl_random_seed_used=-7,dl_last_production_module_date=12,dl_production_cycle=5,dn_setup_location_knowledge_radius=1;
 INSERT INTO tdta_Mystic_Realms_game_move_log(fi_game,dl_game_date,dl_moves_sent_out) VALUES(7,13,99);`

const cycleState = `SELECT printf('%d/%d/%d',dl_current_module_date,db_current_module_date_updated,fi_simulation_status) FROM tkey_Mystic_Realms_game WHERE id_game=7`

func reopenCycle(t *testing.T, path string) *sql.DB {
	t.Helper()
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("expected private file %s: %v", path, err)
	}
	db, err := OpenDatabase(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestOfflineDays(t *testing.T) {
	s := restSimulation(t, offlineFixture)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	inbox := writeMoves(t, map[string]string{"local.txt": restMove})
	out := filepath.Join(t.TempDir(), "run")
	if err := RunOffline(t.Context(), source, inbox, out, 7, 2); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, cycleState, "12/1/0")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_order_to_be_executed`, "0")
	for _, path := range []string{filepath.Join(inbox, "local.txt"), filepath.Join(out, "cycle-1/moves/local.txt")} {
		if data, err := os.ReadFile(path); err != nil || string(data) != restMove {
			t.Fatal("move not preserved", err)
		}
	}
	first := reopenCycle(t, filepath.Join(out, "cycle-1/after.db"))
	checkValue(t, first, cycleState, "13/1/0")
	checkValue(t, first, `SELECT dl_random_seed_used FROM tkey_Mystic_Realms_game`, "-7")
	checkValue(t, first, `SELECT count(*) FROM tdta_order_to_be_executed WHERE fi_order_execution_status=7 AND dl_executing_game_object_id=22`, "1")
	checkValue(t, first, `SELECT count(*) FROM tdta_report_area_explored WHERE id_module_date=13`, "2")
	checkValue(t, first, `SELECT group_concat(ds_game_object_sighted_name) FROM tdta_report_area_sighting`, "Border")
	data, err := os.ReadFile(filepath.Join(out, "cycle-1/reports/position-11.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"North was resting", "Heath", "Border"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, reject := range []string{"Outside", "Secret", "Orchid"} {
		if strings.Contains(string(data), reject) {
			t.Errorf("unexpected %q", reject)
		}
	}
	second := reopenCycle(t, filepath.Join(out, "cycle-2/before.db"))
	checkValue(t, second, cycleState, "14/0/0")
	checkValue(t, second, `SELECT dl_random_seed_used>=0 FROM tkey_Mystic_Realms_game`, "1")
	world := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, world, cycleState, "14/1/0")
	checkValue(t, world, `SELECT group_concat(dl_moves_sent_out ORDER BY dl_game_date) FROM tdta_Mystic_Realms_game_move_log`, "1,0")
	checkValue(t, world, `SELECT dl_number_of_moves_sent_in FROM tkey_Mystic_Realms_position WHERE id_position=11`, "1")
	checkValue(t, world, `PRAGMA integrity_check`, "ok")
	checkValue(t, world, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
}

func TestOfflineTwoPositions(t *testing.T) {
	t.Run("five-day", testFiveDayTurns)
	s := restSimulation(t, offlineFixture+`
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution) VALUES
 ('MOV','BEW','move','bewege','myr_MOVe',1,1,1,0,1,1),('ODDJ','ARBT','odd_jobs','Gelegenheitsarbeiten','myr_ODD_Jobs',1,1,1,1,1,1);
 INSERT INTO trel_order_x_order_parameter VALUES('ODDJ','days',1,1);
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5);
 UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=1,dl_move_cycle=1,dd_syntax_error_line_size=.1,dn_setup_location_knowledge_radius=0;
 UPDATE tkey_Mystic_Realms_position SET db_active=1,fi_main_character=24 WHERE id_position=12;
 INSERT INTO tkey_item(id_item,dn_weight,dn_price,db_money,dn_money_value,db_divisible) VALUES(1,1,1,1,1,1);
 INSERT INTO tfix_character_class(id_character_class,dn_odd_job_income_base) VALUES(17,2);
 UPDATE tkey_habitation SET cf_inhabitants=10000 WHERE id_habitation=1;
 UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_habitation=1,fi_soul_in_habitation=1,
 fi_character_class=17,dn_class_level=2,cf_physical_game=7,cf_ordering_game=7 WHERE id_character=21;
 INSERT INTO tkey_character(id_character,ds_first_name,fi_body_map,fi_body_x_coord,fi_body_y_coord,fi_soul_map,fi_soul_x_coord,fi_soul_y_coord,
 cf_physical_game,cf_ordering_game,dn_constitution) VALUES(24,'Scout',1,3,8,1,3,8,7,7,6);
 INSERT INTO tfix_terrain_type(id_terrain_type,ds_terrain_type_name,dn_sight_range) VALUES(1,'Meadow',30);
 UPDATE tkey_area SET fi_terrain_type=1,dn_current_weather=1;
 INSERT INTO tfix_travel_mode(id_travel_mode) VALUES(0),(1);
 INSERT INTO tkey_group(id_group,fi_map) VALUES(0,1);
 INSERT INTO trel_race_travel_speed VALUES(1,1,6);`)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	inbox := writeMoves(t, map[string]string{
		"work.txt": "begin_Mys(7,11,pilot,31,Orchid)\nodd_jobs(c#21)\nbuy(c#21,1)\nend_Mys()",
		"walk.txt": "begin_Mys(7,12,second,32,Quartz)\nmove(c#24,\"3\")\nmove(g#31,1)\nend_Mys()",
	})
	base := t.TempDir()
	first := filepath.Join(base, "first")
	if err := RunOffline(t.Context(), source, inbox, first, 7, 1); err != nil {
		t.Fatal(err)
	}
	world := filepath.Join(first, "world.db")
	db := reopenCycle(t, world)
	checkValue(t, db, `SELECT group_concat(fi_order||':'||fi_order_execution_status ORDER BY fi_position,id_order_to_be_executed) FROM tdta_order_to_be_executed`, "ODDJ:7,MOV:7,MOV:2")
	checkValue(t, db, `SELECT dl_last_move_syntax_errors=1 AND abs(dd_last_move_size-1.1)<.001 FROM tkey_Mystic_Realms_position WHERE id_position=11`, "1")
	checkValue(t, db, `SELECT dl_last_move_syntax_errors=0 AND dd_last_move_size=2 FROM tkey_Mystic_Realms_position WHERE id_position=12`, "1")
	checkValue(t, db, `SELECT count(*) FROM trel_character_x_item WHERE fi_character=21 AND fi_item=1 AND dl_amount>0`, "1")
	checkValue(t, db, `SELECT fi_body_x_coord=4 AND fi_soul_x_coord=4 AND dn_time_left<1 FROM tkey_character WHERE id_character=24`, "1")
	report := func(dir, position string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, "cycle-1/reports/position-"+position+".txt"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	work, walk := report(first, "11"), report(first, "12")
	if !strings.Contains(work, "earned") || !strings.Contains(work, "unsupported order") || strings.Contains(work, "walked") ||
		!strings.Contains(walk, "Order refused") || strings.Contains(work, "Order refused") ||
		!strings.Contains(walk, "walked to (4,8)") || !strings.Contains(walk, "Sighted: Border") || strings.Contains(walk, "earned") {
		t.Fatalf("unexpected private reports: %s\n%s", work, walk)
	}
	second := filepath.Join(base, "second")
	next := writeMoves(t, map[string]string{
		"work.txt": "begin_Mys(7,11,pilot,31,Orchid)\nrest(c#21)\nend_Mys()",
		"walk.txt": "begin_Mys(7,12,second,32,Quartz)\nodd_jobs(c#21)\nend_Mys()",
	})
	if err := RunOffline(t.Context(), world, next, second, 7, 1); err != nil {
		t.Fatal(err)
	}
	resumed := reopenCycle(t, filepath.Join(second, "world.db"))
	checkValue(t, resumed, cycleState, "14/1/0")
	checkValue(t, resumed, `SELECT group_concat(dl_moves_sent_out ORDER BY dl_game_date) FROM tdta_Mystic_Realms_game_move_log`, "2,2")
	checkValue(t, resumed, `SELECT fi_order_execution_status FROM tdta_order_to_be_executed WHERE fi_position=12 AND dl_module_day=14`, "2")
	if !strings.Contains(report(second, "12"), "Order refused") || strings.Contains(report(second, "11"), "Order refused") {
		t.Fatal("wrong-owner failure did not stay with the sender")
	}
	checkValue(t, resumed, `PRAGMA integrity_check`, "ok")
	checkValue(t, resumed, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
}

const offlinePartyFixture = offlineFixture + equipFixture + `
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,dd_line_cost,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter,db_parallel_execution) VALUES
 ('MOV','BEW','move','bewege','myr_MOVe',1,1,1,0,1,1),('FOR','SAM','forage','sammle_Nahrung','myr_FORage',1,1,1,1,1,1);
 INSERT INTO trel_order_x_order_parameter VALUES('FOR','days',1,1);
 UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=1,dl_move_cycle=1,dn_setup_location_knowledge_radius=0;
 UPDATE tkey_Mystic_Realms_position SET db_active=1,fi_main_character=22 WHERE id_position=12;
 DELETE FROM tkey_soldier_unit;
 DELETE FROM tkey_character WHERE id_character=23;
 UPDATE tkey_group SET fi_parent_group=0,fi_map=1,fi_x_coord=3,fi_y_coord=8;
 INSERT INTO tdta_equipment(id_equipment) VALUES(3),(4);
 UPDATE tkey_character SET fi_controlling_character=0,dd_current_freshness=1,dn_constitution=6,dn_strength=6,
 fi_travel_equipment=3,fi_combat_equipment=4,fi_current_equipment=4 WHERE id_character=22;
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,7,1),(22,8,1);
 INSERT INTO tkey_item(id_item,ds_item_name,dn_weight,db_edible,dn_food_supply_value,db_divisible) VALUES(2,'food',1,1,1,1);
 INSERT INTO tfix_skill(id_skill,ds_skill_name,db_allow_amateur_level) VALUES(13,'Hunting',1);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dn_effective_skill_level) VALUES(21,13,4),(22,13,5);
 UPDATE tfix_month SET di_number_of_days=30;
 UPDATE tkey_Mystic_Realms_scenario SET dl_scenario_starting_day=1,dl_scenario_starting_year=500;
 INSERT INTO tfix_season(id_season) VALUES(5),(6);
 INSERT INTO trel_climate_zone_x_season(fi_climate_zone,fi_season,dn_growth_factor) VALUES(2,5,1),(2,6,1);
 UPDATE tkey_plane SET dn_chaos_level=-1;
 INSERT INTO tfix_terrain_type(id_terrain_type,fi_terrain_type_category,ds_terrain_type_name) VALUES(1,1,'Meadow');
 UPDATE tkey_area SET fi_terrain_type=1,dn_current_weather=1,dn_fertility=1,dd_timber=2,fi_climate_zone=2;
 INSERT INTO tfix_travel_mode(id_travel_mode) VALUES(0),(1);
 INSERT INTO tkey_group(id_group,fi_map) VALUES(0,1);
 INSERT INTO trel_race_travel_speed VALUES(1,1,6);`

func testFiveDayTurns(t *testing.T) {
	s := restSimulation(t, offlinePartyFixture+trainingFixture+hireFixture+conditionFixture+visitOrders+findFixture+chartFixture+`
 UPDATE tkey_Mystic_Realms_game SET dl_report_cycle=5,dl_move_cycle=5;
 INSERT INTO tfix_season(id_season) VALUES(7);
 INSERT INTO trel_climate_zone_x_season(fi_climate_zone,fi_season,dn_growth_factor) VALUES(2,7,1);
 UPDATE trel_character_x_item SET dl_amount=100 WHERE fi_character=21 AND fi_item=1;
 INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(21,2,30),(22,2,30),(24,2,30);
 UPDATE tkey_Mystic_Realms_position SET fi_main_character=22 WHERE id_position=12;
 INSERT INTO tfix_order(id_order_code,id_order_code_german,ds_order_name,ds_order_name_german,ds_basic_routine,
 db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter) VALUES
 ('CGRP','EGRP','create_group','erschaffe_Gruppe','myr_CReate_GRoup',1,1,0,1),
 ('ODDJ','ARBT','odd_jobs','Gelegenheitsarbeiten','myr_ODD_Jobs',1,1,1,1),
 ('BUY','KAUF','buy','kaufe','myr_BUY',1,1,1,1),('HIRE','HEUR','hire','heuer_an','myr_HIRE',1,1,0,1);
 UPDATE tfix_order SET dd_line_cost=1 WHERE id_order_code IN ('CGRP','ODDJ','BUY','HIRE','CHRT','TRN','REST');
 INSERT INTO trel_order_x_order_parameter VALUES('ODDJ','days',1,1);
 UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_body_map=1,fi_soul_map=1,
 fi_body_x_coord=3,fi_body_y_coord=8,fi_soul_x_coord=3,fi_soul_y_coord=8 WHERE id_character=22;
 DELETE FROM tkey_group WHERE id_group>0;
 INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord) VALUES(0,0,0);
 INSERT INTO tkey_habitation(id_habitation,fi_map) VALUES(0,1);
 INSERT INTO tkey_building(id_building,fi_map,fi_creation_origin,fi_location_in_habitation) VALUES(0,1,NULL,NULL);
 INSERT INTO tkey_dungeon(id_dungeon,fi_map,fi_habitation) VALUES(0,1,0);
 INSERT INTO tkey_dungeon_level(fi_dungeon,id_dungeon_level) VALUES(0,0);
 INSERT INTO tfix_group_tactic(id_group_tactic) VALUES(0);
 INSERT INTO tfix_operational_feint(id_operational_feint) VALUES(0);
 INSERT INTO tfix_group_strategy(id_strategy) VALUES(0),(1);
 INSERT INTO tfix_character_class(id_character_class,fi_profession_category,dn_odd_job_income_base) VALUES(17,1,2);
 UPDATE tkey_habitation SET cf_inhabitants=10000 WHERE id_habitation=1;
 UPDATE tkey_character SET fi_group=0,fi_soul_in_group=0,fi_habitation=1,fi_soul_in_habitation=1,
 fi_character_class=17,dn_class_level=2,cf_physical_game=7,cf_ordering_game=7 WHERE id_character=21;
 INSERT INTO tkey_character(id_character,ds_first_name,fi_habitation,fi_soul_in_habitation,fi_character_class,fi_sex,dn_time_left) VALUES(24,'Wren',1,1,17,1,1);
 INSERT INTO tkey_language(id_language) VALUES(1);
 INSERT INTO trel_character_x_language(fi_character,fi_language,db_fluent) VALUES(21,1,1),(24,1,1);
 INSERT INTO tfix_building_type(id_building_type,db_public,ds_type_name) VALUES(20,1,'Clock');
 UPDATE tkey_building SET fi_building_type=20,dn_condition=1,db_inhabitated=1 WHERE id_building=7;
 INSERT INTO tkey_text(id_text,dm_text) VALUES(2950,'The bell rings'),(606,'<#1> bought <#2>');
 INSERT INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(14,'i');
 INSERT INTO tkey_market(fi_habitation,dd_trade_account,dd_storehouse_capacity) VALUES(1,100,10);
 INSERT INTO tkey_item(id_item,ds_item_name,dn_price,dn_bulk,db_divisible,dn_pf_variable_e,dn_weight) VALUES(5,'Salt',1,1,1,0,1);
 INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_consumption,dd_buy_price,dd_sale_price) VALUES(1,5,5,0,12,8);
 INSERT INTO tfix_skill(id_skill,db_ignore_physical_handicap,db_allow_amateur_level,db_acquire_by_doing,dn_difficulty) VALUES(44,1,1,1,1);
 INSERT INTO trel_character_x_skill(fi_character,fi_skill,dd_experience_points,dn_effective_skill_level) VALUES(21,44,900,3);`)
	base := t.TempDir()
	s.date = 12
	s.recalculatePositions(t.Context())
	initial := filepath.Join(base, "initial")
	if n, err := s.generateReports(t.Context(), initial); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	report := func(dir, position string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, "position-"+position+".txt"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if !strings.Contains(report(initial, "11"), "Character #21 D'Arcy — habitation #1") || !strings.Contains(report(initial, "12"), "c#22 item #8 cloak") {
		t.Fatal("incomplete starting reports")
	}
	run := func(name, src, inbox string, days int) string {
		t.Helper()
		out := filepath.Join(base, name)
		if err := RunOffline(t.Context(), src, inbox, out, 7, days); err != nil {
			t.Fatal(err)
		}
		db := reopenCycle(t, filepath.Join(out, "world.db"))
		checkValue(t, db, `PRAGMA integrity_check`, "ok")
		checkValue(t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
		checkValue(t, db, `SELECT count(*) FROM tkey_Mystic_Realms_position WHERE dl_last_move_syntax_errors=0 AND dd_last_move_size=CASE id_position WHEN 11 THEN 4 ELSE 5 END`, "2")
		return out
	}
	// The starting brief names the market item, public building and independent recruit.
	first := run("first", source, writeMoves(t, map[string]string{
		"town.txt": `begin_Mys(7,11,pilot,31,Orchid)
odd_jobs(c#21)
buy(1,c#21,1,"#5")
enter_building(2,c#21,b#7)
hire(3,c#21,c#24,1,1,1)
end_Mys()`,
		"trail.txt": `begin_Mys(7,12,second,32,Quartz)
create_group(c#22,"Dawnwalkers")
equip(1,c#22,0,0,0,0,0,0,"#8")
move(2,"g#Dawnwalkers","3")
forage(3,"g#Dawnwalkers",1)
chart(4,c#22,0)
end_Mys()`,
	}), 5)
	reports := filepath.Join(first, "cycle-5/reports")
	town, trail := report(reports, "11"), report(reports, "12")
	if !strings.Contains(town, "c#21 skill #2 adventuring") || !strings.Contains(town, "b#7") ||
		!strings.Contains(town, "earned") || !strings.Contains(town, "item #5 Salt: 1") || strings.Contains(trail, "earned") ||
		!strings.Contains(trail, "Missing location.") || strings.Contains(town, "Missing location.") || !strings.Contains(trail, "cloak × 1") {
		t.Fatalf("missing or misdirected results: %s\n%s", town, trail)
	}
	party := regexp.MustCompile(`Group (#\d+) Dawnwalkers — map 1 \(4,8\); leader: c#22`).FindStringSubmatch(trail)
	if party == nil {
		t.Fatal("missing arrival")
	}
	// The negative control deliberately uses the other player's reported ID.
	second := run("second", filepath.Join(first, "world.db"), writeMoves(t, map[string]string{
		"town.txt": `begin_Mys(7,11,pilot,31,Orchid)
seek: find(c#21,b#7,0)
if ORSU("seek") then rest(1,c#21)
train(2,c#21,sk#2)
visit_building(4,c#21,b#7)
end_Mys()`,
		"trail.txt": fmt.Sprintf(`begin_Mys(7,12,second,32,Quartz)
rest(c#21)
if HAST("%[1]s") > 0 then rest(1,%[1]s)
if HAST("%[1]s") > 2 then rest(2,%[1]s)
end_Mys()`, "g"+party[1]),
	}), 5)
	reports = filepath.Join(second, "cycle-5/reports")
	town, trail = report(reports, "11"), report(reports, "12")
	if !strings.Contains(town, "Seeking Tower") || !strings.Contains(town, "D'Arcy was resting") || !strings.Contains(town, "Finished adventuring") ||
		strings.Contains(town, "Order refused") || !strings.Contains(trail, "Order refused") || !strings.Contains(trail, "North was resting") || strings.Contains(trail, "Seeking Tower") {
		t.Fatalf("unexpected final reports: %s\n%s", town, trail)
	}
	world := reopenCycle(t, filepath.Join(second, "world.db"))
	checkValue(t, world, cycleState, "22/1/0")
	checkValue(t, world, `SELECT group_concat(dl_game_date||':'||dl_moves_sent_out ORDER BY dl_game_date) FROM tdta_Mystic_Realms_game_move_log WHERE dl_moves_sent_out>0`, "17:2,22:2")
	checkValue(t, world, trainingXP, "100.5")
	checkValue(t, world, `SELECT dl_amount FROM trel_character_x_item WHERE fi_character=21 AND fi_item=5`, "1")
	checkValue(t, world, `SELECT fi_x_coord||':'||fi_y_coord FROM tkey_group WHERE fi_leading_character=22 AND ds_group_name='Dawnwalkers'`, "4:8")
	// Hunting, admission and persuasion can fail on a legitimate random roll.
	checkValue(t, world, `SELECT count(*) FROM tdta_order_to_be_executed WHERE (fi_order IN ('FOR','ENTB') AND fi_order_execution_status IN (5,6,7)) OR
 (fi_order='HIRE' AND fi_order_execution_status IN (5,6,7) AND (fi_order_execution_status=7)=(SELECT fi_controlling_character=21 FROM tkey_character WHERE id_character=24))`, "3")
	checkValue(t, world, `SELECT group_concat(fi_order||':'||fi_order_execution_status ORDER BY fi_position,dl_module_day) FROM tdta_order_to_be_executed WHERE dl_module_day>=18`, "FIND:7,REST:7,TRN:2,VBUI:2,REST:2,REST:7,REST:0")
	checkValue(t, world, `SELECT count(*) FROM tdta_order_to_be_executed WHERE fi_position=12 AND fi_order_execution_status=0 AND dl_retries_left=3 AND dd_line_cost=2`, "1")
	checkValue(t, world, `SELECT count(*) FROM tdta_order_to_be_executed JOIN tdta_report ON id_report=fi_execution_report WHERE fi_order_execution_status=2 AND dd_line_cost=1 AND fi_player_position=fi_position`, "4")

	// Only the checkpoint day reuses the saved seed. Later days reseed from the clock.
	checkpoint := filepath.Join(second, "cycle-1")
	replay := run("replay", filepath.Join(checkpoint, "before.db"), filepath.Join(checkpoint, "moves"), 1)
	saved := reopenCycle(t, filepath.Join(checkpoint, "after.db"))
	replayed := reopenCycle(t, filepath.Join(replay, "world.db"))
	for _, query := range []string{
		`SELECT group_concat(printf('%d:%s:%d:%g:%d:%s',fi_position,ds_order_line,fi_order_execution_status,dd_line_cost,dl_retries_left,ds_condition_line) ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`,
		`SELECT group_concat(fi_player_position||':'||dm_text ORDER BY id_report) FROM tdta_report WHERE dl_module_day=18`,
		`SELECT group_concat(printf('%d:%d:%d:%g',id_character,fi_group,fi_controlling_character,dn_time_left) ORDER BY id_character) FROM tkey_character`,
		`SELECT group_concat(printf('%d:%d:%g',fi_character,fi_item,dl_amount+dn_fraction) ORDER BY fi_character,fi_item) FROM trel_character_x_item`,
	} {
		var want string
		if err := saved.QueryRow(query).Scan(&want); err != nil {
			t.Fatal(err)
		}
		checkValue(t, replayed, query, want)
	}
}

func TestOfflinePartyReports(t *testing.T) {
	s := restSimulation(t, offlinePartyFixture+`
 INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(1),(2),(4),(5);
 INSERT INTO tkey_character(id_character,fi_body_map,fi_soul_map) VALUES(0,1,1);`)
	s.recalculatePositions(t.Context())
	s.date = 12
	base := t.TempDir()
	reports := filepath.Join(base, "initial")
	if n, err := s.generateReports(t.Context(), reports); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	// Take actor and item IDs from each player's latest report.
	for _, turn := range []string{"travel", "hunt", "result"} {
		moves := map[string]string{}
		for _, p := range []struct{ position, login, gear, other string }{
			{"11", "pilot,31,Orchid", "knife", "cloak"}, {"12", "second,32,Quartz", "cloak", "knife"},
		} {
			data, err := os.ReadFile(filepath.Join(reports, "position-"+p.position+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			text := string(data)
			for _, secret := range []string{p.other, "Orchid", "Quartz", "pilot", "second,32"} {
				if strings.Contains(text, secret) {
					t.Fatalf("unexpected %s: %s", secret, text)
				}
			}
			member := regexp.MustCompile(`(g#\d+) member (c#\d+)`).FindStringSubmatch(text)
			if member == nil || !strings.Contains(text, "leader: "+member[2]) {
				t.Fatal(text)
			}
			group, leader := member[1], member[2]
			order := "forage(" + group + ",1)"
			if turn == "travel" {
				item := regexp.MustCompile(leader + ` item (#\d+) ` + p.gear).FindStringSubmatch(text)
				if item == nil || !strings.Contains(text, "map 1 (3,8)") {
					t.Fatal(text)
				}
				slots := ""
				if p.gear == "cloak" {
					slots = "0,0,0,0,0,"
				}
				order = fmt.Sprintf("equip(%s,0,%s%q)\nmove(%s,\"3\")", leader, slots, item[1], group)
			} else if !strings.Contains(text, "map 1 (4,8)") || !strings.Contains(text, "(current);") || !strings.Contains(text, p.gear+" × 1") || !strings.Contains(text, "Hunting") {
				t.Fatal(text)
			}
			if turn == "result" && !strings.Contains(text, group+" item #2 food (provisions): ") {
				t.Fatal(text)
			}
			moves[p.position+".txt"] = "begin_Mys(7," + p.position + "," + p.login + ")\n" + order + "\nend_Mys()"
		}
		if turn == "result" {
			break
		}
		out := filepath.Join(base, turn)
		if err := RunOffline(t.Context(), source, writeMoves(t, moves), out, 7, 1); err != nil {
			t.Fatal(err)
		}
		source = filepath.Join(out, "world.db")
		reports = filepath.Join(out, "cycle-1/reports")
	}
	db := reopenCycle(t, source)
	checkValue(t, db, `SELECT count(*) FROM trel_group_x_item WHERE fi_item=2 AND dl_amount>0`, "2")
	checkValue(t, db, `PRAGMA integrity_check`, "ok")
	checkValue(t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
}

func TestOfflineRetry(t *testing.T) {
	s := restSimulation(t, offlineFixture+`ALTER TABLE tfix_file_format RENAME TO unavailable;`)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	out := filepath.Join(base, "failed")
	if err := RunOffline(t.Context(), source, "", out, 7, 2); err == nil || !strings.Contains(err.Error(), "generate reports") {
		t.Fatalf("expected report failure: %v", err)
	}
	failed := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, failed, cycleState, "13/0/0")
	checkValue(t, failed, `SELECT dl_moves_sent_out FROM tdta_Mystic_Realms_game_move_log`, "99")
	before := filepath.Join(out, "cycle-1/before.db")
	db := reopenCycle(t, before)
	checkValue(t, db, cycleState, "13/0/0")
	if _, err := db.Exec(`ALTER TABLE unavailable RENAME TO tfix_file_format`); err != nil {
		t.Fatal(err)
	}
	retry := filepath.Join(base, "retry")
	if err := RunOffline(t.Context(), before, filepath.Join(out, "cycle-1/moves"), retry, 7, 1); err != nil {
		t.Fatal(err)
	}
	checkValue(t, reopenCycle(t, filepath.Join(retry, "world.db")), cycleState, "13/1/0")
}

func TestCompletionWarnings(t *testing.T) {
	s := restSimulation(t, `UPDATE tkey_Mystic_Realms_game SET dl_current_module_date=13,db_current_module_date_updated=0;
	 UPDATE tkey_Mystic_Realms_position SET db_active=0;
	 CREATE TRIGGER reject_log BEFORE INSERT ON tdta_Mystic_Realms_game_move_log BEGIN SELECT RAISE(ABORT,'log unavailable'); END;`)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "after.db"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.completeDay(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, cycleState, "13/1/0")
	checkValue(t, s.db, `SELECT count(distinct ds_procedure) FROM tdta_simulation_log WHERE db_error AND ds_procedure IN ('msim_main: Log_Move','msim_main: Master_Process')`, "2")
}
