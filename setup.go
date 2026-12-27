// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// syncSetup is the offline, already staged part of Synchronize_Setup_DB
// (morg_download_setups:75). Account and world provisioning are external to
// this step (#68). Only committed positions require an ownership refresh.
func (s *simulation) syncSetup(ctx context.Context) (int, error) {
	if err := s.updateSetupGame(ctx); err != nil {
		s.record(ctx, true, "morg_download_setups: Update_Game", err.Error())
	}
	const proc = "morg_download_setups: Download_Setups"
	var accounts, positions int
	err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM tdta_download_account WHERE fi_download_status=0),
		(SELECT count(*) FROM tdta_download_Mystic_Realms_position
		 WHERE fi_download_status=0 AND dl_module_date_start<=?)`, s.date).Scan(&accounts, &positions)
	if err != nil {
		return 0, err
	}
	if accounts > 0 {
		s.record(ctx, true, proc, fmt.Sprintf("There are %d accounts not released yet for download.", accounts))
	}
	if positions > 0 {
		s.record(ctx, true, proc, fmt.Sprintf("There are %d positions not released yet for download.", positions))
	}

	// Download_Positions:1211 checks release, not the planned start date (#67).
	rows, err := s.db.QueryContext(ctx, `SELECT fi_setup_position FROM tdta_download_Mystic_Realms_position
		WHERE fi_game=? AND fi_download_status=1 ORDER BY fi_setup_position`, s.game)
	if err != nil {
		return 0, err
	}
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	downloaded := 0
	for _, id := range ids {
		ok, err := s.downloadPosition(ctx, id)
		if err != nil {
			s.record(ctx, true, "morg_download_setups: Download_Single_Position", fmt.Sprintf("Setup position #%d: %v", id, err))
		} else if ok {
			downloaded++
		}
		if ctx.Err() != nil {
			return downloaded, ctx.Err()
		}
	}
	return downloaded, s.advanceSetupDate(ctx)
}

// Update_Game copies matching fields other than IDs and memo fields. The
// simulation is running, so use the current date without subtracting a day.
func (s *simulation) updateSetupGame(ctx context.Context) error {
	var fields string
	err := s.db.QueryRowContext(ctx, `SELECT group_concat(printf('"%w"', name), ',')
		FROM pragma_table_info('tkey_stp_conf_game') JOIN pragma_table_info('tkey_Mystic_Realms_game') USING(name)
		WHERE name NOT GLOB 'id_*' AND name NOT GLOB 'dm_*'`).Scan(&fields)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE tkey_stp_conf_game SET (`+fields+`)=(SELECT `+fields+`
		FROM tkey_Mystic_Realms_game WHERE id_game=?) WHERE id_game=?`, s.game, s.game)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return fmt.Errorf("Game #%d not found.", s.game)
	}
	return err
}

