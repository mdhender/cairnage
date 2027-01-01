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

// Cvt_Text_List raises "Invalid use of Null" for a Null name.
func setTextList(en, de any) ([2]string, error) {
	var t [2]string
	for i, v := range []any{en, de} {
		switch v := v.(type) {
		case nil:
			return t, setAbort{"Invalid use of Null"}
		case float64:
			t[i] = formatNumber(v, i == 1)
		default:
			t[i] = fmt.Sprint(v)
		}
	}
	return t, nil
}

// lookupNames reads two name fields by ID; a missing row or field is Null.
func (s *simulation) lookupNames(ctx context.Context, table, name, nameGerman, key string, v any) (any, any, error) {
	if !vbaIsNumeric(v) {
		return nil, nil, nil
	}
	var en, de any
	err := s.db.QueryRowContext(ctx, `SELECT `+name+`,`+nameGerman+` FROM `+table+` WHERE `+key+`=?`, math.RoundToEven(vbaNumberOf(v))).Scan(&en, &de)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}
	return en, de, err
}

func fieldOf(fields []string) func(int) string {
	return func(typ int) string {
		if typ < 1 || typ > len(fields) {
			return ""
		}
		return fields[typ-1]
	}
}

var setcFields = []string{"db_use_appellation_in_name", "db_use_appellation_as_prefix", "db_use_first_name", "db_use_family_name",
	"db_use_origin", "db_use_title", "db_use_title_as_prefix", "db_detailed_play", "db_detailed_report", "db_transfer_spells",
	"db_transfer_abilities", "db_traveling_incognito", "db_allow_item_transfer", "dn_applying_stealth", "fi_title_of_choice", "fi_combat_tactic"}

var setcTexts = []int{9842, 9841, 9843, 9844, 9845, 9846, 9847, 9851, 9840, 9839, 9838, 9836, 9837, 9850, 9849, 9848}

