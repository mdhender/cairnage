// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"math"
)

// myr_SEND_message (morg_player_order_code:6506). The wrapper reads the
// target, the message and the seal; a fourth parameter is ignored.
func init() {
	playerActions["SEND"] = playerAction{routine: "myr_SEND_message", kinds: []int{restCharacter}, maxParams: -1, run: soloAction((*simulation).sendMessage),
		params: func(args []argument) bool {
			return (len(args) == 0 || chatTargetSyntax(args[0])) && !optionalMissing(args, 1) && (len(args) < 3 || chatTargetSyntax(args[2]))
		}}
}

// sendKinds are the types an unprefixed SEND target can name. GOB_by_Name
// tries every catalog type in order; the port looks only at the types the
// lookup supports. Other types could only be rejected by Ensure as the
// wrong type.
var sendKinds = []int{gobBuilding, restCharacter, gobDungeon, restGroup, gobHabitation}

func (s *simulation) sendMessage(ctx context.Context, o executionOrder, r orderResult, p restMember, args []argument) (orderResult, error) {
	target, err := s.lookupObjects(ctx, o.position, sendKinds, args[1:min(2, len(args))])
	if err != nil {
		return r, err
	}
	seal := 0
	if len(args) > 3 {
		who, err := s.lookupObjects(ctx, o.position, []int{restCharacter}, args[3:4])
		if err != nil {
			return r, err
		}
		seal = who.id
	}
	days := p.time
	r.status, err = s.sendKernel(ctx, o, &r, p, gameObject{kind: target.kind, id: target.id}, &days, optionalString(args, 2, ""), seal, seal > 0)
	if err != nil {
		return r, err
	}
	return r, s.reduceTime(ctx, []restMember{p}, p.time-days, p.time, r.status)
}

