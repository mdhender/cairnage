// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"fmt"
	"math"
)

type tradeRoute struct {
	id, seller, buyer    int
	volume, loaded, trip float64
	sea, departing       bool
}

// Trade_Route_Order_New_Shipment. Reload the route for every order: earlier
// goods may already have consumed space or set both journey dates.
func (s *simulation) tradeOrder(ctx context.Context, id, item, pass int, days float64, cash, remaining *float64) error {
	r := tradeRoute{id: id}
	var offer, weight, ceiling float64
	err := s.db.QueryRowContext(ctx, `SELECT fi_exporting_habitation,fi_importing_habitation,dn_trade_volume_max,dn_standard_trip_time,
 db_sea_transport,db_departing_today,(SELECT coalesce(sum(dn_current_trade_amount),0) FROM trel_trade_route_x_item WHERE fi_trade_route=id_trade_route),
 e.dd_amount_stored-e.dd_consumption,dn_weight,i.dd_sale_price FROM tkey_trade_route
 JOIN trel_market_x_item e ON e.fi_market=fi_exporting_habitation JOIN tkey_item ON id_item=e.fi_item
 JOIN trel_market_x_item i ON i.fi_market=fi_importing_habitation AND i.fi_item=e.fi_item WHERE id_trade_route=? AND e.fi_item=?`, id, item).
		Scan(&r.seller, &r.buyer, &r.volume, &r.trip, &r.sea, &r.departing, &r.loaded, &offer, &weight, &ceiling)
	if err != nil {
		return err
	}
	amount := min(*remaining, offer, (r.volume-r.loaded)/weight)
	if amount <= 0 {
		return nil
	}
	cargo, err := s.tradeVolume(ctx, r, item, amount, pass)
	if err != nil || len(cargo) == 0 {
		return err
	}
	saved := *cash
	for i, c := range cargo {
		var floor float64
		if err := s.db.QueryRowContext(ctx, `SELECT max(dd_buy_price*(1+coalesce(dn_activation_profit,0)),dn_price)
 FROM trel_market_x_item m JOIN tkey_item ON id_item=m.fi_item LEFT JOIN trel_trade_route_x_item t ON t.fi_item=m.fi_item AND fi_trade_route=?
 WHERE fi_market=? AND m.fi_item=?`, id, r.seller, c.item).Scan(&floor); err != nil {
			return err
		}
		// Even filler goods use the original requested item's ceiling (#49).
		if floor > ceiling {
			cargo[i].amount = 0
			continue
		}
		s.record(ctx, false, "msim_economy: Trade_Route_Order_New_Shipment", fmt.Sprintf("Should be buying %g of item #%d from habitation #%d for habitation #%d at %g shillings", c.amount, c.item, r.seller, r.buyer, floor))
		bought, spent, condition, err := s.tradeBuy(ctx, r.seller, c.item, c.amount, floor, ceiling, days, cash, false)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.record(ctx, true, "msim_economy: Buy_Kernel", err.Error())
		}
		bought *= min(1, condition)
		if c.item == item {
			if bought <= 0 {
				*cash = saved
				return nil
			}
			*remaining -= bought
		}
		cargo[i].amount = bought
		if bought > 0 {
			cargo[i].price = spent / bought
		}
	}
	cost, variation := 8.0, 8.0 // Land uses cost/day, not the land variation constant (#49).
	if r.sea {
		cost, variation = 5, 1.5
	}
	ordered := false
	for _, c := range cargo {
		if c.amount <= 0 {
			continue
		}
		// The original replaces rather than increments a previously loaded amount.
		res, err := s.db.ExecContext(ctx, `UPDATE trel_trade_route_x_item SET dn_current_trade_amount=?,dn_buy_price=? WHERE fi_trade_route=? AND fi_item=?`, c.amount, c.price, id, c.item)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			margin := math.RoundToEven((.05+r.trip*cost/(r.volume*.2*.5))*1000) / 1000
			if _, err := s.db.ExecContext(ctx, `INSERT INTO trel_trade_route_x_item(fi_trade_route,fi_item,dn_activation_profit,dn_current_trade_amount,dn_buy_price,di_priority)
 SELECT ?,?,?,?,?,coalesce(max(di_priority),0)+1 FROM trel_trade_route_x_item WHERE fi_trade_route=?`, id, c.item, margin, c.amount, c.price, id); err != nil {
				return err
			}
		}
		ordered = true
	}
	if ordered && !r.departing {
		leg := func() int { return int(math.Floor(r.trip*s.tradeVariation(variation))) + 1 }
		arrival := s.date + leg()
		_, err = s.db.ExecContext(ctx, `UPDATE tkey_trade_route SET dl_arrival_day=?,dl_departure_day=?,db_departing_today=1 WHERE id_trade_route=?`, arrival, arrival+leg(), id)
	}
	return err
}

// Trade_Route_Volume_OK counts previously loaded units, but doesn't subtract
// the requested cargo's weight from the minimum to be filled (#49).
func (s *simulation) tradeVolume(ctx context.Context, r tradeRoute, item int, amount float64, pass int) ([]tradeCargo, error) {
	cargo := []tradeCargo{{item: item, amount: amount}}
	minimum := .2 * r.volume
	if pass > 1 {
		minimum = .05 * r.volume
	}
	needed := minimum - r.loaded
	if needed <= 0 {
		return cargo, nil
	}
	type offer struct {
		item                    int
		available, need, weight float64
	}
	offers, err := s.tradeRows(ctx, func(rows *sql.Rows, o *offer) error { return rows.Scan(&o.item, &o.available, &o.need, &o.weight) }, `
 SELECT e.fi_item,e.dd_amount_stored-e.dd_consumption,i.dd_consumption-i.dd_amount_stored,dn_weight
 FROM trel_market_x_item e JOIN trel_market_x_item i ON e.fi_item=i.fi_item JOIN tkey_item ON id_item=e.fi_item
 LEFT JOIN trel_trade_route_x_item t ON t.fi_item=e.fi_item
 WHERE i.fi_market=? AND e.fi_market=? AND e.dd_amount_stored>e.dd_consumption
 AND i.dd_sale_price>=e.dd_buy_price*(1+coalesce(dn_activation_profit,.333)) AND coalesce(fi_trade_route,?)=?
 AND (db_arms_good OR db_food_good OR db_manufactured_good OR db_raw_material OR db_luxury_good)
 ORDER BY coalesce(di_priority,1000),sin(e.fi_item*?),e.fi_item`, r.buyer, r.seller, r.id, r.id, s.tradeSeed())
	if err != nil {
		return nil, err
	}
	slots := map[int]int{item: 0}
	for stage := range 2 {
		if stage == 1 && pass >= 3 {
			needed += r.volume - minimum
		}
		for _, o := range offers {
			if needed <= 0 {
				break
			}
			slot, present := slots[o.item]
			available := o.available
			if stage == 0 {
				if o.item == item {
					continue
				}
				available = min(available, o.need)
			} else if present {
				available -= cargo[slot].amount
			}
			take := min(needed/o.weight, available)
			if take <= 0 {
				continue
			}
			if present {
				cargo[slot].amount += take
			} else {
				slots[o.item] = len(cargo)
				cargo = append(cargo, tradeCargo{item: o.item, amount: take})
			}
			needed -= take * o.weight
		}
	}
	if pass >= 3 {
		needed -= r.volume - minimum
	}
	if math.RoundToEven(needed*1e6) > 0 {
		return nil, nil
	}
	return cargo, nil
}
