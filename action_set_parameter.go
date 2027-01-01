// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// msim_set_parameter: SETC, SETG, SETP and SETA change stored settings of a
// character, group, position or account. Parameters come in pairs of a
// field number and a value.

func init() {
	// Each pair checks the field number as a required positive vbLong and
	// the value as a required parameter of any type.
	pairs := func(args []argument) bool {
		for i := 0; i < len(args); i += 2 {
			if !checkNumber(args, i, false, false, false) || optionalMissing(args, i+1) {
				return false
			}
		}
		return true
	}
	playerActions["SETC"] = playerAction{routine: "myr_SET_Character_parameter", kinds: []int{restCharacter}, maxParams: -1, params: pairs,
		run: (*simulation).setCharacterParameter}
	playerActions["SETG"] = playerAction{routine: "myr_SET_Group_parameter", kinds: []int{restGroup}, maxParams: -1, params: pairs,
		run: (*simulation).setGroupParameter}
	// SETP and SETA run without an executor. The catalog gives SETA an
	// executor slot, which holds the position number, so the compiler
	// checks it like an executor ID.
	playerActions["SETP"] = playerAction{routine: "myr_SET_Position_parameter", maxParams: -1, params: pairs,
		run: (*simulation).setPositionParameter}
	playerActions["SETA"] = playerAction{routine: "myr_SET_Account_parameter", maxParams: -1, params: pairs,
		run: (*simulation).setAccountParameter}
}

// Result states of Set_Parameter_Status.
const (
	setUnchangedOn  = 1
	setUnchangedOff = 2
	setSwitchedOn   = 3
	setSwitchedOff  = 4
)

// Problem types and verbs of Set_Parameter_Error_Report_Special.
const (
	setNotExistent   = 1
	setNoEqualName   = 2
	setNotAvailable  = 3
	setVerbExist     = 1
	setVerbAvailable = 2
)

const (
	genderFemale = 1
	genderMale   = 2
	genderNeuter = 3
)

// setAbort is a runtime error that reaches a Set_*_Parameter handler,
// which warns and returns 0 without writing the collected report text.
type setAbort struct{ message string }

func (e setAbort) Error() string { return e.message }

// The parameter values are Variants: nil for Null, float64, string or bool.
func setValues(args []argument) []any {
	values := make([]any, len(args))
	for i, a := range args {
		switch {
		case a.quoted:
			values[i] = a.text
		case strings.TrimSpace(a.text) == "":
			values[i] = nil
		default:
			if n, err := strconv.ParseFloat(strings.TrimSpace(a.text), 64); err == nil {
				values[i] = n
			} else {
				values[i] = a.text
			}
		}
	}
	return values
}

var vbaNumber = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)

// IsNumeric for a Variant.
func vbaIsNumeric(v any) bool {
	switch v := v.(type) {
	case float64, bool:
		return true
	case string:
		return vbaNumber.MatchString(strings.TrimSpace(v))
	}
	return false
}

// vbaNumberOf converts a numeric Variant; True is -1.
func vbaNumberOf(v any) float64 {
	switch v := v.(type) {
	case float64:
		return v
	case bool:
		if v {
			return -1
		}
		return 0
	case string:
		n, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return n
	}
	return 0
}

// CInt: a type mismatch or an overflow is a runtime error.
func vbaCInt(v any) (int, error) {
	if !vbaIsNumeric(v) {
		return 0, setAbort{"Type mismatch"}
	}
	n := math.RoundToEven(vbaNumberOf(v))
	if n < math.MinInt16 || n > math.MaxInt16 {
		return 0, setAbort{"Overflow"}
	}
	return int(n), nil
}

// vbaCompare compares two Variants as VBA's comparison operators do under
// Option Compare Database: Null makes the result Null, numbers (and
// Booleans) compare numerically, strings without case, and a number is
// less than a string.
func vbaCompare(a, b any) (int, bool) {
	if a == nil || b == nil {
		return 0, false
	}
	as, aText := a.(string)
	bs, bText := b.(string)
	switch {
	case aText && bText:
		return strings.Compare(strings.ToLower(as), strings.ToLower(bs)), true
	case aText:
		return 1, true
	case bText:
		return -1, true
	}
	x, y := vbaNumberOf(a), vbaNumberOf(b)
	switch {
	case x < y:
		return -1, true
	case x > y:
		return 1, true
	}
	return 0, true
}

// vbaText is a Variant as a template insertion.
func vbaText(v any) any {
	switch v := v.(type) {
	case bool:
		if v {
			return "True"
		}
		return "False"
	case float64:
		return v
	case string:
		return v
	}
	return nil
}

