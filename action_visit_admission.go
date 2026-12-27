// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"math"
	"slices"
)

// Building_Enter_Building (msim_character_actions_information:5721).
// A tall visitor stays outside. A single oversized possession, even one
// belonging to an excluded visitor, stops the entire party.
func (s *simulation) admitVisitors(ctx context.Context, o executionOrder, r *orderResult, people []restMember, id int, days float64) ([]restMember, float64, float64, error) {
	var name, german, kind, typ string
	var fee, condition float64
	var town, gender, appearance, entry, site int
	var public, closed bool
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_building_name,''),coalesce(ds_building_name_german,''),coalesce(ds_type_name,''),coalesce(ds_type_name_german,''),
 coalesce(fi_name_gender_german,0),coalesce(dn_entry_fee,0),coalesce(dn_condition,0),coalesce(fi_habitation,0),coalesce(fi_appearance_text,0),coalesce(fi_entry_text,0),
 iif(db_special_site,1,2),db_public,NOT db_inhabitated AND dl_workers+dl_craftsmen+dl_other_inhabitants=0
 FROM tkey_building JOIN tfix_building_type ON id_building_type=fi_building_type WHERE id_building=?`, id).Scan(&name, &german, &kind, &typ, &gender, &fee, &condition, &town, &appearance, &entry, &site, &public, &closed)
	if err != nil {
		return nil, 0, 0, err
	}
	say := func(first int, en, de []any) error { return s.chatSay(ctx, r.report, first, 2, en, de) }
	if err := s.chatAdd(ctx, r.report, name+" ("+kind+")", german+" ("+typ+")"); err != nil {
		return nil, 0, 0, err
	}
	switch {
	case condition <= .3*randomVariation(.1, s.random.Float64()):
		return nil, 0, 0, say(2922, []any{name}, []any{german})
	case !public:
		return nil, 0, 0, say(2924, []any{name, kind}, []any{german, typ, gender})
	case closed:
		return nil, 0, 0, say(2926, []any{name, kind}, []any{german, typ, gender})
	}
	var dislike float64
	height := 4.0
	if town > 0 {
		dislike, err = (&tavernVisit{simulation: s, r: r}).townDislike(ctx, town)
		if err != nil {
			return nil, 0, 0, err
		}
		// Habitations_Standard_Inhabitants_Size: include size classes with
		// at least five percent of residents. Empty settlements default to 3.
		err = s.db.QueryRowContext(ctx, `WITH sizes AS (SELECT dn_size,sum(dl_number_of_individuals) n FROM tkey_urban_pop_group
 JOIN trel_urban_pop_subgroup ON id_urban_pop_group=fi_urban_pop_group JOIN tkey_race ON id_race=fi_race WHERE fi_habitation=? GROUP BY dn_size)
 SELECT coalesce(sum(dn_size*n)/sum(n),3) FROM sizes WHERE n>=.05*(SELECT sum(n) FROM sizes)`, town).Scan(&height)
		if err != nil {
			return nil, 0, 0, err
		}
	} else {
		var dominant int
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(fi_dominant_people),0) FROM tkey_area JOIN tkey_region ON id_region=fi_region JOIN tkey_realm ON id_realm=fi_realm WHERE fi_map=? AND id_x_coord=? AND id_y_coord=?`, r.actor.worldMap, r.actor.x, r.actor.y).Scan(&dominant)
		if err != nil {
			return nil, 0, 0, err
		}
		if dominant > 0 {
			var weight float64
			for _, p := range people {
				weight = float64(p.amount)
				var target int
				if p.kind == restCharacter {
					person, _ := s.dislikePerson(ctx, p.id)
					target = person.people
				} else {
					target = s.soldierUnitPeople(ctx, p.id)
				}
				if target > 0 || p.kind == restCharacter {
					dislike += weight * calcDislike(s.dislikePeople(ctx, dominant, target))
				}
			}
			if weight > 0 {
				dislike /= weight
			}
			if r.actor.kind == restGroup {
				dislike = calcDislike(dislike)
			}
			dislike = calcDislike(dislike)
		}
	}
	height *= 1.3
	var visitors []restMember
	var en, de []string
	count := 0
	for _, p := range people {
		var size float64
		var underground bool
		tall := 2936
		query := `SELECT c.dn_size,coalesce(db_go_underground,1) FROM tkey_character c LEFT JOIN tkey_race ON id_race=c.fi_race WHERE id_character=?`
		if p.kind == restSoldier {
			tall = 2938
			query = `SELECT r.dn_size,db_go_underground FROM tkey_soldier_unit JOIN tkey_soldier_type ON id_soldier_type=fi_soldier_type JOIN tkey_race r ON id_race=fi_race WHERE id_soldier_unit=?`
		}
		if err := s.db.QueryRowContext(ctx, query, p.id).Scan(&size, &underground); err != nil {
			return nil, 0, 0, err
		}
		reason := 1
		if size > height {
			if err := say(tall, []any{p.en}, []any{p.de}); err != nil {
				return nil, 0, 0, err
			}
			reason = 2
		}
		if !underground {
			if err := say(2928, []any{p.en, reason}, []any{p.de, reason}); err != nil {
				return nil, 0, 0, err
			}
		}
		if ok, err := s.visitBaggage(ctx, r.report, p, height); err != nil || !ok {
			return nil, 0, 0, err
		}
		if size <= height && underground {
			visitors = append(visitors, p)
			en = append(en, p.en)
			de = append(de, p.de)
			count += p.amount
		}
	}
	if len(visitors) == 0 {
		return nil, 0, 0, say(2934, nil, nil)
	}
	stay, err := s.visitTime(ctx, r, days, fee, .5)
	if err != nil {
		return nil, 0, 0, err
	}
	var e, d string
	if entry > 0 {
		e, d, _ = s.getText(ctx, entry)
	}
	if appearance > 0 {
		a, b, _ := s.getText(ctx, appearance)
		slices.Reverse(en)
		slices.Reverse(de)
		he, er := "he", "er"
		if count > 1 {
			he, er = "they", "sie"
		}
		if err := say(2940, []any{marketJoin(en, "and"), count, a, he, site}, []any{marketJoin(de, "und"), count, b, er, site}); err != nil {
			return nil, 0, 0, err
		}
	}
	s.random.Float64() // picture selection, omitted from text reports
	chance := .5 + math.Atan((dislike-2)/3*math.Tan(1.47*math.Pi))/math.Pi
	if (&supplyPerson{simulation: s}).luck(ctx, true) < chance {
		value := int(dislike*.75 + 1.5)
		return nil, 0, 0, say(2944, []any{value}, []any{value})
	}
	return visitors, stay, dislike, say(2942, []any{e, site}, []any{d, site})
}

