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

// The expression wrappers default Missing and Null to True, then use
// CBool. Invalid text raises a handled error rather than meaning False.
func conditionFlag(args []argument, i int) (bool, bool) {
	if optionalMissing(args, i) {
		return true, true
	}
	value := strings.TrimSpace(args[i].text)
	switch strings.ToLower(value) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	n, err := strconv.ParseFloat(value, 64)
	return n != 0, err == nil && !math.IsInf(n, 0) && !math.IsNaN(n)
}

// morg_player_expression_code:278–890. Only INSA requires ownership of
// both arguments. INBU, INHA and INGR can name someone else's container.
func (s *simulation) conditionValue(ctx context.Context, position int, code string, args []argument, call string) (float64, error) {
	if code == "ORSU" {
		ok, err := s.orderSuccessful(ctx, args, call)
		return conditionBool(ok), err
	}
	if code == "INSA" {
		var objects, areas [2]gameObject
		for i, arg := range args {
			name := arg.text
			if strings.Contains(name, "/") {
				if prefix, tail, found := strings.Cut(name, "#"); found {
					if strings.TrimSpace(prefix) != "" {
						var area bool
						err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tfix_game_object WHERE id_game_object=4 AND (ds_input_letters=?1 OR ds_input_letters_german=?1))`, strings.TrimSpace(prefix)).Scan(&area)
						if err != nil || !area {
							return 0, err
						}
					}
					name = tail
				}
				world, err := s.playerMap(ctx, position)
				if err != nil {
					return 0, err
				}
				m, x, y, ok := walkCoordinates(name, world)
				if !ok {
					return 0, nil
				}
				objects[i] = gameObject{gobArea, m, x, y}
				areas[i] = objects[i]
				continue
			}
			a, err := s.conditionActor(ctx, position, code, args[i:])
			if err != nil || a.kind == 0 {
				return 0, err
			}
			objects[i] = gameObject{kind: a.kind, id: a.id}
			areas[i], err = s.locationOfUntil(ctx, objects[i], gobArea)
			if err != nil || areas[i].kind != gobArea {
				return 0, err
			}
		}
		return conditionBool(objects[0] != objects[1] && areas[0] == areas[1]), nil
	}
	a, err := s.conditionActor(ctx, position, code, args)
	if err != nil || a.kind == 0 {
		return 0, err
	}
	var value float64
	switch code {
	case "ISFO":
		return -1, nil
	case "INBU", "INHA", "INGR":
		targetKind := map[string]int{"INBU": gobBuilding, "INHA": gobHabitation, "INGR": restGroup}[code]
		target, err := s.lookupObjects(ctx, position, []int{targetKind}, args[1:])
		if err != nil || target.kind == 0 {
			return 0, err
		}
		groups, validGroups := conditionFlag(args, 2)
		buildings, validBuildings := conditionFlag(args, 3)
		if !validGroups || !validBuildings {
			s.record(ctx, true, "morg_player_expression_code: "+conditionCalls[code].routine, "Invalid Boolean: "+call)
			return 0, nil
		}
		var skip []int
		if code != "INGR" && groups {
			skip = append(skip, restGroup)
		}
		if code == "INHA" && buildings {
			skip = append(skip, gobBuilding)
		}
		at, err := s.locationOfUntilNot(ctx, gameObject{kind: a.kind, id: a.id}, skip...)
		return conditionBool(at.kind == target.kind && at.id == target.id), err
	case "HASI":
		item, err := s.marketItem(ctx, executionOrder{position: position}, args[1])
		if _, rejected := errors.AsType[marketReject](err); rejected {
			return 0, nil
		}
		if err != nil || item == 0 {
			return 0, err
		}
		items, err := s.marketPossessions(ctx, a.kind, a.id)
		if err != nil {
			return 0, err
		}
		value = items[item][0]
	case "HAST", "HASA":
		people, err := s.restMembers(ctx, a)
		if err != nil {
			return 0, err
		}
		if a.kind == restGroup {
			var leader int
			if err := s.db.QueryRowContext(ctx, `SELECT fi_leading_character FROM tkey_group WHERE id_group=?`, a.id).Scan(&leader); err != nil {
				return 0, err
			}
			i, err := s.personListLeader(ctx, people, leader)
			if err != nil {
				return 0, err
			}
			if i > 0 {
				people[0], people[i] = people[i], people[0]
			}
		}
		if code == "HAST" {
			value = gobTimeLeft(people)
			break
		}
		size := 0
		for _, person := range people {
			size += person.amount
		}
		for _, person := range people {
			var ability float64
			if person.kind == restCharacter {
				ability, err = s.currentAbleness(ctx, person.id, true, true)
			} else {
				unit := executor{kind: restSoldier, id: person.id}
				if _, err = s.restArea(ctx, &unit); err != nil {
					return 0, err
				}
				ability, _, _, err = s.tavernSoldier(ctx, unit.worldMap, unit.id)
				if errors.Is(err, sql.ErrNoRows) {
					ability, err = 1, nil
				}
			}
			if err != nil {
				return 0, err
			}
			value += ability
			// Current_Ableness_Group divides inside the loop (#172).
			if a.kind == restGroup {
				if size == 0 {
					s.record(ctx, true, "mstd_group: Current_Ableness_Group", "Division by zero")
					break
				}
				value /= float64(size)
			}
		}
	}
	return math.RoundToEven(max(0, value)*1000) / 1000, nil
}

func (s *simulation) conditionActor(ctx context.Context, position int, code string, args []argument) (executor, error) {
	kinds := []int{restCharacter, restGroup}
	switch code {
	case "HAST", "HASA", "INGR":
		kinds = append(kinds, restSoldier)
	case "HASI":
		kinds = append(kinds, gobBuilding)
	case "INSA", "ISFO":
		kinds = []int{gobBuilding, restCharacter, restGroup, gobHabitation}
	}
	a, err := s.lookupObjects(ctx, position, kinds, args)
	if err != nil || a.kind == 0 {
		return executor{}, err
	}
	owner, err := s.restOwner(ctx, a)
	if err != nil || owner == 0 || owner != position {
		return executor{}, err
	}
	// Ensure_Correct_Action_Parameters checks death and imprisonment
	// separately. Are_All_Flag_Status lets groups through (#40).
	if a.kind == restCharacter && (code == "INBU" || code == "INGR" || code == "INHA" || code == "INSA") {
		var able bool
		err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_character WHERE id_character=? AND dd_current_health>0 AND NOT db_imprisoned)`, a.id).Scan(&able)
		if err != nil || !able {
			return executor{}, err
		}
	}
	return a, nil
}
