// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func init() {
	// Check_Parameters_Correctness(vbString, missing not allowed) accepts
	// an empty string. Later parameters are never read.
	playerActions["SPAC"] = playerAction{routine: "myr_SPecial_ACtion", kinds: []int{restCharacter, restGroup, restSoldier}, maxParams: -1,
		params: func(args []argument) bool { return !optionalMissing(args, 0) }, run: (*simulation).specialAction}
}

// myr_SPecial_ACtion (morg_player_order_code:8003) and Special_Action
// (morg_gamemaster:113). The first attempt files a gamemaster task; later
// attempts wait until the gamemaster completes it.
func (s *simulation) specialAction(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	days := gobTimeLeft(people)
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	var completed bool
	var day, status int
	var minutes float64
	err := s.db.QueryRowContext(ctx, `SELECT db_task_completed,coalesce(dl_module_day,0),coalesce(fi_special_action_execution_status,0),coalesce(dn_minutes_spent,0)
 FROM tdta_gamemaster_task WHERE fi_ingame_report=? ORDER BY id_gamemaster_task LIMIT 1`, r.report).Scan(&completed, &day, &status, &minutes)
	if errors.Is(err, sql.ErrNoRows) {
		ok, err := s.specialEnsure(ctx, o, &r, people)
		if err != nil || !ok {
			r.status = 2
			return r, err
		}
		r.status = 4
		return r, s.newSpecialTask(ctx, o, r, people[0], days, optionalString(args, 1, ""))
	}
	if err != nil {
		return r, err
	}
	if !completed || s.date < day {
		r.status = 4
		return r, nil
	}
	if minutes > 0 {
		if err := s.billSpecialAction(ctx, o.position, minutes); err != nil {
			return r, err
		}
	}
	r.status = status
	return r, s.reduceTime(ctx, people, days-min(days, 0), days, status)
}

// Ensure_Correct_Action_Parameters for Special_Action: a character that is
// not imprisoned, hospitalized, dead, enslaved or traveling.
func (s *simulation) specialEnsure(ctx context.Context, o executionOrder, r *orderResult, people []restMember) (bool, error) {
	// Check_GOB_OK names the executor.
	var name [2]string
	if r.actor.kind == restSoldier {
		name = [2]string{people[0].en, people[0].de}
	} else {
		en, de, err := s.checkGOBName(ctx, gameObject{kind: r.actor.kind, id: r.actor.id}, o.position)
		if err != nil {
			return false, err
		}
		name = [2]string{en, de}
	}
	text := 0
	if r.actor.kind != restCharacter {
		text = 1928
	} else {
		var imprisoned bool
		if err := s.db.QueryRowContext(ctx, `SELECT db_imprisoned FROM tkey_character WHERE id_character=?`, r.actor.id).Scan(&imprisoned); err != nil {
			return false, err
		}
		traveling, err := s.marketTraveling(ctx, r.actor.id)
		if err != nil {
			return false, err
		}
		p := people[0]
		// Check_All_Parameters keeps only the last failing text.
		for _, c := range []struct {
			bad bool
			id  int
		}{{imprisoned, 8190}, {p.hospital, 8204}, {p.dead, 8182}, {p.slave, 8197}, {traveling, 2217}} {
			if c.bad {
				text = c.id
			}
		}
	}
	if text == 0 {
		return true, nil
	}
	at, err := s.physicalLocationOf(ctx, gameObject{kind: r.actor.kind, id: r.actor.id}, true)
	if err != nil {
		return false, err
	}
	place := marketPlace{kind: at.kind, id: at.id, x: at.id2, y: at.id3}
	if err := s.marketPlaceName(ctx, &place); err != nil {
		return false, err
	}
	lead, leadDe, err := s.leadingSentence(ctx, o, at, name, [2]string{"something", "etwas"}, [2]string{place.en, place.de},
		[2]string{"<#1> was doing something special", "<#1> etwas besonderes tun wollte"})
	if err != nil {
		return false, err
	}
	if err := s.orderText(ctx, o, r, 90, lead, leadDe); err != nil {
		return false, err
	}
	return false, s.orderText(ctx, o, r, text, []any{name[0]}, []any{name[1]})
}

// The task text names position #1, not the acting position (#188).
func (s *simulation) newSpecialTask(ctx context.Context, o executionOrder, r orderResult, p restMember, days float64, description string) error {
	var account int
	var german bool
	var player, first string
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(p.fi_Spielteilnehmer,0),coalesce(p.db_alternative_language,0),
 trim(coalesce(a.ds_Vorname,'')||' '||coalesce(a.ds_Nachname,'')),
 coalesce((SELECT iif(p.db_alternative_language,coalesce(ds_position_name_german,ds_position_name),ds_position_name) FROM tkey_Mystic_Realms_position WHERE id_position=1),'')
 FROM tkey_Mystic_Realms_position p LEFT JOIN tkey_Spielteilnehmer t ON t.id_Spielteilnehmer=p.fi_Spielteilnehmer LEFT JOIN tkey_Adressen a ON a.id_Adress_Nr=t.fi_Adresse
 WHERE p.id_position=?`, o.position).Scan(&account, &german, &player, &first)
	if err != nil {
		return err
	}
	id := func(n int) string {
		if german {
			return "Nr. " + strconv.Itoa(n)
		}
		return "#" + strconv.Itoa(n)
	}
	language, kind := "ENGLISH", "character"
	if german {
		language, kind = "DEUTSCH", "Charakter"
	}
	var actor string
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(nullif(trim(coalesce(ds_first_name,'')||' '||coalesce(ds_family_name,'')),''),
 '''' || nullif(ds_appellation,'') || '''',?) FROM tkey_character WHERE id_character=?`, iif(german, p.de, p.en), r.actor.id).Scan(&actor)
	if err != nil {
		return err
	}
	d, err := s.gameDay(ctx, s.date)
	if err != nil {
		return err
	}
	month := d.month
	// Format_Number(d_days, "0.00") rounds halves away from zero.
	time := fmt.Sprintf("%.2f", math.Round(days*100)/100)
	if german {
		month = d.monat
		time = strings.Replace(time, ".", ",", 1)
	}
	en, de, ok := s.getText(ctx, 525)
	if !ok {
		return nil
	}
	text := en
	if german {
		text = de
	}
	text = s.fillTemplate(ctx, text, german, []any{player + " (" + id(account) + ")", first + " (" + id(1) + ")", id(r.report), language,
		actor + " (" + kind + " " + id(r.actor.id) + ")", time, fmt.Sprintf("%02d-%s-%d", d.day, month, d.year), description})
	_, err = s.db.ExecContext(ctx, `INSERT INTO tdta_gamemaster_task(fi_creation_origin,fi_game,fi_ingame_report,fi_special_action_execution_status,dl_module_day,dt_time_stamp,db_task_completed,dm_task_text)
 VALUES(3,?,?,0,?,datetime('now','localtime'),0,?)`, s.game, r.report, s.date, text)
	return err
}

