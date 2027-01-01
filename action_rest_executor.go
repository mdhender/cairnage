// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
)

const (
	restCharacter = 6
	restGroup     = 12
	restSoldier   = 25
)

// Convert the compiler's SQL-style literals back to parseCall's quoting.
func (o executionOrder) arguments() []argument {
	line := strings.NewReplacer(`"`, `""`, `'`, `"`).Replace(o.line)
	name, args, ok := parseCall(line)
	if !ok || !strings.EqualFold(name, playerActions[o.code].routine) || o.runtime < 0 || o.runtime >= len(args) {
		return nil
	}
	return args[o.runtime:]
}

// Get_Executing_GOB uses an already assigned executor for routing only.
func (s *simulation) resolveExecutor(ctx context.Context, o executionOrder) (executor, error) {
	a, err := s.orderExecutor(ctx, o)
	if err != nil {
		return executor{}, err
	}
	_, err = s.restArea(ctx, &a)
	return a, err
}

// Get_Executing_GOB (morg_player_order_execution:550): the saved executor,
// else the one the order line names.
func (s *simulation) orderExecutor(ctx context.Context, o executionOrder) (executor, error) {
	var a executor
	err := s.db.QueryRowContext(ctx, `SELECT fi_executing_game_object_type,dl_executing_game_object_id FROM tdta_order_to_be_executed
 WHERE id_order_to_be_executed=? AND fi_executing_game_object_type>0 AND dl_executing_game_object_id>0`, o.id).Scan(&a.kind, &a.id)
	if errors.Is(err, sql.ErrNoRows) {
		a, err = s.lookupActor(ctx, o, o.arguments())
	}
	return a, err
}

