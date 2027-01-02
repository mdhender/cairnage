// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package engine

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSeedWorld(t *testing.T) {
	// Minimal catalog and zero rows required by the live insert triggers.
	db := simulationDB(t, `
	INSERT INTO tkey_Mystic_Realms_game(id_game,dl_move_cycle,dl_report_cycle) VALUES(10,5,5);
	INSERT INTO tfix_mailing_mode(id_mailing_mode) VALUES(3);
	INSERT INTO tfix_compression_format(id_compression_format) VALUES(1);
	INSERT INTO tfix_coat_of_arms_option(id_coat_of_arms_option) VALUES(1);
	INSERT INTO tfix_file_format(id_file_format) VALUES(1);
	INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord) VALUES(0,0,0),(10,20,10);
	INSERT INTO tkey_habitation(id_habitation,fi_map,cf_ordering_game_position) VALUES(0,1,0),(90004,10,0),(3,1,1);
	INSERT INTO tkey_item(id_item,fi_weapon_type,dn_weight) VALUES(0,0,1),(1,0,1),(2,0,1),(145,45,1);
	INSERT INTO tfix_skill(id_skill) VALUES(2),(13),(32),(44);
	INSERT INTO tkey_character(id_character,fi_body_map,fi_soul_map) VALUES(0,1,1);
	INSERT INTO tkey_alliance(id_alliance,fi_coat_of_arms) VALUES(0,NULL);
	INSERT INTO tkey_title(id_title) VALUES(0);
	INSERT INTO tkey_people(id_people,fi_std_elite_soldier_type) VALUES(0,NULL);
	INSERT INTO tfix_game_importance(id_importance) VALUES(1);
	INSERT INTO tkey_text(id_text) VALUES(0);
	INSERT INTO tkey_faith(id_faith) VALUES(1);
	INSERT INTO tfix_sex(id_sex) VALUES(2);
	INSERT INTO tfix_social_class(id_social_class) VALUES(0);
	INSERT INTO tfix_character_usage(id_current_usage) VALUES(3),(4);
	INSERT INTO tfix_creation_origin(id_creation_origin) VALUES(3);
	INSERT INTO tfix_character_class(id_character_class) VALUES(12),(17);
	INSERT INTO tkey_race(id_race) VALUES(1);
	INSERT INTO tkey_region(id_region) VALUES(0);
	INSERT INTO tkey_building(id_building,fi_map,fi_creation_origin,fi_location_in_habitation) VALUES(0,1,NULL,NULL);
	INSERT INTO tkey_group(id_group,fi_map) VALUES(0,1);
	INSERT INTO tkey_dungeon_level(fi_dungeon,id_dungeon_level) VALUES(0,0);
	INSERT INTO tfix_character_tactic(id_character_tactic) VALUES(0);
	INSERT INTO tfix_celestial_rank(id_celestial_rank) VALUES(1);
	INSERT INTO tfix_scenario_special_rank(id_scenario_special_rank) VALUES(1);
	INSERT INTO tkey_soldier_type(id_soldier_type,fi_race) VALUES(10,1);
	INSERT INTO tfix_group_tactic(id_group_tactic) VALUES(0);
	INSERT INTO tfix_operational_feint(id_operational_feint) VALUES(0);
	INSERT INTO tfix_group_strategy(id_strategy) VALUES(0),(1);
	INSERT INTO tfix_travel_mode(id_travel_mode) VALUES(0);
	INSERT INTO tkey_rural_pop_group(fi_estate) VALUES(0);
	INSERT INTO tkey_urban_pop_group(id_urban_pop_group) VALUES(0);`)
	var source string
	if err := db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../cmd/seed/example.json")
	if err != nil {
		t.Fatal(err)
	}
	var players []SeedPosition
	if err := json.Unmarshal(data, &players, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "seed")
	players[1].Characters = append(players[1].Characters, SeedCharacter{ID: 100003, Name: "Ash", Class: 12})
	if err := SeedWorld(t.Context(), source, out, players); err != nil {
		t.Fatal(err)
	}
	world := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, world, `SELECT count(*) FROM tkey_Mystic_Realms_position WHERE db_active AND dl_number_of_reports_sent_out=0`, "2")
	checkValue(t, world, `SELECT fi_clinch_weapon FROM tkey_character JOIN tdta_equipment ON id_equipment=fi_current_equipment WHERE id_character=100001 AND fi_travel_equipment=fi_current_equipment AND fi_body_x_coord=20 AND fi_soul_y_coord=10`, "145")
	checkValue(t, world, `SELECT fi_controlling_character FROM tkey_character WHERE id_character=100003 AND cf_ordering_game_position=22 AND fi_soul_in_habitation=90004`, "100002")
	// Each garrison stays where its leader starts, outside the leader's own orders.
	checkValue(t, world, `SELECT group_concat(u.id_soldier_unit||'/'||u.dl_amount||'/'||u.fi_owning_character||'/'||g.cf_ordering_game_position||'/'||g.fi_habitation||'/'||g.fi_map||'/'||g.fi_x_coord||'/'||g.fi_y_coord||'/'||x.dl_amount,';' ORDER BY u.id_soldier_unit)
	 FROM tkey_soldier_unit u JOIN tkey_group g ON g.id_group=u.fi_group AND g.fi_leading_character=u.fi_owning_character JOIN trel_group_x_item x ON x.fi_group=g.id_group AND x.fi_item=2 WHERE u.id_soldier_unit>0`,
		"100101/3/100001/21/0/10/20/10/350;100102/3/100002/22/90004/0/0/0/350;100103/2/100001/21/0/10/20/10/350;100104/2/100002/22/90004/0/0/0/350")
	// The second garrison starts empty at the same place, named apart.
	checkValue(t, world, `SELECT group_concat(id_group||'/'||fi_leading_character||'/'||cf_ordering_game_position||'/'||fi_habitation||'/'||fi_map||'/'||fi_x_coord||'/'||fi_y_coord||'/'||ds_group_name||'/'||ds_group_name_german,';' ORDER BY id_group)
	 FROM tkey_group WHERE id_group IN (100203,100204) AND NOT EXISTS(SELECT 1 FROM tkey_soldier_unit WHERE fi_group=id_group) AND NOT EXISTS(SELECT 1 FROM trel_group_x_item WHERE fi_group=id_group)`,
		"100203/100001/21/0/10/20/10/Briar's soldiers (2)/Briars Soldaten (2);100204/100002/22/90004/0/0/0/Reed's soldiers (2)/Reeds Soldaten (2)")
	checkValue(t, world, `SELECT count(*) FROM tkey_character WHERE fi_group BETWEEN 100201 AND 100204 OR fi_soul_in_group BETWEEN 100201 AND 100204`, "0")
	checkValue(t, db, `SELECT count(*) FROM tkey_Spielteilnehmer`, "0")
	for name, change := range map[string]func(*SeedPosition){
		"stale owner":           func(p *SeedPosition) { p.ID = 1 },
		"duplicate login":       func(p *SeedPosition) { p.Login = "TRAIL" },
		"mixed location":        func(p *SeedPosition) { p.X, p.Y = 20, 10 },
		"other player's weapon": func(p *SeedPosition) { p.Characters[0].TravelWeapon = 145 },
		"duplicate character":   func(p *SeedPosition) { p.Characters[1].ID = 100001 },
		"unknown soldier type": func(p *SeedPosition) {
			p.Characters[0].Soldiers = []SeedSoldiers{{Group: 100205, Units: []SeedUnit{{ID: 100105, Type: 11, Amount: 3}}}}
		},
		"duplicate soldiers": func(p *SeedPosition) {
			p.Characters[0].Soldiers = []SeedSoldiers{{Group: 100205, Units: []SeedUnit{{ID: 100101, Type: 10, Amount: 3}}}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := players[1]
			p.Characters = slices.Clone(p.Characters)
			change(&p)
			bad := filepath.Join(t.TempDir(), "bad")
			if err := SeedWorld(t.Context(), source, bad, []SeedPosition{players[0], p}); err == nil {
				t.Fatal("accepted invalid second position")
			}
			if _, err := os.Stat(bad); !os.IsNotExist(err) {
				t.Fatalf("partial output: %v", err)
			}
		})
	}
}