// myr_SET_Character_parameter (morg_player_order_code:7409) and
// Set_Character_Parameter (msim_set_parameter:1587). No time is used.
func (s *simulation) setCharacterParameter(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	params := setValues(args[1:])
	if len(params) == 0 {
		// ReDim v_parameters(0 To -1) fails in the wrapper.
		s.record(ctx, true, "morg_player_order_code: myr_SET_Character_parameter", "Subscript out of range")
		r.executed = false
		return r, nil
	}
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	days := gobTimeLeft(people)
	r.status = 2
	ok, err := s.setInit(ctx, o, &r, params)
	if err != nil || !ok {
		return r, err
	}
	// SETC_Param_Init: the character must not be dead.
	if ok, err = s.ensureAction(ctx, o, &r, people, ensureCall{acting: ensureStates{dead: true}}); err != nil || !ok {
		return r, err
	}
	var gender int
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_sex,0) FROM tkey_character WHERE id_character=?`, r.actor.id).Scan(&gender); err != nil {
		return r, err
	}
	character := r.actor.id
	t := setTable{proc: "msim_set_parameter: Set_Character_Parameter", table: "tkey_character", key: "id_character", id: character,
		field: fieldOf(setcFields), fieldProc: "msim_set_parameter: SETP_Param_SQL"}
	t.check = func(ctx context.Context, p *setPair) error {
		sp := newSetSpecial(p.column)
		var title [2]string
		hasTitle := false
		switch p.column {
		case "fi_title_of_choice":
			var err error
			if hasTitle, title, err = s.setcTitle(ctx, p, &sp, character); err != nil {
				return err
			}
		case "fi_combat_tactic":
			sp.noun[1] = "Kampftaktik"
			if err := s.setIDCheck(ctx, p, &sp, sp.nounGender, "id_character_tactic", "tfix_character_tactic", "ds_character_tactic_name", "ds_character_tactic_name_german", "Kampftaktik"); err != nil {
				return err
			}
			// The second check can only fail further (#192).
			if !p.integrity {
				if err := s.setIDCheck(ctx, p, &sp, sp.nounGender, "id_character_tactic", "tfix_character_tactic", "ds_character_tactic_name", "ds_character_tactic_description_german", "Kampftaktik"); err != nil {
					return err
				}
			}
		case "dn_applying_stealth":
			setClamp(p.value)
		}
		if hasTitle && !p.integrity {
			// The title exists but the character may not carry it.
			en, de := fmt.Sprintf("'%s'", title[0]), fmt.Sprintf("'%s'", title[1])
			p.err[0], p.err[1] = s.filledText(ctx, 9856, []any{sp.nounGender, sp.noun[0], setNotAvailable, en, sp.verb, gender},
				[]any{sp.nounGender, sp.noun[1], setNotAvailable, de, sp.verb, gender})
		} else {
			s.setErrorReport(ctx, p, sp, gender)
		}
		s.setStandard(ctx, p, gender)
		return nil
	}
	t.text = func(ctx context.Context, p *setPair) ([2]string, error) {
		v := *p.value
		var name [2]string
		noTitle := false
		switch p.column {
		case "fi_title_of_choice":
			if c, known := vbaCompare(v, 0.); known && c > 0 {
				var err error
				if name, err = s.setTextID(ctx, v, "tkey_title", "ds_full_title_name", "ds_append", "id_title"); err != nil {
					return name, err
				}
			} else {
				noTitle = true
			}
		case "fi_combat_tactic":
			var err error
			if name, err = s.setTextID(ctx, v, "tfix_character_tactic", "ds_character_tactic_name", "ds_character_tactic_name_german", "id_character_tactic"); err != nil {
				return name, err
			}
		}
		id := setcTexts[p.typ-1]
		var text [2]string
		switch p.column {
		case "dn_applying_stealth":
			if v == nil {
				return text, setAbort{"Invalid use of Null"}
			}
			percent := strconv.FormatFloat(float64(float32(vbaNumberOf(v))*100), 'g', 7, 32)
			text = s.setSubText(ctx, id, []any{percent}, []any{percent})
		case "fi_title_of_choice":
			if noTitle {
				id = 9900
			}
			// Both languages get the English title; the German field holds the append.
			text = s.setSubText(ctx, id, []any{name[0]}, []any{name[0]})
		case "fi_combat_tactic":
			text = s.setSubText(ctx, id, []any{name[0]}, []any{name[1]})
		default:
			text = s.setSubText(ctx, id, nil, nil)
		}
		if !p.integrity {
			text[0], text[1] = concatSentences(text[0], p.err[0]), concatSentences(text[1], p.err[1])
		}
		return s.setMainText(ctx, 9834, 9835, []any{gender, p.status, text[0]}, []any{gender, p.status, text[1]}, true), nil
	}
	if r.status, err = s.setParameters(ctx, o, &r, t, params); err != nil {
		return r, err
	}
	return r, s.reduceTime(ctx, people, 0, days, r.status)
}

// setClamp limits a numeric stealth value to 0..1.
func setClamp(v *any) {
	if !vbaIsNumeric(*v) {
		return
	}
	switch n := vbaNumberOf(*v); {
	case n < 0:
		*v = 0.
	case n > 1:
		*v = 1.
	}
}

// SETC_Param_Title_Integrity (msim_set_parameter:1690). It reports whether
// an existing title was found that the character may not carry.
func (s *simulation) setcTitle(ctx context.Context, p *setPair, sp *setSpecial, character int) (bool, [2]string, error) {
	var title [2]string
	sp.noun = [2]string{strings.ReplaceAll(sp.noun[0], "_", " "), "Titel"}
	if !vbaIsNumeric(*p.value) {
		text := fmt.Sprint(vbaText(*p.value))
		if strings.Contains(text, "'") {
			return false, title, setAbort{"Syntax error (missing operator) in query expression"}
		}
		var id int
		pattern := accessLike(text)
		// The query has no ORDER BY; take the lowest ID (#190).
		err := s.db.QueryRowContext(ctx, `SELECT id_title FROM tkey_title WHERE ds_full_title_name LIKE ?1 ESCAPE '\' OR ds_full_title_name_female LIKE ?1 ESCAPE '\' ORDER BY id_title LIMIT 1`, pattern).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			p.integrity = false
			sp.problem = setNoEqualName
			return false, title, nil
		}
		if err != nil {
			return false, title, err
		}
		*p.value = float64(id)
	}
	n := math.RoundToEven(vbaNumberOf(*p.value))
	if n < math.MinInt32 || n > math.MaxInt32 {
		return false, title, setAbort{"Overflow"}
	}
	var held bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_standard_title WHERE fi_title=?1 AND fi_character=?2)
 OR EXISTS(SELECT 1 FROM tkey_title WHERE id_title=?1 AND fi_title_holder=?2)`, n, character).Scan(&held)
	if err != nil || held {
		return false, title, err
	}
	p.integrity = false
	var en, de any
	err = s.db.QueryRowContext(ctx, `SELECT ds_full_title_name,ds_append FROM tkey_title WHERE id_title=?`, n).Scan(&en, &de)
	if errors.Is(err, sql.ErrNoRows) {
		return false, title, nil
	}
	if err != nil {
		return false, title, err
	}
	sp.verb = setVerbAvailable
	// A title without an append aborts the order, including title 0 (#193).
	title, err = setTextList(en, de)
	return true, title, err
}

var setgFields = []string{"fi_strategy", "fi_default_strategy", "fi_tactic", "dn_applying_stealth", "db_allow_character_transfer",
	"db_allow_item_transfer", "db_allow_soldier_transfer", "dl_minimum_size", "dl_MAXIMUM_size", "db_accept_honor_duel",
	"ds_group_name", "ds_group_name_german", "fi_operational_feint"}

var setgTexts = []int{9886, 9893, 9887, 9894, 9895, 9897, 9896, 9890, 9891, 9898, 9888, 9889, 9892}

// myr_SET_Group_parameter (morg_player_order_code:7533) and
// Set_Group_Parameter (msim_set_parameter:1091). No time is used.
func (s *simulation) setGroupParameter(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	params := setValues(args[1:])
	if len(params) == 0 {
		s.record(ctx, true, "morg_player_order_code: myr_SET_Group_parameter", "Subscript out of range")
		r.executed = false
		return r, nil
	}
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	days := gobTimeLeft(people)
	r.status = 2
	ok, err := s.setInit(ctx, o, &r, params)
	if err != nil || !ok {
		return r, err
	}
	group := r.actor.id
	sizes := [2][2]string{{"minimum size", "minimale Größe"}, {"maximum size", "maximale Größe"}}
	t := setTable{proc: "msim_set_parameter: Set_Group_Parameter", table: "tkey_group", key: "id_group", id: group,
		field: fieldOf(setgFields), fieldProc: "msim_set_parameter: SETG_Param_SQL"}
	t.check = func(ctx context.Context, p *setPair) error {
		sp := newSetSpecial(p.column)
		switch p.typ {
		case 1, 2:
			if err := s.setIDCheck(ctx, p, &sp, genderFemale, "id_strategy", "tfix_group_strategy", "ds_strategy_name", "ds_strategy_name_german", "Strategie"); err != nil {
				return err
			}
		case 13:
			if err := s.setIDCheck(ctx, p, &sp, genderFemale, "id_operational_feint", "tfix_operational_feint", "ds_operational_feint_name", "ds_operational_feint_name_german", "Täuschung"); err != nil {
				return err
			}
		case 4:
			setClamp(p.value)
		case 9:
			sp.noun = sizes[1]
			ok, err := s.setMinMax(ctx, p, true, group, 8, "dl_minimum_size", "tkey_group", "id_group", genderFemale, genderFemale, sizes[0], sizes[1])
			if err != nil {
				return err
			}
			p.integrity = ok
		case 8:
			sp.noun = sizes[0]
			ok, err := s.setMinMax(ctx, p, false, group, 9, "dl_MAXIMUM_size", "tkey_group", "id_group", genderFemale, genderFemale, sizes[1], sizes[0])
			if err != nil {
				return err
			}
			p.integrity = ok
		}
		if p.err == [2]string{} {
			s.setErrorReport(ctx, p, sp, genderNeuter)
		}
		s.setStandard(ctx, p, genderNeuter)
		return nil
	}
	t.text = func(ctx context.Context, p *setPair) ([2]string, error) {
		v := *p.value
		gender := genderFemale
		if p.typ == 11 || p.typ == 12 {
			gender = genderMale
		}
		var name [2]string
		var err error
		switch p.typ {
		case 1, 2:
			name, err = s.setTextID(ctx, v, "tfix_group_strategy", "ds_strategy_name", "ds_strategy_name_german", "id_strategy")
		case 3:
			name, err = s.setTextID(ctx, v, "tfix_group_tactic", "ds_group_tactic_name", "ds_group_tactic_name_german", "id_group_tactic")
		case 13:
			name, err = s.setTextID(ctx, v, "tfix_operational_feint", "ds_operational_feint_name", "ds_operational_feint_name_german", "id_operational_feint")
		}
		if err != nil {
			return name, err
		}
		id := setgTexts[p.typ-1]
		var text [2]string
		switch p.typ {
		case 5, 6, 7, 10:
			text = s.setSubText(ctx, id, []any{setOnOff(p.status)}, []any{setOnOff(p.status)})
		case 4:
			if v == nil {
				return text, setAbort{"Invalid use of Null"}
			}
			percent := int(math.RoundToEven(float64(float32(vbaNumberOf(v)) * 100)))
			text = s.setSubText(ctx, id, []any{percent}, []any{percent})
		default:
			text = s.setSubText(ctx, id, nil, nil)
		}
		switch p.typ {
		case 4, 5, 6, 7, 10:
			en, de, _ := s.getText(ctx, 9883)
			return [2]string{s.fillTemplate(ctx, en, false, []any{group, p.status - 1, text[0], p.err[0]}),
				s.fillTemplate(ctx, de, true, []any{group, p.status - 1, text[1], p.err[1]})}, nil
		case 1, 2, 3, 13:
			return s.setMainText(ctx, 9884, 9885, []any{gender, text[0], group, p.status, name[0], p.err[0]},
				[]any{gender, text[1], group, p.status, name[1], p.err[1]}, true), nil
		}
		return s.setMainText(ctx, 9884, 9885, []any{gender, text[0], group, p.status, vbaText(v), p.err[0]},
			[]any{gender, text[1], group, p.status, vbaText(v), p.err[1]}, true), nil
	}
	if r.status, err = s.setParameters(ctx, o, &r, t, params); err != nil {
		return r, err
	}
	return r, s.reduceTime(ctx, people, 0, days, r.status)
}

var setpFields = []string{"fi_Urlaubsvertretung", "fi_send_report_mode", "fi_receive_move_mode", "fi_compression_format",
	"db_password_protect_compressed", "db_alternative_language", "dl_default_retries", "db_default_order_urgency", "fi_default_map",
	"db_translate_messages", "db_numeric_report", "db_show_compiler_report", "db_show_position_data", "db_show_character_data",
	"db_show_building_data", "db_show_habitation_data", "db_show_estate_data", "db_show_group_data", "db_group_events_by_object",
	"db_sort_objects_by_id"}

// positionReport is Get_Current_Orders_Report(Empty_GOB, position, type).
func (s *simulation) positionReport(ctx context.Context, o executionOrder, r *orderResult, kind int) error {
	if r.report != 0 {
		return nil
	}
	return s.db.QueryRowContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,fi_player_position,dl_module_day) VALUES(?,?,?,?) RETURNING id_report`,
		kind, s.game, o.position, s.date).Scan(&r.report)
}

