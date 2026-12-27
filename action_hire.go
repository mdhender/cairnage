// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"math"
)

// myr_DISMiss and myr_HIRE (morg_player_order_code:1169,1296).
func init() {
	for code, routine := range map[string]string{"HIRE": "myr_HIRE", "DISM": "myr_DISMiss"} {
		limit := 3
		if code == "HIRE" {
			limit = 6
		}
		playerActions[code] = playerAction{routine: routine, kinds: []int{restCharacter}, maxParams: limit, run: soloAction((*simulation).hireOrder), params: func(args []argument) bool {
			if len(args) > limit || !checkNumber(args, 1, true, true, false) || !checkBool(args, 2, true) {
				return false
			}
			if optionalMissing(args, 0) && code == "DISM" || len(args) > 0 && !chatTargetSyntax(args[0]) {
				return false
			}
			return checkNumber(args, 3, true, true, false) && (len(args) < 5 || chatTargetSyntax(args[4])) && checkNumber(args, 5, true, true, false)
		}}
	}
}

type hireAttempt struct {
	*simulation
	actor, target       chatPerson
	report, other, boss int
	days, dislike       float64
}

func (s *simulation) hireOrder(ctx context.Context, o executionOrder, r orderResult, p restMember, args []argument) (orderResult, error) {
	reject := func(en, de string) (orderResult, error) {
		err := s.actionFeedback(ctx, o, &r, en, de)
		return r, err
	}
	who, err := s.lookupActor(ctx, o, args[1:])
	if err != nil {
		return r, err
	}
	hiring := o.code == "HIRE"
	if hiring && (who.id == 0 || !optionalMissing(args, 5) || !optionalMissing(args, 6)) {
		return reject("HIRE requires an existing character; generating recruits by class is not supported yet.", "HIRE erfordert einen vorhandenen Charakter; Rekrutierung nach Klasse wird noch nicht unterstützt.")
	}
	h := hireAttempt{simulation: s}
	if h.actor, err = s.chatLoad(ctx, p.id); err != nil {
		return r, err
	}
	if h.target, err = s.chatLoad(ctx, who.id); err != nil {
		return r, err
	}
	offer := optionalFloat(args, 4, -1)
	if h.target.exists {
		var followers bool
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(fi_controlling_character,0),EXISTS(SELECT 1 FROM tkey_character WHERE fi_controlling_character=?1) FROM tkey_character WHERE id_character=?1`, who.id).Scan(&h.boss, &followers)
		if err != nil {
			return r, err
		}
		if hiring && offer > 0 && h.boss == 0 && followers && who.id != p.id {
			return reject("HIRE cannot recruit a character with followers yet.", "HIRE kann noch keine Charaktere mit Gefolge anwerben.")
		}
	}
	prepared := r
	over, days, base := preparationOver(&prepared, p.time, optionalFloat(args, 2, 1))
	if !over {
		prepared.status = 4
		return prepared, s.reduceTime(ctx, []restMember{p}, base-days, p.time, 4)
	}
	if h.target.exists {
		spirit, err := s.restSpirit(ctx, h.actor.exec, 0)
		if err != nil {
			return r, err
		}
		if spirit || h.actor.illusion || h.actor.separated && !h.actor.materializing {
			// Check_Constellation_Of_Spheres tests the acting body twice (#108).
			panic("Check_Constellation_Of_Spheres: no material body")
		}
		if hiring {
			for _, c := range []chatPerson{h.actor, h.target} {
				moving, err := s.marketTraveling(ctx, c.id)
				if err != nil {
					return r, err
				}
				if c.imprisoned || c.enslaved || moving {
					return reject("Imprisoned, enslaved or traveling characters cannot negotiate employment.", "Gefangene, versklavte oder reisende Charaktere können keine Anstellung aushandeln.")
				}
			}
		}
	}
	// Reuse the two-character Find_Main and physical location checks. Unlike
	// CHAT neither order tests language or target materiality, and DISM has
	// no target death check. Only the searcher is subject to Find's checks.
	target := h.target
	target.illusion, target.separated = false, false
	target.dead = hiring && target.dead
	talk, err := s.chatAssess(ctx, h.actor, target, p, days)
	if err != nil {
		return r, err
	}
	if talk.unsupported != "" {
		return reject("Walking to another subarea for employment is not supported yet.", "Ein Ortswechsel für eine Anstellung wird noch nicht unterstützt.")
	}
	r = prepared
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	h.report = r.report
	h.days = days
	if talk.failed() {
		// Only the Ensure failure prefix of Chat is shared.
		r.status, err = s.chatTalk(ctx, o, &r, h.actor, target, talk, &h.days)
	} else {
		h.days = talk.find.left
		if err := talk.find.finish(ctx, r.report, false); err != nil {
			return r, err
		}
		var urgent bool
		if hiring && optionalMissing(args, 3) {
			if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(db_default_urgency),0) FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=?`, o.id).Scan(&urgent); err != nil {
				return r, err
			}
		}
		r.status, err = h.run(ctx, hiring, offer, optionalBool(args, 3, urgent))
	}
	if err != nil {
		return r, err
	}
	return r, s.reduceTime(ctx, []restMember{p}, base-h.days, p.time, r.status)
}

