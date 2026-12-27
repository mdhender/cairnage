// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strconv"
	"strings"
)

// Is_Same_Subarea_Location (mstd_terrain_and_area:746).
func walkSame(a, b travelSAL) bool {
	return sameSubarea(subareaLocation{axis: a.axis, point: a.tp, edge: a.edge}, subareaLocation{axis: b.axis, point: b.tp, edge: b.edge})
}

// Subarea_Route_Node_to_SAL: node 0 is the center, 1–8 the half-axis ends.
func walkNode(node int) travelSAL {
	if node == 0 {
		return travelSAL{axis: 1}
	}
	return travelSAL{axis: node, tp: 1}
}

// Neighbor_Direction_of_SAL (mstd_terrain_and_area:1112).
func walkNeighbor(a travelSAL) int {
	if a.edge {
		if a.axis%2 == 0 && 1-a.tp > negligibleTraversePoint || a.tp <= negligibleTraversePoint {
			return a.axis%8 + 1
		}
		return a.axis
	}
	if a.tp > 0 {
		return a.axis
	}
	return 0
}

// Subarea_Half_Axis_Length in area side lengths.
func walkAxisLength(axis int) float64 {
	if axis%2 == 0 {
		return math.Sqrt2 * .5
	}
	return .5
}

// Subarea_Distance (mstd_terrain_and_area:1151).
func walkDistance(a, b travelSAL) float64 {
	switch {
	case walkSame(a, b):
		return 0
	case a.axis == b.axis:
		if a.edge {
			return math.Abs(a.tp-b.tp) * .5
		}
		return math.Abs(a.tp-b.tp) * walkAxisLength(a.axis)
	case 0 < a.tp && a.tp < 1:
		if a.edge {
			return a.tp * .5
		}
		if b.tp == 0 {
			return a.tp * walkAxisLength(a.axis)
		}
		return (1 - a.tp) * walkAxisLength(a.axis)
	case 0 < b.tp && b.tp < 1:
		if b.edge {
			return b.tp * .5
		}
		if a.tp == 0 {
			return b.tp * walkAxisLength(b.axis)
		}
		return (1 - b.tp) * walkAxisLength(b.axis)
	case a.tp == 0 && !a.edge:
		return walkAxisLength(walkNeighbor(b))
	case b.tp == 0 && !b.edge:
		return walkAxisLength(walkNeighbor(a))
	}
	return .5
}

// Common_Axis_of_2_Nodes and Determine_Terrain_to_Traverse (:1688–1755).
func commonAxis(start, end travelSAL) travelSAL {
	switch {
	case start.axis == end.axis && start.edge == end.edge:
		return start
	case 0 < start.tp && start.tp < 1:
		return start
	case 0 < end.tp && end.tp < 1:
		return end
	}
	x, y := walkNeighbor(start), walkNeighbor(end)
	if x == 0 || y == 0 {
		return walkNode(max(x, y))
	}
	if abs(x-y) == 7 {
		return travelSAL{axis: 8, edge: true}
	}
	return travelSAL{axis: min(x, y), edge: true}
}

// The point reached when time runs out (Move_to_Subarea_Execute:1574–1608).
func walkReached(start, end travelSAL, fraction float64) travelSAL {
	at := commonAxis(start, end)
	point := func(a travelSAL) float64 {
		switch {
		case a.tp == 0 && !a.edge:
			return 0
		case a.axis == at.axis && a.edge == at.edge:
			return a.tp
		case a.tp == 1:
			return 0
		}
		return 1
	}
	from, to := point(start), point(end)
	at.tp = from + fraction*(to-from)
	return at
}

