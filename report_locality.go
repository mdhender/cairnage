// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
)

// Generate_Setup_Location_Knowledge_Report (morg_player_report_generate_all:1968).
// Keep the actual observations, not just a description of today's map.
func (s *simulation) reportLocality(ctx context.Context, position int) error {
	var main int
	var radius float64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_main_character,0),coalesce(dn_setup_location_knowledge_radius,0)
	 FROM tkey_Mystic_Realms_position JOIN tkey_Mystic_Realms_game ON fi_game=id_game WHERE id_position=? AND id_game=?`, position, s.game).Scan(&main, &radius)
	if err != nil {
		return err
	}
	if main == 0 {
		return fmt.Errorf("no main character for position #%d", position)
	}
	w := recoveryWorker{simulation: s}
	center, _, err := w.mapLocation(ctx, w.location(ctx, recoveryMember{id: main}))
	if err != nil {
		return err
	}
	var report int
	err = s.db.QueryRowContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,fi_player_position,dl_module_day,db_non_proportional_font)
	 SELECT 11,?,?,?,db_use_non_proportional_font FROM tfix_report_type WHERE id_report_type=11 RETURNING id_report`, s.game, position, s.date).Scan(&report)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO tdta_report_area_explored(fi_report,fi_area_map,fi_area_x_coord,fi_area_y_coord,id_module_date,
	 fi_terrain_type,fi_region,fi_coastal_form,fi_appearance_text,fi_climate_zone,db_landing_possible,dy_river_entries,dy_river_exits,dy_river_sides,
	 db_river_navigable,dy_fords,dy_roads,dn_fertility,dn_current_weather)
	 SELECT ?1,fi_map,id_x_coord,id_y_coord,?2,fi_terrain_type,fi_region,fi_coastal_form,fi_appearance_text,fi_climate_zone,db_landing_possible,
	 dy_river_entries,dy_river_exits,dy_river_sides,db_river_navigable,dy_fords,dy_roads,dn_fertility,dn_current_weather
	 FROM tkey_area WHERE fi_map=?3 AND id_x_coord>0 AND id_y_coord>0 AND sqrt(pow(id_x_coord-?4,2)+pow(id_y_coord-?5,2))<=?6`,
		report, s.date, center.world, center.x, center.y, radius)
	if err != nil {
		return err
	}
	for _, query := range []string{
		`SELECT 8,id_dungeon,ds_dungeon_name,ds_dungeon_name_german,fi_map,fi_x_coord,fi_y_coord FROM tkey_dungeon WHERE dn_hiddeness<=1`,
		`SELECT 13,id_habitation,ds_habitation_name,ds_habitation_name,fi_map,fi_x_coord,fi_y_coord FROM tkey_habitation WHERE dn_hiddeness<=1`,
		`SELECT 10,id_estate,ds_estate_name,ds_estate_name,fi_map,fi_x_coord,fi_y_coord FROM tkey_estate`,
	} {
		_, err := s.db.ExecContext(ctx, `WITH places(kind,id,en,de,world,x,y) AS (`+query+`)
		 INSERT INTO tdta_report_area_sighting(fi_report,fi_area_map,fi_area_x_coord,fi_area_y_coord,id_module_date,
		 fi_game_object_sighted_type,id_game_object_sighted,ds_game_object_sighted_name,ds_game_object_sighted_name_german)
		 SELECT ?1,world,x,y,?2,kind,id,en,de FROM places WHERE world=?3 AND x>0 AND y>0 AND sqrt(pow(x-?4,2)+pow(y-?5,2))<=?6`,
			report, s.date, center.world, center.x, center.y, radius)
		if err != nil {
			return err
		}
	}
	var en, de strings.Builder
	fmt.Fprintf(&en, "Local knowledge of map %d", center.world)
	fmt.Fprintf(&de, "Ortskenntnis auf Karte %d", center.world)
	// Dungeon_Resident prefers a character to a group. Only reveal residents
	// within half the radius, and never report a hidden dungeon (#76).
	rows, err := s.db.QueryContext(ctx, `WITH lines(x,y,kind,id,en,de,resident) AS (
	 SELECT fi_area_x_coord,fi_area_y_coord,0,fi_terrain_type,ds_terrain_type_name,ds_terrain_type_name_german,NULL
	 FROM tdta_report_area_explored LEFT JOIN tfix_terrain_type ON id_terrain_type=fi_terrain_type WHERE fi_report=?1
	 UNION ALL SELECT fi_area_x_coord,fi_area_y_coord,fi_game_object_sighted_type,id_game_object_sighted,
	 ds_game_object_sighted_name,ds_game_object_sighted_name_german,
	 CASE WHEN fi_game_object_sighted_type=8 THEN coalesce(
	 (SELECT coalesce(cf_name_presented,ds_first_name) FROM tkey_character WHERE fi_soul_in_dungeon=id_game_object_sighted AND id_character>0 ORDER BY id_character LIMIT 1),
	 (SELECT ds_group_name FROM tkey_group WHERE fi_dungeon=id_game_object_sighted AND id_group>0 ORDER BY id_group LIMIT 1)) END
	 FROM tdta_report_area_sighting WHERE fi_report=?1)
	 SELECT x,y,kind,id,coalesce(en,''),coalesce(de,en,''),coalesce(resident,'') FROM lines ORDER BY x,y,kind,id`, report)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var x, y, kind, id int
		var name, german, resident string
		if err := rows.Scan(&x, &y, &kind, &id, &name, &german, &resident); err != nil {
			return err
		}
		label := map[int]string{0: "Terrain", 8: "Dungeon", 10: "Estate", 13: "Town"}[kind]
		fmt.Fprintf(&en, "\n(%d,%d) %s #%d %s", x, y, label, id, name)
		fmt.Fprintf(&de, "\n(%d,%d) %s #%d %s", x, y, label, id, german)
		if resident != "" && math.Hypot(float64(x-center.x), float64(y-center.y)) <= radius/2 {
			fmt.Fprintf(&en, " (resident: %s)", resident)
			fmt.Fprintf(&de, " (Bewohner: %s)", resident)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// Generate_Setup_Location_Knowledge_Report_Rumors (:2094). Permanent
	// rumors have date zero. Private, future and expired rumors stay out.
	limit := int(math.RoundToEven(8 * (.75 + .5*s.random.Float64())))
	rumors, err := s.tradeRows(ctx, tradeID, `SELECT fi_rumor_text FROM tdta_rumor JOIN trel_region_x_rumor ON fi_rumor=id_rumor
	 WHERE db_public AND (dl_arrival_date=0 OR (dl_arrival_date<=?1 AND dl_arrival_date>?1-90))
	 AND fi_region IN (SELECT fi_region FROM tdta_report_area_explored WHERE fi_report=?2 AND fi_region>0)
	 ORDER BY sin(fi_region*?3),fi_region,id_rumor`, s.date, report, s.tradeSeed())
	if err != nil {
		return err
	}
	for _, id := range rumors {
		if limit == 0 {
			break
		}
		if s.random.Float64() > .2 {
			continue
		}
		var a, b string
		if err := s.db.QueryRowContext(ctx, `UPDATE tkey_text SET dl_times_used=dl_times_used+1 WHERE id_text=? RETURNING coalesce(dm_text,''),coalesce(dm_text_german,dm_text,'')`, id).Scan(&a, &b); err != nil {
			s.record(ctx, true, "mstd_string_and_text: Get_Text", err.Error())
			continue
		}
		fmt.Fprintf(&en, "\nRumor: %s", a)
		fmt.Fprintf(&de, "\nGerücht: %s", b)
		limit--
	}
	type deed struct {
		character, building, person, race int
		alive                             bool
	}
	deeds, err := s.tradeRows(ctx, func(r *sql.Rows, d *deed) error {
		return r.Scan(&d.character, &d.building, &d.person, &d.race, &d.alive)
	}, `SELECT
	 coalesce((SELECT min(fi_character) FROM trel_character_rewarding_deed WHERE fi_deed=id_deed AND fi_character>0),0),
	 coalesce((SELECT min(fi_building) FROM trel_building_rewarding_deed WHERE fi_deed=id_deed AND fi_building>0),0),
	 fi_bring_character,fi_bring_race_member,db_character_alive FROM tkey_deed WHERE fi_character=0 AND NOT db_prototype AND id_deed>0 ORDER BY id_deed`)
	if err != nil {
		return err
	}
	for _, d := range deeds {
		if s.random.Float64() > .8 || d.character == 0 && d.building == 0 {
			continue
		}
		loc := recoveryLocation{building: d.building}
		who := fmt.Sprintf("Building #%d", d.building)
		if d.character > 0 {
			loc = w.location(ctx, recoveryMember{id: d.character})
			who = fmt.Sprintf("Character #%d", d.character)
		}
		loc, _, err = w.mapLocation(ctx, loc)
		if err != nil || loc.world != center.world || loc.x <= 0 || loc.y <= 0 || math.Hypot(float64(loc.x-center.x), float64(loc.y-center.y)) > radius {
			continue
		}
		what, was := "an item", "einen Gegenstand"
		if d.person > 0 || d.race > 0 {
			what, was = "a person", "eine Person"
			if d.person == 0 {
				what, was = "a member of a race", "ein Mitglied eines Volkes"
			}
			if d.alive {
				what += " alive"
				was += " (lebend)"
			} else {
				what += " dead"
				was += " (tot)"
			}
		}
		fmt.Fprintf(&en, "\nQuest: %s at (%d,%d) seeks %s.", who, loc.x, loc.y, what)
		fmt.Fprintf(&de, "\nAuftrag: %s in (%d,%d) sucht %s.", who, loc.x, loc.y, was)
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tdta_report SET dm_text=?,dm_text_german=? WHERE id_report=?`, en.String(), de.String(), report)
	return err
}
