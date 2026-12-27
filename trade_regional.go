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

// Main_Production_and_Regional_Trade, habitations part 2. The caller skips
// wilderness. Under_Siege (msim_military:47) always returns False.
func (s *simulation) regionalTrade(ctx context.Context, region, world, seed int, days float64) error {
	type town struct{ id, residence int }
	towns, err := s.tradeRows(ctx, func(rows *sql.Rows, t *town) error { return rows.Scan(&t.id, &t.residence) }, `
 SELECT id_habitation,coalesce(fi_ruler_residence,0) FROM tkey_habitation JOIN tkey_market ON fi_habitation=id_habitation
 WHERE fi_map=? AND fi_region=? ORDER BY sin(id_habitation*?),id_habitation`, world, region, seed)
	if err != nil {
		return err
	}
	r := &estateRegion{simulation: s, region: region, world: world, days: days, items: make(map[int]*estateItem)}
	for _, t := range towns {
		market, err := s.tradeMarket(ctx, t.id, days)
		if err != nil {
			return err
		}
		if market.people <= 0 {
			continue
		}
		if err := s.tradeTown(ctx, t.id, region, days, market); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.record(ctx, true, "msim_economy: Habitation_Regional_Trade", err.Error())
		}
		if t.residence > 0 {
			residence := estate{estateRegion: r, residence: t.residence}
			if err := residence.estateResidence(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

// Habitation_Regional_Trade (2264). Both item lists are snapshots, with
// the second opened only after the sales have changed stock.
func (s *simulation) tradeTown(ctx context.Context, id, region int, days float64, market tradeMarket) error {
	m, items, err := s.tradeSupply(ctx, id, days)
	if err != nil {
		return err
	}
	credit := s.tradeCredit(market, days)
	cash := market.account + credit
	shuffle := func(items []townItem) {
		seed := float64(s.tradeSeed())
		slices.SortFunc(items, func(a, b townItem) int {
			return cmp.Compare(math.Sin(float64(a.id)*seed), math.Sin(float64(b.id)*seed))
		})
	}
	shuffle(items)
	for _, i := range items {
		surplus := i.stored - i.consumption*days
		if surplus <= 0 || i.average(m.supply, true) <= 1.2*(.9+.2*s.random.Float64()) || i.category < 0 {
			continue
		}
		c := i.category
		initial := min(surplus, (m.supply[c]-1)*m.need[c]/i.value[c])
		if initial <= 0 {
			continue
		}
		remaining := initial
		targets, err := s.tradeRows(ctx, tradeID, `SELECT fi_market FROM trel_market_x_item JOIN tkey_habitation ON id_habitation=fi_market
 JOIN tkey_market ON fi_habitation=fi_market WHERE fi_item=? AND fi_region=? AND fi_market<>? ORDER BY dd_sale_price DESC,fi_market`, i.id, region, id)
		if err != nil {
			return err
		}
		sell := func(target int, missing bool) {
			minimum := i.price * .5 * s.tradeVariation(.25)
			sold, earned, err := s.tradeSell(ctx, target, i, remaining, minimum, days, missing)
			if err != nil {
				s.record(ctx, true, "msim_economy: Sell_Kernel", err.Error())
			}
			remaining -= sold
			cash += earned
			m.tradeChange(i, -townRound(sold), days)
		}
		for _, target := range targets {
			sell(target, false)
		}
		// Random_Integer(1,100,Rnd) has reversed arguments: the first
		// parameter is the roll, and the last converts to a Long.
		seed := 1 + int(math.RoundToEven(s.random.Float64()))
		missing, err := s.tradeRows(ctx, tradeID, `SELECT fi_habitation FROM tkey_market JOIN tkey_habitation ON id_habitation=fi_habitation
 WHERE fi_region=? AND fi_habitation<>? AND NOT EXISTS(SELECT 1 FROM trel_market_x_item WHERE fi_market=fi_habitation AND fi_item=?)
 ORDER BY sin(fi_habitation*?),fi_habitation`, region, id, i.id, seed)
		if err != nil {
			return err
		}
		for _, target := range missing {
			sell(target, true)
		}
		// #47: Sell_Item decrements the offered amount, not its countdown.
		// Negating the difference therefore ADDS sales back to the seller.
		if err := s.tradeAdd(ctx, id, i.id, -townRound(remaining-initial)); err != nil {
			return err
		}
	}
	items, err = s.townItems(ctx, id)
	if err != nil {
		return err
	}
	shuffle(items)
	for _, i := range items {
		need := i.consumption*days - i.stored
		if need <= 0 || cash <= 0 {
			continue
		}
		type offer struct {
			market  int
			surplus float64
		}
		offers, err := s.tradeRows(ctx, func(rows *sql.Rows, o *offer) error { return rows.Scan(&o.market, &o.surplus) }, `
 SELECT fi_market,dd_amount_stored-dd_consumption FROM trel_market_x_item JOIN tkey_habitation ON id_habitation=fi_market
 JOIN tkey_market ON fi_habitation=fi_market WHERE fi_item=? AND fi_region=? AND fi_market<>? ORDER BY dd_buy_price,fi_market`, i.id, region, id)
		if err != nil {
			return err
		}
		for _, o := range offers {
			if cash <= 0 {
				break
			}
			if o.surplus <= 0 {
				continue
			}
			ceiling := i.price * 3 * s.tradeVariation(.333)
			// #47: Buy_Kernel receives literal 1, not n_item_condition. The
			// caller multiplies the purchase by its unchanged zero local, so
			// neither need nor the buyer's stock changes, even after payment.
			if _, _, _, err := s.tradeBuy(ctx, o.market, i.id, min(need, o.surplus), 0, ceiling, days, &cash, true); err != nil {
				s.record(ctx, true, "msim_economy: Buy_Kernel", err.Error())
			}
		}
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_market SET dd_trade_account=? WHERE fi_habitation=?`, cash-credit, id)
	return err
}
