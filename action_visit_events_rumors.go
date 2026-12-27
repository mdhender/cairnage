// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"math"
	"slices"
	"strconv"
)

type tavernRumor struct {
	id, text, level int
	public, truth   bool
	en, de          string
}

// Get_Regional_Rumors, Filter_Rumors (mstd_rumor_and_story:412,501).
// Unlike the setup report there is no expiry test or known-rumor filter.
func (v *tavernVisit) listen(ctx context.Context, location gameObject, days float64, significance int) error {
	area, err := v.locationOfUntil(ctx, location, gobArea)
	if err != nil {
		return err
	}
	town := 0
	if location.kind == gobHabitation {
		town = location.id
	}
	all, err := v.tradeRows(ctx, func(rows *sql.Rows, r *tavernRumor) error {
		return rows.Scan(&r.id, &r.text, &r.level, &r.public, &r.truth, &r.en, &r.de)
	}, `SELECT id_rumor,fi_rumor_text,fi_significance_level,db_public,db_true,coalesce(ds_significance_name,''),coalesce(ds_significance_name_german,'')
 FROM trel_region_x_rumor JOIN tdta_rumor ON fi_rumor=id_rumor JOIN tfix_rumor_significance_level ON id_significance_level=fi_significance_level
 WHERE dl_arrival_date<=? AND fi_region=coalesce((SELECT nullif(fi_region,0) FROM tkey_habitation WHERE id_habitation=? AND id_habitation>0),
 (SELECT fi_region FROM tkey_area WHERE fi_map=? AND id_x_coord=? AND id_y_coord=?),0) ORDER BY id_rumor`, v.date, town, area.id, area.id2, area.id3)
	if err != nil || len(all) == 0 {
		return err
	}
	var skill, understanding float64
	for _, p := range v.visitors {
		if p.kind == restSoldier {
			for _, id := range []int{40, 2} {
				level, err := v.soldierSkill(ctx, p, area.id, id)
				if err != nil {
					return err
				}
				skill = max(skill, level)
			}
			continue
		}
		x := skillUser{supplyPerson: supplyPerson{simulation: v.simulation, id: p.id}}
		skill = max(skill, x.effective(ctx, 40), x.effective(ctx, 2))
		if x.err != nil {
			return x.err
		}
		// Understand_Others_Level_GOL checks the outer rs.NoMatch, not
		// rs_other.NoMatch. Any known spoken language suffices (#161).
		var level float64
		err := v.db.QueryRowContext(ctx, `SELECT coalesce(max(iif(db_fluent,1,.8)),0) FROM trel_character_x_language
 JOIN tkey_language ON id_language=fi_language JOIN tkey_character ON id_character=fi_character
 WHERE id_language>0 AND fi_character=? AND NOT db_imprisoned AND NOT db_hospitalized AND NOT db_momentarily_forgotten`, p.id).Scan(&level)
		if err != nil {
			return err
		}
		understanding = max(understanding, level)
	}
	if understanding == 0 {
		return nil
	}
	luck := supplyPerson{simulation: v.simulation}
	for _, r := range all {
		if r.level > significance {
			continue
		}
		prob := skill * days * understanding / 6
		if !r.public {
			prob *= .2
		}
		if luck.luck(ctx, false) <= prob {
			v.rumors = append(v.rumors, r)
		}
	}
	return nil
}

// Taverns_Tell_Rumor_Of_List (:2134) and Character_Knows_Rumor
// (mstd_rumor_and_story:306). Existing secrecy and forgotten flags survive.
func (v *tavernVisit) tell(ctx context.Context) error {
	i := v.randomSelect(0, len(v.rumors))
	r := v.rumors[i]
	v.rumors = slices.Delete(v.rumors, i, i+1)
	en, de, _ := v.getText(ctx, r.text)
	truth := "gelogen"
	if r.truth {
		truth = "wahr"
	}
	ids := tavernTypes[v.kind].rumor
	if ids == nil {
		ids = tavernTypes[0].rumor
	}
	if err := v.say(ctx, v.pick(ids), []any{en, r.en, strconv.FormatBool(r.truth)}, []any{de, r.de, truth}); err != nil {
		return err
	}
	base := 3.
	if r.public {
		base = 1
	}
	for _, p := range v.visitors {
		if p.kind != restCharacter {
			continue
		}
		level := min(4, max(0, int(math.RoundToEven(base+v.traitValue(ctx, p.id, 7)-3))))
		_, err := v.db.ExecContext(ctx, `INSERT INTO trel_character_x_rumor(fi_character,fi_rumor,fi_secrecy_level) VALUES(?,?,?) ON CONFLICT(fi_character,fi_rumor) DO NOTHING`, p.id, r.id, level)
		if err != nil {
			return err
		}
	}
	return nil
}
