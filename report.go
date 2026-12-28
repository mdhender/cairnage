// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type reportPosition struct {
	id, mode, last                    int
	first, credit, substitute, format bool
}

// Older compilation reports can echo the submitted credentials (#76).
var moveHeader = regexp.MustCompile(`(?i)\b(begin_mys|beginne_mys|bmys)\s*\([^\r\n]*`)

// Generate_All_Player_Reports (morg_player_report_generate_all:117). A
// substitute is a possible CC, never the account tested for credit. Offline
// we record eligibility without creating a second copy or exposing an address.
func (s *simulation) generateReports(ctx context.Context, dir string) (int, error) {
	if err := os.Mkdir(dir, 0700); err != nil {
		return 0, err
	}
	// #175: the GM record contains fully rendered feedback, not a text ID.
	// Match text 68 at feedback boundaries, including repeated attempts and
	// names containing line breaks. Never resolve names against later ownership.
	var en, de string
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(dm_text),''),coalesce(max(dm_text_german),'')
		FROM tkey_text WHERE id_text=68`).Scan(&en, &de); err != nil {
		return 0, err
	}
	refusals := make(map[*regexp.Regexp]string)
	for _, text := range []struct{ template, safe string }{
		{en, "Order refused: you do not control this executor."},
		{de, "Befehl abgelehnt: Ihr habt hier keine Befehlsgewalt."},
	} {
		if !strings.Contains(text.template, "<#2>") {
			continue
		}
		pattern := strings.NewReplacer("<#1>", `[^\r\n]*`, "<#2>", `(?s:.*?)`).Replace(regexp.QuoteMeta(text.template))
		re, err := regexp.Compile(`(?m)^` + pattern + `\r?$`)
		if err != nil {
			return 0, err
		}
		refusals[re] = text.safe
	}
	positions, err := s.tradeRows(ctx, func(rows *sql.Rows, p *reportPosition) error {
		return rows.Scan(&p.id, &p.mode, &p.last, &p.first, &p.credit, &p.substitute, &p.format)
	}, `WITH game AS (SELECT id_game,coalesce(dl_report_cycle,0) AS cycle,coalesce(dl_move_cycle,0) AS moves
		FROM tkey_Mystic_Realms_game WHERE id_game=?1)
	SELECT id_position,coalesce(fi_send_report_mode,0),coalesce(dl_last_report_game_date,0),
		coalesce(dl_number_of_reports_sent_out,0)=0,coalesce(dc_Aktueller_Kontostand>=dc_Kreditrahmen,0),
		coalesce(fi_Urlaubsvertretung>0 AND (db_immer_Urlaubsvertretung_zulassen OR
		date('now','localtime') BETWEEN coalesce(date(dt_Urlaubsbeginn),'1899-12-30') AND date(dt_Urlaubsende)),0),
		EXISTS(SELECT 1 FROM tfix_file_format f LEFT JOIN trel_Mystic_Realms_position_x_file_format x
			ON x.fi_file_format=f.id_file_format AND x.fi_position=p.id_position
			WHERE CASE fi_send_report_mode WHEN 6 THEN id_file_format=4 WHEN 4 THEN id_file_format=1 OR x.fi_position IS NOT NULL
			ELSE fi_send_report_mode IN (1,2,3,5,7,8) AND x.fi_position IS NOT NULL END)
	FROM tkey_Mystic_Realms_position p JOIN game ON p.fi_game=game.id_game
	LEFT JOIN tkey_Spielteilnehmer ON id_Spielteilnehmer=p.fi_Spielteilnehmer
	WHERE db_active AND NOT db_next_report_on_hold AND id_position>0 AND
		(dl_number_of_reports_sent_out=0 OR (?2>=dl_last_report_game_date+cycle AND
		(moves<>cycle OR coalesce(dl_number_of_moves_sent_in,0)<=0 OR ?2>=dl_last_move_game_date+cycle-1)))
	ORDER BY id_position`, s.game, s.date)
	if err != nil {
		return 0, err
	}
	const proc = "morg_player_report_generate_all: Generate_All_Player_Reports"
	n := 0
	for _, p := range positions {
		if _, err := s.db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_position SET db_low_account_warning_sent=?
			WHERE id_position=? AND db_low_account_warning_sent IS NOT ?`, !p.credit, p.id, !p.credit); err != nil {
			return n, err
		}
		if !p.credit {
			s.record(ctx, true, proc, fmt.Sprintf("Report postponed for position #%d: account unavailable or below credit limit", p.id))
			continue
		}
		if p.substitute {
			s.record(ctx, false, proc, fmt.Sprintf("Position #%d has an active holiday substitute; no delivery", p.id))
		}
		if p.mode == 7 {
			// #70: the original warns on pickup, but supplies no format query.
			s.record(ctx, true, proc, fmt.Sprintf("Position #%d: using local pickup with configured formats", p.id))
		}
		ok, err := s.generatePlayerReport(ctx, dir, p, refusals)
		if err != nil {
			// A rejected position update is local; an unusable database is not.
			if e, ok := errors.AsType[*sqlite.Error](err); ok && e.Code()&0xff == sqlite3.SQLITE_CONSTRAINT {
				s.record(ctx, true, proc, fmt.Sprintf("Report update rejected for position #%d", p.id))
				continue
			}
			return n, fmt.Errorf("report for position #%d: %w", p.id, err)
		}
		if ok {
			n++
		}
	}
	return n, ctx.Err()
}

