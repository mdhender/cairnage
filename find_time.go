// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"math"
)

// Find_Main (msim_find:993–1015). Only searches exceeding ten hours
// are converted to workdays, before weighting the two searching powers.
func (f *search) timeModifier(ctx context.Context, target gameObject, days float64) (float64, error) {
	open, closed, err := f.searchTime(ctx, f.site, target, make(map[gameObject]bool))
	if err != nil {
		return 0, err
	}
	total := open + closed
	if total == 0 {
		return 0, nil
	}
	if total*24 > 10 {
		scale := (total * 24 / 10) / total
		open *= scale
		closed *= scale
		total = open + closed
	}
	// Time_Searching_Modifier (:730). A soldier unit contributes once,
	// regardless of its size. Can_Fly rolls travel speed even indoors.
	var outdoor, indoor float64
	for _, m := range f.people {
		var intelligence float64
		flying := false
		if m.kind == restCharacter {
			err = f.db.QueryRowContext(ctx, `SELECT coalesce(dn_intelligence,3) FROM tkey_character WHERE id_character=?`, m.id).Scan(&intelligence)
			if err == nil {
				flying, err = f.searchFlight(ctx, m)
			}
		} else {
			err = f.db.QueryRowContext(ctx, `SELECT coalesce(r.dn_intelligence,3) FROM tkey_soldier_unit JOIN tkey_soldier_type ON id_soldier_type=fi_soldier_type JOIN tkey_race r ON id_race=fi_race WHERE id_soldier_unit=?`, m.id).Scan(&intelligence)
		}
		if err != nil {
			return 0, err
		}
		power := mentalHandicap(intelligence, 3)
		indoor += power
		if flying {
			power *= 10
		}
		outdoor += power
	}
	modifier := days * (open/total*outdoor + closed/total*indoor) / total
	if modifier > 1 {
		modifier = math.Sqrt(modifier)
	}
	return modifier, nil
}

// Can_Fly (msim_movement). Load_Travel_Data has no soldier-unit case.
// Calculate travel for the individual, even when searching in a group.
func (f *search) searchFlight(ctx context.Context, m restMember) (bool, error) {
	area, err := f.locationOfUntil(ctx, f.site, gobArea)
	if err != nil {
		return false, err
	}
	j := walkJourney{simulation: f.simulation, id: m.id, world: area.id, mode: 2, minSpeed: -14, area: walkingArea{x: area.id2, y: area.id3}}
	var equipment int
	err = f.db.QueryRowContext(ctx, `WITH calendar AS (SELECT sum(di_number_of_days) year FROM tfix_month WHERE id_month>0)
 SELECT c.fi_race,coalesce(r.db_nocturnal,0),coalesce(c.dn_applying_stealth,0),coalesce(c.dn_constitution*1.0/nullif(r.dn_constitution,0),1),
 coalesce(c.fi_current_equipment,0),coalesce(c.dn_strength,0),iif(c.fi_origin_habitation>0,-coalesce(h.fi_region,0),coalesce(c.fi_origin_region,0)),
 coalesce((SELECT di_speed_bonus FROM tdta_character_duty JOIN tfix_duty_type ON id_duty_type=fi_duty_type WHERE fi_character=?1),0),
 coalesce(((?2+dl_scenario_starting_day-2)%year)*12/year+1,0)
 FROM tkey_character c JOIN tkey_race r ON id_race=c.fi_race LEFT JOIN tkey_habitation h ON h.id_habitation=c.fi_origin_habitation
 CROSS JOIN calendar LEFT JOIN tkey_Mystic_Realms_scenario ON id_scenario=?3 WHERE id_character=?1`, m.id, f.date, f.scenario).Scan(&j.race, &j.nocturnal, &j.stealth, &j.conRel, &equipment, &j.strength, &j.home, &j.duty, &j.season)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if j.ableness, err = f.currentAbleness(ctx, m.id, true, true); err != nil {
		return false, err
	}
	if j.hindrance, err = f.currentHindranceFactor(ctx, m.id, equipment); err != nil {
		return false, err
	}
	if reason, _, err := j.loadTransport(ctx, []restMember{m}); err != nil || reason != "" {
		return false, err
	}
	if err = j.loadWalkingArea(ctx, &j.area); errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	speed := j.speed(j.area)
	return speed.total >= -14 && !speed.standstill && speed.flying, nil
}

