// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"cmp"
	"context"
	"database/sql"
	"math"
	"slices"
)

// Hiddeness_Of (msim_find:1225). A subgroup inherits its parent's
// concealment even if the subgroup itself is only a cache.
func (f *search) hiddenness(ctx context.Context, target gameObject) (float64, error) {
	seen := map[gameObject]bool{}
	best := math.Inf(-1)
	for {
		locationCycle(seen, target)
		people, err := f.restMembers(ctx, executor{kind: target.kind, id: target.id})
		if err != nil {
			return 0, err
		}
		var parent, leader, count int
		var applied, level float64
		for _, p := range people {
			count += p.amount
		}
		switch target.kind {
		case restGroup:
			err = f.db.QueryRowContext(ctx, `SELECT coalesce(g.fi_parent_group,0),coalesce(g.fi_leading_character,0),
 max(coalesce(g.dn_applying_stealth,0),coalesce(p.dn_applying_stealth,0)),coalesce(g.dn_hiddeness_as_cache,0)
 FROM tkey_group g LEFT JOIN tkey_group p ON p.id_group=g.fi_parent_group AND p.id_group>0 WHERE g.id_group=?`, target.id).Scan(&parent, &leader, &applied, &level)
		case restCharacter:
			leader = target.id
			err = f.db.QueryRowContext(ctx, `SELECT coalesce(dn_applying_stealth,0) FROM tkey_character WHERE id_character=?`, target.id).Scan(&applied)
		case restSoldier:
			err = f.db.QueryRowContext(ctx, `SELECT coalesce(dn_applying_stealth,0) FROM tkey_soldier_unit LEFT JOIN tkey_group ON id_group=fi_group WHERE id_soldier_unit=?`, target.id).Scan(&applied)
		}
		if err != nil {
			return 0, err
		}
		if count > 0 || target.kind != restGroup {
			level, err = f.hiddenPeople(ctx, people, leader, applied, float64(count))
			if err != nil {
				return 0, err
			}
		}
		best = max(best, float64(float32(level)))
		if parent <= 0 {
			return best, nil
		}
		target = gameObject{kind: restGroup, id: parent}
	}
}

// Cvt_GObject_to_Person_List and Choose_Leader (mstd_game_object_list).
// Move the leader to the front before applying the shared stealth value.
func (f *search) hidingLeader(ctx context.Context, people []restMember, leader int) (int, error) {
	for i, p := range people {
		if p.kind == restCharacter && p.id == leader && leader > 0 {
			return i, nil
		}
	}
	chosen := -1
	var incumbent skillUser
	var incumbentAuthority, charisma float64
	for i, p := range people {
		if p.kind != restCharacter {
			continue
		}
		var imprisoned bool
		var authority, charm float64
		x := skillUser{supplyPerson: supplyPerson{simulation: f.simulation, id: p.id}}
		err := f.db.QueryRowContext(ctx, `SELECT db_imprisoned,coalesce(cf_authority,0),coalesce(dn_charisma,0),coalesce(fi_current_equipment,0) FROM tkey_character WHERE id_character=?`, p.id).Scan(&imprisoned, &authority, &charm, &x.equipment)
		if err != nil {
			return -1, err
		}
		eligible := !imprisoned && !p.hospital && !p.slave
		// The first eligible character wins without a skill check. Later
		// comparisons retest both candidates (tools can break on use).
		better := eligible
		if chosen >= 0 {
			value := 0.
			if eligible {
				value = x.effective(ctx, 18) + .1*authority
				if x.err != nil {
					return -1, x.err
				}
			}
			score := incumbent.effective(ctx, 18) + .1*incumbentAuthority
			if incumbent.err != nil {
				return -1, incumbent.err
			}
			if score <= 0 && value <= 0 {
				chosen = -1
				continue
			}
			better = value > score
			if min(value, score) > 0 && math.Abs(value-score) < .25 {
				better = charm > charisma
				if math.Abs(charm-charisma) < .25 {
					better = f.random.Float64() < .5
				}
			}
		}
		if better {
			chosen, incumbent, incumbentAuthority, charisma = i, x, authority, charm
		}
	}
	return chosen, nil
}

