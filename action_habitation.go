// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func init() {
	// myr_ENTer_Habitation (morg_player_order_code:4301) and
	// myr_EXIt_Habitation (:5609). Every option after the target is a
	// Boolean or an unrestricted Double, which always passes
	// Check_Parameters_Correctness. Only the target syntax can fail.
	// Because of #95, neither order reaches relocation, tolls, guards,
	// bribes, sneaking, fighting or harbor exits, so those branches are not
	// ported; #96 lists the defects that a fix for #95 would expose.
	playerActions["ENTH"] = playerAction{routine: "myr_ENTer_Habitation", kinds: []int{restCharacter, restGroup}, maxParams: 10,
		params: func(args []argument) bool { return len(args) <= 10 && habitationSyntax(args) },
		run: func(s *simulation, ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
			target, err := s.habitationTarget(ctx, args)
			if err != nil {
				return r, err
			}
			err = s.habitationEnsure(ctx, o, &r, people, &target, true, 4, "a town was to be entered", "eine Stadt betreten werden sollte")
			return r, err
		}}
	playerActions["EXIH"] = playerAction{routine: "myr_EXIt_Habitation", kinds: []int{restCharacter, restGroup}, maxParams: 5,
		params: func(args []argument) bool { return len(args) <= 5 },
		run: func(s *simulation, ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
			// Exit_Habitation (msim_enter_habitation:4364) passes
			// Location_Of_Until(..., gci_HABITATION) as the target. It
			// has no allowed types, so only its name could be used, and
			// the leading sentence has no marker for it.
			err := s.habitationEnsure(ctx, o, &r, people, nil, false, 13, "a town was to be left", "eine Stadt verlassen werden sollte")
			return r, err
		}}
}

// habitationObject is a Game_Object: id2 and id3 are area coordinates.
type habitationObject struct{ kind, id, x, y int }

// GOB_by_Name with b_syntax_check_only (morg_player_order_execution:1685).
// An empty or zero target returns before the check and so passes.
func habitationSyntax(args []argument) bool {
	if len(args) == 0 {
		return true
	}
	text := strings.TrimSpace(args[0].text)
	if n, err := strconv.ParseFloat(text, 64); text == "" || err == nil && n == 0 {
		return true
	}
	if _, tail, ok := strings.Cut(text, "#"); ok {
		text = strings.TrimSpace(tail)
	}
	if text == "" {
		return false
	}
	n, err := strconv.ParseFloat(text, 64)
	return err != nil || n > 0
}