// myr_SET_Position_parameter (morg_player_order_code:7657) and
// Set_Position_Parameter (msim_set_parameter:1329) for the executing
// position. There is no executor and no time.
func (s *simulation) setPositionParameter(ctx context.Context, o executionOrder, r orderResult, _ []restMember, args []argument) (orderResult, error) {
	r.status = 2
	params := setValues(args)
	if len(params) == 0 {
		s.record(ctx, true, "morg_player_order_code: myr_SET_Position_parameter", "Subscript out of range")
		r.executed = false
		return r, nil
	}
	if err := s.positionReport(ctx, o, &r, 3); err != nil {
		return r, err
	}
	ok, err := s.setInit(ctx, o, &r, params)
	if err != nil || !ok {
		return r, err
	}
	t := setTable{proc: "msim_set_parameter: Set_Position_Parameter", table: "tkey_Mystic_Realms_position", key: "id_position", id: o.position,
		field: fieldOf(setpFields), fieldProc: "msim_set_parameter: SETP_Param_SQL"}
	t.check = func(ctx context.Context, p *setPair) error {
		sp := newSetSpecial(p.column)
		var err error
		switch p.typ {
		case 4:
			err = s.setIDCheck(ctx, p, &sp, genderNeuter, "id_compression_format", "tfix_compression_format", "ds_compression_format_name", "ds_compression_format_name_german", "Kompressionsverfahren")
			// The extension check can only fail further (#192).
			if err == nil && !p.integrity {
				err = s.setIDCheck(ctx, p, &sp, genderNeuter, "id_compression_format", "tfix_compression_format", "ds_compression_format_name", "ds_compression_extension", "Kompressionsverfahren")
			}
		case 2, 3:
			err = s.setIDCheck(ctx, p, &sp, genderMale, "id_mailing_mode", "tfix_mailing_mode", "ds_mailing_mode_name", "ds_mailing_mode_name_german", "Versandmodus")
		case 9, 1:
			// The holiday replacement is checked against maps (#194).
			err = s.setIDCheck(ctx, p, &sp, genderFemale, "id_map", "tkey_map", "ds_map_name", "ds_map_name_german", "Karte")
		}
		if err != nil {
			return err
		}
		s.setErrorReport(ctx, p, sp, genderNeuter)
		s.setStandard(ctx, p, genderNeuter)
		return nil
	}
	t.text = func(ctx context.Context, p *setPair) ([2]string, error) {
		v := *p.value
		main := p.typ != 4 && p.typ != 9 && p.typ != 7
		gender := genderFemale
		if p.typ == 4 {
			gender = genderNeuter
		}
		id := 9858 + p.typ
		var text, name [2]string
		switch p.typ {
		case 1:
			var shown any = ""
			if c, known := vbaCompare(v, 0.); known && c > 0 {
				shown = vbaText(v)
			}
			text = s.setSubText(ctx, id, []any{p.status, shown}, []any{p.status, shown})
		case 2, 3:
			en, de, err := s.lookupNames(ctx, "tfix_mailing_mode", "ds_mailing_mode_name", "ds_mailing_mode_name_german", "id_mailing_mode", v)
			if err != nil {
				return text, err
			}
			text = s.setSubText(ctx, id, []any{en}, []any{de})
		case 4, 9:
			table, field, key := "tfix_compression_format", "ds_compression_format_name", "id_compression_format"
			if p.typ == 9 {
				table, field, key = "tkey_map", "ds_map_name", "id_map"
			}
			en, de, err := s.lookupNames(ctx, table, field, field+"_german", key, v)
			if err != nil {
				return text, err
			}
			if name, err = setTextList(en, de); err != nil {
				return text, err
			}
			text = s.setSubText(ctx, id, nil, nil)
		case 7:
			shown := fmt.Sprint(vbaText(v))
			if v == nil {
				return text, setAbort{"Invalid use of Null"}
			}
			if n, ok := v.(float64); ok {
				shown = formatNumber(n, false)
			}
			name = [2]string{shown, shown}
			text = s.setSubText(ctx, id, nil, nil)
		default:
			text = s.setSubText(ctx, id, []any{setOnOff(p.status)}, []any{setOnOff(p.status)})
		}
		if main {
			return s.setMainText(ctx, 9879, 9881, []any{p.status - 1, text[0], p.err[0]}, []any{p.status - 1, text[1], p.err[1]}, true), nil
		}
		en, de, _ := s.getText(ctx, 9880)
		return [2]string{s.fillTemplateCase(ctx, en, false, []any{gender, text[0], p.status - 1, name[0], p.err[0]}, false),
			s.fillTemplateCase(ctx, de, true, []any{gender, text[1], p.status - 1, name[1], p.err[1]}, false)}, nil
	}
	r.status, err = s.setParameters(ctx, o, &r, t, params)
	return r, err
}