// Total_Time_Used_For_Searching (:526). Only descend into containers
// that could hold this kind of target, not just the target's ancestors.
func (f *search) searchTime(ctx context.Context, site, target gameObject, path map[gameObject]bool) (float64, float64, error) {
	if site == target {
		return 0, groupFindTime, nil
	}
	locationCycle(path, site)
	defer delete(path, site)
	var open, closed float64
	var children []int
	var err error
	where := "fi_" + findTables[site.kind] + "=?"
	args := []any{site.id}
	// Time_Used_For_Searching (:410). The minimum applies per location,
	// before the contents of that location are added.
	switch site.kind {
	case gobArea:
		children = []int{gobEstate, gobBuilding, gobHabitation, gobDungeon, restGroup}
		where = "fi_map=? AND fi_x_coord=? AND fi_y_coord=?"
		args = []any{site.id, site.id2, site.id3}
		open, err = f.areaSearchTime(ctx, site)
	case gobEstate:
		children = []int{gobBuilding}
		open = groupFindTime
	case gobBuilding:
		children = []int{restGroup, gobDungeon}
		err = f.db.QueryRowContext(ctx, `SELECT coalesce(max(dn_area_of_site*iif(db_public,1,5)),0)/86400.0 FROM tkey_building JOIN tfix_building_type ON id_building_type=fi_building_type WHERE id_building=?`, site.id).Scan(&closed)
	case gobHabitation:
		children = []int{gobDungeon, restGroup, gobBuilding}
		err = f.db.QueryRowContext(ctx, `SELECT coalesce(max(cf_inhabitants),0)/86400.0 FROM tkey_habitation WHERE id_habitation=?`, site.id).Scan(&closed)
	case gobDungeon:
		children = []int{restGroup}
		// The joins deliberately use only the dungeon ID, and COUNT includes false entries.
		var nodes, entries float64
		err = f.db.QueryRowContext(ctx, `SELECT coalesce(sum(dl_nodes),0),count(a.db_entry)+count(b.db_entry)+count(h.db_entry)
 FROM tkey_dungeon_level l LEFT JOIN trel_dungeon_level_x_area a ON a.fi_dungeon=l.fi_dungeon
 LEFT JOIN trel_dungeon_level_x_building b ON b.fi_dungeon=l.fi_dungeon
 LEFT JOIN trel_dungeon_level_x_habitation h ON h.fi_dungeon=l.fi_dungeon
 LEFT JOIN tfix_dungeon_level_type ON id_dungeon_level_type=l.fi_level_type WHERE l.fi_dungeon=?`, site.id).Scan(&nodes, &entries)
		closed = math.Pow(nodes, 1.4) / max(entries, .001) * .004
	case restGroup:
		children = []int{restGroup}
		where = "fi_parent_group=?"
		members, e := f.restMembers(ctx, executor{kind: restGroup, id: site.id})
		if e != nil {
			return 0, 0, e
		}
		for _, m := range members {
			closed += float64(m.amount)
		}
		closed /= 86400
	default:
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	if open == 0 {
		closed = max(closed, groupFindTime)
	}
	person := target.kind == restGroup || target.kind == restCharacter || target.kind == restSoldier
	for _, kind := range children {
		if !f.scope.includes(kind) {
			continue
		}
		switch kind {
		case gobHabitation:
			if target.kind == gobEstate {
				continue
			}
		case gobEstate:
			if target.kind == gobHabitation {
				continue
			}
		case gobBuilding:
			if !person && target.kind != gobDungeon {
				continue
			}
		case gobDungeon, restGroup:
			if !person {
				continue
			}
		}
		table := findTables[kind]
		ids, err := f.tradeRows(ctx, tradeID, `SELECT id_`+table+` FROM tkey_`+table+` WHERE `+where+` ORDER BY 1`, args...)
		if err != nil {
			return 0, 0, err
		}
		for _, id := range ids {
			child := gameObject{kind: kind, id: id}
			how, _, err := f.simple(ctx, child)
			if err != nil {
				return 0, 0, err
			}
			switch how {
			case alreadyFound:
				closed += groupFindTime
			case ordinary, parentKnown:
				a, b, err := f.searchTime(ctx, child, target, path)
				if err != nil {
					return 0, 0, err
				}
				if how == parentKnown {
					a *= .333
					b *= .333
				}
				open += a
				closed += b
			}
		}
	}
	return open, closed, nil
}

// Time_Used_For_Searching (:424–456) uses the fastest able walker,
// not the travel speed of the group. A workday converts m/s to km/day
// with a further division by three for searching.
func (f *search) areaSearchTime(ctx context.Context, area gameObject) (float64, error) {
	var speed float64
	for _, m := range f.people {
		var quickness, ability float64
		if m.kind == restCharacter {
			var equipment int
			if err := f.db.QueryRowContext(ctx, `SELECT dn_quickness,coalesce(fi_current_equipment,0) FROM tkey_character WHERE id_character=?`, m.id).Scan(&quickness, &equipment); err != nil {
				return 0, err
			}
			var err error
			ability, err = f.currentAbleness(ctx, m.id, false, true)
			if err != nil {
				return 0, err
			}
			hindrance, err := f.currentHindranceFactor(ctx, m.id, equipment)
			if err != nil {
				return 0, err
			}
			encumbrance, err := f.forageEncumbrance(ctx, m.id, equipment)
			if err != nil {
				return 0, err
			}
			ability *= hindrance * encumbrance
		} else {
			var intelligence, health, mutation float64
			var physical bool
			err := f.db.QueryRowContext(ctx, `SELECT r.dn_quickness,r.dn_intelligence,u.dn_unwounded,coalesce(x.dn_intelligence_factor,1),
 NOT (t.db_separated_soul AND NOT u.db_soul_materializing) AND EXISTS(SELECT 1 FROM tkey_map JOIN tkey_plane ON id_plane=fi_plane WHERE id_map=? AND db_material)
 FROM tkey_soldier_unit u JOIN tkey_soldier_type t ON id_soldier_type=u.fi_soldier_type JOIN tkey_race r ON id_race=t.fi_race
 LEFT JOIN tkey_mutation x ON x.id_mutation=t.fi_mutation AND x.id_mutation<>0 WHERE id_soldier_unit=?`, area.id, m.id).Scan(&quickness, &intelligence, &health, &mutation, &physical)
			if err != nil {
				return 0, err
			}
			ability = math.Sqrt(m.fresh) * health
			if physical {
				factors, err := f.tradeRows(ctx, func(r *sql.Rows, v *float64) error { return r.Scan(v) }, `SELECT dn_intelligence_factor FROM trel_soldier_unit_x_ailment JOIN tfix_ailment ON id_ailment=fi_ailment WHERE fi_soldier_unit=? AND NOT db_momentarily_ineffective`, m.id)
				if err != nil {
					return 0, err
				}
				for _, factor := range factors {
					mutation *= factor
				}
				ability *= mentalHandicap(float64(float32(intelligence*mutation)), intelligence)
			}
		}
		speed = max(speed, math.Sqrt(quickness*ability))
	}
	var side, sight, weather float64
	err := f.db.QueryRowContext(ctx, `SELECT coalesce(dn_area_size,0),dn_sight_range,dn_current_weather FROM tkey_area JOIN tkey_map ON id_map=fi_map JOIN tfix_terrain_type ON id_terrain_type=fi_terrain_type WHERE fi_map=? AND id_x_coord=? AND id_y_coord=?`, area.id, area.id2, area.id3).Scan(&side, &sight, &weather)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	distance := math.Sqrt(math.Pi*sight*sight*max(weather, .0001)) * speed * 12
	if distance == 0 { // The local error handler leaves the preceding assignment intact.
		return side * side, nil
	}
	return side * side / distance, nil
}
