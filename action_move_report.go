// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"math"
)

// Record_Area_Traversed and Record_Area_Data_Modify (msim_movement:5079).
// Even on dry land two failed charting rolls can invent roads or rivers.
// chart is the walker's effective charting skill.
func (s *simulation) walkExplored(ctx context.Context, report int, chart float64, a walkingArea, world int) error {
	var known bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tdta_report_area_explored
 WHERE fi_report=?1 AND fi_area_map=?2 AND fi_area_x_coord=?3 AND fi_area_y_coord=?4)`, report, world, a.x, a.y).Scan(&known)
	if err != nil || known {
		return err
	}
	landing, navigable := a.landing, a.navigable
	roads, entries, exits, sides, fords, coast := a.roads, a.entries, a.exits, a.sides, a.fords, a.coast
	switch s.chartFailures(chart, 1) {
	case 1:
		roads = 0
	case 2:
		roads = s.random.IntN(256)
	}
	switch s.chartFailures(chart, 2) {
	case 1:
		entries, exits, sides, fords = 0, 0, 0, 0
		navigable = false
	case 2:
		entries, exits = s.random.IntN(256), s.random.IntN(256)
		navigable = s.random.IntN(2) == 0
		sides, fords = s.random.IntN(16), s.random.IntN(256)
	}
	switch s.chartFailures(chart, 3) {
	case 1:
		coast = 0
		landing = false
	case 2:
		forms, err := s.tradeRows(ctx, func(rows *sql.Rows, id *int) error { return rows.Scan(id) }, `SELECT id_coastal_form FROM tfix_coastal_form WHERE id_coastal_form>0 ORDER BY id_coastal_form`)
		if err != nil {
			return err
		}
		if len(forms) > 0 {
			coast = forms[s.random.IntN(len(forms))]
		}
		landing = s.random.IntN(2) == 0
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO tdta_report_area_explored(fi_report,fi_area_map,fi_area_x_coord,fi_area_y_coord,id_module_date,
 fi_terrain_type,fi_region,fi_coastal_form,fi_appearance_text,fi_climate_zone,db_landing_possible,dy_river_entries,dy_river_exits,dy_river_sides,db_river_navigable,dy_fords,dy_roads,dn_current_weather)
 SELECT ?,fi_map,id_x_coord,id_y_coord,?,?,fi_region,?,fi_appearance_text,fi_climate_zone,?,?,?,?,?,?,?,?
 FROM tkey_area WHERE fi_map=? AND id_x_coord=? AND id_y_coord=?`, report, s.date, a.terrain, coast, landing, entries, exits, sides, navigable, fords, roads, math.RoundToEven(a.weather*10)/10, world, a.x, a.y)
	return err
}

// Multiple_Successes with two trials and default luck (mstd_character:586,
// 960,1209). Only consecutive failures starting on the first roll count.
func (s *simulation) chartFailures(skill, difficulty float64) int {
	chance := .5 + math.Atan((skill-difficulty+1)*math.Tan(.4*math.Pi))/math.Pi
	luck := 0.
	for _, n := range []int{s.dayOfMonth, s.month} {
		switch n {
		case 17:
			luck += .5
		case 13:
			luck -= .5
		}
	}
	exponent := math.Pow(1.5, luck)
	first, second := math.Pow(s.randomRoll(), exponent), math.Pow(s.randomRoll(), exponent)
	if first <= chance {
		return 0
	}
	if second <= chance {
		return 1
	}
	return 2
}

// Area_Sightings (msim_movement:5348). The caller at 1186 omits the
// optional ByRef distance, so the distance term at 5372 is always zero.
func (s *simulation) walkSightings(ctx context.Context, o executionOrder, r *orderResult, a walkingArea, side float64) error {
	type sighting struct {
		kind, id       int
		en, de         string
		hidden, factor float64
	}
	world := r.actor.worldMap
	objects, err := s.tradeRows(ctx, func(rows *sql.Rows, v *sighting) error {
		return rows.Scan(&v.kind, &v.id, &v.en, &v.de, &v.hidden, &v.factor)
	}, `WITH objects(kind,id,en,de,hidden,factor) AS (
 SELECT 8,id_dungeon,coalesce(ds_dungeon_name,''),coalesce(ds_dungeon_name_german,''),dn_hiddeness,0.4 FROM tkey_dungeon WHERE fi_map=?1 AND fi_x_coord=?2 AND fi_y_coord=?3
 UNION ALL SELECT 13,id_habitation,coalesce(ds_habitation_name,''),coalesce(ds_habitation_name,''),dn_hiddeness,1.25 FROM tkey_habitation WHERE fi_map=?1 AND fi_x_coord=?2 AND fi_y_coord=?3
 UNION ALL SELECT 10,id_estate,coalesce(ds_estate_name,''),coalesce(ds_estate_name,''),1-dn_size,1 FROM tkey_estate WHERE fi_map=?1 AND fi_x_coord=?2 AND fi_y_coord=?3
 ) SELECT * FROM objects ORDER BY CASE kind WHEN 8 THEN 1 WHEN 13 THEN 2 ELSE 3 END,id`, world, a.x, a.y)
	if err != nil {
		return err
	}
	sight := a.sight * max(a.weather, .00001)
	chance := math.Pi * sight * sight / side * (1 + a.scout*.5)
	for _, v := range objects {
		if s.randomRoll() >= v.factor*chance/math.Pow(1+v.hidden, 2) {
			continue
		}
		_, err = s.db.ExecContext(ctx, `INSERT INTO tdta_report_area_sighting(fi_report,fi_area_map,fi_area_x_coord,fi_area_y_coord,id_module_date,
 fi_game_object_sighted_type,id_game_object_sighted,ds_game_object_sighted_name,ds_game_object_sighted_name_german) VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`, r.report, world, a.x, a.y, s.date, v.kind, v.id, v.en, v.de)
		if err != nil {
			return err
		}
		if err = s.actionFeedback(ctx, o, r, "Sighted: "+v.en, "Gesichtet: "+v.de); err != nil {
			return err
		}
	}
	return nil
}