func (h *hireAttempt) run(ctx context.Context, hiring bool, offer float64, urgent bool) (int, error) {
	a, b := h.actor, h.target
	verb, verbDe := "to dismiss", "zu entlassen"
	if hiring {
		if offer < 0 {
			return 2, h.chatSay(ctx, h.report, 2496, 1, []any{b.en}, []any{b.de})
		}
		verb, verbDe = "to hire", "anzustellen"
	} else if h.boss != a.id {
		return 2, h.chatSay(ctx, h.report, 2509, 1, []any{b.en}, []any{b.de})
	}
	if err := h.chatSay(ctx, h.report, 2448, 4, []any{verb, a.en, b.en}, []any{verbDe, a.de, b.de}); err != nil {
		return 0, err
	}
	other := orderResult{actor: b.exec}
	if err := h.restLink(ctx, executionOrder{}, &other, true); err != nil {
		return 0, err
	}
	h.other = other.report
	// Both orders pass days >= 14 as first_impression_only (#165).
	h.dislike = h.characterDislikeLevel(ctx, b.id, a.id, h.days >= 14)
	if hiring {
		return h.negotiate(ctx, offer, urgent)
	}
	// Dismiss (:1026) clears only direct control, not group, pay or debts.
	en, de := "difficult", "schwer"
	if h.dislike > 0 {
		en, de = "easy", "leicht"
	}
	if err := h.chatSay(ctx, h.report, 2505, 2, []any{max(1, b.sex), en}, []any{max(1, b.sex), de}); err != nil {
		return 0, err
	}
	if err := h.chatSay(ctx, h.other, 2507, 2, []any{max(1, a.sex), a.en}, []any{max(1, a.sex), a.de}); err != nil {
		return 0, err
	}
	if _, err := h.db.ExecContext(ctx, `UPDATE tkey_character SET fi_controlling_character=0 WHERE id_character=?`, b.id); err != nil {
		return 0, err
	}
	result := chatUnopposed(h.traitValue(ctx, b.id, 19), math.Pow(1.1, h.dislike)) - h.roll(ctx, b.id)
	if result < 0 {
		return 7, h.failure(ctx, -1.5*result, 2510)
	}
	return 7, nil
}

func (h *hireAttempt) roll(ctx context.Context, id int) float64 {
	p := supplyPerson{simulation: h.simulation, id: id}
	return p.luck(ctx, false)
}

