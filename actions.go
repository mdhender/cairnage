// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// playerAction is one supported tfix_order entry. Each family registers its
// orders from an init function in its own file.
type playerAction struct {
	routine string
	// kinds are the executor types the wrapper passes to GOB_by_Name.
	kinds []int
	// params is the wrapper's compile-time Check_Parameters_Correctness for
	// the parameters after the executor.
	params func(args []argument) bool
	// maxParams bounds the parameters after the executor at execution,
	// because imported queues bypass the compiler. Negative means no limit.
	maxParams int
	// ownerOnly skips the availability and time checks after ownership.
	ownerOnly bool
	// run executes after the shared ownership, availability and time checks.
	// Actions without kinds have no executor and run with no checks.
	run func(s *simulation, ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error)
}

var playerActions = map[string]playerAction{}

// Get_Optional_Parameters treats an omitted or Null parameter as missing.
func optionalMissing(args []argument, i int) bool {
	return i >= len(args) || !args[i].quoted && args[i].text == ""
}

// Get_Optional_Parameters with vbBoolean. Words are compared without case.
func optionalBool(args []argument, i int, def bool) bool {
	if optionalMissing(args, i) {
		return def
	}
	text := strings.TrimSpace(args[i].text)
	if n, err := strconv.ParseFloat(text, 64); err == nil {
		return n != 0
	}
	switch strings.ToLower(text) {
	case "yes", "true", "on", "ja", "wahr", "an":
		return true
	case "no", "false", "off", "nein", "falsch", "aus":
		return false
	}
	n, _ := strconv.ParseFloat(durationPrefix.FindString(text), 64)
	return n != 0
}

// Get_Optional_Parameters with vbDouble: CDbl, or Val for other text (#30).
func optionalFloat(args []argument, i int, def float64) float64 {
	if optionalMissing(args, i) {
		return def
	}
	text := strings.TrimSpace(args[i].text)
	if n, err := strconv.ParseFloat(text, 64); err == nil {
		return n
	}
	n, _ := strconv.ParseFloat(durationPrefix.FindString(text), 64)
	return n
}

// Get_Optional_Parameters with vbLong.
func optionalLong(args []argument, i int, def int) int {
	if optionalMissing(args, i) {
		return def
	}
	return int(math.RoundToEven(optionalFloat(args, i, 0)))
}

func optionalString(args []argument, i int, def string) string {
	if optionalMissing(args, i) {
		return def
	}
	return args[i].text
}

// Check_Parameters_Correctness for a Boolean. Any value converts, so only a
// required parameter can fail.
func checkBool(args []argument, i int, missingOK bool) bool {
	return missingOK || !optionalMissing(args, i)
}

// Check_Parameters_Correctness for vbDouble or vbLong.
func checkNumber(args []argument, i int, missingOK, zeroOK, negativeOK bool) bool {
	if optionalMissing(args, i) {
		return missingOK
	}
	if strings.TrimSpace(args[i].text) == "" {
		return true
	}
	n := optionalFloat(args, i, 0)
	return (zeroOK || n != 0) && (negativeOK || n >= 0)
}

// Get_GOBs_Time_Left: the least time of any member, or one second.
func gobTimeLeft(people []restMember) float64 {
	if len(people) == 0 {
		return 1. / 86400
	}
	least := people[0].time
	for _, p := range people[1:] {
		least = min(least, p.time)
	}
	return least
}

// Reduce_GOBs_Time_Left. A negative limit means none was passed.
func (s *simulation) reduceTime(ctx context.Context, people []restMember, used, limit float64, status int) error {
	if used <= 0 {
		if status >= 5 && status <= 7 {
			s.record(ctx, false, "morg_player_order_execution: Reduce_GOBs_Time_Left", "Possibly no time used in the current character order")
		}
		return nil
	}
	for _, p := range people {
		query := `UPDATE tkey_character SET dn_time_left=iif(?2<0,coalesce(dn_time_left,0)-?1,min(coalesce(dn_time_left,0)-?1,?2)) WHERE id_character=?3`
		if p.kind == restSoldier {
			query = `UPDATE tkey_soldier_unit SET dn_time_left=iif(?2<0,coalesce(dn_time_left,0)-?1,min(coalesce(dn_time_left,0)-?1,?2)) WHERE id_soldier_unit=?3`
		}
		if _, err := s.db.ExecContext(ctx, query, used, limit, p.id); err != nil {
			return err
		}
	}
	return nil
}

// Preparation_Days_Over. It returns whether the threshold is reached, the
// accumulated days and d_time, the base the wrapper charges against.
func preparationOver(r *orderResult, days, required float64) (bool, float64, float64) {
	today := days
	if days > 0 {
		r.preparation += days
		days = r.preparation
	}
	over := days >= required
	if !over && days > 0 {
		return false, days, days + today
	}
	return over, days, today
}