// Game_Position_Of (mstd_game_object:3230) follows at most two superiors.
func (s *simulation) restOwner(ctx context.Context, a executor) (int, error) {
	switch a.kind {
	case gobBuilding:
		owner, err := s.buildingOwner(ctx, a.id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		if err != nil {
			return 0, err
		}
		a = executor{kind: restCharacter, id: owner}
	case gobHabitation:
		var owner int
		if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(fi_title_holder),0) FROM tkey_habitation JOIN tkey_title ON fi_current_ruler=id_title WHERE id_habitation=? AND fi_government_type<>1 AND id_title>0`, a.id).Scan(&owner); err != nil {
			return 0, err
		}
		a = executor{kind: restCharacter, id: owner}
	}
	var position int
	err := s.db.QueryRowContext(ctx, `WITH RECURSIVE owners(id,depth) AS (
 SELECT CASE ?1 WHEN 6 THEN ?2 WHEN 12 THEN (SELECT fi_leading_character FROM tkey_group WHERE id_group=?2)
 WHEN 25 THEN (SELECT fi_owning_character FROM tkey_soldier_unit WHERE id_soldier_unit=?2) END,0
 UNION ALL SELECT fi_controlling_character, depth+1 FROM owners JOIN tkey_character ON id_character=id WHERE depth<2 AND id>0)
 SELECT coalesce((SELECT id_position FROM owners JOIN tkey_Mystic_Realms_position p ON fi_main_character=id
 JOIN trel_Mystic_Realms_module_in_scenario m ON m.fi_game=p.fi_game WHERE id>0 AND m.fi_scenario=?3 ORDER BY depth,id_position LIMIT 1),0)`, a.kind, a.id, s.scenario).Scan(&position)
	return position, err
}

func (s *simulation) lookupActor(ctx context.Context, o executionOrder, args []argument) (executor, error) {
	// Keep the existing executor tie order: character, group, soldier.
	kinds := slices.Sorted(slices.Values(playerActions[o.code].kinds))
	return s.lookupObjects(ctx, o.position, kinds, args)
}

// Search_GOB_By_Name, morg_player_order_execution:1422. Numeric references
// participate even if missing. Equal distances prefer ownership then lower ID.
func (s *simulation) lookupObjects(ctx context.Context, position int, kinds []int, args []argument) (executor, error) {
	var best executor
	if len(args) == 0 {
		return best, nil
	}
	name := strings.TrimSpace(args[0].text)
	var german bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_Mystic_Realms_position WHERE id_position=? AND db_alternative_language)`, position).Scan(&german); err != nil {
		return best, err
	}
	var kind int
	if prefix, tail, ok := strings.Cut(name, "#"); ok {
		name = strings.TrimSpace(tail)
		if prefix != "" {
			err := s.db.QueryRowContext(ctx, `SELECT id_game_object FROM tfix_game_object WHERE ds_input_letters=?1 OR (?2 AND ds_input_letters_german=?1)
 ORDER BY (?2 AND ds_input_letters_german=?1) DESC,id_game_object LIMIT 1`, strings.TrimSpace(prefix), german).Scan(&kind)
			if errors.Is(err, sql.ErrNoRows) {
				return best, nil
			}
			if err != nil {
				return best, err
			}
		}
	}
	if name == "" {
		return best, nil
	}
	name = strings.ToUpper(strings.Join(strings.Fields(name), " "))
	id, numeric := (argument{text: name}).integer()
	bestDistance := 5
	for _, k := range kinds {
		if kind != 0 && k != kind {
			continue
		}
		var matches []executor
		if numeric {
			if id <= 0 {
				return best, nil
			}
			matches = []executor{{kind: k, id: id}}
		} else {
			if k == restSoldier { // No ds_*name field on soldier units.
				continue
			}
			query := `SELECT id_character,coalesce(ds_first_name,''),coalesce(ds_family_name,''),coalesce(ds_appellation,''),
 coalesce(iif(?1,cf_name_presented_german,cf_name_presented),'') FROM tkey_character WHERE id_character>0 ORDER BY id_character`
			switch k {
			case gobSkill:
				query = `SELECT id_skill,coalesce(ds_skill_name,''),coalesce(ds_skill_name_german,''),'','' FROM tfix_skill WHERE id_skill>0 ORDER BY id_skill`
			case gobLanguage:
				query = `SELECT id_language,coalesce(ds_language_name,''),coalesce(ds_language_name_german,''),'','' FROM tkey_language WHERE id_language>0 ORDER BY id_language`
			case gobDuty:
				query = `SELECT id_duty_type,coalesce(ds_duty_name,''),coalesce(ds_duty_name_german,''),'','' FROM tfix_duty_type WHERE id_duty_type>0 ORDER BY id_duty_type`
			case gobHabitation:
				query = `SELECT id_habitation,coalesce(ds_habitation_name,''),'','','' FROM tkey_habitation WHERE id_habitation>0 ORDER BY id_habitation`
			case gobBuilding, gobDungeon:
				table := findTables[k]
				query = `SELECT id_` + table + `,coalesce(ds_` + table + `_name,''),coalesce(ds_` + table + `_name_german,''),'','' FROM tkey_` + table + ` WHERE id_` + table + `>0 ORDER BY id_` + table
			case restGroup:
				query = `SELECT id_group,coalesce(iif(?1,ds_group_name_german,ds_group_name),''),
 coalesce(iif(?1,'',ds_group_name_german),''),'','' FROM tkey_group WHERE id_group>0 ORDER BY id_group`
			}
			rows, err := s.db.QueryContext(ctx, query, german)
			if err != nil {
				return best, err
			}
			var exact executor
			count := 0
			distance := 5
			for rows.Next() {
				var first, family, title, shown string
				var a executor
				a.kind = k
				if err := rows.Scan(&a.id, &first, &family, &title, &shown); err != nil {
					rows.Close()
					return best, err
				}
				if strings.EqualFold(name, first) || strings.EqualFold(name, family) || strings.EqualFold(name, title) || strings.EqualFold(name, shown) {
					exact = a
					count++
				}
				first, family, title = strings.TrimSpace(first), strings.TrimSpace(family), strings.TrimSpace(title)
				candidate := cmp.Or(first, title, family)
				if k == restCharacter && strings.Contains(name, " ") {
					candidate = first + " " + family
				}
				if k == restCharacter && name[0] >= 'A' && name[0] <= 'Z' &&
					!strings.HasPrefix(strings.ToUpper(first), name[:1]) && !strings.HasPrefix(strings.ToUpper(family), name[:1]) &&
					!strings.HasPrefix(strings.ToUpper(title), name[:1]) && !strings.HasPrefix(strings.ToUpper(shown), name[:1]) {
					continue
				}
				d := restDistance(name, candidate)
				if k == restGroup && !german || k == gobBuilding || k == gobDungeon || k == gobSkill || k == gobLanguage || k == gobDuty {
					d = min(restDistance(name, first), restDistance(name, family))
				}
				if strings.Contains(name, " ") && strings.Contains(shown, " ") {
					d = min(d, restDistance(name, shown))
				}
				if d < distance {
					distance = d
					matches = nil
				}
				if d == distance && d <= 4 {
					matches = append(matches, a)
				}
			}
			if err := rows.Err(); err != nil {
				return best, err
			}
			if count == 1 {
				if position != 0 {
					best = exact
					bestDistance = 0
					continue
				}
				matches, distance = []executor{exact}, 0
			}
			if distance > bestDistance {
				continue
			}
			if distance < bestDistance {
				best = executor{}
				bestDistance = distance
			}
		}
		for _, a := range matches {
			if best.kind == 0 {
				best = a
				continue
			}
			if position == 0 {
				if a.id < best.id {
					best = a
				}
				continue
			}
			owner, err := s.restOwner(ctx, a)
			if err != nil {
				return best, err
			}
			prior, err := s.restOwner(ctx, best)
			if err != nil {
				return best, err
			}
			if (owner == position && prior != position) || ((owner == position) == (prior == position) && a.id < best.id) {
				best = a
			}
		}
	}
	return best, nil
}

