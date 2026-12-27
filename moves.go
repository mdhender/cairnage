// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

const (
	notCompilable = 1
	outdated      = 2
	holding       = 3
	compiled      = 4
	unknownSender = 6
)

type moveFile struct {
	name, received    string
	id, status, until int
}

// Preserve arrival order on replay, including moves with no incoming row.
func copyMoves(inbox, backup string) ([]os.FileInfo, error) {
	entries, err := os.ReadDir(inbox)
	if err != nil {
		return nil, err
	}
	if err := os.Mkdir(backup, 0700); err != nil {
		return nil, err
	}
	var inputs []os.FileInfo
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(name), ".txt") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(filepath.Join(inbox, name))
		if err != nil {
			return nil, err
		}
		path := filepath.Join(backup, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			return nil, err
		}
		if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
			return nil, err
		}
		inputs = append(inputs, info)
	}
	return inputs, nil
}

// Fill_Move_File_Table (morg_player_order_compilation:564). Snapshot every
// input before processing the first one. No mail client or historical paths.
func (s *simulation) stageMoves(ctx context.Context, inbox, backup string) ([]moveFile, error) {
	inputs, err := copyMoves(inbox, backup)
	if err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM ttmp_move_file`); err != nil {
		return nil, err
	}
	for _, info := range inputs {
		name := info.Name()
		_, err = s.db.ExecContext(ctx, `INSERT INTO ttmp_move_file(ds_move_file_name,dt_creation_date,fi_incoming)
			SELECT ?,coalesce(dt_time_received,?),coalesce(fi_message,0) FROM (SELECT 1)
			LEFT JOIN tdta_incoming ON ds_move_file_name=? ORDER BY fi_message DESC LIMIT 1`,
			name, info.ModTime().UTC().Format(time.DateTime), name)
		if err != nil {
			return nil, err
		}
	}
	// The mail helper is missing. See #26 for the day and tie rules.
	if _, err := s.db.ExecContext(ctx, `UPDATE tdta_incoming SET fi_incoming_status=5
		WHERE fi_game=? AND dl_module_date=? AND fi_incoming_status=4`, s.game, s.date-1); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT f.ds_move_file_name,f.dt_creation_date,f.fi_incoming,
		coalesce(i.fi_incoming_status,0),coalesce(i.dl_compilation_postponed_until,0)
		FROM ttmp_move_file f LEFT JOIN tdta_incoming i ON i.fi_message=f.fi_incoming
		ORDER BY julianday(f.dt_creation_date) DESC,f.fi_incoming DESC,f.ds_move_file_name,f.ds_move_file_name COLLATE BINARY`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var files []moveFile
	for rows.Next() {
		var file moveFile
		if err := rows.Scan(&file.name, &file.received, &file.id, &file.status, &file.until); err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

// Transfer_Text_to_Input_Table cuts comments even inside quoted strings.
func (s *simulation) moveLines(ctx context.Context, path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) {
		data, err = charmap.Windows1252.NewDecoder().Bytes(data)
		if err != nil {
			return nil, err
		}
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM ttmp_move_line`); err != nil {
		return nil, err
	}
	var lines []string
	for line := range strings.SplitSeq(strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r", "\n"), "\n") {
		line, _, _ = strings.Cut(line, ";")
		line = strings.Trim(strings.Map(func(r rune) rune {
			if r < 32 {
				return ' '
			}
			return r
		}, line), " ")
		if line == "" {
			continue
		}
		lines = append(lines, line)
		if _, err := s.db.ExecContext(ctx, `INSERT INTO ttmp_move_line(dm_line) VALUES(?)`, line); err != nil {
			return nil, err
		}
	}
	return lines, nil
}

type playerMove struct {
	position, retries, defaultDate int
	urgent, german                 bool
	lines                          []string
}

// Get_Compiling_Player and Account_Can_Play_Position. The substitute supplies
// the login, but the owner's holiday window and credit limit apply.
func (s *simulation) verifyMove(ctx context.Context, args []argument, received string) (playerMove, int, error) {
	var m playerMove
	if len(args) < 5 || len(args) > 6 {
		return m, notCompilable, nil
	}
	game, ok := args[0].integer()
	if !ok || game != s.game || game <= 0 {
		return m, notCompilable, nil
	}
	position, ok := args[1].integer()
	if !ok || position == 0 {
		return m, notCompilable, nil
	}
	account, ok := args[3].integer()
	if !ok || account == 0 {
		return m, notCompilable, nil
	}
	var first, last, login, password string
	var older, credit bool
	var moves, lastDay, cycle, start int
	// The VBA checks the submitted game, but looks up the position by ID
	// alone (#29). Always verify ownership, including for inactive positions.
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(a.ds_Vorname,''),coalesce(a.ds_Nachname,''),coalesce(u.ds_login_name,''),u.ds_Kodewort,
		p.dl_default_retries,p.db_default_order_urgency,p.db_alternative_language,p.dl_number_of_moves_sent_in,p.dl_last_move_game_date,
		g.dl_move_cycle,g.dl_scenario_date_start,coalesce(julianday(p.dt_last_move_sendin_date)>julianday(?),0),
		coalesce(owner.dc_Aktueller_Kontostand>=owner.dc_Kreditrahmen,0)
		FROM tkey_Mystic_Realms_position p CROSS JOIN tkey_Mystic_Realms_game g
		JOIN tkey_Spielteilnehmer owner ON owner.id_Spielteilnehmer=p.fi_Spielteilnehmer
		JOIN tkey_Spielteilnehmer u ON u.id_Spielteilnehmer=? JOIN tkey_Adressen a ON a.id_Adress_Nr=u.fi_Adresse
		WHERE p.id_position=? AND g.id_game=? AND (u.id_Spielteilnehmer=p.fi_Spielteilnehmer OR
		(u.id_Spielteilnehmer=p.fi_Urlaubsvertretung AND (owner.db_immer_Urlaubsvertretung_zulassen OR
		date('now','localtime') BETWEEN coalesce(date(owner.dt_Urlaubsbeginn),'1899-12-30') AND date(owner.dt_Urlaubsende))))`,
		received, account, position, game).Scan(&first, &last, &login, &password, &m.retries, &m.urgent, &m.german, &moves, &lastDay, &cycle, &start, &older, &credit)
	if errors.Is(err, sql.ErrNoRows) {
		return m, notCompilable, nil
	}
	if err != nil {
		return m, 0, err
	}
	first, last = strings.TrimSpace(first), strings.TrimSpace(last)
	name := strings.TrimSpace(args[2].text)
	matched := false
	for _, candidate := range []string{first, last, first + " " + last, last + ", " + first, login} {
		if strings.EqualFold(name, strings.TrimSpace(candidate)) {
			matched = true
			break
		}
	}
	secret := strings.TrimSpace(args[4].text)
	if name == "" || !matched || secret == "" || !strings.EqualFold(secret, strings.TrimSpace(password)) {
		return m, notCompilable, nil
	}
	m.position = position
	m.defaultDate = s.date
	if older {
		return m, outdated, nil
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_position SET dt_last_move_sendin_date=? WHERE id_position=?`, received, position); err != nil {
		return m, 0, err
	}
	due := s.date
	if len(args) == 6 {
		if args[5].quoted {
			due, err = s.dateNumber(ctx, args[5].text)
			if err != nil {
				return m, 0, err
			}
		} else if offset, ok := args[5].integer(); ok && offset > 0 {
			due = start + offset
			if moves > 0 {
				due = lastDay + cycle + offset
			}
		}
	}
	if s.date < due || moves > 0 && s.date < lastDay+cycle {
		_, err = s.db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_position SET db_early_move_already_confirmed=1 WHERE id_position=?`, position)
		return m, holding, err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_position SET db_low_account_warning_sent=? WHERE id_position=?`, !credit, position)
	if !credit {
		s.record(ctx, true, "morg_player_accounting: Check_Account_during_Compilation", "Move postponed: balance below credit limit")
		return m, holding, err
	}
	return m, compiled, err
}

// Update_Incoming_Table only assigns missing identifiers. The VBA checks
// OUTDATED rather than HOLDING for the postponement date, so a newly held
// file keeps its old date (#27).
func (s *simulation) updateIncoming(ctx context.Context, file moveFile, status, position int, reason string) error {
	if file.id == 0 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE tdta_incoming SET fi_incoming_status=?1,
		fi_game=CASE WHEN ?2<>0 AND fi_game=0 THEN ?3 ELSE fi_game END,
		fi_player=CASE WHEN ?2<>0 AND coalesce(fi_player,0)=0 THEN ?2 ELSE fi_player END,
		dl_module_date=CASE WHEN ?2<>0 AND dl_module_date=0 THEN ?4 ELSE dl_module_date END,
		ds_compile_error_text=coalesce(nullif(?5,''),ds_compile_error_text) WHERE fi_message=?6`,
		status, position, s.game, s.date, reason, file.id)
	return err
}