// Hiddeness_Of_GOL (msim_find:1487). A unit contributes once to the
// sum, but each soldier counts in the divisor. The VBA reuses pol for
// unequipped soldiers and carries v_applying_stealth between members.
func (f *search) hiddenPeople(ctx context.Context, people []restMember, leader int, applied, count float64) (float64, error) {
	if len(people) == 0 {
		return 0, nil
	}
	index, err := f.hidingLeader(ctx, people, leader)
	if err != nil {
		return 0, err
	}
	if index > 0 {
		people[0], people[index] = people[index], people[0]
	}
	last := people[len(people)-1]
	town, err := f.locationOfUntil(ctx, gameObject{kind: last.kind, id: last.id}, gobHabitation, gobArea)
	if err != nil {
		return 0, err
	}
	var inhabitants, monsters, total, highest, tactics float64
	var government, equipment int
	if town.kind == gobHabitation {
		err = f.db.QueryRowContext(ctx, `SELECT coalesce(cf_inhabitants,0),coalesce(fi_government_type,0) FROM tkey_habitation WHERE id_habitation=?`, town.id).Scan(&inhabitants, &government)
		if err != nil {
			return 0, err
		}
	}
	var possessions []hidingItem
	for i, p := range people {
		g := gameObject{kind: p.kind, id: p.id}
		m := recoveryMember{id: p.id, soldier: p.kind == restSoldier}
		var size, single float64
		var equipped, incognito bool
		if m.soldier {
			err = f.db.QueryRowContext(ctx, `SELECT db_prisoners,db_equipped,coalesce(t.fi_race,0),coalesce(t.fi_mutation,0),coalesce(r.dn_size,3),u.fi_soldier_type
 FROM tkey_soldier_unit u LEFT JOIN tkey_soldier_type t ON t.id_soldier_type=u.fi_soldier_type LEFT JOIN tkey_race r ON r.id_race=t.fi_race WHERE id_soldier_unit=?`, p.id).Scan(&m.prisoner, &equipped, &m.race, &m.mutation, &size, &m.travel)
		} else {
			err = f.db.QueryRowContext(ctx, `SELECT db_imprisoned,db_traveling_incognito,coalesce(fi_race,0),coalesce(dn_size,3),coalesce(fi_current_equipment,0),coalesce(fi_travel_equipment,0) FROM tkey_character WHERE id_character=?`, p.id).Scan(&m.prisoner, &incognito, &m.race, &size, &m.equipment, &m.travel)
		}
		if err != nil {
			return 0, err
		}
		if i == 0 {
			equipment = m.equipment
		}
		if town.kind == gobHabitation && government != 1 {
			var weight float64
			err = f.db.QueryRowContext(ctx, `SELECT coalesce(max(CASE WHEN db_monster_type AND ?>=1.5 THEN 1 WHEN NOT EXISTS(SELECT 1 FROM tkey_urban_pop_group WHERE fi_habitation=? AND fi_race=id_race) THEN 0.5 ELSE 0 END),0) FROM tkey_race WHERE id_race=?`, size, town.id, m.race).Scan(&weight)
			if err != nil {
				return 0, err
			}
			monsters += weight * float64(p.amount)
		}
		if m.prisoner {
			continue
		}
		area, err := f.locationOfUntil(ctx, g, gobArea)
		if err != nil {
			return 0, err
		}
		if m.soldier {
			level, err := f.soldierSkill(ctx, p, area.id, 42)
			if err != nil {
				return 0, err
			}
			single = applied * level
		} else {
			at, err := f.locationOf(ctx, g)
			if err != nil {
				return 0, err
			}
			if at.kind == restGroup {
				m.group = at.id
				err = f.db.QueryRowContext(ctx, `SELECT max(?,coalesce(g.dn_applying_stealth,0),coalesce(p.dn_applying_stealth,0)) FROM tkey_group g LEFT JOIN tkey_group p ON p.id_group=g.fi_parent_group AND p.id_group>0 WHERE g.id_group=?`, applied, at.id).Scan(&applied)
				if err != nil {
					return 0, err
				}
			}
			place, err := f.locationOfUntil(ctx, g, gobDungeon, gobHabitation, gobArea)
			if err != nil {
				return 0, err
			}
			a := .75
			if place.kind == gobDungeon {
				a = .9
			} else if place.kind == gobHabitation {
				a = .5
			}
			x := skillUser{supplyPerson: supplyPerson{simulation: f.simulation, id: p.id}, equipment: m.equipment}
			stealth := x.effective(ctx, 42)
			secondary := max(stealth, .7*x.effective(ctx, 32), .3*x.effective(ctx, 30), .4*x.effective(ctx, 2))
			if x.err != nil {
				return 0, x.err
			}
			single = a * applied * stealth
			if incognito {
				single += (1 - a) * secondary
			}
		}
		factor, err := f.hidingFactors(ctx, g, &m, area)
		if err != nil {
			return 0, err
		}
		single *= factor
		if !m.soldier || equipped {
			worn := `SELECT fi_item,dl_amount,0 FROM trel_equipment_x_item_worn WHERE fi_equipment=?`
			if m.soldier {
				worn = `SELECT fi_item,dl_amount,0 FROM trel_soldier_type_x_item_worn WHERE fi_soldier_type=?`
			}
			armor, err := f.hidingItems(ctx, worn, m.travel)
			if err != nil {
				return 0, err
			}
			for _, item := range armor {
				single *= math.Pow(item.hide, item.zone)
			}
			if m.soldier {
				possessions = armor
			} else {
				possessions, err = f.hidingPossessions(ctx, m.id, m.group)
				if err != nil {
					return 0, err
				}
			}
		}
		single += f.hidingPenalty(possessions, size)
		total += single
		highest = max(highest, single)
	}
	if index >= 0 {
		x := skillUser{supplyPerson: supplyPerson{simulation: f.simulation, id: people[0].id}, equipment: equipment}
		tactics = x.effective(ctx, 43)
		if x.err != nil {
			return 0, x.err
		}
	}
	n := max(1, count)
	level := (total/n + highest) * .5 / math.Pow(n, 1/(4+2*tactics))
	if town.kind == gobHabitation {
		minority := max(1, inhabitants*randomVariation(.2, f.randomRoll())*.01)
		if count > minority {
			level *= math.Sqrt(count / minority)
		}
		if government != 1 && count > 0 {
			level *= 1 - .5*monsters/count
		}
	}
	return level, nil
}

