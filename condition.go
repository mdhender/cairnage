// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Only literal calls from morg_player_expression_code are allowed. Neither
// player input nor a saved condition is evaluated by SQL or a host language.
var conditionCalls = map[string]struct {
	routine          string
	minArgs, maxArgs int
}{
	"ORSU": {"myr_ORder_SUccessful", 1, 2},
	"HASI": {"myr_HAS_Item", 2, 2},
	"HAST": {"myr_HaS_Time_left", 1, 1},
	"HASA": {"myr_HAS_Ableness", 1, 1},
	"INBU": {"myr_INside_Building", 2, 3},
	"INGR": {"myr_INside_Group", 2, 2},
	"INHA": {"myr_INside_Habitation", 2, 4},
	"INSA": {"myr_IN_Same_Area", 2, 2},
	"ISFO": {"myr_IS_my_Follower", 1, 1},
}

type conditionPart struct{ text, label string }

// Substitute only ORSU's first argument, never a matching object name.
func resolveCondition(parts []conditionPart, tags map[string]int64) (string, bool) {
	var line strings.Builder
	ok := true
	for i, part := range parts {
		if i > 0 {
			line.WriteByte(' ')
		}
		if part.label != "" {
			if id := tags[part.label]; id > 0 {
				prefix, suffix, _ := strings.Cut(part.text, "(")
				line.WriteString(prefix + "(" + strconv.FormatInt(id, 10) + suffix)
				continue
			}
			ok = false
		}
		line.WriteString(part.text)
	}
	return line.String(), ok
}

// A catalog means compile and render; without one, read the saved routine
// names and evaluate both operands against the current position's world.
type conditionParser struct {
	*simulation
	catalog                catalog
	input                  string
	position               int
	german, called, tagged bool
	parts                  []conditionPart
	en, de                 []string
	cost                   float64
	err                    error
}

var conditionToken = regexp.MustCompile(`^(?:[\pL_$][\pL_0-9]*|<>|<=|>=|[()=<>])`)

func (p *conditionParser) peek() string {
	p.input = strings.TrimSpace(p.input)
	return conditionToken.FindString(p.input)
}

func (p *conditionParser) matches(code, word string) bool {
	if p.catalog == nil {
		return strings.EqualFold(code, word)
	}
	return p.catalog.matches(code, word)
}

func (p *conditionParser) consume(word, code string) {
	p.input = p.input[len(word):]
	if p.catalog == nil {
		return
	}
	d, ok := p.catalog[code]
	if !ok {
		d = orderDefinition{routine: code, name: word, germanName: word}
	}
	p.parts = append(p.parts, conditionPart{text: d.routine})
	p.en = append(p.en, d.name)
	p.de = append(p.de, d.germanName)
}

// Access comparisons produce True (-1) or False (0). Logical operators
// work on rounded integers, not short-circuiting Go booleans.
func conditionBool(b bool) float64 {
	if b {
		return -1
	}
	return 0
}

