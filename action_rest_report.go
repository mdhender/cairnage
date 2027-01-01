// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Get_Current_Orders_Report and Link_Report. The scheduler saves the link
// from the order; report-to-object links belong to the action.
func (s *simulation) restLink(ctx context.Context, o executionOrder, r *orderResult, link bool) error {
	a := r.actor
	kind := 3
	if a.kind == restCharacter {
		kind = 4
	} else if a.kind == restSoldier || a.kind == restGroup {
		kind = 7
	}
	if r.report == 0 {
		err := s.db.QueryRowContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,fi_player_position,dl_module_day) VALUES(?,?,?,?) RETURNING id_report`, kind, s.game, o.position, s.date).Scan(&r.report)
		if err != nil {
			return err
		}
	}
	var query string
	switch a.kind {
	case restCharacter:
		query = `INSERT OR IGNORE INTO trel_report_x_character VALUES(?,?)`
		if !link {
			query = `DELETE FROM trel_report_x_character WHERE fi_report=? AND fi_character=?`
		}
	case restGroup:
		query = `INSERT OR IGNORE INTO trel_report_x_group VALUES(?,?)`
		if !link {
			query = `DELETE FROM trel_report_x_group WHERE fi_report=? AND fi_group=?`
		}
	case restSoldier:
		// Link_Report forwards to the group; Unlink_Report lacks this case.
		query = `INSERT OR IGNORE INTO trel_report_x_group SELECT ?,fi_group FROM tkey_soldier_unit WHERE id_soldier_unit=?`
	default:
		return nil
	}
	_, err := s.db.ExecContext(ctx, query, r.report, a.id)
	return err
}

func (s *simulation) restDate(ctx context.Context) (string, string, error) {
	return s.fancyDate(ctx, s.date)
}

type gameDay struct {
	day, year               int
	month, monat, era, zeit string
}

// Get_Day_of_Month, Get_Month and Get_Year for a module day.
func (s *simulation) gameDay(ctx context.Context, date int) (gameDay, error) {
	var d gameDay
	err := s.db.QueryRowContext(ctx, `WITH months AS (SELECT *,sum(di_number_of_days) OVER (ORDER BY id_month) last_day,
 sum(di_number_of_days) OVER () year_length FROM tfix_month WHERE id_month>0),
 dates AS (SELECT *,dl_scenario_starting_day+?1-2 elapsed FROM months CROSS JOIN tkey_Mystic_Realms_scenario WHERE id_scenario=?2)
 SELECT elapsed%year_length+1-last_day+di_number_of_days,dl_scenario_starting_year+elapsed/year_length,
 coalesce(ds_month_name,id_month),coalesce(ds_month_name_german,id_month),coalesce(ds_year_name,''),coalesce(ds_year_name_german,'')
 FROM dates WHERE elapsed%year_length<last_day ORDER BY id_month LIMIT 1`, date, s.scenario).Scan(&d.day, &d.year, &d.month, &d.monat, &d.era, &d.zeit)
	return d, err
}

// Datenumber_to_Fancystring (mstd_date) in both languages.
func (s *simulation) fancyDate(ctx context.Context, date int) (string, string, error) {
	d, err := s.gameDay(ctx, date)
	if err != nil {
		return "", "", err
	}
	day, year, month, monat, era, zeit := d.day, d.year, d.month, d.monat, d.era, d.zeit
	suffix := "th"
	if day < 11 || day > 13 {
		switch day % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strings.TrimSpace(fmt.Sprintf("%d%s of %s %d %s", day, suffix, month, year, era)), strings.TrimSpace(fmt.Sprintf("%d. %s %d %s", day, monat, year, zeit)), nil
}

var restVerb = regexp.MustCompile(`<#[2] "([^"]*)"(?:,"([^"]*)")?>`)

func (s *simulation) restReport(ctx context.Context, o executionOrder, r *orderResult, id int, en, de string, amount int) error {
	// Texts 68 and 69 reject an object of another position and unlink the
	// executor from the report.
	if r.report == 0 || id == 68 || id == 69 {
		if err := s.restLink(ctx, o, r, id != 68 && id != 69); err != nil {
			return err
		}
	}
	var text, german string
	err := s.db.QueryRowContext(ctx, `UPDATE tkey_text SET dl_times_used=dl_times_used+1 WHERE id_text=? RETURNING coalesce(dm_text,''),coalesce(dm_text_german,'')`, id).Scan(&text, &german)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, "mstd_string_and_text: Get_Text", fmt.Sprintf("Unknown text #%d", id))
		return nil
	}
	if err != nil {
		return err
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return err
	}
	if id == 90 {
		var desc, beschreibung string
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_order_description,'<#1>'),coalesce(ds_order_description_german,'<#1>') FROM tfix_order WHERE id_order_code='REST'`).Scan(&desc, &beschreibung)
		if err != nil {
			return err
		}
		en = strings.ReplaceAll(desc, "<#1>", en)
		de = strings.ReplaceAll(beschreibung, "<#1>", de)
	}
	fill := func(t, date, name string) string {
		if id == 79 || id == 80 {
			// The third insertion is sex for characters. With no insertion
			// for units, Fill_Special_Templates chooses a random alternative.
			t = supplyChoice.ReplaceAllStringFunc(t, func(tag string) string {
				options := strings.Split(tag[5:len(tag)-2], `","`)
				if r.actor.kind == restGroup {
					return options[int(s.random.Float64()*float64(len(options)))]
				}
				return options[min(max(amount, 1), len(options))-1]
			})
		}
		if id >= 9213 {
			t = restVerb.ReplaceAllStringFunc(t, func(word string) string {
				parts := restVerb.FindStringSubmatch(word)
				if amount != 1 && parts[2] != "" {
					return parts[2]
				}
				return parts[1]
			})
			return strings.NewReplacer("<#1>", date, "<#2>", strconv.Itoa(amount), "<#3>", name).Replace(t)
		}
		if id > 90 {
			return strings.ReplaceAll(t, "<#1>", name)
		}
		return strings.NewReplacer("<#1>", date, "<#2>", name).Replace(t)
	}
	return s.actionFeedback(ctx, o, r, fill(text, date, en), fill(german, datum, de))
}

func (s *simulation) actionFeedback(ctx context.Context, o executionOrder, r *orderResult, en, de string) error {
	if r.report == 0 {
		if err := s.restLink(ctx, o, r, true); err != nil {
			return err
		}
	}
	_, err := s.db.ExecContext(ctx, `UPDATE tdta_report SET dm_text=coalesce(dm_text||char(10),'')||?,dm_text_german=coalesce(dm_text_german||char(10),'')||? WHERE id_report=?`, en, de, r.report)
	return err
}