// Generate_Player_Report and Update_Position_Data (:331, :286). The turn
// increment survives a failed output. Only a completed file counts as sent.
func (s *simulation) generatePlayerReport(ctx context.Context, dir string, p reportPosition, refusals map[*regexp.Regexp]string) (bool, error) {
	var turn int
	if err := s.db.QueryRowContext(ctx, `UPDATE tkey_Mystic_Realms_position
		SET dl_current_turn_number=coalesce(dl_current_turn_number,0)+1 WHERE id_position=?
		RETURNING dl_current_turn_number`, p.id).Scan(&turn); err != nil {
		return false, err
	}
	const proc = "morg_player_report_generate_all: Output_Tables_and_Reports"
	if p.first {
		if err := s.reportLocality(ctx, p.id); err != nil {
			s.record(ctx, true, "morg_player_report_generate_all: Generate_Setup_Location_Knowledge_Report", err.Error())
		}
	}
	if !p.format {
		s.record(ctx, true, proc, fmt.Sprintf("No output format for position #%d", p.id))
		return false, nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Game %d | Position #%d | Turn %d | Day %d\n", s.game, p.id, turn, s.date)
	if p.first {
		b.WriteString("Welcome to Mysticora!\n")
	}
	if p.last > 0 {
		p.last++
	}
	for _, section := range []struct {
		heading, query string
		args           []any
	}{
		{"Orders and events", reportEvents, []any{p.id, s.game, p.last, s.date}},
		{"Your world", reportWorld, []any{p.id, s.game}},
	} {
		fmt.Fprintf(&b, "\n%s\n", section.heading)
		rows, err := s.db.QueryContext(ctx, section.query, section.args...)
		if err != nil {
			return false, err
		}
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				rows.Close()
				return false, err
			}
			if section.query == reportEvents {
				for pattern, safe := range refusals {
					line = pattern.ReplaceAllLiteralString(line, safe)
				}
			}
			fmt.Fprintln(&b, moveHeader.ReplaceAllString(line, "$1(****)"))
		}
		if err := rows.Err(); err != nil {
			return false, err
		}
	}
	if err := s.writePartyReport(ctx, &b, p.id); err != nil {
		return false, err
	}
	path := filepath.Join(dir, fmt.Sprintf("position-%d.txt", p.id))
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err == nil {
		_, err = f.WriteString(b.String())
		err = errors.Join(err, f.Close())
		if err != nil {
			if removeErr := os.Remove(path); removeErr != nil {
				return false, errors.Join(err, removeErr)
			}
		}
	}
	if err != nil {
		s.record(ctx, true, proc, fmt.Sprintf("Could not write report for position #%d", p.id))
		return false, nil
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_position SET
		dt_play_start_real_date=CASE WHEN ?1 THEN datetime('now','localtime') ELSE dt_play_start_real_date END,
		dl_play_start_module_date=CASE WHEN ?1 THEN ?2 ELSE dl_play_start_module_date END,
		dl_number_of_reports_sent_out=coalesce(dl_number_of_reports_sent_out,0)+1,
		dt_last_report_sendout_date=date('now','localtime'),dl_last_report_game_date=?2,dd_last_report_size=?3,
		db_next_report_on_hold=coalesce(db_hold_report_until_move_sent_in,0) WHERE id_position=?4`,
		p.first, s.date, float64(b.Len())/(1<<20), p.id)
	if err != nil {
		if removeErr := os.Remove(path); removeErr != nil {
			return false, fmt.Errorf("remove uncounted report: %w", removeErr)
		}
		return false, err
	}
	return true, nil
}
