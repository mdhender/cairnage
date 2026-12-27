// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"fmt"
	"math"
)

// New_Item_Condition (mstd_item_and_possession_list:32) takes Single
// conditions and Double amounts. The independently accumulated inventory
// can differ from old+added by one ulp, enough to break the storage check.
func newItemCondition(old, condition, added, incoming float64) float64 {
	a, b := float64(float32(condition)), float64(float32(incoming))
	if old == 0 && added == 0 {
		return float64(float32((a + b) / 2))
	}
	return float64(float32((old*a + added*b) / (old + added)))
}

// Execute_Economy (msim_day_end:317). The game date stays fixed during
// catch-up. A failed map leaves earlier writes intact but doesn't advance
// the production date. The caller continues with hired payments.
func (s *simulation) executeEconomy(ctx context.Context) error {
	const proc = "msim_day_end: Execute_Economy"
	var last, cycle int
	err := s.db.QueryRowContext(ctx, `SELECT max(dl_last_production_module_date,dl_scenario_date_start-1),dl_production_cycle
	 FROM tkey_Mystic_Realms_game WHERE id_game=?`, s.game).Scan(&last, &cycle)
	if err != nil {
		return err
	}
	maps, err := s.tradeRows(ctx, tradeID, `SELECT id_map FROM tkey_map WHERE fi_game=? ORDER BY id_map`, s.game)
	if err != nil {
		return err
	}
	if len(maps) == 0 {
		return fmt.Errorf("game #%d has no maps", s.game)
	}
	if cycle <= 0 {
		return fmt.Errorf("game #%d has a nonadvancing production cycle", s.game)
	} // #61
	for due := last + cycle; due <= s.date; due += cycle {
		for _, world := range maps {
			s.record(ctx, false, proc, fmt.Sprintf("Starting economic simulation of map #%d for module date %d", world, due))
			if err := s.economyMain(ctx, world, float64(cycle)); err != nil {
				s.record(ctx, true, "msim_economy: Economy_Main", err.Error())
				return fmt.Errorf("economic simulation of map #%d for module date %d failed: %w", world, due, err)
			}
			s.record(ctx, false, proc, fmt.Sprintf("Successful economic simulation of map #%d for module date %d", world, due))
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_game SET dl_last_production_module_date=? WHERE id_game=?`, due, s.game); err != nil {
			return err
		}
	}
	return nil
}

// Economy_Main (msim_economy:1515). Regional failures have a local
// warning exit; a missing region list fails the map itself.
func (s *simulation) economyMain(ctx context.Context, world int, days float64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tkey_habitation AS h SET fi_region=a.fi_region FROM tkey_area a
	 WHERE h.fi_region=0 AND a.fi_map=? AND h.fi_map=a.fi_map AND h.fi_x_coord=a.id_x_coord AND h.fi_y_coord=a.id_y_coord`, world)
	if err != nil {
		return err
	}
	s.chaos = 0
	if err := s.db.QueryRowContext(ctx, `SELECT dn_chaos_level FROM tkey_map JOIN tkey_plane ON id_plane=fi_plane WHERE id_map=?`, world).Scan(&s.chaos); err != nil {
		s.record(ctx, true, "mstd_game_object: Chaos_Level_Of", err.Error())
	}
	type region struct {
		id         int
		wilderness bool
	}
	regions, err := s.tradeRows(ctx, func(rows *sql.Rows, r *region) error { return rows.Scan(&r.id, &r.wilderness) },
		`SELECT id_region,db_wilderness FROM tkey_region WHERE cf_map=? ORDER BY sin(id_region*?),id_region`, world, s.tradeSeed())
	if err != nil {
		return err
	}
	if len(regions) == 0 {
		return fmt.Errorf("no regions present for map #%d", world)
	}
	for _, r := range regions {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Both passes traverse the same habitation order (msim_economy:1666).
		seed := s.tradeSeed()
		err := s.produceTowns(ctx, r.id, world, seed, days)
		if err == nil {
			err = s.produceEstates(ctx, r.id, world, r.wilderness, days)
		}
		if err == nil && !r.wilderness {
			err = s.regionalTrade(ctx, r.id, world, seed, days)
		}
		if err != nil {
			s.record(ctx, true, "msim_economy: Main_Production_and_Regional_Trade", fmt.Sprintf("region #%d: %v", r.id, err))
		}
	}
	if err := s.interregionalTrade(ctx, world, days); err != nil {
		return err
	}
	towns, err := s.tradeRows(ctx, tradeID, `SELECT h.id_habitation FROM tkey_habitation h JOIN tkey_area a
	 ON h.fi_map=a.fi_map AND h.fi_x_coord=a.id_x_coord AND h.fi_y_coord=a.id_y_coord WHERE a.fi_map=? ORDER BY h.id_habitation`, world)
	if err != nil {
		return err
	}
	for _, town := range towns {
		if err := s.updatePrices(ctx, town, days); err != nil {
			s.record(ctx, true, "msim_economy: Habitation_Prices_Update", err.Error())
		}
	}
	return ctx.Err()
}

// Random_Roll (mstd_math:751) after Set_Chaos_Level. Explicit Rnd calls
// such as regional ordering use the unmodified stream instead.
func (s *simulation) randomRoll() float64 {
	if s.chaos < -.999999 {
		return .5
	}
	r := s.random.Float64()
	if s.chaos == 0 || r == .5 {
		return r
	}
	if s.chaos > .999999 {
		return math.Round(r)
	}
	x := 2*r - 1
	exponent := math.Pow(1-math.Abs(s.chaos), math.Copysign(1, s.chaos))
	return .5 + math.Copysign(math.Pow(math.Abs(x), exponent)/2, x)
}