// Get_Special_Ability_Hiding_Bonus (:1310) and the open terrain modifier.
func (f *search) hidingFactors(ctx context.Context, g gameObject, m *recoveryMember, area gameObject) (float64, error) {
	physical, err := f.physicalLocationOf(ctx, g, false)
	if err != nil {
		return 0, err
	}
	var flux, timber, terrain float64
	err = f.db.QueryRowContext(ctx, `SELECT coalesce(max(dn_magic_flux),0),coalesce(max(dd_timber),0),coalesce(max(dn_hide_factor),1) FROM tkey_area LEFT JOIN tfix_terrain_type ON id_terrain_type=fi_terrain_type WHERE fi_map=? AND id_x_coord=? AND id_y_coord=?`, area.id, area.id2, area.id3).Scan(&flux, &timber, &terrain)
	if err != nil {
		return 0, err
	}
	type bonus struct {
		id     int
		factor float64
	}
	bonuses, err := f.tradeRows(ctx, func(rows *sql.Rows, b *bonus) error { return rows.Scan(&b.id, &b.factor) }, `SELECT id_special_ability,dn_hide_factor FROM tfix_special_ability WHERE id_special_ability=7 OR (dn_hide_factor<>1 AND (? OR EXISTS(SELECT 1 FROM trel_character_x_special_ability WHERE fi_character=? AND fi_special_ability=id_special_ability))) ORDER BY id_special_ability<>7,id_special_ability`, m.soldier, m.id)
	if err != nil {
		return 0, err
	}
	factor := 1.
	for _, b := range bonuses {
		if !f.hasSpecialAbility(ctx, m, b.id, flux) {
			continue
		}
		if b.id != 7 {
			factor *= b.factor
		} else if physical.kind == gobArea && timber >= .75*randomVariation(.1, f.random.Float64()) {
			factor *= 1.5
		}
	}
	if physical.kind == gobArea {
		factor *= terrain
	}
	return factor, nil
}

