// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Val reads a leading number and returns zero if there is none (#30).
var durationPrefix = regexp.MustCompile(`^[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)

type compiledLine struct {
	code, tag, condition, call, en, de string
	forward                            []conditionPart
	date, retries, repeats, runtime    int
	cost, secondPassCost               float64
}

func takeTag(line string) (string, string) {
	label, rest, ok := strings.Cut(line, ":")
	if !ok || strings.Contains(label, "(") || utf8.RuneCountInString(label) > 30 {
		return "", line
	}
	return strings.ToLower(label), strings.TrimSpace(rest)
}

// Compile_Line checks object syntax without looking up runtime state.
func (s *simulation) compileLine(ctx context.Context, m *playerMove, c catalog, line string, tags map[string]int64) (compiledLine, bool, error) {
	var o compiledLine
	o.tag, line = takeTag(line)
	if word, rest, ok := strings.Cut(line, " "); ok && c.matches("IF", word) {
		p := conditionParser{simulation: s, catalog: c, german: m.german, input: strings.NewReplacer("“", `"`, "”", `"`).Replace(rest)}
		_, valid := p.expression(ctx, 1)
		then, body, ok := strings.Cut(strings.TrimSpace(p.input), " ")
		if !valid || p.err != nil || !p.called || !ok || !c.matches("THEN", then) {
			return o, false, p.err
		}
		o.condition, ok = resolveCondition(p.parts, tags)
		if utf8.RuneCountInString(o.condition) > 255 {
			return o, false, nil
		}
		if !ok {
			o.forward = p.parts
		}
		// Compile_Line evaluates the whole condition twice for tags.
		// A failed second pass refunds only one evaluation (#173).
		o.cost = p.cost
		if p.tagged {
			o.cost *= 2
			o.secondPassCost = p.cost
		}
		o.en = c["IF"].name + " " + strings.Join(p.en, " ") + " " + c["THEN"].name + " "
		o.de = c["IF"].germanName + " " + strings.Join(p.de, " ") + " " + c["THEN"].germanName + " "
		inner, body := takeTag(strings.TrimSpace(body))
		if o.tag == "" {
			o.tag = inner
		}
		line = body
	}
	name, args, ok := parseCall(line)
	if !ok {
		return o, false, nil
	}
	if c.matches("SD", name) && o.condition == "" && len(args) <= 1 {
		date := m.defaultDate
		if len(args) == 1 && (args[0].quoted || args[0].text != "") {
			if args[0].quoted {
				var err error
				date, err = s.dateNumber(ctx, args[0].text)
				if err != nil {
					return o, false, err
				}
			} else if offset, ok := args[0].integer(); ok {
				date += offset
			} else {
				return o, false, nil
			}
		}
		if date <= 0 || date > math.MaxInt32 {
			return o, false, nil
		}
		m.defaultDate = date
		o.code = "SD"
		o.cost = c["SD"].cost
		return o, true, nil
	}
	// myr_Set_Urgency has no error handler: CBool must accept the value.
	if c.matches("SU", name) && o.condition == "" && len(args) == 1 {
		text := strings.TrimSpace(args[0].text)
		urgent, err := strconv.ParseFloat(text, 64)
		switch {
		case err == nil:
			m.urgent = urgent != 0
		case strings.EqualFold(text, "true") || strings.EqualFold(text, "false"):
			m.urgent = strings.EqualFold(text, "true")
		default:
			return o, false, nil
		}
		o.code = "SU"
		o.cost = c["SU"].cost
		return o, true, nil
	}
	var d orderDefinition
	var action playerAction
	for code, a := range playerActions {
		if c.matches(code, name) && strings.EqualFold(c[code].routine, a.routine) {
			d, action = c[code], a
			break
		}
	}
	if d.code == "" {
		return o, false, nil
	}
	o.code = d.code
	o.date = s.date
	if d.date {
		o.date = m.defaultDate
	}
	if d.retry {
		o.retries = min(30, m.retries)
	}
	// Get_Compiletime_Params: the first non-date string starts runtime
	// parameters immediately, even if slots for retries/repeats remain.
	for slot, enabled := range []bool{d.date, d.retry, d.repeat} {
		if !enabled {
			continue
		}
		if o.runtime >= len(args) {
			if d.executor {
				return o, false, nil
			}
			o.runtime++ // an Empty slot
			continue
		}
		a := args[o.runtime]
		if a.quoted {
			if slot != 0 || len(a.text) == 0 || a.text[0] < '0' || a.text[0] > '9' || !strings.ContainsAny(a.text, "-:./") {
				break
			}
			var err error
			o.date, err = s.dateNumber(ctx, a.text)
			if err != nil || o.date < 0 {
				return o, false, err
			}
		} else if a.text != "" {
			n, ok := a.integer()
			if !ok {
				return o, false, nil
			}
			switch slot {
			case 0:
				o.date = max(0, o.date+n)
			case 1:
				o.retries = max(0, min(30, n))
			case 2:
				o.repeats = max(0, min(90, n))
			}
		}
		o.runtime++
	}
	if o.date > math.MaxInt32 {
		return o, false, nil
	}
	if !d.executor {
		// myr_REvoke_All_Orders starts its parameters one slot earlier.
		params := args[min(o.runtime, len(args)):]
		if !action.params(params) {
			return o, false, nil
		}
		if d.code == "CALL" && len(params) > 0 {
			if valid, err := s.validObjectPrefix(ctx, params[0], m.german); err != nil || !valid {
				return o, false, err
			}
		}
		return s.finishLine(o, d, args, line), true, nil
	}
	if o.runtime >= len(args) {
		return o, false, nil
	}
	actor := args[o.runtime]
	if !actor.quoted {
		if id, ok := actor.integer(); !ok || id <= 0 {
			return o, false, nil
		}
	}
	object := strings.TrimSpace(actor.text)
	if prefix, value, found := strings.Cut(object, "#"); found {
		object = strings.TrimSpace(value)
		if prefix != "" {
			var valid bool
			allowed := action.kinds
			if d.code == "FIND" { // myr_FIND accepts soldiers only at compile time (#152).
				allowed = []int{restCharacter, restGroup, restSoldier}
			}
			kinds, _ := json.Marshal(allowed)
			// myr_REST and myr_PLuNDer pass no allowed types when compiling.
			err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tfix_game_object WHERE id_game_object BETWEEN 1 AND 39
				AND (ds_input_letters=?1 OR (?2 AND ds_input_letters_german=?1)) AND (?3 IN ('REST','PLND') OR id_game_object IN (SELECT value FROM json_each(?4))))`, prefix, m.german, d.code, string(kinds)).Scan(&valid)
			if err != nil || !valid {
				return o, false, err
			}
		}
	}
	if object == "" {
		return o, false, nil
	}
	if n, err := strconv.ParseFloat(object, 64); err == nil && n <= 0 {
		return o, false, nil
	}
	if !action.params(args[o.runtime+1:]) {
		return o, false, nil
	}
	// GOB_by_Name validates an explicit target prefix against the catalog
	// during compilation, leaving the type check to the action.
	var targets []argument
	params := args[o.runtime+1:]
	switch d.code {
	case "EXIB":
		if len(params) == 1 {
			targets = params
		}
	case "FIND", "EXAB", "EXAH", "VBUI", "VTAV", "ENTB", "HIRE", "DISM", "SWPG", "SEFG", "APLD", "TRWO",
		"ATK", "PLND", "EXDU", "ARR", "ASS", "CAPT", "FREE", "KIDN", "RSC", "SPY", "STRP",
		"BFR", "CONV", "SEDC", "BRB", "THRT", "RVKN", "CAIS", "TRSO", "COSO":
		targets = params[:min(1, len(params))]
	case "TACT", "SPSO":
		targets = params[min(1, len(params)):min(2, len(params))]
	case "STEL": // Each amount followed by another parameter is a name (#182).
		targets = params[:min(1, len(params))]
		for i := 4; i+1 < len(params); i += 2 {
			if params[i].text != "" {
				targets = append(targets, params[i])
			}
		}
	case "TRN", "ADTY", "QUQU", "CWAR":
		targets = params[:min(2, len(params))]
	case "CLRW":
		targets = params[:min(3, len(params))]
	case "SEND":
		targets = append([]argument{}, params[:min(1, len(params))]...)
		if len(params) > 2 {
			targets = append(targets, params[2])
		}
	case "RDTY":
		targets = params[:min(1, len(params))]
	case "TEAC":
		targets = append([]argument{params[0]}, params[min(4, len(params)):]...)
	}
	for _, target := range targets {
		if valid, err := s.validObjectPrefix(ctx, target, m.german); err != nil || !valid {
			return o, false, err
		}
	}
	return s.finishLine(o, d, args, line), true, nil
}

// finishLine charges the line and builds the stored and presented lines.
func (s *simulation) finishLine(o compiledLine, d orderDefinition, args []argument, line string) compiledLine {
	actionCost := d.cost * float64(o.repeats+1)
	o.cost += actionCost
	o.secondPassCost += actionCost
	literals := make([]string, len(args))
	for i, a := range args {
		literals[i] = a.literal()
	}
	o.call = d.routine + "(" + strings.Join(literals, ",") + ")"
	suffix := line[strings.IndexByte(line, '('):]
	o.en += d.name + suffix
	o.de += d.germanName + suffix
	return o
}

func (s *simulation) validObjectPrefix(ctx context.Context, target argument, german bool) (bool, error) {
	prefix, _, ok := strings.Cut(target.text, "#")
	if !ok || strings.TrimSpace(prefix) == "" {
		return true, nil
	}
	var valid bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tfix_game_object WHERE id_game_object BETWEEN 1 AND 39 AND (ds_input_letters=?1 OR (?2 AND ds_input_letters_german=?1)))`, strings.TrimSpace(prefix), german).Scan(&valid)
	return valid, err
}
