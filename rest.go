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
	code, tag, condition, forward, tail, call, en, de string
	date, retries, repeats, runtime                   int
	cost                                              float64
}

func takeTag(line string) (string, string) {
	label, rest, ok := strings.Cut(line, ":")
	if !ok || strings.Contains(label, "(") || utf8.RuneCountInString(label) > 30 {
		return "", line
	}
	return strings.ToLower(label), strings.TrimSpace(rest)
}

// Compile_Line, with Set_Date and Order_Successful
// from morg_player_expression_code:40,185. No runtime object lookup yet.
func (s *simulation) compileLine(ctx context.Context, m *playerMove, c catalog, line string, tags map[string]int64) (compiledLine, bool, error) {
	var o compiledLine
	o.tag, line = takeTag(line)
	if word, rest, ok := strings.Cut(line, " "); ok && c.matches("IF", word) {
		end := strings.IndexByte(rest, ')')
		if end < 0 {
			return o, false, nil
		}
		then, body, ok := strings.Cut(strings.TrimSpace(rest[end+1:]), " ")
		if !ok || !c.matches("THEN", then) {
			return o, false, nil
		}
		name, args, ok := parseCall(rest[:end+1])
		if !ok || !c.matches("ORSU", name) || !strings.EqualFold(c["ORSU"].routine, "myr_ORder_SUccessful") || len(args) < 1 || len(args) > 2 || args[0].text == "" {
			return o, false, nil
		}
		if len(args) == 2 {
			o.tail = "," + args[1].literal()
		}
		target := args[0].literal()
		o.cost = c["ORSU"].cost
		if args[0].quoted {
			label := strings.ToLower(strings.TrimSuffix(args[0].text, ":"))
			if label == "" {
				return o, false, nil
			}
			if id := tags[label]; id != 0 {
				target = strconv.FormatInt(id, 10)
			} else {
				o.forward = label
			}
			o.cost += c["ORSU"].cost // evaluated again after tag substitution
		} else if id, ok := args[0].integer(); !ok || id <= 0 {
			return o, false, nil
		}
		o.condition = c["ORSU"].routine + "(" + target + o.tail + ")"
		suffix := rest[strings.IndexByte(rest, '(') : end+1]
		o.en = c["IF"].name + " " + c["ORSU"].name + suffix + " " + c["THEN"].name + " "
		o.de = c["IF"].germanName + " " + c["ORSU"].germanName + suffix + " " + c["THEN"].germanName + " "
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
	var d orderDefinition
	var action playerAction
	for code, a := range playerActions {
		if c.matches(code, name) && strings.EqualFold(c[code].routine, a.routine) {
			d, action = c[code], a
			break
		}
	}
	if !d.executor {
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
			return o, false, nil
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
	if o.date > math.MaxInt32 || o.runtime >= len(args) {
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
			err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tfix_game_object WHERE id_game_object BETWEEN 1 AND 39
				AND (ds_input_letters=?1 OR (?2 AND ds_input_letters_german=?1)) AND (?3='REST' OR id_game_object IN (SELECT value FROM json_each(?4))))`, prefix, m.german, d.code, string(kinds)).Scan(&valid)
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
	case "FIND", "EXAB", "EXAH", "VBUI", "VTAV", "ENTB", "HIRE", "DISM", "SWPG", "APLD", "TRWO":
		targets = params[:min(1, len(params))]
	case "TRN":
		targets = params[:min(2, len(params))]
	case "TEAC":
		targets = append([]argument{params[0]}, params[min(4, len(params)):]...)
	}
	for _, target := range targets {
		if prefix, _, ok := strings.Cut(target.text, "#"); ok && strings.TrimSpace(prefix) != "" {
			var valid bool
			err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tfix_game_object WHERE id_game_object BETWEEN 1 AND 39 AND (ds_input_letters=?1 OR (?2 AND ds_input_letters_german=?1)))`, strings.TrimSpace(prefix), m.german).Scan(&valid)
			if err != nil || !valid {
				return o, false, err
			}
		}
	}
	o.cost += d.cost * float64(o.repeats+1)
	literals := make([]string, len(args))
	for i, a := range args {
		literals[i] = a.literal()
	}
	o.call = d.routine + "(" + strings.Join(literals, ",") + ")"
	suffix := line[strings.IndexByte(line, '('):]
	o.en += d.name + suffix
	o.de += d.germanName + suffix
	return o, true, nil
}
