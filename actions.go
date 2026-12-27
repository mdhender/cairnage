// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
	"math"
	"slices"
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
	// run executes after the shared ownership, availability and time checks.
	run func(s *simulation, ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error)
}

var playerActions = map[string]playerAction{}

func (a playerAction) accepts(kind int) bool { return slices.Contains(a.kinds, kind) }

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
	for start := strings.Index(t, "<"); start >= 0; start = strings.Index(t, "<") {
		end := start + 1
		for end < len(t) && t[end] != ' ' && t[end] != '"' && t[end] != '>' {
			end++
		}
		classifier := strings.TrimSpace(t[start+1 : end])
		// Find_Right_End_of_Classifier skips quoted list elements.
		stop, quoted := end, false
		for stop < len(t) && (quoted || t[stop] != '>') {
			if t[stop] == '"' {
				quoted = !quoted
			}
			stop++
		}
		var options []string
		if list := strings.TrimSpace(t[end:stop]); strings.HasPrefix(list, `"`) && strings.HasSuffix(list, `"`) && len(list) > 1 {
			options = strings.Split(list[1:len(list)-1], `","`)
		}
		pick := func() string {
			if len(options) == 0 {
				return ""
			}
			return options[int(s.random.Float64()*float64(len(options)))]
		}
		filling := ""
		switch {
		case classifier == "#R":
			filling = pick()
		case strings.HasPrefix(classifier, "#"):
			n, err := strconv.Atoi(classifier[1:])
			if err != nil {
				s.record(ctx, true, "mstd_string_and_text: Fill_Special_Templates", "Unknown or illegal template class <"+classifier+">")
				break
			}
			if n < 1 || n > len(values) {
				filling = pick()
				break
			}
			switch v := values[n-1].(type) {
			case string:
				filling = v
			case nil:
				filling = pick()
			default:
				var x float64
				if i, ok := v.(int); ok {
					x = float64(i)
				} else {
					x = v.(float64)
				}
				if len(options) == 0 {
					filling = formatNumber(x, german)
				} else {
					filling = options[min(max(int(math.RoundToEven(x)), 1), len(options))-1]
				}
			}
		default:
			s.record(ctx, true, "mstd_string_and_text: Fill_Special_Templates", "Unknown or illegal template class <"+classifier+">")
		}
		if stop < len(t) {
			stop++
		}
		t = t[:start] + filling + t[stop:]
	}
	if dot := strings.Index(t, "."); dot >= 0 {
		t = capitalize(t)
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