// Move_to_Subarea_Load_Travel_Time_Matrix (msim_movement:1241)
// and Move_to_Subarea_Dijkstra_Calc (:1384). Nodes 0–8 are
// the subarea points, 9 the start and 10 the target.
func walkDijkstra(start, target travelSAL, speed float64, edges [8]waterEdge) ([]int, bool) {
	const none = -1.
	var m [11][11]float64
	for i := range m {
		for k := range m[i] {
			m[i][k] = none
		}
		m[i][i] = 0
	}
	for i := 1; i <= 8; i++ {
		if v := edges[i-1].speed; v > 0 {
			k := i%8 + 1
			m[i][k], m[k][i] = .5/v, .5/v
		}
		if speed > 0 {
			m[0][i] = walkAxisLength(i) / speed
			m[i][0] = m[0][i]
		}
	}
	connect := func(node int, a travelSAL) {
		switch {
		case !a.edge && a.tp <= negligibleTraversePoint:
			m[0][node], m[node][0] = 0, 0
		case a.tp <= negligibleTraversePoint || 1-a.tp <= negligibleTraversePoint:
			k := walkNeighbor(a)
			m[k][node], m[node][k] = 0, 0
		case a.edge:
			k, l := a.axis%8+1, a.axis
			if v := edges[l-1].speed; v > 0 {
				m[k][node], m[l][node] = a.tp*.5/v, (1-a.tp)*.5/v
				m[node][k], m[node][l] = m[k][node], m[l][node]
			}
			m[k][l], m[l][k] = none, none
		default:
			k := a.axis
			if speed > 0 {
				m[0][node] = a.tp * walkAxisLength(a.axis) / speed
				m[k][node] = (1 - a.tp) * walkAxisLength(a.axis) / speed
			}
			m[node][0], m[node][k] = m[0][node], m[k][node]
			m[0][k], m[k][0] = none, none
		}
	}
	connect(9, start)
	connect(10, target)
	if walkSame(start, target) {
		m[9][10], m[10][9] = 0, 0
	} else if start.axis == target.axis && start.edge == target.edge {
		// The direct link omits the speed; the execution recomputes time (#119).
		m[9][10] = walkAxisLength(target.axis) * math.Abs(start.tp-target.tp)
		if target.edge {
			m[9][10] = .5 * math.Abs(start.tp-target.tp)
		}
		m[10][9] = m[9][10]
	}
	var used [11]float64
	var routes [11][]int
	for i := range used {
		used[i] = m[9][i]
		if used[i] != none {
			routes[i] = []int{i}
		}
	}
	done := 0
	for {
		low := -1
		for i := range used {
			if done&(1<<i) == 0 && used[i] != none && (low < 0 || used[low] > used[i]) {
				low = i
			}
		}
		if low < 0 {
			break
		}
		done |= 1 << low
		for i := range used {
			if m[low][i] != none && (m[low][i]+used[low] < used[i] || used[i] == none) {
				used[i] = m[low][i] + used[low]
				routes[i] = append(append([]int(nil), routes[low]...), i)
			}
		}
	}
	return routes[10], used[10] == none
}

