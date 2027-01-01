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
	"strconv"
	"strings"
	"unicode/utf8"
)

type dayStage int

const (
	throughCompilation dayStage = iota
	throughOrders
	throughPayments
)

// CompileMoves prepares one pending day on a disposable database and compiles
// a dedicated local inbox. It does not execute orders or complete the day.
// The checkpoint directory must be new. Consumed files move to a private
// archive inside the inbox; held files remain in place for the next attempt.
func CompileMoves(ctx context.Context, db *sql.DB, game int, inbox, checkpoint string) error {
	return runPendingDay(ctx, db, game, inbox, checkpoint, throughCompilation)
}

// RunThroughOrders prepares a disposable world and compiles the same local
// inbox as CompileMoves, then runs day resets and due orders. It leaves the
// day pending. Restore the checkpoint before replaying the day.
func RunThroughOrders(ctx context.Context, db *sql.DB, game int, inbox, checkpoint string) error {
	return runPendingDay(ctx, db, game, inbox, checkpoint, throughOrders)
}

// RunThroughPayments extends RunThroughOrders through ownership, supply,
// production and hired payments. As with RunThroughOrders, use a disposable
// world and restore the checkpoint before replay. The day is not complete.
func RunThroughPayments(ctx context.Context, db *sql.DB, game int, inbox, checkpoint string) error {
	return runPendingDay(ctx, db, game, inbox, checkpoint, throughPayments)
}

func runPendingDay(ctx context.Context, db *sql.DB, game int, inbox, checkpoint string, stop dayStage) (err error) {
	if err := os.Mkdir(checkpoint, 0700); err != nil {
		return err
	}
	s := simulation{db: db, game: game}
	if err := s.start(ctx, 1, filepath.Join(checkpoint, "world.db")); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.release(ctx)) }()
	return s.runStages(ctx, inbox, checkpoint, stop)
}

func (s *simulation) runStages(ctx context.Context, inbox, checkpoint string, stop dayStage) error {
	if err := s.compileMoves(ctx, inbox, filepath.Join(checkpoint, "moves")); err != nil {
		s.record(ctx, true, "morg_player_order_compilation: Compile_Moves", err.Error())
		return err
	}
	if stop == throughCompilation {
		return nil
	}
	if err := s.startDay(ctx); err != nil {
		s.record(ctx, true, "msim_day_begin: Beginning_of_Simulation_Day_Resets", err.Error())
	}
	if err := s.executeOrders(ctx); err != nil || stop == throughOrders {
		return err
	}
	return s.endDayThroughPayments(ctx)
}

type orderDefinition struct {
	code, germanCode, name, germanName, routine string
	synonyms                                    []string
	cost                                        float64
	date, retry, repeat, executor               bool
}

type catalog map[string]orderDefinition

func supportedCodes() string {
	codes := make([]string, 0, len(playerActions))
	for code := range playerActions {
		codes = append(codes, strconv.Quote(code))
	}
	for code := range conditionCalls {
		codes = append(codes, strconv.Quote(code))
	}
	return "[" + strings.Join(codes, ",") + "]"
}

// Replace_Function_Names tries both languages, then Find_Synonym.
func (c catalog) matches(code, name string) bool {
	d, ok := c[code]
	if !ok || name == "" {
		return false
	}
	for _, word := range append([]string{d.name, d.germanName, d.code, d.germanCode}, d.synonyms...) {
		if strings.EqualFold(name, word) {
			return true
		}
	}
	return false
}