// accessLike turns Access's "value*" LIKE pattern into a SQLite pattern.
func accessLike(v string) string {
	var b strings.Builder
	for _, r := range v {
		switch r {
		case '*':
			b.WriteByte('%')
		case '?':
			b.WriteByte('_')
		case '%', '_', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('%')
	return b.String()
}

// setTable describes what one Set_*_Parameter changes.
type setTable struct {
	proc       string // the routine whose handler catches errors
	table, key string
	id         int
	field      func(typ int) string
	fieldProc  string // the SETx_Param_SQL warning's procedure
	check      func(ctx context.Context, p *setPair) error
	text       func(ctx context.Context, p *setPair) ([2]string, error)
}

// setPair is one field number and value in the parameter loop.
type setPair struct {
	typ       int
	column    string
	value     *any
	params    []any
	old       any
	exists    bool
	integrity bool
	status    int
	err       [2]string // txt_error
}

// setSpecial holds Set_Parameter_Data_Integrity_Special_Init's defaults.
type setSpecial struct {
	problem, nounGender, verb int
	noun                      [2]string
}

func newSetSpecial(column string) setSpecial {
	return setSpecial{problem: setNotExistent, nounGender: genderMale, verb: setVerbExist,
		noun: [2]string{strings.ReplaceAll(column[min(3, len(column)):], "-", " "), ""}}
}

// Set_Parameter_Error_Report_Special without the title case.
func (s *simulation) setErrorReport(ctx context.Context, p *setPair, sp setSpecial, gobGender int) {
	if p.integrity {
		p.err = [2]string{}
		return
	}
	if sp.problem == setNoEqualName {
		*p.value = fmt.Sprintf("'%v'", vbaText(*p.value))
	}
	if sp.verb == setVerbExist {
		gobGender = genderNeuter
	}
	v := vbaText(*p.value)
	p.err[0], p.err[1] = s.filledText(ctx, 9856, []any{sp.nounGender, sp.noun[0], sp.problem, v, sp.verb, gobGender},
		[]any{sp.nounGender, sp.noun[1], sp.problem, v, sp.verb, gobGender})
}

// Set_Parameter_ID_Check: a number must be an ID; text is matched against
// the names and replaced by the first matching ID. Its handler swallows
// errors, leaving the check passed.
func (s *simulation) setIDCheck(ctx context.Context, p *setPair, sp *setSpecial, gender int, field, table, name, nameGerman, noun string) error {
	const proc = "msim_set_parameter: Set_Parameter_ID_Check"
	sp.noun[1] = noun
	sp.nounGender = gender
	v := *p.value
	if vbaIsNumeric(v) {
		id, err := vbaCInt(v)
		if err != nil {
			s.record(ctx, true, proc, err.Error())
			return nil
		}
		var exists bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+table+` WHERE `+field+`=?)`, id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			p.integrity = false
		}
		return nil
	}
	text := fmt.Sprint(vbaText(v))
	if strings.Contains(text, "'") {
		s.record(ctx, true, proc, "Syntax error (missing operator) in query expression")
		return nil
	}
	// The query has no ORDER BY; take the lowest ID (#190).
	var id int
	pattern := accessLike(text)
	err := s.db.QueryRowContext(ctx, `SELECT `+field+` FROM `+table+` WHERE `+name+` LIKE ?1 ESCAPE '\' OR `+nameGerman+` LIKE ?1 ESCAPE '\' ORDER BY `+field+` LIMIT 1`, pattern).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		p.integrity = false
		sp.problem = setNoEqualName
		return nil
	}
	if err != nil {
		return err
	}
	*p.value = float64(id)
	return nil
}

// Set_Parameter_Min_Max: the value must not be below (or above) the other
// field, taken from the same order if it sets it, otherwise from the
// table. Its handler leaves the check failed without a text.
func (s *simulation) setMinMax(ctx context.Context, p *setPair, greater bool, id, compareType int, compareField, table, key string, gender, compareGender int, compare, noun [2]string) (bool, error) {
	var other any
	found := false
	for i := 0; i < len(p.params); i += 2 {
		n, err := vbaCInt(p.params[i])
		if err != nil {
			s.record(ctx, true, "msim_set_parameter: Set_Parameter_Min_Max", err.Error())
			return false, nil
		}
		if n == compareType {
			if i+1 < len(p.params) {
				other = p.params[i+1]
			}
			found = true
			break
		}
	}
	if !found {
		var v sql.NullFloat64
		err := s.db.QueryRowContext(ctx, `SELECT `+compareField+` FROM `+table+` WHERE `+key+`=?`, id).Scan(&v)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		if v.Valid {
			other = v.Float64
		}
	}
	c, known := vbaCompare(other, *p.value)
	ok := known && (greater && c <= 0 || !greater && c >= 0)
	if !ok {
		i := 1
		if greater {
			i = 2
		}
		en, de, _ := s.getText(ctx, 9899)
		p.err[0] = s.fillTemplateCase(ctx, en, false, []any{gender, noun[0], i, compareGender, compare[0]}, false)
		p.err[1] = s.fillTemplateCase(ctx, de, true, []any{gender, noun[1], i, compareGender, compare[1]}, false)
	}
	return ok, nil
}