type hidingItem struct {
	id                               int
	amount, length, bulk, hide, zone float64
	animal                           bool
}

func (f *search) hidingItems(ctx context.Context, query string, id int) ([]hidingItem, error) {
	return f.tradeRows(ctx, func(rows *sql.Rows, it *hidingItem) error {
		return rows.Scan(&it.id, &it.amount, &it.length, &it.bulk, &it.animal, &it.hide, &it.zone)
	}, `WITH items(item,n,fraction) AS (`+query+`)
 SELECT item,iif(n=0 AND fraction<.1,fraction,round(n+fraction,6)),dn_length,dn_bulk,db_animal OR coalesce(fi_enslaved_being_race,0)>0,coalesce(a.dn_hide_factor,1),coalesce(z.dn_area,0)
 FROM items JOIN tkey_item ON id_item=item LEFT JOIN tfix_armor_type a ON id_armor_type=fi_armor_hindrance_type LEFT JOIN tfix_body_zone z ON id_body_zone=fi_body_zone WHERE item>0 ORDER BY item`, id)
}

// TOP Int(100 / Group_Size(..., , False)) PERCENT ordered by Sin (:1557).
func (f *search) hidingPossessions(ctx context.Context, id, group int) ([]hidingItem, error) {
	var shared []hidingItem
	if group > 0 {
		var n int
		err := f.db.QueryRowContext(ctx, `SELECT count(*) FROM tkey_character JOIN tkey_group ON id_group=fi_soul_in_group WHERE id_group=?1 OR fi_parent_group=?1`, group).Scan(&n)
		if err != nil {
			return nil, err
		}
		seed := f.randomSelect(1, 100)
		shared, err = f.hidingItems(ctx, `SELECT fi_item,dl_amount,dn_fraction FROM trel_group_x_item WHERE fi_group=?`, group)
		if err != nil {
			return nil, err
		}
		slices.SortFunc(shared, func(a, b hidingItem) int {
			return cmp.Compare(math.Sin(float64(seed*a.id)), math.Sin(float64(seed*b.id)))
		})
		shared = shared[:(len(shared)*(100/max(1, n))+99)/100]
	}
	owned, err := f.hidingItems(ctx, `SELECT fi_item,dl_amount,dn_fraction FROM trel_character_x_item WHERE fi_character=?`, id)
	return append(owned, shared...), err
}

// Get_Possessions_Hiding_Bonus (:1383). Items occupy volume, animals and
// enslaved beings contribute their length instead.
func (f *search) hidingPenalty(items []hidingItem, size float64) float64 {
	if len(items) == 0 {
		return 0
	}
	var volume, animals float64
	for _, item := range items {
		bulk, length := .001*item.bulk, .5*item.length
		if item.animal {
			animals += max(math.Cbrt(bulk), length) * item.amount
		} else {
			volume += max(bulk, length*length*length) * item.amount
		}
	}
	if volume <= .5*randomVariation(.1, f.random.Float64()) {
		volume = 0
	}
	if animals <= randomVariation(.3, f.random.Float64()) {
		animals = 0
	}
	meters := .6 * size
	if meters == 0 {
		return 0
	}
	return -volume/(meters*meters*meters) - animals/meters
}