func (s *simulation) visitBaggage(ctx context.Context, report int, p restMember, height float64) (bool, error) {
	possessions := `SELECT fi_item,dl_amount+dn_fraction amount FROM trel_character_x_item WHERE fi_character=?`
	if p.kind == restSoldier {
		possessions = `WITH gear AS (SELECT t.* FROM tkey_soldier_unit JOIN tkey_soldier_type t ON id_soldier_type=fi_soldier_type WHERE id_soldier_unit=? AND db_equipped)
 SELECT fi_item,sum(n) amount FROM (SELECT fi_item,dl_amount n FROM gear JOIN trel_soldier_type_x_item_worn ON id_soldier_type=fi_soldier_type
 UNION ALL SELECT fi_clinch_weapon,1 FROM gear UNION ALL SELECT fi_melee_weapon,1 FROM gear UNION ALL SELECT fi_secondary_melee_weapon,1 FROM gear
 UNION ALL SELECT fi_ranged_weapon,1 FROM gear UNION ALL SELECT fi_mount,1 FROM gear) WHERE fi_item>0 GROUP BY fi_item`
	}
	type item struct {
		amount, length, bulk, size float64
		race, gender               int
		en, de                     string
	}
	items, err := s.tradeRows(ctx, func(rows *sql.Rows, i *item) error {
		return rows.Scan(&i.amount, &i.length, &i.bulk, &i.size, &i.race, &i.gender, &i.en, &i.de)
	}, `SELECT amount,coalesce(dn_length,0),coalesce(dn_bulk,0),coalesce(r.dn_size,0),coalesce(fi_enslaved_being_race,0),coalesce(i.fi_name_gender_german,0),
 coalesce(iif(amount>1,ds_plural_name,ds_item_name),''),coalesce(iif(amount>1,ds_plural_name_german,ds_item_name_german),'') FROM (`+possessions+`) JOIN tkey_item i ON id_item=fi_item LEFT JOIN tkey_race r ON id_race=fi_enslaved_being_race ORDER BY id_item`, p.id)
	if err != nil {
		return false, err
	}
	for _, i := range items {
		if i.race != 0 {
			if i.size >= height {
				return false, s.chatSay(ctx, report, 2932, 2, []any{p.en}, []any{p.de})
			}
		} else if max(math.Cbrt(i.amount*i.bulk/1000), i.amount*i.length)/.6 > height {
			if s.random.Float64() < .5 {
				return false, s.chatSay(ctx, report, 2930, 1, []any{p.en, i.en, i.gender}, []any{p.de, i.de, i.gender})
			}
			return false, s.chatSay(ctx, report, 2931, 1, []any{p.en, i.en, "their"}, []any{p.de, i.de, "ihr"})
		}
	}
	return true, nil
}