// Levenstein_Metric seeds the first cell with the first-character mismatch.
func restDistance(name, candidate string) int {
	x, y := []rune(name), []rune(strings.ToUpper(candidate))
	if len(y) == 0 || len(x) == 0 {
		return len(x) + len(y)
	}
	if len(x) > len(y)+4 || len(y) > len(x)+4 {
		return 5
	}
	row := make([]int, len(x))
	if x[0] != y[0] {
		row[0] = 1
	}
	for i := 1; i < len(x); i++ {
		row[i] = row[i-1] + 1
	}
	for _, b := range y[1:] {
		prev := row[0]
		row[0]++
		for i := 1; i < len(x); i++ {
			if x[i] != b {
				prev++
			}
			prev, row[i] = row[i], min(prev, row[i]+1, row[i-1]+1)
		}
	}
	return row[len(x)-1]
}

// Location_Of_Until(gob, area) through Location_Of: follow the soul for
// separated characters, then climb containers. It sets the area of a and
// returns the outermost group, which Is_GOB_Available also uses.
func (s *simulation) restArea(ctx context.Context, a *executor) (int, error) {
	a.worldMap, a.x, a.y = 0, 0, 0
	outer := 0
	g := gameObject{kind: a.kind, id: a.id}
	seen := map[gameObject]bool{}
	if g.kind == restGroup {
		locationCycle(seen, g)
		outer = g.id
	}
	for {
		next, err := s.locationOf(ctx, g)
		switch {
		case err != nil:
			return outer, err
		case next.kind == gobArea:
			a.worldMap, a.x, a.y = next.id, next.id2, next.id3
			return outer, nil
		case next.kind == restGroup:
			locationCycle(seen, next)
			outer = next.id
		case next.kind == gobNone:
			return outer, nil
		}
		g = next
	}
}