// Send_Message (msim_message:130). d_days is ByRef: only the writing time
// is charged. A sealed message passes b_send_without_seal=True, so a seal
// that can't be used is dropped silently (#201). The seal check accepts any
// character at the messenger's location ("Or True", #201).
func (s *simulation) sendKernel(ctx context.Context, o executionOrder, r *orderResult, p restMember, target gameObject, days *float64, message string, seal int, withoutSeal bool) (int, error) {
	ok, err := s.ensureAction(ctx, o, r, []restMember{p}, ensureCall{
		acting:    ensureStates{imprisoned: true, dead: true, enslaved: true, traveling: true, spirit: ensureFalse, body: ensureTrue},
		hasTarget: true, targetGOB: target, targetKinds: []int{restCharacter, gobBuilding, gobHabitation, gobDungeon, gobEstate},
		able: .1, age: 5,
		desc: [2]string{"a message was to be sent", "eine Nachricht versandt werden sollte"}})
	if err != nil || !ok {
		return 2, err
	}
	say := func(id int, en, de []any) error {
		a, b := s.filledText(ctx, id, en, de)
		return s.actionFeedback(ctx, o, r, a, b)
	}
	pick := func(ids ...int) int { return ids[int(s.random.Float64()*float64(len(ids)))] }
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return 0, err
	}
	me := gameObject{kind: restCharacter, id: p.id}
	sender, sender2, err := s.objectName(ctx, me)
	if err != nil {
		return 0, err
	}
	to, to2, err := s.objectName(ctx, target)
	if err != nil {
		return 0, err
	}
	owner := 0
	if target.kind != restCharacter {
		if owner, err = s.owningCharacter(ctx, target); err != nil {
			return 0, err
		}
		if owner == 0 {
			return 2, say(8276, []any{date, sender, to}, []any{datum, sender2, to2})
		}
		ownerEn, ownerDe, err := s.objectName(ctx, gameObject{kind: restCharacter, id: owner})
		if err != nil {
			return 0, err
		}
		article := "den Verantwortlichen"
		if s.sexOf(ctx, owner) == 1 {
			article = "die Verantwortliche"
		}
		// The group and default texts keep the source's punctuation and
		// German nouns; groups can't pass Ensure.
		switch target.kind {
		case gobBuilding:
			to, to2 = "the responsible person for the building '"+to+"', "+ownerEn+",", article+" für das Gebäude '"+to2+"', "+ownerDe+","
		case gobHabitation:
			to, to2 = "the responsible person for the town '"+to+"', "+ownerEn+",", article+" für die Stadt '"+to2+"', "+ownerDe+","
		default:
			if article == "die Verantwortliche" {
				to = "the responsible person for '" + to + "', " + ownerEn + ","
			} else {
				to = "the responsible person for '" + to + ", " + ownerEn + ","
			}
			to2 = article + " für '" + to2 + "', " + ownerDe + ","
		}
	}
	if err := say(pick(8299, 8298), []any{date, sender, to}, []any{datum, sender2, to2}); err != nil {
		return 0, err
	}
	if writing := .02 * randomVariation(.5, s.random.Float64()); *days < writing {
		// Text 8275 names <#2>, but only one value is passed (#202).
		return 5, say(8275, []any{sender}, []any{sender2})
	} else {
		*days -= writing
	}
	var sealEn, sealDe, sealTo, sealTo2 string
	if seal > 0 {
		var exists bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_character WHERE id_character=?)`, seal).Scan(&exists); err != nil {
			return 0, err
		}
		if exists {
			name, name2, err := s.objectName(ctx, gameObject{kind: restCharacter, id: seal})
			if err != nil {
				return 0, err
			}
			here, err := s.locationOfUntilNot(ctx, me, restGroup)
			if err != nil {
				return 0, err
			}
			there, err := s.locationOfUntilNot(ctx, gameObject{kind: restCharacter, id: seal}, restGroup)
			if err != nil {
				return 0, err
			}
			if here == there {
				sealEn, sealDe = " Then, the message was sealed with the seal of "+name+".", " Dann wurde die Nachricht mit dem Siegel von "+name2+" verschlossen."
				// The German line uses the English name.
				sealTo, sealTo2 = " The message bore the seal of "+name+".", " Die Nachricht trug außerdem das Siegel von "+name+"."
			} else if !withoutSeal {
				return 2, say(8291, []any{name, sender}, []any{name2, sender2})
			}
		} else if !withoutSeal {
			return 2, say(8289, []any{seal, sender2}, []any{seal, sender2})
		}
	}
	gender := s.sexOf(ctx, p.id)
	spent := math.RoundToEven(2*randomVariation(2.5, s.random.Float64())*100) / 100
	owned, err := s.marketMoney(ctx, restCharacter, p.id)
	if err != nil {
		return 0, err
	}
	if spent > owned {
		return 2, say(8294, []any{sender}, []any{sender2})
	}
	shown := math.RoundToEven(spent*10) / 10
	money, geld := numberDescription(shown, false, "no", "one")+" shillings", numberDescription(shown, true, "keinen", "einen")+" Schillinge"
	if shown == 1 {
		money, geld = numberDescription(shown, false, "no", "one")+" shilling", numberDescription(shown, true, "keinen", "einen")+" Schilling"
	}
	he, er := personalPronounCase(false, gender, caseNominative), personalPronounCase(true, gender, caseNominative)
	him, ihm := personalPronounCase(false, gender, caseDative), personalPronounCase(true, gender, caseDative)
	x := skillUser{supplyPerson: supplyPerson{simulation: s, id: p.id}}
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_current_equipment,0) FROM tkey_character WHERE id_character=?`, p.id).Scan(&x.equipment); err != nil {
		return 0, err
	}
	// Personal_Luck is evaluated before Eff_Skill_Level.
	passes := func(test float64) (bool, error) {
		luck := x.luck(ctx, false)
		skill := x.effective(ctx, 70) // heraldry
		return luck < chatUnopposed(skill, test), x.err
	}
	place, err := s.locationOfUntil(ctx, me, gobHabitation, gobArea, gobDungeon)
	if err != nil {
		return 0, err
	}
	status := 0
	switch place.kind {
	case gobDungeon:
		return 2, say(8297, []any{sender, he}, []any{sender2, er})
	case gobArea:
		var wild bool
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(db_wilderness),0) FROM tkey_region JOIN tkey_area ON fi_region=id_region
 WHERE fi_map=? AND id_x_coord=? AND id_y_coord=?`, place.id, place.id2, place.id3).Scan(&wild)
		if err != nil {
			return 0, err
		}
		if wild {
			ok, err := passes(4)
			if err != nil {
				return 0, err
			}
			if !ok {
				return 5, say(pick(8296, 8281), []any{sender, he, him}, []any{sender2, er, ihm})
			}
			status = 7
			if err := say(8286, []any{sender, money, him, he, message, sealEn}, []any{sender2, geld, ihm, er, message, sealDe}); err != nil {
				return 0, err
			}
		} else {
			ok, err := passes(2.5)
			if err != nil {
				return 0, err
			}
			if !ok {
				return 5, say(pick(8295, 8281), []any{sender, he, him}, []any{sender2, er, ihm})
			}
			if err := say(pick(8293, 8292), []any{sender, he, message, sealEn, money}, []any{sender2, er, message, sealDe, geld}); err != nil {
				return 0, err
			}
			status = 7
		}
	case gobHabitation:
		ok, err := passes(1)
		if err != nil {
			return 0, err
		}
		if !ok {
			return 5, say(pick(8285, 8282), []any{sender, he, him}, []any{sender2, er, ihm})
		}
		if err := say(pick(8288, 8287), []any{sender, he, message, sealEn, money}, []any{sender2, er, message, sealDe, geld}); err != nil {
			return 0, err
		}
		status = 7
	}
	if _, err := s.getMoney(ctx, restCharacter, p.id, spent); err != nil {
		return 0, err
	}
	from, err := s.locationOfUntil(ctx, place, gobArea)
	if err != nil {
		return 0, err
	}
	recipientPlace, err := s.locationOfUntil(ctx, target, gobArea, gobHabitation, gobDungeon)
	if err != nil {
		return 0, err
	}
	recipientArea, err := s.locationOfUntil(ctx, recipientPlace, gobArea)
	if err != nil {
		return 0, err
	}
	var side float64
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(dn_area_size),0) FROM tkey_map WHERE id_map=?`, recipientArea.id).Scan(&side); err != nil {
		return 0, err
	}
	// Dist(x1, y1, x2, y2) receives both x coordinates first (#200).
	distance := math.Hypot(float64(recipientArea.id2-recipientArea.id3), float64(from.id2-from.id3)) * side
	travel := int(math.RoundToEven(distance / 70))
	arrival, ankunft, err := s.fancyDate(ctx, s.date+travel)
	if err != nil {
		return 0, err
	}
	recipient := target.id
	if target.kind != restCharacter {
		recipient = owner
	}
	name, name2, err := s.objectName(ctx, gameObject{kind: restCharacter, id: recipient})
	if err != nil {
		return 0, err
	}
	sex := s.sexOf(ctx, recipient)
	var enslaved, imprisoned bool
	if err := s.db.QueryRowContext(ctx, `SELECT db_enslaved,db_imprisoned FROM tkey_character WHERE id_character=?`, recipient).Scan(&enslaved, &imprisoned); err != nil {
		return 0, err
	}
	position, err := s.restOwner(ctx, executor{kind: restCharacter, id: recipient})
	if err != nil {
		return 0, err
	}
	if position == 0 || enslaved || imprisoned {
		return status, nil
	}
	f := search{simulation: s}
	hidden, err := f.hiddenness(ctx, gameObject{kind: restCharacter, id: recipient})
	if err != nil {
		return 0, err
	}
	factor := max(hidden, 0)/.5 + 1
	if recipientPlace.kind == gobDungeon {
		return status, nil
	}
	var prestige float64
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(cf_prestige),0) FROM tkey_character WHERE id_character=?`, recipient).Scan(&prestige); err != nil {
		return 0, err
	}
	chance := (math.Log10(max(math.Abs(prestige), 1)*10) - (math.Sqrt(distance)-10)*.005) / factor
	if x.luck(ctx, false) > chance {
		return status, nil
	}
	report := orderResult{actor: executor{kind: restCharacter, id: recipient}}
	err = s.db.QueryRowContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,fi_player_position,dl_module_day,db_non_proportional_font)
 SELECT 4,?,0,?,db_use_non_proportional_font FROM tfix_report_type WHERE id_report_type=4 RETURNING id_report`, s.game, s.date+travel).Scan(&report.report)
	if err != nil {
		return 0, err
	}
	if err := s.restLink(ctx, executionOrder{}, &report, true); err != nil {
		return 0, err
	}
	she, sie := personalPronounCase(false, sex, caseNominative), personalPronounCase(true, sex, caseNominative)
	switch recipientPlace.kind {
	case gobHabitation:
		aunt, tante := "Uncle", "Onkel"
		if gender == 1 {
			aunt, tante = "Aunt", "Tante"
		}
		en, de := s.filledText(ctx, pick(8284, 8278, 8277, 8274, 8273),
			[]any{arrival, name, she, sealTo, message, aunt, possessivePronoun(false, sex, caseDative, 3)},
			[]any{ankunft, name2, sie, sealTo2, message, tante, possessivePronoun(true, sex, caseDative, 3)})
		return status, s.actionFeedback(ctx, executionOrder{}, &report, en, de)
	case gobArea:
		// <#7> and <#8> use the sender's pronouns in the recipient's text (#202).
		id := pick(8283, 8280, 8279, 8272, 8271)
		couriers := []string{"Radon Rerolus", "Bardus Nielon", "Vlado Hasala", "Miam Chocci"}
		courier := couriers[int(s.random.Float64()*4)]
		kurier := couriers[int(s.random.Float64()*4)]
		en, de := s.filledText(ctx, id,
			[]any{arrival, name, she, courier, message, sealTo, possessivePronoun(false, gender, caseDative, 2), possessivePronoun(false, gender, caseAccusative, 1), personalPronounCase(false, sex, caseAccusative)},
			[]any{ankunft, name2, sie, kurier, message, sealTo2, possessivePronoun(true, gender, caseDative, 2), possessivePronoun(true, gender, caseAccusative, 1), personalPronounCase(true, sex, caseAccusative)})
		return status, s.actionFeedback(ctx, executionOrder{}, &report, en, de)
	}
	return status, nil
}