var setaFields = []string{"db_immer_Urlaubsvertretung_zulassen", "dt_Urlaubsbeginn", "dt_Urlaubsende", "ds_Strasse", "ds_Postleitzahl",
	"ds_Bundesland", "ds_Stadt", "fi_Land", "ds_Telefon_privat", "ds_EMail_Adresse", "ds_EMail_Adresse_alternativ", "ds_ICQ"}

// myr_SET_Account_parameter (morg_player_order_code:7763) and
// Set_Account_Parameter (msim_set_parameter:792).
func (s *simulation) setAccountParameter(ctx context.Context, o executionOrder, r orderResult, _ []restMember, args []argument) (orderResult, error) {
	r.status = 2
	if optionalLong(args, 0, 0) != o.position {
		if err := s.positionReport(ctx, o, &r, 1); err != nil {
			return r, err
		}
		// Name_Of(Empty_Game_Object), once per language.
		for range 2 {
			s.record(ctx, true, "mstd_game_object: Is_Proper_Game_Object", "Even though they exist as records, objects with id #0 are not proper game objects! Check the following error message to see where this occured.")
			s.record(ctx, true, "mstd_game_object: Name_Of", "Improper game object given")
		}
		date, datum, err := s.restDate(ctx)
		if err != nil {
			return r, err
		}
		return r, s.orderText(ctx, o, &r, 68, []any{date, ""}, []any{datum, ""})
	}
	params := setValues(args[min(1, len(args)):])
	if len(params) == 0 {
		s.record(ctx, true, "morg_player_order_code: myr_SET_Account_parameter", "Subscript out of range")
		r.executed = false
		return r, nil
	}
	if err := s.positionReport(ctx, o, &r, 3); err != nil {
		return r, err
	}
	var err error
	if r.status, err = s.setAccount(ctx, o, &r, params); err != nil {
		return r, err
	}
	return r, s.reduceTime(ctx, nil, 0, 0, r.status)
}

