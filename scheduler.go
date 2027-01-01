// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
)

type executionOrder struct {
	id, position, runtime, report, status int
	preparation                           float64
	code, line, condition                 string
	priority                              int
}

type executor struct{ kind, id, x, y, worldMap int }

type orderResult struct {
	status, userError, report int
	preparation               float64
	actor                     executor
	executed                  bool
}

// Execute_Orders_Main (morg_player_order_execution:881). The assignment
// reset deliberately includes other games (#32), unlike the due-order query.
func (s *simulation) executeOrders(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE tdta_order_to_be_executed SET fi_simulation_process=0`); err != nil {
		return err
	}
	serial, err := s.dueOrders(ctx, false)
	if err != nil {
		return err
	}
	positions := s.actingPositions(serial)
	if err := s.runPositions(ctx, positions, true); err != nil {
		return err
	}
	// Execute_Parallel_Orders requeries after the first serial half.
	parallel, err := s.dueOrders(ctx, true)
	if err != nil {
		return err
	}
	if err := s.parallelOrders(ctx, parallel); err != nil {
		return err
	}
	return s.runPositions(ctx, positions, false)
}

func (s *simulation) dueOrders(ctx context.Context, parallel bool) ([]executionOrder, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id_order_to_be_executed,fi_position,coalesce(di_first_runtime_param_index,0),
		coalesce(fi_execution_report,0),fi_order_execution_status,coalesce(dd_no_of_preparation_days,0),
		id_order_code,coalesce(ds_order_line,''),coalesce(ds_condition_line,''),coalesce(di_execution_priority,0)
		FROM tdta_order_to_be_executed JOIN tfix_order ON id_order_code=fi_order
		WHERE fi_game=? AND dl_module_day<=? AND (db_parallel_execution AND db_executor_parameter)=? AND `+restActive+`
		ORDER BY di_execution_priority,dl_module_day,id_order_to_be_executed`, s.game, s.date, parallel)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var orders []executionOrder
	for rows.Next() {
		var o executionOrder
		if err := rows.Scan(&o.id, &o.position, &o.runtime, &o.report, &o.status, &o.preparation, &o.code, &o.line, &o.condition, &o.priority); err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

type actingPosition struct {
	orders                  []executionOrder
	high, middle, done, key int
}

func (s *simulation) actingPositions(orders []executionOrder) []*actingPosition {
	var positions []*actingPosition
	byID := make(map[int]*actingPosition)
	var last *actingPosition
	for _, o := range orders {
		last = byID[o.position]
		if last == nil {
			last = &actingPosition{}
			byID[o.position] = last
			positions = append(positions, last)
		}
		last.orders = append(last.orders, o)
		if o.priority > 0 {
			last.high++
		}
	}
	// Get_Acting_Positions:449 uses l_pos, not i, for BOTH counts (#31).
	// Even the parallel pass consumes these draws, though it ignores middle.
	for _, p := range positions {
		p.middle = int(math.Floor((s.random.Float64()-.1)*float64(len(p.orders)-last.high)/.8)) + last.high
	}
	return positions
}

func (s *simulation) runPositions(ctx context.Context, positions []*actingPosition, first bool) error {
	for {
		// VBA assigns Rnd*10000 to Long and uses selection sort, including
		// on the final round in which no order executes.
		for _, p := range positions {
			p.key = int(math.RoundToEven(s.random.Float64() * 10000))
		}
		for i := range positions {
			mark := i
			for j := i + 1; j < len(positions); j++ {
				if positions[j].key < positions[mark].key {
					mark = j
				}
			}
			positions[i], positions[mark] = positions[mark], positions[i]
		}
		found := false
		for _, p := range positions {
			if first && p.done >= p.middle {
				continue
			}
			for len(p.orders) > 0 {
				o := p.orders[0]
				p.orders = p.orders[1:]
				// Requery_Orders_To_Be_Executed drops orders that REOR or REAO
				// revoked earlier in the day.
				var active bool
				if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=? AND `+restActive+`)`, o.id).Scan(&active); err != nil {
					return err
				}
				if !active {
					continue
				}
				ok, err := s.orderCondition(ctx, o.position, o.condition)
				if err != nil {
					return err
				}
				if !ok {
					continue
				}
				found = true
				p.done++
				if err := s.runOrder(ctx, o); err != nil {
					return fmt.Errorf("execute order #%d: %w", o.id, err)
				}
				break
			}
		}
		if !found {
			return nil
		}
	}
}

// Evaluate_Player_Order:930 defaults syntax errors to True for conditions.
// Errors inside myr_ORder_SUccessful itself return False instead.
func (s *simulation) orderCondition(ctx context.Context, position int, line string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "true", "null":
		return true, nil
	case "false":
		return false, nil
	}
	p := conditionParser{simulation: s, position: position, input: strings.NewReplacer(`"`, `""`, `'`, `"`).Replace(line)}
	value, ok := p.expression(ctx, 1)
	if p.err != nil {
		return false, p.err
	}
	if !ok || strings.TrimSpace(p.input) != "" {
		s.record(ctx, true, "morg_order_compilation: Evaluate_Player_Order", "Unsupported or malformed order condition: "+line)
		return true, nil
	}
	return value != 0, nil
}

func (s *simulation) orderSuccessful(ctx context.Context, args []argument, line string) (bool, error) {
	const proc = "morg_player_expression_code: myr_ORder_SUccessful"
	id, valid := args[0].integer()
	if args[0].quoted || !valid || id <= 0 {
		s.record(ctx, true, proc, "Illegal order reference: "+line)
		return false, nil
	}
	var status sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT fi_order_execution_status FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=?`, id).Scan(&status)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if !status.Valid {
		s.record(ctx, true, proc, fmt.Sprintf("Unknown order #%d given", id))
		return false, nil
	}
	includeHalf, valid := conditionFlag(args, 1)
	if !valid {
		s.record(ctx, true, proc, "Invalid Boolean: "+line)
		return false, nil
	}
	return status.Int64 == 7 || includeHalf && status.Int64 == 6, nil
}

// Execute_Parallel_Orders:774 groups by area, not by player or actor. A
// single local worker processes newly allocated IDs in ascending order (#22).
func (s *simulation) parallelOrders(ctx context.Context, orders []executionOrder) (err error) {
	type process struct {
		id     int64
		orders []executionOrder
	}
	var processes []*process
	areas := make(map[[3]int]*process)
	for _, o := range orders {
		if playerActions[o.code].routine == "" {
			ok, err := s.orderCondition(ctx, o.position, o.condition)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			if err := s.runOrder(ctx, o); err != nil {
				return err
			}
			continue
		}
		a, err := s.resolveExecutor(ctx, o)
		if err != nil {
			return fmt.Errorf("resolve executor for order #%d: %w", o.id, err)
		}
		if a.kind == 0 || a.worldMap == 0 {
			// A missing executor always costs a retry. For an executor with
			// no location, VBA decrements according to the *previous* status.
			s.record(ctx, false, "morg_player_order_execution: Get_Executing_GOB", fmt.Sprintf("Cannot determine executor area for order #%d", o.id))
			_, err = s.db.ExecContext(ctx, `UPDATE tdta_order_to_be_executed SET fi_order_execution_status=2,
				dl_retries_left=max(0,dl_retries_left-?),dl_repeats_left=max(0,dl_repeats_left-?)
				WHERE id_order_to_be_executed=?`, a.kind == 0 || o.status == 2, a.kind != 0 && o.status >= 5 && o.status <= 7, o.id)
			if err != nil {
				return err
			}
			continue
		}
		area := [3]int{a.worldMap, a.x, a.y}
		p := areas[area]
		if p == nil {
			result, err := s.db.ExecContext(ctx, `INSERT INTO tdta_simulation_process(db_being_executed) VALUES(0)`)
			if err != nil {
				return err
			}
			id, err := result.LastInsertId()
			if err != nil {
				return err
			}
			p = &process{id: id}
			areas[area] = p
			processes = append(processes, p)
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE tdta_order_to_be_executed SET fi_simulation_process=? WHERE id_order_to_be_executed=?`, p.id, o.id); err != nil {
			return err
		}
		p.orders = append(p.orders, o)
	}
	if len(processes) == 0 {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_game SET fi_simulation_status=2 WHERE id_game=?`, s.game); err != nil {
		return err
	}
	defer func() {
		_, reset := s.db.ExecContext(context.WithoutCancel(ctx), `UPDATE tkey_Mystic_Realms_game SET fi_simulation_status=1 WHERE id_game=?`, s.game)
		err = errors.Join(err, reset)
	}()
	for _, p := range processes {
		if _, err := s.db.ExecContext(ctx, `UPDATE tdta_simulation_process SET db_being_executed=1 WHERE id_simulation_process=?`, p.id); err != nil {
			return err
		}
		if err := s.runPositions(ctx, s.actingPositions(p.orders), false); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE tdta_simulation_process SET db_finished=1 WHERE id_simulation_process=?`, p.id); err != nil {
			return err
		}
	}
	return nil
}

const singleOrderProc = "morg_player_order_execution: Execute_Single_Order"

func (s *simulation) runOrder(ctx context.Context, o executionOrder) error {
	s.record(ctx, false, singleOrderProc, fmt.Sprintf("Now executing order #%d %s", o.id, o.line))
	var r orderResult
	if action := playerActions[o.code]; action.routine != "" {
		var err error
		if action.kinds == nil {
			r, err = action.run(s, ctx, o, orderResult{report: o.report, executed: true}, nil, o.arguments())
		} else {
			r, err = s.executeAction(ctx, o)
		}
		if err != nil {
			return err
		}
	} else {
		// Imported queues bypass the offline compiler. Explain the refusal
		// to the issuing position, without echoing a stored executable line.
		message := fmt.Sprintf("Unsupported order %s (#%d)", o.code, o.id)
		s.record(ctx, true, singleOrderProc, message)
		if err := s.actionFeedback(ctx, o, &r, message, fmt.Sprintf("Nicht unterstützter Befehl %s (#%d)", o.code, o.id)); err != nil {
			return err
		}
	}
	return s.saveOrderResult(ctx, o, r)
}

func (s *simulation) saveOrderResult(ctx context.Context, o executionOrder, r orderResult) error {
	if !r.executed {
		r.status = 1
	}
	if r.status < 1 || r.status > 7 {
		s.record(ctx, true, singleOrderProc, fmt.Sprintf("Order #%d returned a value of %d", o.id, r.status))
		r.status = 1
	}
	noTime := r.status == 2 && r.userError == 1
	if !noTime && r.status != 4 && o.report == 0 && r.report == 0 {
		var last int
		if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(id_report),0) FROM tdta_report`).Scan(&last); err != nil {
			return err
		}
		s.record(ctx, true, singleOrderProc, fmt.Sprintf("Order #%d was not linked to a report. Maybe report #%d should be used here?", o.id, last))
	}
	if r.status != 4 {
		r.preparation = 0
	}
	var saveActor bool
	if r.status != 1 && r.status != 3 && r.actor.id > 0 {
		// GOB_Exists, restricted to the three valid REST actor types.
		err := s.db.QueryRowContext(ctx, `SELECT CASE ?1
			WHEN 6 THEN EXISTS(SELECT 1 FROM tkey_character WHERE id_character=?2)
			WHEN 12 THEN EXISTS(SELECT 1 FROM tkey_group WHERE id_group=?2)
			WHEN 25 THEN EXISTS(SELECT 1 FROM tkey_soldier_unit WHERE id_soldier_unit=?2)
			ELSE 0 END`, r.actor.kind, r.actor.id).Scan(&saveActor)
		if err != nil {
			return err
		}
	}
	// Do not write a missing report link: the legacy update trigger rejects
	// NULL, and the action may already have attached a report of its own.
	if r.report != 0 && r.report != o.report {
		if _, err := s.db.ExecContext(ctx, `UPDATE tdta_order_to_be_executed SET fi_execution_report=? WHERE id_order_to_be_executed=?`, r.report, o.id); err != nil {
			return err
		}
	}
	result, err := s.db.ExecContext(ctx, `UPDATE tdta_order_to_be_executed SET
		fi_order_execution_status=?1,dd_no_of_preparation_days=?2,
		fi_user_error_type=CASE WHEN ?1=2 THEN ?3 ELSE fi_user_error_type END,
		di_failures_no_time=CASE WHEN ?4 THEN coalesce(di_failures_no_time,0)+1 ELSE di_failures_no_time END,
		dl_retries_left=CASE WHEN ?1=2 THEN max(?4,dl_retries_left-1) ELSE dl_retries_left END,
		dl_repeats_left=CASE WHEN ?1 BETWEEN 5 AND 7 THEN max(0,dl_repeats_left-1) ELSE dl_repeats_left END,
		fi_executing_game_object_type=CASE WHEN ?5 THEN ?6 ELSE fi_executing_game_object_type END,
		dl_executing_game_object_id=CASE WHEN ?5 THEN ?7 ELSE dl_executing_game_object_id END
		WHERE id_order_to_be_executed=?8`, r.status, r.preparation, r.userError, noTime, saveActor, r.actor.kind, r.actor.id, o.id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		s.record(ctx, true, singleOrderProc, fmt.Sprintf("Order to be executed #%d not found", o.id))
	}
	return err
}