// Name_Of for the objects SEND names: a character by its presented name,
// anything else by its location name.
func (s *simulation) objectName(ctx context.Context, g gameObject) (string, string, error) {
	if g.kind == restCharacter || g.kind == restGroup {
		position, err := s.restOwner(ctx, executor{kind: g.kind, id: g.id})
		if err != nil {
			return "", "", err
		}
		return s.checkGOBName(ctx, g, position)
	}
	en, de, _, err := s.locationName(ctx, g)
	return en, de, err
}

// Gender_Of (mstd_character:9818).
func (s *simulation) sexOf(ctx context.Context, id int) int {
	var sex int
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_sex,0) FROM tkey_character WHERE id_character=?`, id).Scan(&sex)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, "mstd_character: Gender_Of", err.Error())
	}
	return sex
}

// Owning_Character (mstd_character:9785) through Owner_Of
// (mstd_game_object:3452) for the targets SEND allows. Dungeons have no
// owner. Under_Siege always returns False (#60).
func (s *simulation) owningCharacter(ctx context.Context, g gameObject) (int, error) {
	var owner int
	var err error
	switch g.kind {
	case gobBuilding:
		owner, err = s.buildingOwner(ctx, g.id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
	case gobHabitation:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(fi_title_holder),0) FROM tkey_habitation JOIN tkey_title ON fi_current_ruler=id_title
 WHERE id_habitation=? AND fi_government_type<>1 AND id_title>0`, g.id).Scan(&owner)
	case gobEstate:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(fi_title_holder),0) FROM tkey_estate JOIN tkey_title ON fi_current_ruler=id_title
 WHERE id_estate=? AND id_title>0`, g.id).Scan(&owner)
	case restGroup:
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(fi_leading_character),0) FROM tkey_group WHERE id_group=?`, g.id).Scan(&owner)
	}
	return owner, err
}