// Set_Account_Parameter. The player and address rows hold personal data.
// Every path past the initialization ends in the routine's handler, which
// warns and returns 0 without writing a text: a valid value at the backup
// remark, and the rest at the timestamp, assigned without Edit (#195). The
// checks below therefore only decide which warning the handler records.
func (s *simulation) setAccount(ctx context.Context, o executionOrder, r *orderResult, params []any) (int, error) {
	const proc = "msim_set_parameter: Set_Account_Parameter"
	abort := func(message string) (int, error) {
		s.record(ctx, true, proc, message)
		return 0, nil
	}
	if ok, err := s.setInit(ctx, o, r, params); err != nil || !ok {
		return 2, err
	}
	var account, address sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT fi_Spielteilnehmer,(SELECT fi_Adresse FROM tkey_Spielteilnehmer WHERE id_Spielteilnehmer=fi_Spielteilnehmer)
 FROM tkey_Mystic_Realms_position WHERE id_position=?`, o.position).Scan(&account, &address)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if !account.Valid || !address.Valid {
		return abort("Invalid use of Null")
	}
	for i := 0; i < len(params); i += 2 {
		typ, err := vbaCInt(params[i])
		if err != nil {
			return abort(err.Error())
		}
		column := fieldOf(setaFields)(typ)
		if column == "" {
			s.record(ctx, true, "msim_set_parameter: SETA_Param_SQL", fmt.Sprintf("unknown i_type: %d", typ))
			return abort("Syntax error in query expression")
		}
		p := setPair{typ: typ, column: column, value: &params[i+1], params: params, integrity: true}
		sp := newSetSpecial(column)
		sp.problem = setNoEqualName
		switch typ {
		case 2, 3:
			// SETA_Param_Date_Change needs the account's country. Whether
			// the date then passes only changes the warning; the port
			// treats it as failed.
			var format sql.NullString
			err := s.db.QueryRowContext(ctx, `SELECT ds_date_format FROM tfix_Laender JOIN tkey_Adressen ON id_land=fi_Land
 JOIN tkey_Spielteilnehmer ON id_Adress_Nr=fi_Adresse WHERE id_Spielteilnehmer=?`, account.Int64).Scan(&format)
			if errors.Is(err, sql.ErrNoRows) {
				return abort("No current record.")
			}
			if err != nil {
				return 0, err
			}
			p.integrity = false
		case 8:
			if err := s.setIDCheck(ctx, &p, &sp, genderNeuter, "id_land", "tfix_laender", "ds_land_name", "ds_land_name_german", "Land"); err != nil {
				return 0, err
			}
		}
		if p.integrity && p.column[:2] != "dt" {
			p.integrity = s.setDataIntegrity(ctx, &p)
		}
		if p.integrity {
			// Simulation_Remark reads rs_temp!parma.
			return abort("Item not found in this collection.")
		}
	}
	// The address came from the player row, so the row exists.
	return abort("Update or CancelUpdate without AddNew or Edit.")
}
