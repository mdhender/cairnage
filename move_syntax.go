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

type argument struct {
	text   string
	quoted bool
}

func (a argument) integer() (int, bool) {
	n, err := strconv.ParseFloat(a.text, 64)
	n = math.RoundToEven(n) // VBA CLng
	return int(n), err == nil && n >= math.MinInt32 && n <= math.MaxInt32
}

func (a argument) literal() string {
	if a.quoted {
		return "'" + strings.ReplaceAll(a.text, "'", "''") + "'"
	}
	if a.text == "" {
		return "Null"
	}
	return a.text
}

// Parse a single literal call. Never pass player text to a SQL or host
// expression evaluator. Empty slots retain their zero-based parameter index.
func parseCall(line string) (string, []argument, bool) {
	name, body, ok := strings.Cut(strings.TrimSpace(line), "(")
	if !ok || !strings.HasSuffix(body, ")") {
		return "", nil, false
	}
	body = strings.TrimSpace(strings.TrimSuffix(body, ")"))
	name = strings.TrimSpace(name)
	if body == "" {
		return name, nil, true
	}
	body = strings.NewReplacer("“", `"`, "”", `"`).Replace(body)
	var args []argument
	for {
		var a argument
		body = strings.TrimSpace(body)
		if strings.HasPrefix(body, `"`) {
			var closed bool
			for i := 1; i < len(body); i++ {
				if body[i] != '"' {
					continue
				}
				if i+1 < len(body) && body[i+1] == '"' {
					i++
					continue
				}
				a = argument{strings.ReplaceAll(body[1:i], `""`, `"`), true}
				body = strings.TrimSpace(body[i+1:])
				closed = true
				break
			}
			if !closed {
				return "", nil, false
			}
		} else {
			value, _, _ := strings.Cut(body, ",")
			body = body[len(value):]
			value = strings.TrimSpace(strings.Trim(strings.TrimSpace(value), "[]"))
			if strings.ContainsAny(value, `"()$`) {
				return "", nil, false
			}
			if value != "" && !strings.EqualFold(value, "null") {
				a.text = value
				if n, err := strconv.ParseFloat(value, 64); err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
					a.quoted = !strings.EqualFold(value, "true") && !strings.EqualFold(value, "false")
				}
			}
		}
		args = append(args, a)
		if body == "" {
			return name, args, true
		}
		if body[0] != ',' || len(args) >= 6 {
			return "", nil, false
		}
		body = body[1:]
	}
}

var gameDate = regexp.MustCompile(`^(\d+)([-:.])([^.:/-]+)([-:./])(\d+)$`)

// Datestring_to_Number (mstd_date:44). The optional syntax result is not
// inspected by Get_Compiling_Player or Get_Compiletime_Params.
func (s *simulation) dateNumber(ctx context.Context, text string) (int, error) {
	parts := gameDate.FindStringSubmatch(text)
	if parts == nil || parts[2] != parts[4] && !(parts[2] == ":" && parts[4] == "/") {
		return 0, nil
	}
	day, e1 := strconv.ParseInt(parts[1], 10, 32)
	year, e2 := strconv.ParseInt(parts[5], 10, 32)
	if e1 != nil || e2 != nil {
		return 0, nil
	}
	month, err := strconv.Atoi(parts[3])
	if err != nil {
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(min(id_month),0) FROM tfix_month WHERE id_month>0 AND
			(instr(lower(ds_month_name),lower(substr(trim(?1),1,3)))=1 OR instr(lower(ds_month_name_german),lower(substr(trim(?1),1,3)))=1)`, parts[3]).Scan(&month)
		if err != nil {
			return 0, err
		}
	}
	var start, base, length, before int64
	err = s.db.QueryRowContext(ctx, `SELECT dl_scenario_starting_day,dl_scenario_starting_year,
		(SELECT sum(di_number_of_days) FROM tfix_month WHERE id_month>0),
		(SELECT coalesce(sum(di_number_of_days),0) FROM tfix_month WHERE id_month>0 AND id_month<?)
		FROM tkey_Mystic_Realms_scenario WHERE id_scenario=?`, month, s.scenario).Scan(&start, &base, &length, &before)
	if err != nil {
		return 0, err
	}
	if year < 100 {
		year += base / 100 * 100
	}
	return int(day + before - start + (year-base)*length + 1), nil
}