func (s *simulation) compileMoves(ctx context.Context, inbox, backup string) error {
	files, err := s.stageMoves(ctx, inbox, backup)
	if err != nil || len(files) == 0 {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id_order_code,coalesce(id_order_code_german,''),ds_order_name,ds_order_name_german,
		coalesce(ds_basic_routine,''),dd_line_cost,db_date_parameter,db_retry_parameter,db_repeat_parameter,db_executor_parameter
		FROM tfix_order WHERE id_order_code IN ('BMYS','EMYS','IF','THEN','NOT','AND','OR','XOR','SD','SU') OR id_order_code IN (SELECT value FROM json_each(?))`, supportedCodes())
	if err != nil {
		return err
	}
	c := catalog{}
	for rows.Next() {
		var d orderDefinition
		if err := rows.Scan(&d.code, &d.germanCode, &d.name, &d.germanName, &d.routine, &d.cost, &d.date, &d.retry, &d.repeat, &d.executor); err != nil {
			rows.Close()
			return err
		}
		if d.routine == "" { // CWAR has no catalog routine (#176).
			d.routine = playerActions[d.code].routine
		}
		c[d.code] = d
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if c["BMYS"].name == "" || c["EMYS"].name == "" {
		return errors.New("missing move delimiters")
	}
	// Find_Synonym ignores db_alternative_language.
	synonyms, err := s.db.QueryContext(ctx, `SELECT id_order_synonym,fi_order FROM tfix_order_synonym ORDER BY id_order_synonym`)
	if err != nil {
		return err
	}
	for synonyms.Next() {
		var word, code string
		if err := synonyms.Scan(&word, &code); err != nil {
			synonyms.Close()
			return err
		}
		if d, ok := c[code]; ok {
			d.synonyms = append(d.synonyms, word)
			c[code] = d
		}
	}
	if err := synonyms.Err(); err != nil {
		return err
	}
	archive, err := os.MkdirTemp(inbox, ".cairnage-archive-")
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.status == holding && file.until > s.date {
			continue
		}
		switch file.status {
		case notCompilable, outdated, unknownSender:
			s.record(ctx, false, "morg_player_order_compilation: Compile_Moves", "Skipped rejected incoming move")
		default:
			lines, err := s.moveLines(ctx, filepath.Join(backup, file.name))
			if err != nil {
				return err
			}
			var m playerMove
			status := notCompilable
			for i, line := range lines {
				start := c["BMYS"].index(line)
				if start < 0 {
					continue
				}
				header, _, found := strings.Cut(line[start:], ")")
				if !found {
					break
				}
				name, args, ok := parseCall(header + ")")
				if ok && c.matches("BMYS", name) {
					m, status, err = s.verifyMove(ctx, args, file.received)
					if err != nil {
						return err
					}
					m.lines = lines[i+1:]
				}
				break
			}
			reason := ""
			switch status {
			case compiled:
				if err := s.compileOrders(ctx, m, c); err != nil {
					return err
				}
			case notCompilable:
				reason = "Player move script contains errors."
				if len(lines) == 0 {
					reason = "Empty player move."
				}
				s.record(ctx, true, "morg_player_order_compilation: Get_Compiling_Player", reason)
			}
			if err := s.updateIncoming(ctx, file, status, m.position, reason); err != nil {
				return err
			}
			if status == holding {
				continue
			}
		}
		if err := os.Rename(filepath.Join(inbox, file.name), filepath.Join(archive, file.name)); err != nil {
			return err
		}
	}
	return nil
}

func (d orderDefinition) index(line string) int {
	for _, word := range []string{d.name, d.germanName} {
		if word != "" {
			for i := range line {
				if i+len(word) <= len(line) && strings.EqualFold(line[i:i+len(word)], word) {
					return i
				}
			}
		}
	}
	return -1
}

type pendingTag struct {
	id    int64
	line  int
	parts []conditionPart
	cost  float64
}

// Compile_Line and Compile_Line_2nd_Pass. Tag IDs are scoped to this one
// verified move, never to an earlier player's scratch rows.
func (s *simulation) compileOrders(ctx context.Context, m playerMove, c catalog) error {
	var en, de strings.Builder
	en.WriteString("0 begin_Mys(****) OK\n")
	de.WriteString("0 beginne_Mys(****) OK\n")
	tags := map[string]int64{}
	var pending []pendingTag
	var total float64
	bad := 0
	syntaxError := func(n int, pass string) {
		bad++
		if pass == "" {
			fmt.Fprintf(&en, "%d unsupported order or syntax error\n", n)
			fmt.Fprintf(&de, "%d nicht unterstützter Befehl oder Syntaxfehler\n", n)
		} else {
			fmt.Fprintf(&en, "%d %s syntax error\n", n, pass)
			fmt.Fprintf(&de, "%d %s Syntaxfehler\n", n, pass)
		}
		s.record(ctx, true, "morg_player_order_compilation: Compile_Line", fmt.Sprintf("Position %d line %d: syntax error %s", m.position, n, pass))
	}
	continued := ""
	for i, line := range m.lines {
		n := i + 1
		if n > 10001 {
			break
		}
		if c["EMYS"].index(line) >= 0 {
			if continued != "" {
				syntaxError(n, "incomplete")
			}
			break
		}
		line = continued + line
		if !strings.HasSuffix(line, ")") {
			if strings.HasSuffix(line, "_") {
				continued = strings.TrimSuffix(line, "_")
			} else {
				continued = " " + line
			}
			continue
		}
		continued = ""
		o, ok, err := s.compileLine(ctx, &m, c, strings.TrimSpace(line), tags)
		if err != nil {
			return err
		}
		if !ok {
			syntaxError(n, "")
			continue
		}
		if o.code == "SD" {
			total += o.cost
			fmt.Fprintf(&en, "%d set_date OK %d\n", n, m.defaultDate)
			fmt.Fprintf(&de, "%d setze_Datum OK %d\n", n, m.defaultDate)
			continue
		}
		if o.code == "SU" {
			total += o.cost
			yes, ja := "NO", "NEIN"
			if m.urgent {
				yes, ja = "YES", "JA"
			}
			fmt.Fprintf(&en, "%d set_urgency OK result=%s\n", n, yes)
			fmt.Fprintf(&de, "%d setze_Dringlichkeit OK Ergebnis=%s\n", n, ja)
			continue
		}
		result, err := s.db.ExecContext(ctx, `INSERT INTO tdta_order_to_be_executed
			(fi_game,fi_position,fi_order,dl_module_day,dl_retries_left,dl_repeats_left,ds_condition_line,ds_order_line,
			dd_line_cost,db_default_urgency,di_first_runtime_param_index,db_compile_on_2nd_pass,dl_compilation_report_line_number,
			ds_presentation_line,ds_presentation_line_german,fi_execution_report,fi_order_execution_status,fi_simulation_process,fi_executing_game_object_type)
			VALUES(?,?,?,?,?,?,nullif(?,''),?,?,?,?,?,?,?,?,0,0,0,0)`, s.game, m.position, o.code, o.date, o.retries, o.repeats, o.condition, o.call,
			o.cost, m.urgent, o.runtime, o.forward != nil, n, o.en, o.de)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.record(ctx, true, "morg_player_order_compilation: Compile_Line", err.Error())
			fmt.Fprintf(&en, "%d queue write failed\n", n)
			fmt.Fprintf(&de, "%d Speicherfehler\n", n)
			continue
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		total += o.cost
		fmt.Fprintf(&en, "%d %s OK", n, o.en)
		fmt.Fprintf(&de, "%d %s OK", n, o.de)
		if o.forward != nil {
			pending = append(pending, pendingTag{id, n, o.forward, o.secondPassCost})
			en.WriteString(" waiting for 2nd pass")
			de.WriteString(" warte auf 2. Durchlauf")
		}
		if o.tag != "" {
			if tags[o.tag] == 0 {
				tags[o.tag] = id
			} else {
				en.WriteString(" duplicate tag")
				de.WriteString(" doppelte Markierung")
			}
		}
		en.WriteByte('\n')
		de.WriteByte('\n')
	}
	for _, p := range pending {
		if condition, ok := resolveCondition(p.parts, tags); ok && utf8.RuneCountInString(condition) <= 255 {
			if _, err := s.db.ExecContext(ctx, `UPDATE tdta_order_to_be_executed SET ds_condition_line=?,db_compile_on_2nd_pass=0 WHERE id_order_to_be_executed=?`, condition, p.id); err != nil {
				return err
			}
			fmt.Fprintf(&en, "%d 2nd pass OK\n", p.line)
			fmt.Fprintf(&de, "%d 2. Durchlauf OK\n", p.line)
		} else {
			if _, err := s.db.ExecContext(ctx, `DELETE FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=?`, p.id); err != nil {
				return err
			}
			total -= p.cost
			syntaxError(p.line, "2nd pass")
		}
	}
	fmt.Fprintf(&en, "%s() OK\n", c["EMYS"].name)
	fmt.Fprintf(&de, "%s() OK\n", c["EMYS"].germanName)
	var penalty float64
	if err := s.db.QueryRowContext(ctx, `SELECT dd_syntax_error_line_size FROM tkey_Mystic_Realms_game WHERE id_game=?`, s.game).Scan(&penalty); err != nil {
		return err
	}
	total += float64(bad) * penalty
	fmt.Fprintf(&en, "Syntax errors: %d; move size: %.2f\n", bad, total)
	fmt.Fprintf(&de, "Syntaxfehler: %d; Zuggröße: %.2f\n", bad, total)
	// Add_to_Compilation_Report (mstd_report:185) appends to the daily report.
	result, err := s.db.ExecContext(ctx, `UPDATE tdta_report SET dm_text=coalesce(dm_text,'')||?,dm_text_german=coalesce(dm_text_german,'')||?
		WHERE id_report=(SELECT min(id_report) FROM tdta_report WHERE fi_player_position=? AND dl_module_day=? AND fi_report_type=2)`, en.String(), de.String(), m.position, s.date)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		_, err = s.db.ExecContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,fi_player_position,dl_module_day,db_non_proportional_font,dm_text,dm_text_german)
			VALUES(2,?,?,?,1,?,?)`, s.game, m.position, s.date, en.String(), de.String())
		if err != nil {
			return err
		}
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_position SET db_next_report_on_hold=0,db_early_move_already_confirmed=0,
		dl_number_of_moves_sent_in=dl_number_of_moves_sent_in+1,dl_last_move_game_date=?,dd_last_move_size=?,dl_last_move_syntax_errors=?,db_active=1
		WHERE id_position=?`, s.date, total, bad, m.position)
	return err
}