// Set_Parameter_Data_Integrity converts the value by the field's prefix.
func (s *simulation) setDataIntegrity(ctx context.Context, p *setPair) bool {
	v := *p.value
	switch p.column[:2] {
	case "db":
		if vbaIsNumeric(v) {
			*p.value = vbaNumberOf(v) != 0
			return true
		}
		switch strings.ToLower(fmt.Sprint(vbaText(v))) {
		case "true":
			*p.value = true
		case "false":
			*p.value = false
		default:
			return false
		}
	case "fi":
		return vbaIsNumeric(v)
	case "dn":
		if !vbaIsNumeric(v) {
			return false
		}
		*p.value = float64(float32(vbaNumberOf(v)))
	case "dl":
		if !vbaIsNumeric(v) {
			return false
		}
		n := math.RoundToEven(vbaNumberOf(v))
		if n < math.MinInt32 || n > math.MaxInt32 {
			// The handler resumes with the check passed and the value unconverted.
			s.record(ctx, true, "msim_set_parameter: Set_Parameter_Data_Integrity", "Overflow")
			return true
		}
		*p.value = n
	case "ds":
		switch v := v.(type) {
		case float64:
			*p.value = formatNumber(v, false)
		case bool:
			*p.value = vbaText(v)
		}
		if *p.value == "" {
			*p.value = nil
		}
	case "dt":
		// Only SETA has date fields, and it stops before using them.
	}
	return true
}

// Set_Parameter_Status compares the stored value with the new one. When
// the check failed, the value becomes the stored one, and a failed
// Boolean reports the opposite of its stored state (#191).
func (s *simulation) setStatus(ctx context.Context, p *setPair) int {
	const proc = "msim_set_parameter: Set_Parameter_Status"
	bool_ := p.column[:2] == "db"
	if !p.integrity {
		if !p.exists {
			s.record(ctx, true, proc, "No current record.")
			return setUnchangedOn
		}
		status := setUnchangedOn
		if bool_ && vbaNumberOf(p.old) != 0 {
			status = setUnchangedOff
		}
		*p.value = p.old
		return status
	}
	if !p.exists {
		s.record(ctx, true, proc, "No current record.")
		return 0
	}
	c, known := vbaCompare(p.old, *p.value)
	equal := known && c == 0
	if !bool_ {
		if equal {
			return setUnchangedOn
		}
		return setSwitchedOn
	}
	switch {
	case equal && vbaNumberOf(p.old) != 0:
		return setUnchangedOn
	case equal:
		return setUnchangedOff
	case p.old != nil && vbaNumberOf(p.old) == 0:
		return setSwitchedOn
	}
	return setSwitchedOff
}

// setColumnValue is the value as stored in the SQLite column.
func setColumnValue(column string, v any) any {
	switch v := v.(type) {
	case bool:
		if v {
			return 1
		}
		return 0
	case float64:
		switch column[:2] {
		case "fi", "dl", "db":
			return int64(math.RoundToEven(v))
		}
		return v
	case string:
		if column[:2] != "ds" && vbaIsNumeric(v) {
			return setColumnValue(column, vbaNumberOf(v))
		}
	}
	return v
}

