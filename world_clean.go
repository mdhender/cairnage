// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// CleanPlan lists the approved exceptions when CleanWorld removes a game's
// historical positions to build a starting world.
type CleanPlan struct {
	Game int
	// Release names position characters that stay as independent residents.
	Release []int
	// KeepUnits names soldier units that stay with a released owner.
	KeepUnits []int
	// Relocate moves surviving top-level groups to an area.
	Relocate []GroupArea
}

// GroupArea places a group in an area of a map.
type GroupArea struct {
	Group, Map, X, Y int
}

// CleanReport counts the changes CleanWorld made.
type CleanReport struct {
	Positions, Characters, Groups, Units, Texts, Equipment int
	Released, Moved, Buildings                             int
	Cleared                                                map[string]int64
}

// cleanHistory lists accounts, mail, reports, setup submissions and
// download history, scratch rows and run logs, children before parents.
// Report 0 is a sentinel and stays, as do reports that game master tasks
// of other games still name.
var cleanHistory = []string{
	"trel_Mystic_Realms_position_x_file_format", "tkey_Mystic_Realms_position", "tkey_Spielteilnehmer", "tkey_Adressen",
	"tdta_attachment", "tdta_incoming", "tdta_mailing_log", "tdta_outgoing", "tdta_message",
	"trel_report_x_character", "trel_report_x_group", "trel_report_x_picture", "tdta_report_area_explored", "tdta_report",
	"tdta_download_Mystic_Realms_position", "tdta_download_account",
	"trel_stp_play_character_x_character_trait", "trel_stp_play_character_x_item", "trel_stp_play_character_x_language",
	"trel_stp_play_character_x_skill", "trel_stp_play_character_x_spell_symbol", "trel_stp_play_group_x_item",
	"trel_stp_play_position_x_file_format", "tkey_stp_play_building", "tkey_stp_play_character", "tkey_stp_play_estate",
	"tkey_stp_play_group", "tkey_stp_play_habitation", "tkey_stp_play_picture", "tkey_stp_play_position",
	"tkey_stp_play_region", "tkey_stp_play_soldier_unit", "tkey_stp_play_text",
	"trel_remap_id_building", "trel_remap_id_character", "trel_remap_id_estate", "trel_remap_id_group",
	"trel_remap_id_habitation", "trel_remap_id_region", "trel_remap_id_soldier_unit",
	"ttmp", "ttmp_common_name_generation", "ttmp_eco_analyze", "ttmp_estate_to_delete", "ttmp_historic_events",
	"ttmp_move_line", "ttmp_player_main_report", "ttmp_rpt_character", "ttmp_rpt_character_equipment",
	"ttmp_rpt_character_x_character_trait", "ttmp_rpt_character_x_item", "ttmp_rpt_character_x_language",
	"ttmp_rpt_character_x_skill", "ttmp_rpt_character_x_spell_symbol", "ttmp_rpt_equipment_x_item_worn",
	"ttmp_rpt_game_object_summary", "ttmp_rpt_position", "ttmp_rpt_report", "ttmp_rpt_report_area_explored",
	"ttmp_rpt_report_area_sighting", "ttmp_test_forage", "ttmp_test_odd_jobs", "ttmp_text",
	"tdta_simulation_log", "tdta_Mystic_Realms_game_move_log", "tdta_move_news", "trel_email_x_position",
}