// GOB_by_Name(target, , , , Array(gci_HABITATION)). Numeric references
// participate even if missing. A name is matched exactly, then by the
// smallest Levenstein_Metric distance up to four; ties take the lower ID.
// A type prefix for another kind of object resolves only numeric IDs.
func (s *simulation) habitationTarget(ctx context.Context, args []argument) (habitationObject, error) {
	if len(args) < 2 {
		return habitationObject{}, nil
	}
	name := strings.TrimSpace(args[1].text)
	kind := 13
	if prefix, tail, ok := strings.Cut(name, "#"); ok {
		name = strings.TrimSpace(tail)
		if prefix = strings.TrimSpace(prefix); prefix != "" {
			err := s.db.QueryRowContext(ctx, `SELECT id_game_object FROM tfix_game_object WHERE ds_input_letters=? ORDER BY id_game_object LIMIT 1`, prefix).Scan(&kind)
			if errors.Is(err, sql.ErrNoRows) {
				return habitationObject{}, nil
			}
			if err != nil {
				return habitationObject{}, err
			}
		}
	}
	if id, numeric := (argument{text: name}).integer(); numeric {
		if id <= 0 {
			return habitationObject{}, nil
		}
		return habitationObject{kind: kind, id: id}, nil
	}
	if name == "" || kind != 13 {
		return habitationObject{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id_habitation,coalesce(ds_habitation_name,'') FROM tkey_habitation WHERE id_habitation>0 ORDER BY id_habitation`)
	if err != nil {
		return habitationObject{}, err
	}
	defer rows.Close()
	name = strings.ToUpper(strings.Join(strings.Fields(name), " "))
	best, distance := habitationObject{}, 5
	for rows.Next() {
		var id int
		var town string
		if err := rows.Scan(&id, &town); err != nil {
			return habitationObject{}, err
		}
		d := restDistance(name, strings.TrimSpace(town))
		if strings.EqualFold(name, town) {
			d = 0
		}
		if d < distance {
			best, distance = habitationObject{kind: 13, id: id}, d
		}
	}
	return best, rows.Err()
}

// Location_Of (mstd_game_object:797) for characters (soul if separated)
// and groups. Groups test the parent group first.
func (s *simulation) habitationLocation(ctx context.Context, a executor) (habitationObject, error) {
	query := `SELECT iif(db_separated_soul,fi_soul_map,fi_body_map),iif(db_separated_soul,fi_soul_x_coord,fi_body_x_coord),iif(db_separated_soul,fi_soul_y_coord,fi_body_y_coord),
 iif(db_separated_soul,fi_soul_in_habitation,fi_habitation),iif(db_separated_soul,fi_soul_in_building,fi_building),
 iif(db_separated_soul,fi_soul_in_dungeon,fi_dungeon),iif(db_separated_soul,fi_soul_in_group,fi_group),0 FROM tkey_character WHERE id_character=?`
	if a.kind == restGroup {
		query = `SELECT fi_map,fi_x_coord,fi_y_coord,fi_habitation,fi_building,fi_dungeon,0,fi_parent_group FROM tkey_group WHERE id_group=?`
	}
	var world, x, y, town, building, dungeon, group, parent sql.NullInt64
	err := s.db.QueryRowContext(ctx, query, a.id).Scan(&world, &x, &y, &town, &building, &dungeon, &group, &parent)
	if errors.Is(err, sql.ErrNoRows) {
		return habitationObject{}, nil
	}
	switch {
	case err != nil:
		return habitationObject{}, err
	case parent.Int64 > 0:
		return habitationObject{kind: restGroup, id: int(parent.Int64)}, nil
	case world.Int64 > 0:
		return habitationObject{kind: 4, id: int(world.Int64), x: int(x.Int64), y: int(y.Int64)}, nil
	case town.Int64 > 0:
		return habitationObject{kind: 13, id: int(town.Int64)}, nil
	case building.Int64 > 0:
		return habitationObject{kind: 5, id: int(building.Int64)}, nil
	case dungeon.Int64 > 0:
		return habitationObject{kind: 8, id: int(dungeon.Int64)}, nil
	case group.Int64 > 0:
		return habitationObject{kind: restGroup, id: int(group.Int64)}, nil
	}
	return habitationObject{}, nil
}

// The naming part of Check_GOB_OK (mstd_character_actions_check:314).
// A missing object, or a character, group or building of another
// position, becomes "this <type>". Building ownership uses the cached
// cf_ordering_game_position instead of a fresh Game_Position_Of.
func (s *simulation) habitationName(ctx context.Context, g habitationObject, position int) (string, string, error) {
	var en, de sql.NullString
	var owner int
	var query string
	switch g.kind {
	case 4:
		query = `SELECT ds_map_name,ds_map_name_german,0 FROM tkey_map WHERE id_map=?`
	case restCharacter:
		query = `SELECT coalesce(nullif(cf_name_presented,''),concat(ds_first_name,' ',ds_family_name)),
 coalesce(nullif(cf_name_presented_german,''),concat(ds_first_name,' ',ds_family_name)),0 FROM tkey_character WHERE id_character=?`
	case 5:
		query = `SELECT ds_building_name,ds_building_name_german,coalesce(cf_ordering_game_position,0) FROM tkey_building WHERE id_building=?`
	case 8:
		query = `SELECT ds_dungeon_name,ds_dungeon_name_german,0 FROM tkey_dungeon WHERE id_dungeon=?`
	case restGroup:
		query = `SELECT ds_group_name,ds_group_name_german,0 FROM tkey_group WHERE id_group=?`
	case 13:
		query = `SELECT ds_habitation_name,ds_habitation_name,0 FROM tkey_habitation WHERE id_habitation=?`
	}
	exists := false
	if query != "" {
		err := s.db.QueryRowContext(ctx, query, g.id).Scan(&en, &de, &owner)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", "", err
		}
		exists = err == nil
	}
	if exists && (g.kind == restCharacter || g.kind == restGroup) {
		var err error
		if owner, err = s.restOwner(ctx, executor{kind: g.kind, id: g.id}); err != nil {
			return "", "", err
		}
	}
	if !exists || (g.kind == restCharacter || g.kind == restGroup || g.kind == 5) && owner != position {
		var thing, sache string
		var gender int
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_game_object_name,'thing'),coalesce(ds_game_object_name_german,'Sache'),coalesce(fi_name_gender_german,1)
 FROM tfix_game_object WHERE id_game_object=?`, g.kind).Scan(&thing, &sache, &gender)
		if errors.Is(err, sql.ErrNoRows) {
			thing, sache, gender = "thing", "Sache", 1
		} else if err != nil {
			return "", "", err
		}
		// Demonstrative_Pronoun, nominative singular (mstd_grammar:178).
		return "this " + thing, map[int]string{1: "diese", 2: "dieser", 3: "dieses"}[gender] + " " + sache, nil
	}
	if g.kind == 4 {
		// Area_Name with the map name (mstd_terrain_and_area:1368).
		coords := fmt.Sprintf(" (%d/%d)", g.x, g.y)
		return en.String + coords, de.String + coords, nil
	}
	return en.String, de.String, nil
}

