// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"fmt"
)

// Physical_Location_Of stops before ascending a dungeon, building or town.
// Keep that identity (including dungeon level) separate from its map square.
type recoveryLocation struct {
	world, x, y, town, building, dungeon, level int
}

type recoveryArea struct {
	game, terrain, temperature int
	flux                       float64
	habitation, material       bool
}

func (w *recoveryWorker) location(ctx context.Context, m recoveryMember) recoveryLocation {
	var loc recoveryLocation
	group := m.group
	if !m.soldier {
		query := `SELECT fi_body_map,fi_body_x_coord,fi_body_y_coord,fi_habitation,fi_building,fi_dungeon,fi_dungeon_level,fi_group FROM tkey_character WHERE id_character=?`
		if m.separated {
			query = `SELECT fi_soul_map,fi_soul_x_coord,fi_soul_y_coord,fi_soul_in_habitation,fi_soul_in_building,fi_soul_in_dungeon,fi_soul_in_dungeon_level,fi_soul_in_group FROM tkey_character WHERE id_character=?`
		}
		if err := w.db.QueryRowContext(ctx, query, m.id).Scan(&loc.world, &loc.x, &loc.y, &loc.town, &loc.building, &loc.dungeon, &loc.level, &group); err != nil {
			w.record(ctx, true, "mstd_game_object: Location_Of", err.Error())
			return recoveryLocation{}
		}
	}
	seen := map[int]bool{}
	for group > 0 {
		if seen[group] {
			w.record(ctx, true, "mstd_game_object: Location_Of", "Group containment cycle")
			return recoveryLocation{}
		}
		seen[group] = true
		if err := w.db.QueryRowContext(ctx, `SELECT fi_map,fi_x_coord,fi_y_coord,fi_habitation,fi_building,fi_dungeon,fi_dungeon_level,fi_parent_group FROM tkey_group WHERE id_group=?`, group).Scan(&loc.world, &loc.x, &loc.y, &loc.town, &loc.building, &loc.dungeon, &loc.level, &group); err != nil {
			if err != sql.ErrNoRows {
				w.record(ctx, true, "mstd_game_object: Location_Of", err.Error())
			}
			return recoveryLocation{}
		}
	}
	switch {
	case loc.world > 0:
		return recoveryLocation{world: loc.world, x: loc.x, y: loc.y}
	case loc.town > 0:
		return recoveryLocation{town: loc.town}
	case loc.building > 0:
		return recoveryLocation{building: loc.building}
	case loc.dungeon > 0:
		return recoveryLocation{dungeon: loc.dungeon, level: loc.level}
	}
	return recoveryLocation{}
}

func (w *recoveryWorker) mapLocation(ctx context.Context, loc recoveryLocation) (recoveryLocation, recoveryArea, error) {
	area := recoveryArea{flux: 1}
	var err error
	var estate int
	if loc.dungeon > 0 {
		err = w.db.QueryRowContext(ctx, `SELECT fi_map,fi_x_coord,fi_y_coord,fi_habitation,fi_building,dn_flux_factor FROM tkey_dungeon WHERE id_dungeon=?`, loc.dungeon).Scan(&loc.world, &loc.x, &loc.y, &loc.town, &loc.building, &area.flux)
	}
	if err == nil && loc.world == 0 && loc.town == 0 && loc.building > 0 {
		var factor float64
		err = w.db.QueryRowContext(ctx, `SELECT fi_map,fi_x_coord,fi_y_coord,fi_habitation,fi_estate,dn_flux_factor FROM tkey_building WHERE id_building=?`, loc.building).Scan(&loc.world, &loc.x, &loc.y, &loc.town, &estate, &factor)
		if err == nil {
			area.flux *= factor
		}
	}
	if err == nil && loc.world == 0 {
		switch {
		case loc.town > 0:
			area.habitation = true
			err = w.db.QueryRowContext(ctx, `SELECT fi_map,fi_x_coord,fi_y_coord FROM tkey_habitation WHERE id_habitation=?`, loc.town).Scan(&loc.world, &loc.x, &loc.y)
		case estate > 0:
			err = w.db.QueryRowContext(ctx, `SELECT fi_map,fi_x_coord,fi_y_coord FROM tkey_estate WHERE id_estate=?`, estate).Scan(&loc.world, &loc.x, &loc.y)
		default:
			err = fmt.Errorf("improper game object")
		}
	}
	return loc, area, err
}

func (w *recoveryWorker) loadArea(ctx context.Context, loc recoveryLocation) recoveryArea {
	loc, area, err := w.mapLocation(ctx, loc)
	if err != nil {
		w.record(ctx, true, "mstd_game_object: Local_Flux_Of", err.Error())
		return area
	}
	var material sql.NullBool
	err = w.db.QueryRowContext(ctx, `SELECT fi_game,db_material FROM tkey_map LEFT JOIN tkey_plane ON id_plane=fi_plane WHERE id_map=?`, loc.world).Scan(&area.game, &material)
	if err != nil || !material.Valid {
		w.record(ctx, true, "mstd_terrain_and_area: Area_on_Material_Plane", fmt.Sprintf("Couldn't find a plane for map #%d", loc.world))
	}
	area.material = material.Bool
	var flux float64
	err = w.db.QueryRowContext(ctx, `SELECT a.dn_magic_flux,coalesce(s.fi_temperature,0),CASE WHEN s.fi_season IS NOT NULL THEN a.fi_terrain_type ELSE 0 END
 FROM tkey_area a LEFT JOIN tfix_climate_zone z ON z.id_climate_zone=a.fi_climate_zone
 LEFT JOIN trel_climate_zone_x_season s ON s.fi_climate_zone=z.id_climate_zone AND s.fi_season=?
 WHERE a.fi_map=? AND a.id_x_coord=? AND a.id_y_coord=?`, w.season, loc.world, loc.x, loc.y).Scan(&flux, &area.temperature, &area.terrain)
	if err != nil {
		w.record(ctx, true, "mstd_game_object: Local_Flux_Of", fmt.Sprintf("Area #%d/%d/%d: %v", loc.world, loc.x, loc.y, err))
	} else {
		area.flux *= flux
	}
	return area
}
