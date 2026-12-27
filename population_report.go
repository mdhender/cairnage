// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"regexp"
	"strings"
)

// Texts 690–696 use the habitation name, random lists (including inside
// text 691's first choice), and the habitation/estate indicator 1/2.
var populationChoice = regexp.MustCompile(`<#[R1] "[^<>]*">`)

func (s *simulation) populationText(ctx context.Context, id int, value string) (string, string) {
	var en, de string
	err := s.db.QueryRowContext(ctx, `UPDATE tkey_text SET dl_times_used=dl_times_used+1 WHERE id_text=? RETURNING coalesce(dm_text,''),coalesce(dm_text_german,'')`, id).Scan(&en, &de)
	if err != nil {
		s.record(ctx, true, "mstd_string_and_text: Get_Text", err.Error())
		return "", ""
	}
	fill := func(t string) string {
		for populationChoice.MatchString(t) {
			t = populationChoice.ReplaceAllStringFunc(t, func(token string) string {
				options := strings.Split(token[5:len(token)-2], `","`)
				if token[2] == 'R' {
					return options[int(s.random.Float64()*float64(len(options)))]
				}
				return options[0]
			})
		}
		return strings.ReplaceAll(t, "<#1>", value)
	}
	return fill(en), fill(de)
}

// Effects_Of_Supply_Create_Report (msim_day_end:1818). Only habitations
// reach this point, so the remaining report key is the player position.
func (s *simulation) populationReport(ctx context.Context, loc populationLocation, reports map[int]int, en, de string) {
	intro, einleitung := s.populationText(ctx, 690, loc.name)
	en, de = "\n"+intro+en, "\n"+einleitung+de
	id := reports[loc.position]
	if id == 0 {
		// Read the report type without rewriting its nullable output group (#7).
		err := s.db.QueryRowContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,fi_player_position,dl_module_day,db_non_proportional_font)
			SELECT id_report_type,?,?,?,db_use_non_proportional_font FROM tfix_report_type WHERE id_report_type=10 RETURNING id_report`, s.game, loc.position, s.date).Scan(&id)
		if err != nil {
			s.record(ctx, true, "mstd_report: Create_Report", err.Error())
			return
		}
		reports[loc.position] = id
		header, titel := s.populationText(ctx, 98, "")
		en, de = header+"\n"+en, titel+"\n"+de
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE tdta_report SET dm_text=coalesce(dm_text,'')||?,dm_text_german=coalesce(dm_text_german,'')||? WHERE id_report=?`, en, de, id); err != nil {
		s.record(ctx, true, "mstd_report: Add_Text_to_Report", err.Error())
	}
}
