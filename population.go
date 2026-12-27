// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"math"
)

type populationLocation struct {
	id, position          int
	name                  string
	estate, missingSupply bool
}

// Effects_Of_Supply cases 6 and 7, with both NPC flags false. Snapshot the
// locations, not their populations: arrivals can be affected later today (#45).
func (s *simulation) supplyPopulation(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT 1 AS estate,id_estate AS id,cf_ordering_game_position,'',
		dn_arms IS NULL OR dn_food IS NULL OR dn_luxury_goods IS NULL OR dn_manufactured_goods IS NULL OR dn_raw_materials IS NULL
		FROM tkey_estate WHERE cf_ordering_game=?1
		UNION ALL SELECT 0,id_habitation,cf_ordering_game_position,coalesce(ds_habitation_name,''),0
		FROM tkey_habitation WHERE cf_ordering_game=?1 ORDER BY estate DESC,id`, s.game)
	if err != nil {
		return err
	}
	defer rows.Close()
	var locations []populationLocation
	for rows.Next() {
		var loc populationLocation
		if err := rows.Scan(&loc.estate, &loc.id, &loc.position, &loc.name, &loc.missingSupply); err != nil {
			return err
		}
		locations = append(locations, loc)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	reports := make(map[int]int)
	for _, loc := range locations {
		if s.random.Float64() >= .2 {
			continue
		}
		// Estate reads its five Doubles, but only the habitation Case
		// contains the effects and report code (msim_day_end:2461–2525, #44).
		if loc.estate {
			if loc.missingSupply {
				panic("Effects_Of_Population_Supply_Kernel: invalid use of Null")
			}
			continue
		}
		if err := s.supplyHabitation(ctx, loc, reports); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			panic(err) // Stop, Resume before the warning handler (#54).
		}
	}
	return ctx.Err()
}

func (s *simulation) supplyHabitation(ctx context.Context, loc populationLocation, reports map[int]int) error {
	var arms, food, luxury, manufactured, raw float64
	err := s.db.QueryRowContext(ctx, `SELECT dn_arms,dn_food,dn_luxury_goods,dn_manufactured_goods,dn_raw_materials FROM tkey_market WHERE fi_habitation=?`, loc.id).Scan(&arms, &food, &luxury, &manufactured, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		arms = .5 + .5*s.random.Float64()
		food = .5 + .5*s.random.Float64()
		luxury, manufactured = 0, .5
		raw = .5 + .5*s.random.Float64()
	} else if err != nil {
		return err
	}

	// Militia and infrastructure updates are commented out at 2843–2846.
	// Low luxury only affects nobles; the merchant branch is unreachable.
	var en, de string
	for _, shortage := range []struct {
		level            float64
		text, profession int
	}{{food, 692, 0}, {arms, 691, 5}, {manufactured, 694, -1}, {raw, 695, -1}, {luxury, 696, 9}} {
		if shortage.level >= 1 {
			continue
		}
		if shortage.profession >= 0 {
			if err := s.populationLoss(ctx, loc.id, shortage.profession, shortage.level); err != nil {
				return err
			}
		}
		if loc.position > 0 {
			if shortage.text == 692 {
				shortage.text += int(2 * s.random.Float64())
			}
			a, b := s.populationText(ctx, shortage.text, "1")
			en += " " + a
			de += " " + b
		}
	}
	if en != "" {
		s.populationReport(ctx, loc, reports, en, de)
	}
	return nil
}

func (s *simulation) populationRound(n float64) int {
	f := math.Floor(n)
	if s.random.Float64() < n-f {
		return int(f) + 1
	}
	return int(f)
}

// Each shortage reopens the group recordset and sees the preceding changes.
func (s *simulation) populationLoss(ctx context.Context, town, profession int, level float64) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id_urban_pop_group,fi_people,dn_morale,
		(SELECT coalesce(sum(dl_number_of_individuals),0) FROM trel_urban_pop_subgroup
		 WHERE fi_urban_pop_group=id_urban_pop_group AND (?1=0 OR fi_profession_category=?1))
		FROM tkey_urban_pop_group WHERE fi_habitation=?2 ORDER BY id_urban_pop_group`, profession, town)
	if err != nil {
		return err
	}
	defer rows.Close()
	type group struct {
		id, people, count int
		morale            float64
	}
	var groups []group
	for rows.Next() {
		var g group
		if err := rows.Scan(&g.id, &g.people, &g.morale, &g.count); err != nil {
			return err
		}
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	degrade := func(value, period float64) float64 {
		return value * math.Pow(.5, min(1, 1-level)*5/period)
	}
	moralePeriod, populationPeriod := 360., 120.
	if profession == 0 {
		moralePeriod, populationPeriod = 30, 30
	}
	for _, g := range groups {
		if profession != 9 {
			if _, err := s.db.ExecContext(ctx, `UPDATE tkey_urban_pop_group SET dn_morale=? WHERE id_urban_pop_group=?`, degrade(g.morale, moralePeriod), g.id); err != nil {
				return err
			}
		}
		if g.count > 0 {
			remaining := s.populationRound(degrade(float64(g.count), populationPeriod))
			if err := s.emigratePopulation(ctx, town, g.id, g.people, profession, remaining); err != nil {
				s.record(ctx, true, "msim_day_end: Effects_Of_Population_Supply_Emigration_From_Habitation", err.Error())
			}
		}
	}
	return ctx.Err()
}