// Get_Text and Fill_Template_Text_List, appended to the order's report.
func (s *simulation) orderText(ctx context.Context, o executionOrder, r *orderResult, id int, en, de []any) error {
	var text, german string
	err := s.db.QueryRowContext(ctx, `UPDATE tkey_text SET dl_times_used=dl_times_used+1 WHERE id_text=? RETURNING coalesce(dm_text,''),coalesce(dm_text_german,'')`, id).Scan(&text, &german)
	if err != nil {
		s.record(ctx, true, "mstd_string_and_text: Get_Text", fmt.Sprintf("Unknown text #%d", id))
		return nil
	}
	return s.actionFeedback(ctx, o, r, s.fillTemplate(ctx, text, false, en), s.fillTemplate(ctx, german, true, de))
}

// Format_Number with VBA Format's 15 significant digits.
func formatNumber(v float64, german bool) string {
	v, _ = strconv.ParseFloat(strconv.FormatFloat(v, 'g', 15, 64), 64)
	text := strconv.FormatFloat(v, 'f', -1, 64)
	if german {
		text = strings.Replace(text, ".", ",", 1)
	}
	return text
}

// Fill_Template_String and Fill_Special_Templates (mstd_string_and_text:440,
// 544). Insertions are strings, numbers or nil for Null.
func (s *simulation) fillTemplate(ctx context.Context, t string, german bool, values []any) string {
	return s.fillTemplateCase(ctx, t, german, values, true)
}

// fillTemplateCase is Fill_Template_String with b_capitalize_first_letter.
// Without it only the first letter stays as it is; later sentences are
// still capitalized.
func (s *simulation) fillTemplateCase(ctx context.Context, t string, german bool, values []any, capitalizeFirst bool) string {
	if len(values) == 0 {
		return t
	}
	for i, v := range values {
		marker := fmt.Sprintf("<#%d>", i+1)
		switch v := v.(type) {
		case string:
			t = strings.ReplaceAll(t, marker, v)
		case float64:
			t = strings.ReplaceAll(t, marker, formatNumber(v, german))
		case int:
			t = strings.ReplaceAll(t, marker, strconv.Itoa(v))
		}
	}
	t = s.specialTemplates(ctx, t, german, values)
	if dot := strings.Index(t, "."); dot >= 0 {
		if capitalizeFirst {
			t = capitalize(t)
		}
		for dot > 0 && dot < len(t)-2 {
			if c := t[dot-1 : dot]; c != strings.ToUpper(c) {
				t = t[:dot+2] + capitalize(t[dot+2:])
			}
			next := strings.Index(t[dot+1:], ". ")
			if next < 0 {
				break
			}
			dot += next + 1
		}
	}
	return strings.ReplaceAll(strings.ReplaceAll(t, ",,", ","), ",.", ".")
}

// templateNumber reads an insertion as VBA's IsNumeric would.
func templateNumber(v any) (float64, bool) {
	switch v := v.(type) {
	case int:
		return float64(v), true
	case float64:
		return v, true
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return n, err == nil
	}
	return 0, false
}

// Fill_Special_Templates (mstd_string_and_text:544). Each pass fills the
// first remaining "<#" template and every identical copy of it, then
// searches again from the start, so nested templates fill in turn. An
// error ends the pass and leaves the remaining templates as they are.
func (s *simulation) specialTemplates(ctx context.Context, t string, german bool, values []any) string {
	const proc = "mstd_string_and_text: Fill_Special_Templates"
	var fixed [10]float64
	for start := strings.Index(t, "<#"); start >= 0; start = strings.Index(t, "<#") {
		end := start + 2
		for end < len(t) && t[end] != ' ' && t[end] != '"' && t[end] != '>' {
			end++
		}
		classifier := strings.TrimSpace(t[start+2 : end])
		stop := templateEnd(t, end)
		options := selectionList(t[end:stop])
		param := func(suffix string) (int, bool) {
			n, err := strconv.Atoi(strings.TrimSuffix(classifier, suffix))
			return n - 1, err == nil && n >= 1 && n <= len(values)
		}
		filling := ""
		number, numeric := strconv.Atoi(classifier)
		switch {
		case classifier == "":
			s.record(ctx, true, proc, "Empty template class identifier given")
		case numeric == nil:
			i := number - 1
			switch {
			case i < 0 || i >= len(values):
				if len(options) > 0 {
					filling = options[int(s.random.Float64()*float64(len(options)))]
				} else {
					s.record(ctx, true, proc, fmt.Sprintf("Template #%d does not have a fill parameter", number))
				}
			case values[i] == nil:
				if len(options) > 0 {
					// Int(Rnd*(UBound+1)) on a one-based list can draw 0.
					k := int(s.random.Float64() * float64(len(options)+1))
					if k == 0 {
						s.record(ctx, true, proc, "Subscript out of range")
						return t
					}
					filling = options[k-1]
				}
			default:
				x, ok := templateNumber(values[i])
				if !ok {
					filling = fmt.Sprint(values[i])
				} else if len(options) == 0 {
					filling = formatNumber(x, german)
					if text, isText := values[i].(string); isText {
						filling = text
					}
				} else {
					filling = options[min(max(int(math.RoundToEven(x)), 1), len(options))-1]
				}
			}
		case classifier == "R":
			if len(options) > 0 {
				filling = options[int(s.random.Float64()*float64(len(options)))]
			}
		case len(classifier) == 2 && classifier[0] == 'R' && classifier[1] >= '0' && classifier[1] <= '9':
			k := classifier[1] - '0'
			if fixed[k] == 0 {
				fixed[k] = s.random.Float64()
			}
			if len(options) > 0 {
				filling = options[int(fixed[k]*float64(len(options)))]
			}
		case strings.HasSuffix(classifier, "+POSSESSIVE"):
			if i, ok := param("+POSSESSIVE"); ok {
				filling = possessiveNoun(fmt.Sprint(values[i]), german)
			} else {
				s.record(ctx, true, proc, "Template "+classifier+" does not have a fill parameter")
			}
		case strings.HasSuffix(classifier, "+ID"):
			if i, ok := param("+ID"); ok {
				if _, ok := templateNumber(values[i]); !ok {
					// Report_ID_Format(CLng(...)) raises a type mismatch.
					s.record(ctx, true, proc, "Type mismatch")
					return t
				}
			}
			s.record(ctx, true, proc, "Unsupported template class <#"+classifier+">")
		default:
			// MONEY and +MONEY need Money_Name; no supported order uses them.
			s.record(ctx, true, proc, "Unknown or unsupported template class <#"+classifier+">")
		}
		if stop < len(t) {
			stop++
		}
		t = strings.ReplaceAll(t, t[start:stop], filling)
	}
	return t
}