// CleanWorld copies source to the new file out and removes the game's
// positions and accounts with everything they control (#15), except the
// plan's released characters and kept units. It clears history that could
// reach new reports or attach to reused IDs, clears the global message and
// recalculates cached ownership. Foreign keys and triggers stay enabled.
// The source is opened read-only. On error, out is removed.
func CleanWorld(ctx context.Context, source, out string, plan CleanPlan) (report CleanReport, err error) {
	abs, err := filepath.Abs(source)
	if err != nil {
		return report, err
	}
	input, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: filepath.ToSlash(abs), RawQuery: "mode=ro"}).String())
	if err != nil {
		return report, err
	}
	defer input.Close()
	if err := copyDatabase(ctx, input, out); err != nil {
		return report, fmt.Errorf("copy source: %w", err)
	}
	db, err := OpenDatabase(ctx, out)
	if err != nil {
		os.Remove(out)
		return report, err
	}
	defer func() {
		err = errors.Join(err, db.Close())
		if err != nil {
			os.Remove(out)
		}
	}()
	s := &simulation{db: db, game: plan.Game, simulationDay: simulationDay{random: rand.New(rand.NewPCG(0, 0))}}
	var status int
	err = db.QueryRowContext(ctx, `SELECT fi_scenario,dl_current_module_date,fi_simulation_status
	 FROM tfix_database_parameters CROSS JOIN tkey_Mystic_Realms_game WHERE id_game=?`, plan.Game).Scan(&s.scenario, &s.date, &status)
	if err != nil {
		return report, fmt.Errorf("read game %d: %w", plan.Game, err)
	}
	if status != 0 {
		return report, fmt.Errorf("game %d is not idle", plan.Game)
	}
	c := cleaner{s: s, report: &report}
	return report, c.run(ctx, plan)
}

type cleaner struct {
	s      *simulation
	report *CleanReport
}

