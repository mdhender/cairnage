// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
)

// Materialize DAO snapshots before touching any of the same tables. An open
// SQLite reader would otherwise block writes on another connection.
func (s *simulation) tradeRows[T any](ctx context.Context, scan func(*sql.Rows, *T) error, query string, args ...any) ([]T, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []T
	for rows.Next() {
		var v T
		if err := scan(rows, &v); err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}

func tradeID(rows *sql.Rows, id *int) error { return rows.Scan(id) }

func (s *simulation) tradeSeed() int { return int(s.random.Float64()*100) + 1 }

func (s *simulation) tradeVariation(v float64) float64 {
	r := s.randomRoll()
	if v > 1 {
		return (v-1/v)*math.Pow(r, v) + 1/v
	}
	return 1 - v + 2*v*r
}

const tradePopulation = `SELECT coalesce(sum(dl_number_of_individuals),0),
 coalesce(sum(dl_number_of_individuals) FILTER(WHERE fi_profession_category=8),0)
 FROM tkey_urban_pop_group JOIN trel_urban_pop_subgroup ON id_urban_pop_group=fi_urban_pop_group
 JOIN tfix_profession_category ON id_profession_category=fi_profession_category WHERE fi_habitation=?`

type tradeMarket struct{ people, merchants, account, capacity float64 }

func (s *simulation) tradeMarket(ctx context.Context, id int, days float64) (tradeMarket, error) {
	var m tradeMarket
	err := s.db.QueryRowContext(ctx, tradePopulation, id).Scan(&m.people, &m.merchants)
	if err != nil {
		return m, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT dd_trade_account,dd_storehouse_capacity*?-
 (SELECT coalesce(sum(dd_amount_stored*dn_bulk),0)/1000 FROM trel_market_x_item JOIN tkey_item ON fi_item=id_item WHERE fi_market=?)
 FROM tkey_market WHERE fi_habitation=?`, days, id, id).Scan(&m.account, &m.capacity)
	m.capacity = max(0, m.capacity)
	return m, err
}

func (s *simulation) tradeCredit(m tradeMarket, days float64) float64 {
	return m.merchants * 500 * days * s.tradeVariation(.1)
}

// Main_Interregional_Trade catches errors from all its route helpers. The
// following Main_Investments (msim_economy:2982) contains only TODO comments.
func (s *simulation) interregionalTrade(ctx context.Context, world int, days float64) error {
	if err := s.tradeRoutes(ctx, world, days); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.record(ctx, true, "msim_economy: Main_Interregional_Trade", err.Error())
	}
	s.record(ctx, false, "msim_economy: Economy_Main", "Economy/Production: doing investments and price updates.")
	return nil
}

func (s *simulation) tradeRoutes(ctx context.Context, world int, days float64) error {
	const reset = `UPDATE tkey_trade_route SET db_departing_today=0 FROM tkey_habitation e,tkey_habitation i
 WHERE e.id_habitation=fi_exporting_habitation AND i.id_habitation=fi_importing_habitation AND (e.fi_map=? OR i.fi_map=?)`
	if _, err := s.db.ExecContext(ctx, reset, world, world); err != nil {
		return err
	}
	if err := s.tradeSettle(ctx, world); err != nil {
		return err
	}
	for pass := 1; pass <= 3; pass++ {
		type need struct {
			market, item        int
			stored, consumption float64
		}
		needs, err := s.tradeRows(ctx, func(rows *sql.Rows, n *need) error { return rows.Scan(&n.market, &n.item, &n.stored, &n.consumption) }, `
 SELECT fi_market,fi_item,dd_amount_stored,dd_consumption FROM trel_market_x_item JOIN tkey_habitation ON id_habitation=fi_market
 WHERE fi_map=? AND dd_consumption>0 AND dd_amount_stored/max(dd_consumption,.0001)<.95
 ORDER BY abs(db_traditional) DESC,(fi_item=2) DESC,dd_amount_stored/max(dd_consumption,.0001),
 sin((fi_market/100.0)*(fi_item/100.0)*?),fi_market,fi_item`, world, s.tradeSeed())
		if err != nil {
			return err
		}
		for _, n := range needs {
			m, err := s.tradeMarket(ctx, n.market, days)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if m.people <= 0 || m.capacity <= 0 {
				continue
			}
			var underway float64
			if err := s.db.QueryRowContext(ctx, `SELECT coalesce(sum(dn_current_trade_amount),0) FROM tkey_trade_route
 JOIN trel_trade_route_x_item ON id_trade_route=fi_trade_route WHERE fi_importing_habitation=? AND fi_item=? AND dl_arrival_day>0`, n.market, n.item).Scan(&underway); err != nil {
				return err
			}
			if n.stored+underway >= .95*n.consumption {
				continue
			}
			routes, err := s.tradeRows(ctx, tradeID, `SELECT id_trade_route FROM tkey_trade_route JOIN trel_market_x_item ON fi_market=fi_exporting_habitation
 WHERE fi_importing_habitation=? AND fi_item=? AND (dl_departure_day<=? OR db_departing_today) AND dd_amount_stored>dd_consumption ORDER BY id_trade_route`, n.market, n.item, s.date)
			if err != nil {
				return err
			}
			if len(routes) == 0 {
				continue
			}
			credit := s.tradeCredit(m, days)
			cash := m.account + credit
			if cash <= 0 {
				continue
			}
			remaining := n.consumption - (n.stored + underway)
			for _, route := range routes {
				if err := s.tradeOrder(ctx, route, n.item, pass, days, &cash, &remaining); err != nil {
					return err
				}
				if remaining <= 0 || cash <= 0 {
					break
				}
			}
			if _, err := s.db.ExecContext(ctx, `UPDATE tkey_market SET dd_trade_account=? WHERE fi_habitation=?`, math.RoundToEven((cash-credit)*100)/100, n.market); err != nil {
				return err
			}
		}
	}
	_, err := s.db.ExecContext(ctx, reset, world, world)
	return err
}

type tradeCargo struct {
	item          int
	amount, price float64
}

// Complete incoming shipments first, then refund lost ones. The reduction
// roll is once per nonempty lost route, not per good.
func (s *simulation) tradeSettle(ctx context.Context, world int) error {
	type shipment struct {
		id, buyer, seller int
		lost              bool
	}
	routes, err := s.tradeRows(ctx, func(rows *sql.Rows, r *shipment) error { return rows.Scan(&r.id, &r.buyer, &r.seller, &r.lost) }, `
 SELECT id_trade_route,fi_importing_habitation,fi_exporting_habitation,dl_arrival_day=0 FROM tkey_trade_route
 JOIN tkey_habitation ON id_habitation=fi_importing_habitation WHERE fi_map=? AND (dl_arrival_day=0 OR dl_arrival_day BETWEEN 1 AND ?)
 ORDER BY dl_arrival_day=0,id_trade_route`, world, s.date)
	if err != nil {
		return err
	}
	for _, r := range routes {
		goods, err := s.tradeRows(ctx, func(rows *sql.Rows, c *tradeCargo) error { return rows.Scan(&c.item, &c.amount, &c.price) }, `SELECT fi_item,dn_current_trade_amount,dn_buy_price FROM trel_trade_route_x_item
 WHERE fi_trade_route=? AND dn_current_trade_amount>0 ORDER BY fi_item`, r.id)
		if err != nil {
			return err
		}
		if len(goods) == 0 {
			continue
		}
		reduce := r.lost && s.random.Float64() < .33
		var money float64
		for _, c := range goods {
			money += c.amount * c.price
			if !r.lost {
				if err := s.tradeAdd(ctx, r.buyer, c.item, c.amount); err != nil {
					return err
				}
				s.record(ctx, false, "msim_economy: Trade_Route_Complete_Incoming_Shipments", fmt.Sprintf("Goods arriving at habitation #%d are %g items #%d imported from habitation #%d", r.buyer, c.amount, c.item, r.seller))
			}
			query := `UPDATE trel_trade_route_x_item SET dn_current_trade_amount=0`
			if reduce {
				query += `,dn_activation_profit=dn_activation_profit/0.5`
			}
			if _, err := s.db.ExecContext(ctx, query+` WHERE fi_trade_route=? AND fi_item=?`, r.id, c.item); err != nil {
				return err
			}
		}
		recipient := r.seller
		if r.lost {
			recipient = r.buyer
		}
		if money > 0 {
			if _, err := s.db.ExecContext(ctx, `UPDATE tkey_market SET dd_trade_account=dd_trade_account+? WHERE fi_habitation=?`, money, recipient); err != nil {
				return err
			}
		}
		if reduce {
			if _, err := s.db.ExecContext(ctx, `UPDATE tkey_trade_route SET dn_trade_volume_max=dn_trade_volume_max*0.5 WHERE id_trade_route=?`, r.id); err != nil {
				return err
			}
		}
	}
	return nil
}

// Change_Item_Amount_on_Market: all positive changes on this path arrive
// in perfect condition. Avoid triggering insert checks on existing rows.
func (s *simulation) tradeAdd(ctx context.Context, market, item int, amount float64) error {
	if amount == 0 {
		return nil
	}
	var old, condition float64
	err := s.db.QueryRowContext(ctx, `SELECT dd_amount_stored,dn_item_condition FROM trel_market_x_item WHERE fi_market=? AND fi_item=?`, market, item).Scan(&old, &condition)
	if err == nil {
		_, err = s.db.ExecContext(ctx, `UPDATE trel_market_x_item SET dn_item_condition=?,dd_amount_stored=? WHERE fi_market=? AND fi_item=?`, newItemCondition(old, condition, amount, 1), old+amount, market, item)
		return err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var price float64
	if err := s.db.QueryRowContext(ctx, `SELECT dn_price FROM tkey_item WHERE id_item=?`, item).Scan(&price); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored,dd_buy_price,dd_sale_price) VALUES(?,?,?,?,?)`, market, item, amount, math.RoundToEven(price*1e6)/1e6, math.RoundToEven(price*.8*1e6)/1e6)
	return err
}