// The shared loop of Set_Character/Group/Position/Account_Parameter after
// their initialization. It returns the status, or 0 when a runtime error
// reached the routine's handler.
func (s *simulation) setParameters(ctx context.Context, o executionOrder, r *orderResult, t setTable, params []any) (int, error) {
	var report [2]string
	half, full := false, true
	for i := 0; i < len(params); i += 2 {
		typ, err := vbaCInt(params[i])
		if err != nil {
			return s.setAborted(ctx, t, err)
		}
		p := setPair{typ: typ, column: t.field(typ), value: &params[i+1], params: params, integrity: true}
		if p.column == "" {
			s.record(ctx, true, t.fieldProc, fmt.Sprintf("Unknown i_type: %d", typ))
			return s.setAborted(ctx, t, setAbort{"Syntax error in query expression"})
		}
		err = s.db.QueryRowContext(ctx, `SELECT `+p.column+` FROM `+t.table+` WHERE `+t.key+`=?`, t.id).Scan(&p.old)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
		p.exists = err == nil
		if old, ok := p.old.(int64); ok {
			p.old = float64(old)
		}
		if p.exists && p.column[:2] == "db" && p.old != nil {
			p.old = vbaNumberOf(p.old) != 0
		}
		if err := t.check(ctx, &p); err != nil {
			return s.setAborted(ctx, t, err)
		}
		half = half || p.integrity
		full = full && p.integrity
		p.status = s.setStatus(ctx, &p)
		if p.integrity {
			if !p.exists {
				s.record(ctx, true, "msim_set_parameter: Set_Parameter_RS_Update", "No current record.")
			} else if _, err := s.db.ExecContext(ctx, `UPDATE `+t.table+` SET `+p.column+`=? WHERE `+t.key+`=?`, setColumnValue(p.column, *p.value), t.id); err != nil {
				// Access rejects the update and the handler warns.
				s.record(ctx, true, "msim_set_parameter: Set_Parameter_RS_Update", err.Error())
			}
		}
		text, err := t.text(ctx, &p)
		if err != nil {
			return s.setAborted(ctx, t, err)
		}
		report[0], report[1] = concatSentences(report[0], text[0]), concatSentences(report[1], text[1])
	}
	// Set_Parameter_Finalize.
	if err := s.actionFeedback(ctx, o, r, report[0], report[1]); err != nil {
		return 0, err
	}
	switch {
	case full:
		return 7, nil
	case half:
		return 6, nil
	}
	return 5, nil
}

// setAborted reports a runtime error that reached the routine's handler.
func (s *simulation) setAborted(ctx context.Context, t setTable, err error) (int, error) {
	var abort setAbort
	if !errors.As(err, &abort) {
		return 0, err
	}
	s.record(ctx, true, t.proc, abort.message)
	return 0, nil
}

// Set_Parameter_Init: the pairs must be complete.
func (s *simulation) setInit(ctx context.Context, o executionOrder, r *orderResult, params []any) (bool, error) {
	if len(params)%2 == 0 {
		return true, nil
	}
	return false, s.actionFeedback(ctx, o, r, "Wrong number or arguments given.", "Falsche Anzahl von Parametern gegeben.")
}

// setStandard finishes a Data_Integrity: the special check, then the
// type conversion with text 9857.
func (s *simulation) setStandard(ctx context.Context, p *setPair, gender int) {
	if !p.integrity {
		return
	}
	if p.integrity = s.setDataIntegrity(ctx, p); !p.integrity {
		v := vbaText(*p.value)
		p.err[0], p.err[1] = s.filledText(ctx, 9857, []any{gender, v}, []any{gender, v})
	}
}

// Set_Parameter_Text_ID looks up the names for an ID.
func (s *simulation) setTextID(ctx context.Context, v any, table, name, nameGerman, key string) ([2]string, error) {
	var names [2]string
	if !vbaIsNumeric(v) {
		s.record(ctx, true, "msim_set_parameter: Set_Parameter_Text_ID", "Invalid use of Null")
		return names, nil
	}
	n := math.RoundToEven(vbaNumberOf(v))
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(`+name+`,''),coalesce(`+nameGerman+`,'') FROM `+table+` WHERE `+key+`=?`, n).Scan(&names[0], &names[1])
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, "msim_set_parameter: Set_Paramter_Text_ID", fmt.Sprintf("msim_set_parameter: should never happen, please check v_value: %v tkey: %s", vbaText(v), table))
		return names, nil
	}
	return names, err
}

// mainText fills one of two random main templates.
func (s *simulation) setMainText(ctx context.Context, first, second int, en, de []any, capitalizeFirst bool) [2]string {
	id := first
	if s.randomSelect(0, 2) == 1 {
		id = second
	}
	text, german, _ := s.getText(ctx, id)
	return [2]string{s.fillTemplateCase(ctx, text, false, en, capitalizeFirst), s.fillTemplateCase(ctx, german, true, de, capitalizeFirst)}
}

// setSubText fills a field text without capitalizing it.
func (s *simulation) setSubText(ctx context.Context, id int, en, de []any) [2]string {
	text, german, _ := s.getText(ctx, id)
	if en == nil {
		return [2]string{text, german}
	}
	return [2]string{s.fillTemplateCase(ctx, text, false, en, false), s.fillTemplateCase(ctx, german, true, de, false)}
}

// setOnOff is (i_result_status Mod 2) + 1.
func setOnOff(status int) int { return status%2 + 1 }