// Draw_Line_Algorithm and Cvt_Draw_Line_Array_To_Steps (mstd_math:1588,
// 1628). Each point is a neighbor of the previous one, so Direction_Towards
// reduces to the compass offset.
func walkLine(x1, y1, x2, y2 int) string {
	dx, dy := abs(x2-x1), abs(y2-y1)
	xinc1, xinc2, yinc1, yinc2 := 1, 1, 1, 1
	if x2 < x1 {
		xinc1, xinc2 = -1, -1
	}
	if y2 < y1 {
		yinc1, yinc2 = -1, -1
	}
	var den, num, add, pixels int
	if dx >= dy {
		xinc1, yinc2 = 0, 0
		den, num, add, pixels = dx, int(math.RoundToEven(float64(dx)/2)), dy, dx
	} else {
		xinc2, yinc1 = 0, 0
		den, num, add, pixels = dy, int(math.RoundToEven(float64(dy)/2)), dx, dy
	}
	x, y := x1, y1
	var steps strings.Builder
	for range pixels {
		num += add
		nx, ny := x, y
		if num >= den {
			num -= den
			nx += xinc1
			ny += yinc1
		}
		nx += xinc2
		ny += yinc2
		for d, delta := range walkDelta {
			if delta == [2]int{nx - x, ny - y} {
				steps.WriteByte(byte('1' + d))
			}
		}
		x, y = nx, ny
	}
	return steps.String()
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Parse_Coordinate_String (mstd_string_and_text:2366). Each section is
// IsNumeric and CInt; a negative or invalid section fails.
func walkCoordinates(text string, defaultMap int) (int, int, int, bool) {
	text = strings.NewReplacer("(", "", ")", "").Replace(text)
	first := strings.Index(text, "/")
	if first < 0 {
		return 0, 0, 0, false
	}
	value := func(s string) int {
		n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil || math.RoundToEven(n) > math.MaxInt16 {
			return -1
		}
		return int(math.RoundToEven(n))
	}
	m, x, y := defaultMap, value(text[:first]), value(text[first+1:])
	if second := strings.Index(text[first+1:], "/"); second >= 0 {
		second += first + 1
		m, x, y = value(text[:first]), value(text[first+1:second]), value(text[second+1:])
	}
	return m, x, y, m >= 0 && x >= 0 && y >= 0
}

// gi_Players_Default_Map: position, game, then the editor map 1.
func (s *simulation) playerMap(ctx context.Context, position int) (int, error) {
	var world int
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(nullif((SELECT fi_default_map FROM tkey_Mystic_Realms_position WHERE id_position=?1),0),
 nullif((SELECT dy_default_map FROM tkey_Mystic_Realms_game WHERE id_game=?2),0),1)`, position, s.game).Scan(&world)
	return world, err
}

// myr_MOVe_To's target and Knows_How_To_Move_To_Target
// (msim_character_actions:2476) for coordinates and objects of the same
// position. It returns the steps, or done when the order has finished.
func (s *simulation) travelTarget(ctx context.Context, o executionOrder, r *orderResult, j *walkJourney, arg argument) (string, bool, error) {
	unsupported := func() (string, bool, error) {
		err := s.actionFeedback(ctx, o, r, "MOVT supports coordinates such as \"23/17\" or \"10/23/17\" and characters, groups or soldier units of the same position as targets.",
			"MOVT unterstützt Koordinaten wie \"23/17\" oder \"10/23/17\" sowie Charaktere, Gruppen oder Soldateneinheiten derselben Position als Ziel.")
		return "", true, err
	}
	text := strings.TrimSpace(arg.text)
	kind, name := 0, text
	if prefix, tail, ok := strings.Cut(text, "#"); ok {
		name = strings.TrimSpace(tail)
		var german bool
		err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_Mystic_Realms_position WHERE id_position=? AND db_alternative_language)`, o.position).Scan(&german)
		if err == nil && strings.TrimSpace(prefix) != "" {
			err = s.db.QueryRowContext(ctx, `SELECT id_game_object FROM tfix_game_object WHERE ds_input_letters=?1 OR (?2 AND ds_input_letters_german=?1)
 ORDER BY (?2 AND ds_input_letters_german=?1) DESC,id_game_object LIMIT 1`, strings.TrimSpace(prefix), german).Scan(&kind)
		}
		if errors.Is(err, sql.ErrNoRows) {
			return unsupported()
		}
		if err != nil {
			return "", true, err
		}
	}
	var target executor
	known := false
	switch {
	case kind == 4 || kind == 0 && strings.Contains(name, "/"):
		defaultMap, err := s.playerMap(ctx, o.position)
		if err != nil {
			return "", true, err
		}
		if m, x, y, ok := walkCoordinates(name, defaultMap); ok {
			target = executor{kind: 4, worldMap: m, x: x, y: y}
			known = m == r.actor.worldMap
		}
	case kind == restCharacter || kind == restGroup || kind == restSoldier:
		id, ok := (argument{text: name}).integer()
		if !ok || id <= 0 {
			return unsupported()
		}
		target = executor{kind: kind, id: id}
		owner, err := s.restOwner(ctx, target)
		if err == nil {
			_, err = s.restArea(ctx, &target)
		}
		if err != nil {
			return "", true, err
		}
		if owner != o.position {
			err = s.actionFeedback(ctx, o, r, "MOVT cannot yet decide whether a traveler knows the way to a target of another position. Give its coordinates instead.",
				"MOVT kann noch nicht entscheiden, ob jemand den Weg zu einem Ziel einer anderen Position kennt. Gib stattdessen die Koordinaten an.")
			return "", true, err
		}
		known = target.worldMap > 0 && target.worldMap == r.actor.worldMap
	default:
		return unsupported()
	}
	if !known {
		// cl_TEXT_KNOWS_MOVE_DOESNT_KNOW names a group with the character's
		// ID (#117).
		var en, de string
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_group_name),''),coalesce(max(ds_group_name_german),max(ds_group_name),'') FROM tkey_group WHERE id_group=?`, j.id).Scan(&en, &de)
		if err == nil {
			err = s.orderText(ctx, o, r, 913, []any{"The " + en}, []any{"Die " + de})
		}
		return "", true, err
	}
	if target.x == r.actor.x && target.y == r.actor.y {
		r.status = 7
		err := s.orderText(ctx, o, r, 914, []any{j.en}, []any{j.de})
		if err == nil {
			s.record(ctx, false, "morg_player_order_execution: Reduce_GOBs_Time_Left", "Possibly no time used in the current character order")
		}
		return "", true, err
	}
	return walkLine(r.actor.x, r.actor.y, target.x, target.y), false, nil
}