func (c *cleaner) run(ctx context.Context, plan CleanPlan) error {
	db := c.s.db
	removed, released, err := c.characters(ctx, plan)
	if err != nil {
		return err
	}
	ids := idList(removed)
	groups, err := intColumn(ctx, db, `SELECT id_group FROM tkey_group WHERE fi_leading_character IN (`+ids+`) ORDER BY 1`)
	if err != nil {
		return err
	}
	units, err := intColumn(ctx, db, `SELECT id_soldier_unit FROM tkey_soldier_unit
	 WHERE fi_owning_character IN (`+idList(slices.Concat(removed, released))+`) AND id_soldier_unit NOT IN (`+idList(plan.KeepUnits)+`) ORDER BY 1`)
	if err != nil {
		return err
	}
	var keepOwned int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM tkey_soldier_unit WHERE id_soldier_unit IN (`+idList(plan.KeepUnits)+`)
	 AND fi_owning_character IN (`+idList(released)+`)`).Scan(&keepOwned); err != nil {
		return err
	}
	if keepOwned != len(plan.KeepUnits) {
		return fmt.Errorf("kept soldier units must belong to released characters")
	}
	var titles int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM tkey_title WHERE fi_title_holder IN (`+ids+`)`).Scan(&titles); err != nil {
		return err
	}
	if titles > 0 {
		return fmt.Errorf("%d titles are held by characters to remove; release their holders", titles)
	}

	// Positions, accounts and history go first, so only world references
	// count when choosing the texts and equipment that become unused.
	c.report.Cleared = map[string]int64{}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM tkey_Mystic_Realms_position WHERE fi_game=?`, plan.Game).Scan(&c.report.Positions); err != nil {
		return err
	}
	for _, table := range cleanHistory {
		where := ""
		if table == "tdta_report" {
			where = " WHERE id_report<>0 AND id_report NOT IN (SELECT fi_ingame_report FROM tdta_gamemaster_task WHERE fi_ingame_report IS NOT NULL)"
		}
		n, err := c.exec(ctx, `DELETE FROM `+table+where)
		if err != nil {
			return fmt.Errorf("clear %s: %w", table, err)
		}
		c.report.Cleared[table] = n
	}
	texts, err := referenced(ctx, db, "tkey_text")
	if err != nil {
		return err
	}
	equipment, err := referenced(ctx, db, "tdta_equipment")
	if err != nil {
		return err
	}

	// Release survivors: no controller or relative among removed characters
	// and no player usage.
	if _, err := c.exec(ctx, `UPDATE tkey_character SET fi_current_usage=1 WHERE id_character IN (`+idList(released)+`) AND fi_current_usage>1`); err != nil {
		return err
	}
	c.report.Released = len(released)
	for _, column := range []string{"fi_controlling_character", "fi_married_to", "fi_mother_of_character", "fi_father_of_character",
		"fi_heir", "fi_familiar_to_character", "fi_conception_father"} {
		if _, err := c.exec(ctx, `UPDATE tkey_character SET `+column+`=0 WHERE `+column+` IN (`+ids+`)`); err != nil {
			return fmt.Errorf("release %s: %w", column, err)
		}
	}
	if _, err := c.exec(ctx, `DELETE FROM trel_character_dislike WHERE fi_disliked_character IN (`+ids+`)`); err != nil {
		return err
	}
	if c.report.Buildings, err = c.execInt(ctx, `UPDATE tkey_building SET fi_personal_possession=0 WHERE fi_personal_possession IN (`+ids+`)`); err != nil {
		return err
	}

	// A group cannot go while anyone stands in it, and a character cannot
	// go while leading a group, so empty the groups first.
	if c.report.Units, err = c.execInt(ctx, `DELETE FROM tkey_soldier_unit WHERE id_soldier_unit IN (`+idList(units)+`)`); err != nil {
		return fmt.Errorf("remove soldier units: %w", err)
	}
	if err := c.leaveGroups(ctx, groups, removed); err != nil {
		return err
	}
	// Subgroups go before their parents.
	for {
		n, err := c.execInt(ctx, `DELETE FROM tkey_group WHERE id_group IN (`+idList(groups)+`)
		 AND NOT EXISTS (SELECT 1 FROM tkey_group s WHERE s.fi_parent_group=tkey_group.id_group)`)
		if err != nil {
			return fmt.Errorf("remove groups: %w", err)
		}
		if n == 0 {
			break
		}
		c.report.Groups += n
	}
	if c.report.Characters, err = c.execInt(ctx, `DELETE FROM tkey_character WHERE id_character IN (`+ids+`)`); err != nil {
		return fmt.Errorf("remove characters: %w", err)
	}
	// No trigger links training results to their trainee.
	if _, err := c.exec(ctx, `DELETE FROM tdta_train_results WHERE fi_character IN (`+ids+`) OR fi_soldier_unit IN (`+idList(units)+`)`); err != nil {
		return err
	}
	if c.report.Equipment, err = c.deleteUnused(ctx, "tdta_equipment", "id_equipment", equipment); err != nil {
		return err
	}
	if c.report.Texts, err = c.deleteUnused(ctx, "tkey_text", "id_text", texts); err != nil {
		return err
	}

	// Members follow their group, as when a group travels.
	for _, g := range plan.Relocate {
		n, err := c.exec(ctx, `UPDATE tkey_group SET fi_map=?2,fi_x_coord=?3,fi_y_coord=?4 WHERE id_group=?1
		 AND fi_parent_group=0 AND fi_habitation=0 AND fi_building=0 AND fi_dungeon=0
		 AND EXISTS (SELECT 1 FROM tkey_area WHERE fi_map=?2 AND id_x_coord=?3 AND id_y_coord=?4)`, g.Group, g.Map, g.X, g.Y)
		if err != nil {
			return fmt.Errorf("relocate group %d: %w", g.Group, err)
		}
		if n != 1 {
			return fmt.Errorf("relocate group %d: not a surviving outdoor group or no area %d (%d, %d)", g.Group, g.Map, g.X, g.Y)
		}
	}
	if _, err := c.exec(ctx, `UPDATE tkey_Mystic_Realms_game SET dm_global_message=NULL,dm_global_message_german=NULL WHERE id_game=?1;
	 UPDATE tkey_stp_conf_game SET dm_global_message=NULL,dm_global_message_german=NULL WHERE id_game=?1`, c.s.game); err != nil {
		return err
	}
	// Recalculate_Positional_Fields, returning each failure instead of
	// logging it.
	if err := c.s.storePositions(ctx); err != nil {
		return fmt.Errorf("store positions: %w", err)
	}
	if _, err := db.ExecContext(ctx, physicalGames); err != nil {
		return fmt.Errorf("store physical games: %w", err)
	}
	if err := c.s.storeOrderingGames(ctx); err != nil {
		return fmt.Errorf("store ordering games: %w", err)
	}
	return c.verify(ctx, removed, groups, units)
}

// characters follows control from the game's main characters to any depth
// and splits the result into characters to remove and to release.
func (c *cleaner) characters(ctx context.Context, plan CleanPlan) (removed, released []int, err error) {
	frontier, err := intColumn(ctx, c.s.db, `SELECT fi_main_character FROM tkey_Mystic_Realms_position WHERE fi_game=? AND fi_main_character>0`, plan.Game)
	if err != nil {
		return nil, nil, err
	}
	controlled := map[int]bool{}
	for len(frontier) > 0 {
		for _, id := range frontier {
			controlled[id] = true
		}
		next, err := intColumn(ctx, c.s.db, `SELECT id_character FROM tkey_character WHERE id_character>0
		 AND fi_controlling_character IN (`+idList(frontier)+`)`)
		if err != nil {
			return nil, nil, err
		}
		frontier = slices.DeleteFunc(next, func(id int) bool { return controlled[id] })
	}
	for _, id := range plan.Release {
		if !controlled[id] {
			return nil, nil, fmt.Errorf("character %d is not controlled by a game %d position", id, plan.Game)
		}
	}
	for id := range controlled {
		if slices.Contains(plan.Release, id) {
			released = append(released, id)
		} else {
			removed = append(removed, id)
		}
	}
	slices.Sort(removed)
	slices.Sort(released)
	return removed, released, nil
}

// leaveGroups empties doomed groups with Remove_Character_From_Group, which
// places each character where the group stands. Moved counts survivors.
func (c *cleaner) leaveGroups(ctx context.Context, groups, removed []int) error {
	rows, err := c.s.db.QueryContext(ctx, `SELECT id_character,fi_soul_in_group FROM tkey_character
	 WHERE fi_soul_in_group IN (`+idList(groups)+`) ORDER BY 1`)
	if err != nil {
		return err
	}
	var moves [][2]int
	for rows.Next() {
		var m [2]int
		if err := rows.Scan(&m[0], &m[1]); err != nil {
			rows.Close()
			return err
		}
		moves = append(moves, m)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, m := range moves {
		ok, err := c.s.groupRemoveCharacter(ctx, m[0], m[1])
		if err != nil {
			return fmt.Errorf("move character %d out of group %d: %w", m[0], m[1], err)
		}
		if !ok {
			return fmt.Errorf("move character %d out of group %d: relocation failed", m[0], m[1])
		}
		if !slices.Contains(removed, m[0]) {
			c.report.Moved++
		}
	}
	var stranded int
	if err := c.s.db.QueryRowContext(ctx, `SELECT count(*) FROM tkey_character WHERE fi_group IN (`+idList(groups)+`)`).Scan(&stranded); err != nil {
		return err
	}
	if stranded > 0 {
		return fmt.Errorf("%d bodies remain in groups to remove", stranded)
	}
	return nil
}

var deleteReference = regexp.MustCompile(`(WHERE EXISTS \(SELECT 1 FROM|DELETE FROM) (\w+) WHERE (\w+) = OLD\.\w+`)

// reference is a column that the delete triggers of its parent restrict
// or cascade. A row uses its parent unless the parent owns it: cascades
// into key tables delete world objects, such as maps, and count as uses.
type reference struct {
	table, column string
	uses          bool
}

// references lists the schema's references to parent.
func references(ctx context.Context, db *sql.DB, parent string) ([]reference, error) {
	rows, err := db.QueryContext(ctx, `SELECT sql FROM sqlite_master WHERE type='trigger' AND tbl_name=? AND sql LIKE '%AFTER DELETE ON%'`, parent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var refs []reference
	for rows.Next() {
		var body string
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		for _, m := range deleteReference.FindAllStringSubmatch(body, -1) {
			uses := m[1] != "DELETE FROM" || strings.HasPrefix(m[2], "tkey_")
			refs = append(refs, reference{m[2], m[3], uses})
		}
	}
	if len(refs) == 0 && rows.Err() == nil {
		return nil, fmt.Errorf("no references to %s", parent)
	}
	return refs, rows.Err()
}

// referenced returns the IDs of table that other rows use.
func referenced(ctx context.Context, db *sql.DB, table string) (map[int]bool, error) {
	refs, err := references(ctx, db, table)
	if err != nil {
		return nil, err
	}
	var parts []string
	for _, r := range refs {
		if r.uses {
			parts = append(parts, `SELECT `+r.column+` FROM `+r.table+` WHERE `+r.column+`>0`)
		}
	}
	ids, err := intColumn(ctx, db, strings.Join(parts, " UNION "))
	set := map[int]bool{}
	for _, id := range ids {
		set[id] = true
	}
	return set, err
}

// deleteUnused deletes rows of table that were referenced before the
// removal and no longer are: content only removed rows used.
func (c *cleaner) deleteUnused(ctx context.Context, table, key string, before map[int]bool) (int, error) {
	after, err := referenced(ctx, c.s.db, table)
	if err != nil {
		return 0, err
	}
	var unused []int
	for id := range before {
		if !after[id] {
			unused = append(unused, id)
		}
	}
	n, err := c.execInt(ctx, `DELETE FROM `+table+` WHERE `+key+` IN (`+idList(unused)+`)`)
	if err != nil {
		return 0, fmt.Errorf("remove unused %s: %w", table, err)
	}
	return n, nil
}

// verify checks that no schema reference reaches a removed object, that
// no ownership cache names a position, and that the file is consistent.
func (c *cleaner) verify(ctx context.Context, removed, groups, units []int) error {
	db := c.s.db
	for parent, ids := range map[string][]int{"tkey_character": removed, "tkey_group": groups, "tkey_soldier_unit": units} {
		refs, err := references(ctx, db, parent)
		if err != nil {
			return err
		}
		for _, r := range refs {
			var n int
			if err := db.QueryRowContext(ctx, `SELECT count(*) FROM `+r.table+` WHERE `+r.column+` IN (`+idList(ids)+`)`).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("%d rows of %s.%s refer to removed %s", n, r.table, r.column, parent)
			}
		}
	}
	var stale int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM tkey_character WHERE cf_ordering_game_position<>0)
	 + (SELECT count(*) FROM tkey_group WHERE cf_ordering_game_position<>0) + (SELECT count(*) FROM tkey_building WHERE cf_ordering_game_position<>0)
	 + (SELECT count(*) FROM tkey_title WHERE cf_ordering_game_position<>0) + (SELECT count(*) FROM tkey_estate WHERE cf_ordering_game_position<>0)
	 + (SELECT count(*) FROM tkey_habitation h JOIN tkey_map m ON m.id_map=h.fi_map WHERE m.fi_game=?1 AND h.cf_ordering_game_position<>0)`,
		c.s.game).Scan(&stale); err != nil {
		return err
	}
	if stale > 0 {
		return fmt.Errorf("%d ownership caches still name a position", stale)
	}
	var warnings string
	if err := db.QueryRowContext(ctx, `SELECT coalesce(group_concat(ds_procedure||': '||ds_entry_text,'; '),'') FROM tdta_simulation_log`).Scan(&warnings); err != nil {
		return err
	}
	if warnings != "" {
		return fmt.Errorf("cleanup logged %s", warnings)
	}
	var integrity string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&integrity); err != nil {
		return err
	}
	var violations int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_foreign_key_check`).Scan(&violations); err != nil {
		return err
	}
	if integrity != "ok" || violations > 0 {
		return fmt.Errorf("integrity_check %q, %d foreign key violations", integrity, violations)
	}
	return nil
}

func (c *cleaner) exec(ctx context.Context, query string, args ...any) (int64, error) {
	r, err := c.s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

func (c *cleaner) execInt(ctx context.Context, query string, args ...any) (int, error) {
	n, err := c.exec(ctx, query, args...)
	return int(n), err
}

func intColumn(ctx context.Context, db *sql.DB, query string, args ...any) ([]int, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// idList formats IDs for an IN list. An empty list matches nothing.
func idList(ids []int) string {
	if len(ids) == 0 {
		return "NULL"
	}
	s := make([]string, len(ids))
	for i, id := range ids {
		s[i] = strconv.Itoa(id)
	}
	return strings.Join(s, ",")
}
