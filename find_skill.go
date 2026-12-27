// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"math"
)

type searchSkill struct {
	id     int
	factor float64
}

// Detect_Ability and Multiple_Try_Get_Skill_Experience_by_Doing use
// the same ordered list (msim_find:1160,1726). The site is the target's
// container, so a building in town is an urban target.
func (r searchResult) skills(ctx context.Context) ([]searchSkill, error) {
	if r.targetSpirit {
		return []searchSkill{{37, 1}}, nil
	}
	place, err := r.physicalLocationOf(ctx, r.target, true)
	if err != nil {
		return nil, err
	}
	switch place.kind {
	case gobBuilding:
		return []searchSkill{{40, 1}, {37, .7}, {2, .5}, {11, .4}}, nil
	case gobHabitation:
		return []searchSkill{{40, 1}, {37, .8}, {2, .5}, {32, .4}}, nil
	case gobArea:
		var water bool
		if err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_area JOIN tfix_terrain_type ON id_terrain_type=fi_terrain_type WHERE fi_map=? AND id_x_coord=? AND id_y_coord=? AND fi_terrain_type_category<>1)`, place.id, place.id2, place.id3).Scan(&water); err != nil {
			return nil, err
		}
		if water {
			return []searchSkill{{37, 1}, {7, .7}, {2, .5}, {28, .6}}, nil
		}
	}
	return []searchSkill{{37, 1}, {7, .7}, {2, .5}}, nil
}

func (r searchResult) detection(ctx context.Context) (float64, error) {
	skills, err := r.skills(ctx)
	if err != nil {
		return 0, err
	}
	area, err := r.locationOfUntil(ctx, r.site, gobArea)
	if err != nil {
		return 0, err
	}
	var region int
	if err := r.db.QueryRowContext(ctx, `SELECT coalesce(max(fi_region),0) FROM tkey_area WHERE fi_map=? AND id_x_coord=? AND id_y_coord=?`, area.id, area.id2, area.id3).Scan(&region); err != nil {
		return 0, err
	}
	var sum, count, home float64
	for _, p := range r.people {
		count += float64(p.amount)
		var best float64
		var origin int
		if p.kind == restCharacter {
			x := skillUser{supplyPerson: supplyPerson{simulation: r.simulation, id: p.id}}
			err = r.db.QueryRowContext(ctx, `SELECT coalesce(c.dn_perception,3),coalesce(c.fi_current_equipment,0),iif(c.fi_origin_habitation>0,coalesce(h.fi_region,0),coalesce(c.fi_origin_region,0)) FROM tkey_character c LEFT JOIN tkey_habitation h ON h.id_habitation=c.fi_origin_habitation WHERE id_character=?`, p.id).Scan(&best, &x.equipment, &origin)
			if err != nil {
				return 0, err
			}
			for _, k := range skills {
				best = max(best, k.factor*x.effective(ctx, k.id))
			}
			if x.err != nil {
				return 0, x.err
			}
			best *= attributeEffect(r.traitValue(ctx, p.id, 9))
		} else {
			err = r.db.QueryRowContext(ctx, `SELECT coalesce(r.dn_perception,3),coalesce(h.fi_region,a.fi_region,0) FROM tkey_soldier_unit u JOIN tkey_soldier_type t ON t.id_soldier_type=u.fi_soldier_type JOIN tkey_race r ON r.id_race=t.fi_race
 LEFT JOIN tkey_urban_pop_group b ON b.id_urban_pop_group=u.fi_origin_urban_pop_group AND b.id_urban_pop_group>0 LEFT JOIN tkey_habitation h ON h.id_habitation=b.fi_habitation
 LEFT JOIN tkey_estate e ON e.id_estate=u.fi_origin_rural_pop_group AND e.id_estate>0 LEFT JOIN tkey_area a ON a.fi_map=e.fi_map AND a.id_x_coord=e.fi_x_coord AND a.id_y_coord=e.fi_y_coord WHERE id_soldier_unit=?`, p.id).Scan(&best, &origin)
			if err != nil {
				return 0, err
			}
			for _, k := range skills {
				v, err := r.soldierSkill(ctx, p, area.id, k.id)
				if err != nil {
					return 0, err
				}
				best = max(best, k.factor*v)
			}
		}
		if origin > 0 && region == origin {
			home++
		}
		sum += best
	}
	if count == 0 {
		return 0, nil
	}
	town, err := r.locationOfUntil(ctx, r.target, gobHabitation, gobArea)
	if err != nil {
		return 0, err
	}
	if town.kind == gobHabitation && town != r.target {
		var anarchy bool
		if err := r.db.QueryRowContext(ctx, `SELECT coalesce(fi_government_type,0)=1 FROM tkey_habitation WHERE id_habitation=?`, town.id).Scan(&anarchy); err != nil {
			return 0, err
		}
		if anarchy {
			sum *= .7
		}
	}
	return sum / math.Pow(count, 1.25) * (1 + home/count), nil
}

// Stop at the first actual gain, otherwise try adventuring at 1/25.
func (r searchResult) experience(ctx context.Context) error {
	skills, err := r.skills(ctx)
	if err != nil {
		return err
	}
	skills = append(skills, searchSkill{2, .04})
	for _, p := range r.people {
		if p.kind != restCharacter {
			continue
		}
		for _, k := range skills {
			const points = `SELECT coalesce(max(dd_experience_points),0) FROM trel_character_x_skill WHERE fi_character=? AND fi_skill=?`
			var before, after float64
			if err := r.db.QueryRowContext(ctx, points, p.id, k.id).Scan(&before); err != nil {
				return err
			}
			if err := r.skillExperienceByDoing(ctx, p.id, k.id, r.level, k.factor, 1); err != nil {
				return err
			}
			if err := r.db.QueryRowContext(ctx, points, p.id, k.id).Scan(&after); err != nil {
				return err
			}
			if after > before {
				break
			}
		}
	}
	return nil
}