func iif[T any](c bool, a, b T) T {
	if c {
		return a
	}
	return b
}

// Bill_Position (morg_player_accounting) at 0.25 per minute. For a
// position that pays, Change_Account fails before writing (#189).
func (s *simulation) billSpecialAction(ctx context.Context, position int, minutes float64) error {
	var account int
	var free bool
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(p.fi_Spielteilnehmer,0),coalesce(g.db_test_mode,0) OR (coalesce(p.fi_Spielteilnehmer,0)>0 AND coalesce(t.db_Testspieler,0))
 OR coalesce(p.db_free_mode,0) OR coalesce(p.dl_number_of_moves_sent_in,0)<coalesce(g.dl_free_beginning_moves,0)
 FROM tkey_Mystic_Realms_position p JOIN tkey_Mystic_Realms_game g ON g.id_game=? LEFT JOIN tkey_Spielteilnehmer t ON t.id_Spielteilnehmer=p.fi_Spielteilnehmer
 WHERE p.id_position=?`, s.game, position).Scan(&account, &free)
	if err != nil || free {
		return err
	}
	amount := -math.RoundToEven(minutes) * .25
	s.record(ctx, true, "morg_player_accounting: Change_Account", "Object variable or With block variable not set")
	s.record(ctx, false, "morg_player_accounting: bill_Position", fmt.Sprintf("Player account #%d was not billed with %s.", account, strconv.FormatFloat(amount, 'f', -1, 64)))
	return nil
}

// GamemasterTask is an open tdta_gamemaster_task row.
type GamemasterTask struct {
	ID, Day, Position, Report int
	Text                      string
}

// OpenGamemasterTasks lists the tasks of a game that wait for the gamemaster.
func OpenGamemasterTasks(ctx context.Context, db *sql.DB, game int) ([]GamemasterTask, error) {
	rows, err := db.QueryContext(ctx, `SELECT id_gamemaster_task,coalesce(t.dl_module_day,0),coalesce(r.fi_player_position,0),coalesce(fi_ingame_report,0),coalesce(dm_task_text,'')
 FROM tdta_gamemaster_task t LEFT JOIN tdta_report r ON id_report=fi_ingame_report WHERE t.fi_game=? AND NOT db_task_completed ORDER BY id_gamemaster_task`, game)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []GamemasterTask
	for rows.Next() {
		var t GamemasterTask
		if err := rows.Scan(&t.ID, &t.Day, &t.Position, &t.Report, &t.Text); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

// CompleteGamemasterTask marks an open task of the game done with the
// special action's result status (5 failed, 6 half successful, 7
// successful) and the minutes spent. Optional English and German text
// becomes a special-order report for the position on the next day to run.
// The special action finishes when that day runs.
func CompleteGamemasterTask(ctx context.Context, db *sql.DB, game, task, status int, minutes float64, en, de string) error {
	if status < 5 || status > 7 {
		return errors.New("status must be 5 (failed), 6 (half successful) or 7 (successful)")
	}
	if minutes < 0 || math.IsNaN(minutes) || math.IsInf(minutes, 0) {
		return errors.New("minutes must be zero or more")
	}
	// The task names the language the player reads; one text serves both.
	if en == "" {
		en = de
	} else if de == "" {
		de = en
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var position, day int
	err = tx.QueryRowContext(ctx, `SELECT coalesce(r.fi_player_position,0),g.dl_current_module_date+g.db_current_module_date_updated
 FROM tdta_gamemaster_task t JOIN tkey_Mystic_Realms_game g ON g.id_game=t.fi_game LEFT JOIN tdta_report r ON id_report=fi_ingame_report
 WHERE id_gamemaster_task=? AND t.fi_game=? AND NOT db_task_completed`, task, game).Scan(&position, &day)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("no open gamemaster task #%d in game %d", task, game)
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tdta_gamemaster_task SET db_task_completed=1,fi_special_action_execution_status=?,dn_minutes_spent=? WHERE id_gamemaster_task=?`, status, minutes, task); err != nil {
		return err
	}
	if en != "" {
		if position == 0 {
			return fmt.Errorf("gamemaster task #%d has no position to report to", task)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,fi_player_position,dl_module_day,dm_text,dm_text_german) VALUES(12,?,?,?,?,?)`, game, position, day, en, de)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
