// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

func init() {
	playerActions["CHRT"] = playerAction{routine: "myr_CHaRT", kinds: []int{restCharacter, restGroup},
		params: chartParams, maxParams: -1, run: (*simulation).chartAction}
}

// myr_CHaRT (morg_player_order_code:8485). Days are optional. Each
// additional sighting type must be present; a negative type selects all.
func chartParams(args []argument) bool {
	if !checkNumber(args, 0, true, true, false) {
		return false
	}
	for i := 1; i < len(args); i++ {
		if !checkNumber(args, i, false, true, true) {
			return false
		}
	}
	return true
}

func (s *simulation) chartAction(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	current := gobTimeLeft(people)
	over, days, base := preparationOver(&r, current, optionalFloat(args, 1, 1))
	if !over {
		r.status = 4
		return r, s.reduceTime(ctx, people, base-days, current, r.status)
	}

	// Chart passes Empty_Game_Object for the location but requires gci_AREA
	// (msim_chart:290–295). With an explicit allowed type, Ensure never
	// substitutes the physical location (mstd_character_actions_check:1198).
	// No sighting flags reach Chart_Init and d_days is unchanged (#151).
	r.status = 2
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	name, german, err := s.checkGOBName(ctx, gameObject{kind: r.actor.kind, id: r.actor.id}, o.position)
	if err != nil {
		return r, err
	}
	en, de, err := s.leadingSentence(ctx, o, gameObject{}, [2]string{name, german}, [2]string{"something", "etwas"}, [2]string{"somewhere", "irgendwo"}, [2]string{})
	if err != nil {
		return r, err
	}
	if err := s.orderText(ctx, o, &r, 90, en, de); err != nil {
		return r, err
	}
	// The first insertion in both texts is the current date.
	if err := s.orderText(ctx, o, &r, 2210, en[:1], de[:1]); err != nil {
		return r, err
	}
	return r, s.reduceTime(ctx, people, base-days, current, r.status)
}