func (p *conditionParser) expression(ctx context.Context, minimum int) (float64, bool) {
	// Bound nesting by the maximum length of a saved presentation line.
	if len(p.parts) > 255 {
		return 0, false
	}
	word := p.peek()
	var left float64
	var ok bool
	switch {
	case word == "(":
		p.consume(word, word)
		left, ok = p.expression(ctx, 1)
		if !ok || p.peek() != ")" {
			return 0, false
		}
		p.consume(")", ")")
	case p.matches("NOT", word):
		p.consume(word, "NOT")
		v, valid := p.expression(ctx, 4)
		if !valid {
			return 0, false
		}
		left = float64(^int32(math.RoundToEven(v)))
	case word == "":
		n := durationPrefix.FindString(p.input)
		v, err := strconv.ParseFloat(n, 64)
		if err != nil {
			return 0, false
		}
		left = v
		p.consume(n, n)
	default:
		switch strings.ToUpper(word) {
		case "TRUE", "$YES", "$JA":
			left = -1
			p.consume(word, "True")
		case "FALSE", "$NO", "$NEIN":
			p.consume(word, "False")
		default:
			left, ok = p.call(ctx, word)
			if !ok || p.err != nil {
				return 0, false
			}
		}
	}
	for {
		word = p.peek()
		op, precedence := word, 5
		switch {
		case p.matches("XOR", word):
			op, precedence = "XOR", 1
		case p.matches("OR", word):
			op, precedence = "OR", 2
		case p.matches("AND", word):
			op, precedence = "AND", 3
		case word == "=", word == "<>", word == "<", word == ">", word == "<=", word == ">=":
		default:
			return left, true
		}
		if precedence < minimum {
			return left, true
		}
		p.consume(word, op)
		right, valid := p.expression(ctx, precedence+1)
		if !valid {
			return 0, false
		}
		a, b := int32(math.RoundToEven(left)), int32(math.RoundToEven(right))
		switch op {
		case "=":
			left = conditionBool(left == right)
		case "<>":
			left = conditionBool(left != right)
		case "<":
			left = conditionBool(left < right)
		case ">":
			left = conditionBool(left > right)
		case "<=":
			left = conditionBool(left <= right)
		case ">=":
			left = conditionBool(left >= right)
		case "AND":
			left = float64(a & b)
		case "OR":
			left = float64(a | b)
		case "XOR":
			left = float64(a ^ b)
		}
	}
}

// Quoted strings may contain commas, parentheses, THEN or doubled quotes.
var conditionArgs = regexp.MustCompile(`^\((?:[^"()]|"[^"]*")*\)`)
var conditionConstant = regexp.MustCompile(`"[^"]*"|\$[\pL_0-9]+`)

func (p *conditionParser) call(ctx context.Context, word string) (float64, bool) {
	var code string
	for k, f := range conditionCalls {
		if p.catalog == nil && strings.EqualFold(word, f.routine) || p.catalog.matches(k, word) && strings.EqualFold(p.catalog[k].routine, f.routine) {
			code = k
			break
		}
	}
	if code == "" {
		return 0, false
	}
	body := strings.TrimSpace(p.input[len(word):])
	suffix := conditionArgs.FindString(body)
	p.input = body[len(suffix):]
	call := word + conditionConstant.ReplaceAllStringFunc(suffix, func(s string) string {
		switch strings.ToUpper(s) {
		case "$YES", "$JA":
			return "True"
		case "$NO", "$NEIN":
			return "False"
		}
		return s
	})
	_, args, ok := parseCall(call)
	f := conditionCalls[code]
	if !ok || len(args) < f.minArgs || len(args) > f.maxArgs {
		return 0, false
	}
	p.called = true
	if p.catalog == nil {
		var value float64
		value, p.err = p.conditionValue(ctx, p.position, code, args, call)
		return value, p.err == nil
	}
	d := p.catalog[code]
	part := conditionPart{}
	if code == "ORSU" {
		if args[0].quoted {
			part.label = strings.ToLower(strings.TrimSuffix(args[0].text, ":"))
			if part.label == "" {
				return 0, false
			}
			p.tagged = true
		} else if id, valid := args[0].integer(); !valid || id <= 0 {
			return 0, false
		}
	} else {
		for i, a := range args[:f.minArgs] {
			if code == "HASI" && i == 1 { // only the owner is syntax checked
				break
			}
			var valid bool
			valid, p.err = p.validObjectPrefix(ctx, a, p.german)
			if !valid || p.err != nil || !marketItemSyntax(a) {
				return 0, false
			}
		}
	}
	literals := make([]string, len(args))
	for i, a := range args {
		literals[i] = a.literal()
	}
	if part.label != "" {
		literals[0] = ""
	}
	part.text = d.routine + "(" + strings.Join(literals, ",") + ")"
	p.parts = append(p.parts, part)
	p.en = append(p.en, d.name+suffix)
	p.de = append(p.de, d.germanName+suffix)
	p.cost += d.cost
	return 0, true
}