// Find_Right_End_of_Classifier counts nested "<#" markers.
func templateEnd(t string, i int) int {
	depth := 0
	for ; i < len(t); i++ {
		switch {
		case t[i] == '>' && depth == 0:
			return i
		case t[i] == '>':
			depth--
		case strings.HasPrefix(t[i:], "<#"):
			depth++
		}
	}
	return len(t)
}

// Parse_Selection_List: comma-separated elements, quoted or trimmed. After a
// quoted element only the next comma starts another one, so in
// `"a";"b"` the list holds just "a". Nested templates stay in the element.
func selectionList(list string) []string {
	list = strings.TrimSpace(list)
	var out []string
	for i := 0; i < len(list); {
		if !strings.HasPrefix(strings.TrimLeft(list[i:], " "), `"`) {
			next := strings.IndexByte(list[i+1:], ',')
			if next < 0 {
				return append(out, strings.TrimSpace(list[i:]))
			}
			out = append(out, strings.TrimSpace(list[i:i+1+next]))
			i += next + 2
			continue
		}
		i += strings.IndexByte(list[i:], '"')
		j := i
		for {
			j = elementEnd(list, j+1)
			if j < len(list)-1 && list[j+1] == '"' {
				j++ // a doubled quotation mark
				continue
			}
			break
		}
		out = append(out, strings.ReplaceAll(list[i+1:j], `""`, `"`))
		next := strings.IndexByte(list[min(j+1, len(list)):], ',')
		if next < 0 {
			return out
		}
		i = j + 1 + next + 1
	}
	return out
}

// Find_Right_End_Selection_List_Element: the next quotation mark outside a
// nested template, or the end of the list.
func elementEnd(list string, i int) int {
	depth := 0
	for ; i < len(list); i++ {
		switch {
		case list[i] == '>':
			depth = max(0, depth-1)
		case strings.HasPrefix(list[i:], "<#"):
			depth++
		case list[i] == '"' && depth == 0:
			return i
		}
	}
	return len(list)
}

// Possessive_Form_of_Noun (mstd_grammar:619). Access compares text without
// case.
func possessiveNoun(noun string, german bool) string {
	suffix := ""
	if strings.Contains(noun, "(") {
		i := strings.Index(noun, " (")
		if i < 0 {
			i = strings.Index(noun, "(")
		}
		noun, suffix = noun[:i], noun[i:]
	}
	last := strings.ToLower(noun[max(0, len(noun)-1):])
	switch {
	case german && (last == "s" || last == "z" || last == "x"):
		noun += "es"
	case german:
		noun += "s"
	case last == "s":
		noun += "'"
	default:
		noun += "'s"
	}
	return noun + suffix
}

// Capitalize changes only a-z and the German umlauts ä, ö and ü.
func capitalize(t string) string {
	for _, prefix := range []string{"ä", "ö", "ü"} {
		if strings.HasPrefix(t, prefix) {
			return strings.ToUpper(prefix) + t[len(prefix):]
		}
	}
	if t != "" && t[0] >= 'a' && t[0] <= 'z' {
		return string(t[0]-32) + t[1:]
	}
	return t
}