// Hire (:1640–1759). The gift is paid even if the subsequent negotiation fails.
func (h *hireAttempt) negotiate(ctx context.Context, offer float64, urgent bool) (int, error) {
	a, b := h.actor, h.target
	x := skillUser{supplyPerson: supplyPerson{simulation: h.simulation, id: a.id}}
	if err := h.db.QueryRowContext(ctx, `SELECT coalesce(fi_current_equipment,0) FROM tkey_character WHERE id_character=?`, a.id).Scan(&x.equipment); err != nil {
		return 0, err
	}
	skill := max(x.effective(ctx, 32), x.effective(ctx, 30), x.effective(ctx, 18))
	if x.err != nil {
		return 0, x.err
	}
	test, wage, err := h.difficulty(ctx, &x, offer)
	if err != nil {
		return 0, err
	}
	if h.boss > 0 {
		// The DAO snapshot projects only dn_monthly_pay; reading
		// dn_payments_made jumps to Hire_Err before Loyalty_Check (#163).
		h.record(ctx, true, "msim_character_actions_diplomatic: Hire", "Item not found in this collection: dn_payments_made (3265)")
		return 0, nil
	}
	modifier := math.Pow(offer/wage, 2)
	if offer > wage {
		modifier = math.Pow(.75, math.Log2(offer/wage)+1)
	}
	test *= modifier
	if err := h.social(ctx, skill, &test); err != nil {
		return 0, err
	}
	chance := chatUnopposed(skill, test+1) // Opposed_Skill_Test_Prob
	if !urgent && chance*math.Pow(1.5, h.traitValue(ctx, a.id, 9)-3) < .5 {
		return 5, h.chatSay(ctx, h.report, 2460, 2, nil, nil)
	}
	result := chance - h.roll(ctx, a.id)
	text := 2466
	if result > .5 {
		text = 2462
	} else if result < -.5 {
		text = 2464
	}
	he, er := personalPronoun(b.sex)
	if err := h.chatSay(ctx, h.report, text, 2, []any{he}, []any{er}); err != nil {
		return 0, err
	}
	he, er = personalPronoun(a.sex)
	if err := h.chatSay(ctx, h.other, text+6, 2, []any{he}, []any{er}); err != nil {
		return 0, err
	}
	status := 5
	if result > 0 {
		advance := 1.5 * randomVariation(.5, h.random.Float64()) * offer
		money, err := h.marketMoney(ctx, restCharacter, a.id)
		if err != nil {
			return 0, err
		}
		if modifier == 0 {
			h.record(ctx, true, "msim_character_actions_diplomatic: Hire", "Division by zero") // #163
			return 0, nil
		}
		status, err = h.follow(ctx, math.Sqrt(result), offer, min(money, advance))
		if err != nil {
			return 0, err
		}
	} else if err := h.failure(ctx, -2*result, h.randomSelect(2428, 2)); err != nil {
		return 0, err
	}
	// Multiple_Try_Get_Skill_Experience_by_Doing stops on the first gain.
	if test > 0 {
		for _, id := range []int{32, 30, 18} {
			const points = `SELECT coalesce(max(dd_experience_points),0) FROM trel_character_x_skill WHERE fi_character=? AND fi_skill=?`
			var before, after float64
			if err := h.db.QueryRowContext(ctx, points, a.id, id).Scan(&before); err != nil {
				return 0, err
			}
			if err := h.skillExperienceByDoing(ctx, a.id, id, test, 1, 1); err != nil {
				return 0, err
			}
			if err := h.db.QueryRowContext(ctx, points, a.id, id).Scan(&after); err != nil {
				return 0, err
			}
			if after > before {
				break
			}
		}
	}
	return status, nil
}

// Change_Following and Give_Up_Following (:2408,2551) for a free character
// without dependents. No loyalty check when the old boss is zero.
func (h *hireAttempt) follow(ctx context.Context, chance, offer, pay float64) (int, error) {
	a, b := h.actor, h.target
	he, er := personalPronoun(b.sex)
	if h.roll(ctx, b.id) > math.Pow(chance, .25) {
		if err := h.chatSay(ctx, h.report, 2400, 2, []any{b.en, he}, []any{b.de, er}); err != nil {
			return 0, err
		}
		return 5, h.chatSay(ctx, h.other, 2410, 2, nil, nil)
	}
	if err := h.chatSay(ctx, h.report, 2420, 2, []any{b.en, he}, []any{b.de, er}); err != nil {
		return 0, err
	}
	if err := h.chatSay(ctx, h.other, 2422, 2, nil, nil); err != nil {
		return 0, err
	}
	boss := a.id
	for {
		if h.roll(ctx, b.id) >= chance {
			if err := h.chatSay(ctx, h.report, 2408, 2, []any{b.en, he}, []any{b.de, er}); err != nil {
				return 0, err
			}
			return 6, h.chatSay(ctx, h.other, 2418, 2, []any{a.en}, []any{a.de})
		}
		var parent, grandparent int
		err := h.db.QueryRowContext(ctx, `SELECT coalesce(c.fi_controlling_character,0),coalesce(p.fi_controlling_character,0) FROM tkey_character c LEFT JOIN tkey_character p ON p.id_character=c.fi_controlling_character WHERE c.id_character=?`, boss).Scan(&parent, &grandparent)
		if err != nil {
			return 0, err
		}
		if parent == 0 || grandparent == 0 {
			break
		}
		// Level three retries with the actor's boss, but the actor pays.
		if boss != a.id || boss == parent {
			return 2, h.chatAdd(ctx, h.report, "Unsupported control hierarchy.", "Nicht unterstützte Befehlshierarchie.")
		}
		boss = parent
	}
	if _, err := h.db.ExecContext(ctx, `UPDATE tkey_character SET fi_controlling_character=? WHERE id_character=?`, boss, b.id); err != nil {
		return 0, err
	}
	if _, err := h.getMoney(ctx, restCharacter, a.id, pay); err != nil {
		return 0, err
	}
	if _, err := h.giveMoney(ctx, restCharacter, b.id, pay); err != nil {
		return 0, err
	}
	_, err := h.db.ExecContext(ctx, `UPDATE tkey_character SET dn_monthly_pay=?,dn_payments_made=? WHERE id_character=?`, offer, pay, b.id)
	return 7, err
}