func (s *simulation) emigratePopulation(ctx context.Context, town, group, people, profession, remaining int) error {
	rows, err := s.db.QueryContext(ctx, `SELECT fi_profession_category,dl_number_of_individuals FROM trel_urban_pop_subgroup
		WHERE fi_urban_pop_group=?1 AND (?2=0 OR fi_profession_category=?2) ORDER BY fi_profession_category`, group, profession)
	if err != nil {
		return err
	}
	defer rows.Close()
	type subgroup struct{ class, count int }
	var origin []subgroup
	for rows.Next() {
		var sub subgroup
		if err := rows.Scan(&sub.class, &sub.count); err != nil {
			return err
		}
		origin = append(origin, sub)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, sub := range origin {
		loss := sub.count - remaining
		factor := 1.
		if profession == 0 {
			// 2600,2692,2706: food overrides the rounded survivor count
			// and uses 70% twice, even for a tiny shortage (#46).
			factor = .7
			loss = s.populationRound(float64(sub.count) * factor)
		}
		if loss <= 0 {
			continue
		}
		if loss >= sub.count {
			_, err = s.db.ExecContext(ctx, `DELETE FROM trel_urban_pop_subgroup WHERE fi_urban_pop_group=? AND fi_profession_category=?`, group, sub.class)
		} else {
			_, err = s.db.ExecContext(ctx, `UPDATE trel_urban_pop_subgroup SET dl_number_of_individuals=? WHERE fi_urban_pop_group=? AND fi_profession_category=?`, sub.count-loss, group, sub.class)
		}
		if err != nil {
			return err
		}
		if migrants := s.populationRound(float64(loss) * factor); migrants > 0 {
			if err := s.resettlePopulation(ctx, town, people, sub.class, migrants); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *simulation) resettlePopulation(ctx context.Context, town, people, class, count int) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id_urban_pop_group FROM tkey_urban_pop_group WHERE fi_people=? AND fi_habitation<>?
		ORDER BY sin(fi_habitation*?),id_urban_pop_group`, people, town, 1+int(100*s.random.Float64()))
	if err != nil {
		return err
	}
	defer rows.Close()
	var destinations []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return err
		}
		destinations = append(destinations, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := 0; count > 0 && len(destinations) > 0; i++ {
		packet := min(count, int(math.RoundToEven(10*(.5+s.random.Float64()))))
		_, err := s.db.ExecContext(ctx, `INSERT INTO trel_urban_pop_subgroup(fi_urban_pop_group,fi_profession_category,dl_number_of_individuals)
			VALUES(?,?,?) ON CONFLICT(fi_urban_pop_group,fi_profession_category) DO UPDATE SET dl_number_of_individuals=dl_number_of_individuals+excluded.dl_number_of_individuals`, destinations[i%len(destinations)], class, packet)
		if err != nil {
			return err
		}
		count -= packet
	}
	return nil
}