// Auto_Increment_Next_Entry_Date runs even if nothing was downloaded.
func (s *simulation) advanceSetupDate(ctx context.Context) error {
	var day int
	var realDate sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT dl_next_entry_date_new_positions+dl_entry_date_auto_increment,
		datetime(julianday('now')+7.0*dl_entry_date_auto_increment/(dl_working_days_per_week*dl_simulation_cycle))
		FROM tkey_Mystic_Realms_game WHERE id_game=? AND dl_next_entry_date_new_positions=? AND dl_entry_date_auto_increment>0`,
		s.game, s.date).Scan(&day, &realDate)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !realDate.Valid { // SQLite returns NULL for division by zero (#75).
		s.record(ctx, true, "morg_download_setups: Auto_Increment_Next_Entry_Date", "Cannot calculate next real entry date.")
		return nil
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_Mystic_Realms_game SET dl_next_entry_date_new_positions=?,
		dt_next_entry_real_date_new_positions=? WHERE id_game=?`, day, realDate, s.game)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE tkey_stp_conf_game SET dl_next_entry_date_new_positions=?,
		dt_next_entry_real_date_new_positions=? WHERE id_game=?`, day, realDate, s.game)
	return err
}

func (s *simulation) downloadPosition(ctx context.Context, id int) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var account, final, source, character int
	var name, german string
	err = tx.QueryRowContext(ctx, `SELECT coalesce(a.fi_final_account,0),coalesce(d.fi_final_position,0),
		coalesce(p.id_position,0),coalesce(c.id_character,0),coalesce(p.ds_position_name,''),coalesce(p.ds_position_name_german,'')
		FROM tdta_download_Mystic_Realms_position d
		LEFT JOIN tdta_download_account a ON a.fi_setup_account=d.fi_setup_account AND a.fi_download_status=2
		LEFT JOIN tkey_stp_play_position p ON p.id_position=d.fi_setup_position AND p.fi_game=d.fi_game AND p.fi_account=d.fi_setup_account
		LEFT JOIN trel_remap_id_character m ON m.fi_character_setup=p.fi_main_character AND m.fi_game=d.fi_game
		LEFT JOIN tkey_character c ON c.id_character=m.fi_character_original
		WHERE d.fi_setup_position=? AND d.fi_game=? AND d.fi_download_status=1`, id, s.game).
		Scan(&account, &final, &source, &character, &name, &german)
	if err != nil {
		return false, err
	}
	status, reason := 3, ""
	switch {
	case account <= 0:
		reason = "Account missing or not successfully downloaded."
	case final != 0:
		status, reason = 4, "Position already exists."
	case source == 0:
		reason = "Setup database position missing."
	case character <= 0:
		return false, errors.New("main character not staged")
	}
	if reason != "" {
		_, err := tx.ExecContext(ctx, `UPDATE tdta_download_Mystic_Realms_position SET fi_download_status=?,
			ds_download_rejection_reason=? WHERE fi_setup_position=?`, status, reason, id)
		if err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		s.record(ctx, true, "morg_download_setups: Download_Positions", fmt.Sprintf("Setup position #%d: %s", id, reason))
		return false, nil
	}

	// Download_Single_Position:1315. DMax + 1 deliberately fails on an empty
	// position table (#71). Jet Booleans accept the setup store's -1 as true.
	title := cases.Title(language.Und)
	err = tx.QueryRowContext(ctx, `INSERT INTO tkey_Mystic_Realms_position(
		id_position,fi_game,fi_Spielteilnehmer,fi_main_character,dl_play_start_module_date,fi_default_map,
		ds_position_name,ds_position_name_german,dn_setup_points_used,db_free_mode,fi_send_report_mode,
		fi_receive_move_mode,fi_compression_format,db_password_protect_compressed,db_alternative_language,
		dl_default_retries,db_default_order_urgency,db_translate_messages,db_numeric_report,db_show_compiler_report,
		db_show_position_data,db_show_character_data,db_show_building_data,db_show_habitation_data,db_show_estate_data,
		db_show_group_data,db_group_events_by_object,db_sort_objects_by_id,db_hold_report_until_move_sent_in)
		SELECT (SELECT max(id_position)+1 FROM tkey_Mystic_Realms_position),p.fi_game,?,?,?,coalesce(g.dy_default_map,0),
		nullif(?,''),nullif(?,''),p.dn_setup_points_used,p.db_free_mode<>0,p.fi_send_report_mode,
		p.fi_receive_move_mode,p.fi_compression_format,p.db_password_protect_compressed<>0,
		CASE a.fi_setup_language WHEN 1 THEN 0 WHEN 2 THEN 1 ELSE p.db_alternative_language<>0 END,
		p.dl_default_retries,p.db_default_order_urgency<>0,p.db_translate_messages<>0,p.db_numeric_report<>0,p.db_show_compiler_report<>0,
		p.db_show_position_data<>0,p.db_show_character_data<>0,p.db_show_building_data<>0,p.db_show_habitation_data<>0,p.db_show_estate_data<>0,
		p.db_show_group_data<>0,p.db_group_events_by_object<>0,p.db_sort_objects_by_id<>0,p.db_hold_report_until_move_sent_in<>0
		FROM tkey_stp_play_position p JOIN tkey_Mystic_Realms_game g ON g.id_game=p.fi_game
		LEFT JOIN tkey_stp_play_account a ON a.id_account=p.fi_account WHERE p.id_position=? RETURNING id_position`,
		account, character, s.date, title.String(name), title.String(german), id).Scan(&final)
	if err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO trel_Mystic_Realms_position_x_file_format
		(fi_position,fi_file_format,db_get_raw_data_output,db_get_formatted_report_output)
		SELECT ?,fi_file_format,db_get_raw_data_output<>0,db_get_formatted_report_output<>0
		FROM trel_stp_play_position_x_file_format WHERE fi_position=?`, final, id)
	if err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE tdta_download_Mystic_Realms_position SET fi_final_position=?,
		dt_real_date_download=CURRENT_TIMESTAMP,fi_download_status=2 WHERE fi_setup_position=?`, final, id)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