// Get_Text and Fill_Template_Text_List without appending to the report.
func (s *simulation) habitationText(ctx context.Context, id int, en, de []any) (string, string, error) {
	var text, german string
	err := s.db.QueryRowContext(ctx, `UPDATE tkey_text SET dl_times_used=dl_times_used+1 WHERE id_text=? RETURNING coalesce(dm_text,''),coalesce(dm_text_german,'')`, id).Scan(&text, &german)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, "mstd_string_and_text: Get_Text", fmt.Sprintf("Unknown text #%d", id))
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	return s.fillTemplate(ctx, text, false, en), s.fillTemplate(ctx, german, true, de), nil
}

// Concat_Sentences (mstd_string_and_text): a space only after punctuation.
func habitationConcat(a, b string) string {
	trimmed := strings.TrimRight(a, " ")
	switch {
	case trimmed == "":
		return a + b
	case strings.ContainsAny(trimmed[len(trimmed)-1:], ".;:,!?'\""):
		return trimmed + " " + strings.TrimLeft(b, " ")
	case strings.HasSuffix(trimmed, ")"):
		if rest := strings.TrimLeft(b, " "); rest != "" && strings.ContainsAny(rest[:1], ".;:,)!?'\"") {
			return trimmed + rest
		}
		return trimmed + " " + strings.TrimLeft(b, " ")
	}
	return a + b
}

