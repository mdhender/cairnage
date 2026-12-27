// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
	"math"
)

// Habitation_Prices_Update (4758) uses the stock remaining after trade,
// not the supply levels saved before production.
func (s *simulation) updatePrices(ctx context.Context, town int, days float64) error {
	m, items, err := s.tradeSupply(ctx, town, days)
	if err != nil || m.population <= 0 {
		return err
	}
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_market WHERE fi_habitation=?)`, town).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		s.record(ctx, true, "msim_economy: Habitation_Prices_Update", fmt.Sprintf("Could not find market for habitation #%d", town))
		return nil
	}
	for _, i := range items {
		if i.money {
			continue
		}
		sale := s.tradePrice(ctx, &m, i, 0)
		factor := tradeFactor(i.average(m.supply, false), sale)
		if sale <= -1 {
			s.record(ctx, true, "msim_economy: FF_Pricefactor", "Invalid logarithm")
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE trel_market_x_item SET dd_sale_price=?,dd_buy_price=? WHERE fi_market=? AND fi_item=?`, sale, sale*factor, town, i.id); err != nil {
			s.record(ctx, true, "msim_economy: Habitation_Prices_Update", err.Error())
			return ctx.Err()
		}
	}
	return nil
}

// Get_Sell_Price (4452), FF_Sell_Price_Segmented (851). The low stock
// limit corresponds to the maximum price and vice versa.
func (i townItem) sellPrice(average, days float64) float64 {
	standard := i.price * i.local * .8
	curve := func(x float64) float64 { return i.a*x*x + i.b*x + i.c + i.d*standard/math.Pow(x, i.e) }
	demand := i.consumption * days
	if demand <= 0 {
		return curve(average)
	}
	ratio := i.stored / demand
	if i.low >= i.high || i.high <= 0 {
		return curve(ratio)
	}
	ceiling := standard * i.maxFactor
	x := ratio
	simple := i.a == 0 && i.b == 0 && i.c == 0
	if simple {
		if ratio < i.low {
			return max(0, ceiling+i.low-ratio)
		}
		if ratio < 1 {
			if i.e == 0 {
				return math.NaN()
			}
			root := math.Pow(i.d, 1/i.e)
			offset := (i.d*standard/ceiling - root*i.low) / (1 - i.low)
			x = (root-offset)*ratio + offset
		}
	}
	sale := curve(x)
	if math.IsInf(sale, 0) || math.IsNaN(sale) {
		return sale
	}
	if ratio < i.low {
		sale = min(sale, ceiling+i.low-ratio)
	} else if ratio > i.high {
		sale = min(sale, standard*i.minFactor)
	}
	return max(0, sale)
}
