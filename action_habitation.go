// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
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
func (s *simulation) habitationTarget(ctx context.Context, args []argument) (gameObject, error) {
	if len(args) < 2 {
		return gameObject{}, nil
	}
	name := strings.TrimSpace(args[1].text)
	kind := 13
	if prefix, tail, ok := strings.Cut(name, "#"); ok {
		name = strings.TrimSpace(tail)
		if prefix = strings.TrimSpace(prefix); prefix != "" {
			err := s.db.QueryRowContext(ctx, `SELECT id_game_object FROM tfix_game_object WHERE ds_input_letters=? ORDER BY id_game_object LIMIT 1`, prefix).Scan(&kind)
			if errors.Is(err, sql.ErrNoRows) {
				return gameObject{}, nil
			}
			if err != nil {
				return gameObject{}, err
			}
		}
	}
	if id, numeric := (argument{text: name}).integer(); numeric {
		if id <= 0 {
			return gameObject{}, nil
		}
		return gameObject{kind: kind, id: id}, nil
	}
	if name == "" || kind != 13 {
		return gameObject{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id_habitation,coalesce(ds_habitation_name,'') FROM tkey_habitation WHERE id_habitation>0 ORDER BY id_habitation`)
	if err != nil {
		return gameObject{}, err
	}
	defer rows.Close()
	name = strings.ToUpper(strings.Join(strings.Fields(name), " "))
	best, distance := gameObject{}, 5
	for rows.Next() {
		var id int
		var town string
		if err := rows.Scan(&id, &town); err != nil {
			return gameObject{}, err
		}
		d := restDistance(name, strings.TrimSpace(town))
		if strings.EqualFold(name, town) {
			d = 0
		}
		if d < distance {
			best, distance = gameObject{kind: 13, id: id}, d
		}
	}
	return best, rows.Err()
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
func (s *simulation) habitationEnsure(ctx context.Context, o executionOrder, r *orderResult, people []restMember, target *gameObject, typedTarget bool, locationKind int, action, aktion string) error {
	a := r.actor
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return err
	}
	location, err := s.locationOf(ctx, gameObject{kind: a.kind, id: a.id})
	if err != nil {
		return err
	}
	// Check_GOB_OK: the executor's type was checked by the wrapper.
	var errEn, errDe string
	addError := func(id int, en, de []any) error {
		e, d := s.filledText(ctx, id, en, de)
		errEn, errDe = habitationConcat(errEn, e), habitationConcat(errDe, d)
		return nil
	}
	if typedTarget {
		if target.kind == 0 {
			err = addError(2204, []any{date}, []any{datum})
		} else {
			var en, de string
			var exists bool
			if en, de, err = s.checkGOBName(ctx, *target, o.position); err == nil && target.kind == 13 {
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
		if locEn, locDe, err = s.checkGOBName(ctx, location, o.position); err != nil {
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
	leadEn, leadDe, err := s.leadingSentence(ctx, o, location, [2]string{}, [2]string{}, [2]string{locEn, locDe}, [2]string{action, aktion})
	if err != nil {
		return err
	}
	lead := true
	report := func(en, de string) error {
		if lead {
			lead = false
			if err := s.orderText(ctx, o, r, 90, leadEn, leadDe); err != nil {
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
		return report(s.filledText(ctx, id, []any{name.en}, []any{name.de}))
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
			if en, de, err = s.checkGOBName(ctx, gameObject{kind: restGroup, id: a.id}, o.position); err != nil {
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