// Ensure_Correct_Action_Parameters (mstd_character_actions_check:1164) as
// called by Simulation_Preparation_For_Entering (msim_enter_habitation:1665)
// and Exit_Habitation (:4364). Both calls pass no d_hiddeness_of_target,
// and the find routine is on by default. Once every other check passes,
// Check_Same_Physical_Location (:880) evaluates CSng on that missing
// Variant, raises a type mismatch and its handler returns False. Neither
// order therefore gets past this check (#95). Enter_Habitation and
// Exit_Habitation then return gci_EXE_USER_ERROR without using any time.
func (s *simulation) habitationEnsure(ctx context.Context, o executionOrder, r *orderResult, people []restMember, target *habitationObject, typedTarget bool, locationKind int, action, aktion string) error {
	a := r.actor
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return err
	}
	location, err := s.habitationLocation(ctx, a)
	if err != nil {
		return err
	}
	// Check_GOB_OK: the executor's type was checked by the wrapper.
	var errEn, errDe string
	addError := func(id int, en, de []any) error {
		e, d, err := s.habitationText(ctx, id, en, de)
		errEn, errDe = habitationConcat(errEn, e), habitationConcat(errDe, d)
		return err
	}
	if typedTarget {
		if target.kind == 0 {
			err = addError(2204, []any{date}, []any{datum})
		} else {
			var en, de string
			var exists bool
			if en, de, err = s.habitationName(ctx, *target, o.position); err == nil && target.kind == 13 {
				err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_habitation WHERE id_habitation=?)`, target.id).Scan(&exists)
			}
			if err == nil && !exists {
				err = addError(1929, []any{en}, []any{de})
			}
		}
		if err != nil {
			return err
		}
	}
	locEn, locDe := "somewhere", "irgendwo"
	if location.kind != 0 {
		if locEn, locDe, err = s.habitationName(ctx, location, o.position); err != nil {
			return err
		}
	}
	switch {
	case location.kind == 0:
		err = addError(2210, []any{date}, []any{datum})
	case location.kind == restGroup && locationKind != restGroup:
		err = addError(2231, []any{locEn}, []any{locDe})
	case location.kind != locationKind:
		err = addError(2209, []any{locEn}, []any{locDe})
	}
	if err != nil {
		return err
	}
	// Leading_Sentence_For_User_Error (morg_player_order_execution:2130).
	// The action descriptions have no markers for executor or target.
	leadEn, leadDe := action, aktion
	switch location.kind {
	case 8, 5, 13, 10, 4:
		leadEn, leadDe = leadEn+" in "+locEn, "in "+locDe+" "+leadDe
	}
	lead := true
	report := func(en, de string) error {
		if lead {
			lead = false
			if err := s.orderText(ctx, o, r, 90, []any{date, leadEn}, []any{datum, leadDe}); err != nil {
				return err
			}
		}
		if en == "" && de == "" {
			return nil
		}
		return s.actionFeedback(ctx, o, r, en, de)
	}
	if errEn != "" || errDe != "" {
		// Ensure_Correct_Action_Parameters_Found_Error: one combined text.
		return report(errEn, errDe)
	}
	failed := false
	text := func(id int, name restMember) error {
		failed = true
		en, de, err := s.habitationText(ctx, id, []any{name.en}, []any{name.de})
		if err == nil {
			err = report(en, de)
		}
		return err
	}
	if a.kind == restGroup {
		// Check_Empty_Groups with Group_Size: souls and soldiers in the
		// group and its subgroups.
		size := 0
		for _, p := range people {
			size += p.amount
		}
		if size == 0 {
			var en, de string
			if en, de, err = s.habitationName(ctx, habitationObject{kind: restGroup, id: a.id}, o.position); err != nil {
				return err
			}
			if err := text(2211, restMember{en: en, de: de}); err != nil {
				return err
			}
		}
		// Check_All_Parameters always passes groups: Are_All_Flag_Status
		// finds unflagged direct members through its OR precedence (#40).
	} else if len(people) > 0 {
		// Check_Some_Status runs imprisoned, hospitalized, then dead.
		// Each failure overwrites txt_error, so only the last is shown.
		var imprisoned bool
		if err := s.db.QueryRowContext(ctx, `SELECT coalesce(db_imprisoned,0) FROM tkey_character WHERE id_character=?`, a.id).Scan(&imprisoned); err != nil {
			return err
		}
		id := 0
		for _, c := range []struct {
			on   bool
			text int
		}{{imprisoned, 8190}, {people[0].hospital, 8204}, {people[0].dead, 8182}} {
			if c.on {
				id = c.text
			}
		}
		if id > 0 {
			if err := text(id, people[0]); err != nil {
				return err
			}
		}
	}
	if !failed {
		s.record(ctx, true, "mstd_character_actions_check: Check_Same_Physical_Location", "Type mismatch")
		return report("", "")
	}
	return nil
}
