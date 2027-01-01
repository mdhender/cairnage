// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

// Social, information and quest orders whose kernels call
// Ensure_Correct_Action_Parameters with a target, the default find switch
// and no hiddeness. Once every earlier check passes, the search fails with
// a handled type mismatch (#95), so none of these kernels gets past its
// parameter check. The kernels after that point (Social_Interaction,
// Bribery_Attempt, Change_Following, Failure_In_Social_Interaction, the
// Threaten attack and Reveal_Knowledge, Query_Quest and Claim_Reward) are
// not ported (#203).
type socialOrder struct {
	routine string
	// kinds are the executor types; targets the target types.
	kinds, targets []int
	// prepare means the wrapper calls Preparation_Days_Over.
	prepare bool
	ensure  ensureCall
}

var socialOrders = map[string]socialOrder{
	// msim_character_actions_diplomatic:539,683,803,949,2266.
	"BRB": {routine: "myr_BRiBe", prepare: true, ensure: ensureCall{
		acting:    ensureStates{imprisoned: true, hospitalized: true, dead: true, enslaved: true, spirit: ensureFalse, body: ensureTrue},
		target:    ensureStates{hospitalized: true, dead: true, traveling: true, spirit: ensureFalse, body: ensureTrue},
		positions: ensureDifferent, groups: ensureDifferent}},
	"BFR": {routine: "myr_BeFRiend", prepare: true, ensure: ensureCall{
		acting: ensureStates{dead: true}, target: ensureStates{dead: true, spirit: ensureSame},
		positions: ensureDifferent, groups: ensureDifferent}},
	"CONV": {routine: "myr_CONVince", prepare: true, ensure: ensureCall{
		acting: ensureStates{dead: true}, target: ensureStates{dead: true, spirit: ensureSame},
		positions: ensureDifferent, groups: ensureDifferent}},
	"SEDC": {routine: "myr_SEDuCe", prepare: true, ensure: ensureCall{
		acting: ensureStates{imprisoned: true, hospitalized: true, dead: true, spirit: ensureFalse, body: ensureTrue},
		target: ensureStates{hospitalized: true, dead: true, spirit: ensureFalse, body: ensureTrue},
		able:   .4, age: 15}},
	"THRT": {routine: "myr_THReaTen", prepare: true, ensure: ensureCall{
		acting:    ensureStates{imprisoned: true, hospitalized: true, dead: true, enslaved: true, traveling: true, spirit: ensureFalse, body: ensureTrue},
		target:    ensureStates{imprisoned: true, hospitalized: true, dead: true, enslaved: true, traveling: true, spirit: ensureFalse, body: ensureTrue},
		positions: ensureDifferent, groups: ensureDifferent}},
	// msim_character_actions_information:5591.
	"RVKN": {routine: "myr_ReVeal_KNowledge", targets: []int{restCharacter, gobBuilding}, prepare: true, ensure: ensureCall{
		acting: ensureStates{dead: true}, target: ensureStates{dead: true}, mayMatch: true}},
	// msim_quest:213,918.
	"QUQU": {routine: "myr_QUery_QUest", kinds: []int{restCharacter, restGroup}, targets: []int{restCharacter, gobBuilding}, ensure: questEnsure},
	"CLRW": {routine: "myr_CLaim_ReWard", kinds: []int{restCharacter, restGroup}, targets: []int{restCharacter, gobBuilding}, ensure: questEnsure},
}

var questEnsure = ensureCall{
	acting: ensureStates{dead: true, spirit: ensureSame, body: ensureSame},
	target: ensureStates{imprisoned: true, hospitalized: true, dead: true, enslaved: true, traveling: true, spirit: ensureSame, body: ensureSame},
}

func init() {
	// Compilation in morg_player_order_code:788,915,1042,1443,1573,2730,4682,5470.
	diplomatic := func(prepZero bool, extra int) func([]argument) bool {
		return func(args []argument) bool {
			ok := (len(args) == 0 || chatTargetSyntax(args[0])) && checkNumber(args, 1, true, prepZero, false) && checkBool(args, 2, true) && checkNumber(args, 3, true, true, true)
			return ok && (extra == 0 || checkBool(args, 4, true))
		}
	}
	params := map[string]func([]argument) bool{
		"BRB": diplomatic(true, 0), "BFR": diplomatic(true, 0), "CONV": diplomatic(false, 0), "SEDC": diplomatic(true, 1), "THRT": diplomatic(true, 0),
		// Every keyword converts to a string.
		"RVKN": func(args []argument) bool {
			return (len(args) == 0 || chatTargetSyntax(args[0])) && checkNumber(args, 1, true, true, false) && checkBool(args, 2, true)
		},
		"QUQU": func(args []argument) bool {
			return (len(args) == 0 || chatTargetSyntax(args[0])) && (len(args) < 2 || chatTargetSyntax(args[1]))
		},
		"CLRW": func(args []argument) bool {
			return (len(args) == 0 || chatTargetSyntax(args[0])) && (len(args) < 2 || chatTargetSyntax(args[1])) &&
				(len(args) < 3 || chatTargetSyntax(args[2])) && checkBool(args, 3, true)
		},
	}
	limits := map[string]int{"BRB": 4, "BFR": 4, "CONV": 4, "SEDC": 5, "THRT": 4, "RVKN": -1, "QUQU": 2, "CLRW": 4}
	for code, order := range socialOrders {
		kinds := order.kinds
		if kinds == nil {
			kinds = []int{restCharacter}
		}
		playerActions[code] = playerAction{routine: order.routine, kinds: kinds, maxParams: limits[code], params: params[code], run: (*simulation).socialAction}
	}
}

func (s *simulation) socialAction(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	order := socialOrders[o.code]
	if o.code == "CLRW" && len(args) < 4 {
		// The wrapper reads the deed only when its slot is the last one or
		// beyond, and the character to deliver likewise, so fewer than
		// three parameters after the target are out of range (#204).
		s.record(ctx, true, "morg_player_order_code: myr_CLaim_ReWard", "Subscript out of range")
		r.executed = false
		return r, nil
	}
	targets := order.targets
	if targets == nil {
		targets = []int{restCharacter}
	}
	who, err := s.lookupObjects(ctx, o.position, targets, args[1:min(2, len(args))])
	if err != nil {
		return r, err
	}
	target := gameObject{kind: who.kind, id: who.id}
	if len(order.targets) == 0 {
		// GOB_by_Name returns character #0 when no character matches.
		target.kind = restCharacter
	}
	if o.code == "RVKN" && target.kind != gobNone {
		owner, err := s.restOwner(ctx, who)
		if err != nil {
			return r, err
		}
		if owner != o.position {
			en, de := "the target character", "die Zielperson"
			if target.kind == gobBuilding {
				if en, de, err = s.objectName(ctx, target); err != nil {
					return r, err
				}
			}
			// Text 69 is missing from the catalog (#205).
			return r, s.restReport(ctx, o, &r, 69, en, de, 0)
		}
	}
	days := gobTimeLeft(people)
	base := days
	if order.prepare {
		var over bool
		over, days, base = preparationOver(&r, days, optionalFloat(args, 2, 1))
		if !over {
			r.status = 4
			return r, s.reduceTime(ctx, people, base-days, gobTimeLeft(people), 4)
		}
	}
	c := order.ensure
	c.hasTarget, c.targetGOB, c.targetKinds, c.find = true, target, targets, true
	if _, err := s.ensureAction(ctx, o, &r, people, c); err != nil {
		return r, err
	}
	return r, s.reduceTime(ctx, people, base-days, gobTimeLeft(people), r.status)
}
