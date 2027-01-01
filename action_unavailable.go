// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
)

// Combat, dungeon and criminal orders compile with their wrappers' checks
// (morg_player_order_code) but do nothing this round (#181): Combat_Main
// and the criminal module reach unconditional Stops. CASP and CAIS do the
// same (#207): both wrappers stop before the spell generator. CWAR, SPSO,
// TRSO, COSO and CALL have no wrappers at all (#176 to #180).
func init() {
	// opt and req are Check_Parameters_Correctness with missing allowed or not.
	opt := func(i int, zero, negative bool) func([]argument) bool {
		return func(a []argument) bool { return checkNumber(a, i, true, zero, negative) }
	}
	flag := func(i int) func([]argument) bool { return func(a []argument) bool { return checkBool(a, i, true) } }
	target := func(i int) func([]argument) bool {
		return func(a []argument) bool { return i >= len(a) || habitationSyntax(a[i:]) }
	}
	// Preparation days, urgency, optional flags and a bribe amount.
	crime := func(flags int) []func([]argument) bool {
		checks := []func([]argument) bool{target(0), opt(1, true, false), flag(2)}
		for i := range flags {
			checks = append(checks, flag(3+i))
		}
		return append(checks, opt(3+flags, true, true))
	}
	req := func(i int, zero, negative bool) func([]argument) bool {
		return func(a []argument) bool { return checkNumber(a, i, false, zero, negative) }
	}
	c, cg, s := []int{restCharacter}, []int{restCharacter, restGroup}, []int{restSoldier}
	for code, a := range map[string]struct {
		routine string
		kinds   []int
		checks  []func([]argument) bool
	}{
		"ATK":  {"myr_ATtacK", cg, []func([]argument) bool{target(0), flag(1), opt(2, true, false), flag(3)}},
		"PLND": {"myr_PLuNDer", []int{restCharacter, restGroup, restSoldier}, []func([]argument) bool{target(0), func(a []argument) bool { return checkNumber(a, 1, false, true, false) }, flag(2), flag(3)}},
		"TACT": {"myr_seT_tACTic", c, []func([]argument) bool{func(a []argument) bool { return checkNumber(a, 0, false, true, false) },
			target(1), opt(2, true, false), opt(3, true, false), flag(4), flag(5)}},
		"EXDU": {"myr_EXplore_Dungeon", cg, []func([]argument) bool{target(0), opt(1, false, false), flag(2), opt(3, false, false), flag(4), flag(5), flag(6),
			opt(7, false, false), opt(8, false, false), opt(9, false, false), opt(10, false, false), flag(11)}},
		"EXID": {"myr_EXIt_Dungeon", cg, nil},
		"ARR":  {"myr_ARRest", cg, crime(0)},
		"ASS":  {"myr_ASSassinate", c, crime(1)},
		"CAPT": {"myr_CAPTure", cg, crime(1)},
		"KIDN": {"myr_KIDNap", cg, crime(1)},
		"RSC":  {"myr_ReSCue", cg, crime(1)},
		"ESC":  {"myr_ESCape", c, []func([]argument) bool{opt(0, true, false), flag(1), opt(2, true, true)}},
		"FREE": {"myr_FREE", c, []func([]argument) bool{target(0), flag(1)}},
		"SPY": {"myr_SPY", c, append(crime(1), func(a []argument) bool {
			for i := 5; i < len(a); i++ {
				if !checkNumber(a, i, true, false, false) {
					return false
				}
			}
			return true
		})},
		"STEL": {"myr_STEaL", c, []func([]argument) bool{target(0), opt(1, true, false), flag(2), opt(3, true, true), func(a []argument) bool {
			for i := 4; i < len(a); i += 2 {
				// The amount, not the item after it, is checked as a name (#182).
				if !checkNumber(a, i, true, true, true) || i+1 < len(a) && a[i].text != "" && !habitationSyntax(a[i:]) {
					return false
				}
			}
			return true
		}}},
		"STRP": {"myr_STRiP_prisoner", cg, []func([]argument) bool{target(0)}},
		// The magic wrappers stop in compile mode after these checks, so
		// later arguments are never checked (#207).
		"CASP": {"myr_CASt_sPell", c, []func([]argument) bool{func(a []argument) bool { return !optionalMissing(a, 0) }, opt(1, true, false)}},
		"CAIS": {"myr_CAst_Item_Spell", c, []func([]argument) bool{target(0)}},
		// No wrapper exists for these five (#176 to #180), so their checks
		// follow the catalog syntax. CWAR has no catalog routine either;
		// the compiler stores it under this name.
		"CWAR": {"myr_Create_WARrant", c, []func([]argument) bool{target(0), target(1), req(2, true, false), req(3, true, false),
			func(a []argument) bool { return !optionalMissing(a, 4) }, req(5, true, false), flag(6), opt(7, true, false)}},
		"SPSO": {"myr_SPlit_SOldier_unit", s, []func([]argument) bool{req(0, false, false), target(1), flag(2)}},
		"TRSO": {"myr_TRansfer_SOldier_unit", s, []func([]argument) bool{target(0), flag(1), flag(2)}},
		"COSO": {"myr_COmbine_SOldier_units", s, []func([]argument) bool{target(0)}},
		// CALL has no executor; $ALL troops reads as zero.
		"CALL": {"myr_CALL_to_arms", nil, []func([]argument) bool{target(0), opt(1, true, false), flag(2)}},
	} {
		playerActions[code] = playerAction{routine: a.routine, kinds: a.kinds, maxParams: -1, run: (*simulation).unavailableOrder,
			params: func(args []argument) bool {
				for _, check := range a.checks {
					if !check(args) {
						return false
					}
				}
				return true
			}}
	}
}

// unavailableOrder finishes without repeats or game time (#181).
func (s *simulation) unavailableOrder(ctx context.Context, o executionOrder, r orderResult, _ []restMember, _ []argument) (orderResult, error) {
	r.status = 5
	var name, code, german string
	err := s.db.QueryRowContext(ctx, `SELECT ds_order_name,coalesce(id_order_code_german,id_order_code),ds_order_name_german FROM tfix_order WHERE id_order_code=?`, o.code).Scan(&name, &code, &german)
	if err != nil {
		return r, err
	}
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE tdta_order_to_be_executed SET dl_repeats_left=0 WHERE id_order_to_be_executed=?`, o.id); err != nil {
		return r, err
	}
	return r, s.actionFeedback(ctx, o, &r, fmt.Sprintf("%s (%s) isn't available in this round.", o.code, name),
		fmt.Sprintf("%s (%s) ist in dieser Runde nicht verfügbar.", code, german))
}
