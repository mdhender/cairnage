// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"math"
)

func init() {
	playerActions["APLD"] = playerAction{routine: "myr_Appoint_LeaDer", kinds: []int{restGroup}, maxParams: 2,
		params: func(args []argument) bool {
			return len(args) <= 2 && !optionalMissing(args, 0) && marketItemSyntax(args[0]) && checkBool(args, 1, true)
		}, run: (*simulation).appointOrder}
}

// myr_Appoint_LeaDer (morg_player_order_code:7882). The group executes
// and pays, but Ensure_Correct_Action_Parameters acts as the candidate.
func (s *simulation) appointOrder(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	group := r.actor.id
	current := gobTimeLeft(people)
	g := groupOrder{s: s, o: o, r: &r, days: current}
	a, err := s.lookupObjects(ctx, o.position, []int{restCharacter}, args[1:])
	if err != nil {
		return r, err
	}
	candidate, err := s.restMembers(ctx, a)
	if err != nil {
		return r, err
	}
	if len(candidate) == 0 {
		err = g.say(ctx, "The proposed group leader was unknown.", "Der vorgeschlagene Gruppenführer war unbekannt.")
		return r, err
	}
	g.p = candidate[0]
	var leader int
	var named bool
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(fi_leading_character,0),coalesce(ds_group_name<>'' AND ds_group_name_german<>'',0) FROM tkey_group WHERE id_group=?`, group).Scan(&leader, &named)
	if err != nil {
		return r, err
	}
	if !named {
		return g.reject(ctx, "Groups without a name", "Gruppen ohne Namen")
	}
	if spirit, err := s.groupInSpiritSpace(ctx, group); err != nil {
		return r, err
	} else if spirit {
		return g.reject(ctx, "Groups in spirit space", "Gruppen im Geisterraum")
	}
	if leader != g.p.id {
		if ok, err := g.appointPreflight(ctx, group, leader); err != nil || !ok {
			return r, err
		}
		if held, err := s.groupUtensilHeld(ctx, leader, group); err != nil {
			return r, err
		} else if held {
			return g.reject(ctx, "Leaders holding a leadership utensil", "Anführer mit Führungsutensil")
		}
	}
	urgent, err := g.appointUrgency(ctx, args)
	if err != nil {
		return r, err
	}
	if err = s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	if _, err = s.db.ExecContext(ctx, `INSERT OR IGNORE INTO trel_report_x_character VALUES(?,?)`, r.report, a.id); err != nil {
		return r, err
	}
	r.status, err = g.appoint(ctx, group, urgent)
	if err != nil {
		return r, err
	}
	// Reduce_GOBs_Time_Left rebuilds the person list after any departures.
	if g.days < current {
		people, err = s.restMembers(ctx, r.actor)
		if err != nil {
			return r, err
		}
	}
	return r, s.reduceTime(ctx, people, current-g.days, current, r.status)
}

func (g *groupOrder) appointUrgency(ctx context.Context, args []argument) (bool, error) {
	var urgent bool
	err := g.s.db.QueryRowContext(ctx, `SELECT coalesce(max(db_default_urgency),0) FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=?`, g.o.id).Scan(&urgent)
	return optionalBool(args, 2, urgent), err
}

// Reject unsupported relocation and leadership variants before JOGR
// changes membership or APLD runs either loyalty check (#103).
func (g *groupOrder) appointPreflight(ctx context.Context, group, leader int) (bool, error) {
	var unsupported bool
	err := g.s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_character WHERE id_character IN (?,?) AND (db_separated_soul OR db_soul_materializing))
 OR EXISTS(SELECT 1 FROM trel_super_consciousness_x_area WHERE fi_character=6)`, leader, g.p.id).Scan(&unsupported)
	if err != nil {
		return false, err
	}
	if unsupported {
		_, err = g.reject(ctx, "Leadership changes for separated souls or super-consciousness domains", "Führungswechsel für getrennte Seelen oder Überbewusstseinsdomänen")
		return false, err
	}
	held, err := g.s.groupUtensilHeld(ctx, g.p.id, group)
	if err != nil || held {
		if err == nil {
			_, err = g.reject(ctx, "Leaders holding a leadership utensil", "Anführer mit Führungsutensil")
		}
		return false, err
	}
	return true, nil
}

// Appoint_Leader (mstd_group:1085). Membership, ownership and proximity
// of the nominee are not requirements. Distance affects the contest only.
func (g *groupOrder) appoint(ctx context.Context, group int, urgent bool) (int, error) {
	s := g.s
	people, err := s.restMembers(ctx, executor{kind: restGroup, id: group})
	if err != nil {
		return 0, err
	}
	var leader, sex int
	var imprisoned bool
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(fi_leading_character,0),coalesce(fi_sex,0),db_imprisoned FROM tkey_group CROSS JOIN tkey_character WHERE id_group=? AND id_character=?`, group, g.p.id).Scan(&leader, &sex, &imprisoned)
	if err != nil {
		return 0, err
	}
	for _, party := range [][]restMember{{g.p}, people} {
		problem, err := s.itemRequirements(ctx, party, .05, 6)
		if err != nil {
			return 0, err
		}
		if problem != 0 || imprisoned || g.p.hospital || g.p.dead || g.p.slave || g.days <= 0 {
			return 2, g.say(ctx, "There was a problem when appointing a new group leader: "+g.p.en+" could not take the lead.",
				"Beim Ernennen eines neuen Gruppenführers gab es ein Problem: "+g.p.de+" konnte die Führung nicht übernehmen.")
		}
	}
	en, de, err := s.groupName(ctx, group)
	if err != nil {
		return 0, err
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return 0, err
	}
	if leader == g.p.id {
		return 2, g.text(ctx, 8693, []any{date, g.p.en, en}, []any{datum, g.p.de, de})
	}
	him, ihn, title := "it", "es", "zum neuen Anführer der"
	switch sex {
	case 1:
		him, ihn, title = "her", "sie", "zur neuen Anführerin der"
	case 2:
		him, ihn = "him", "ihn"
	}
	if err := g.text(ctx, 8692-int(s.random.Float64()*2), []any{date, g.p.en, en, him}, []any{datum, g.p.de, de, ihn, title}); err != nil {
		return 0, err
	}
	status, err := g.appointContest(ctx, group, leader, people, urgent, en, de)
	if err != nil || status < 6 {
		return status, err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE tkey_group SET fi_leading_character=? WHERE id_group=?`, g.p.id, group); err != nil {
		return 0, err
	}
	change, err := s.groupLeaderBonusChange(ctx, group)
	if err != nil {
		return 0, err
	}
	// The source reverses Random_Variation's arguments here (#162).
	en, de = "", ""
	switch {
	case change > .5*randomVariation(s.random.Float64(), .5):
		en, de = ", what influenced the morale positivly", ", was der Moral der Gruppe sicherlich gut tat."
	case change < -.5*randomVariation(s.random.Float64(), .5):
		en, de = ", what influenced the morale negatively", ", was der Moral der Gruppe aber wohl nicht sonderlich gut tat."
	}
	if err := g.text(ctx, 8682, []any{g.p.en, en}, []any{g.p.de, de}); err != nil {
		return 0, err
	}
	g.days -= 5. / 600 * randomVariation(1.5, s.random.Float64())
	return status, nil
}

// The group votes only after a refusal. Popularity is a sum of dislikes,
// so a smaller value is better. Keep the pre-departure values (#162).
func (g *groupOrder) appointContest(ctx context.Context, group, leader int, people []restMember, urgent bool, en, de string) (int, error) {
	s := g.s
	old, err := s.chatLoad(ctx, leader)
	if err != nil {
		return 0, err
	}
	oldTitle := "der alte Anführer"
	if old.sex == 1 {
		oldTitle = "die alte Anführerin"
	}
	groupObj := gameObject{kind: restGroup, id: group}
	oldObj := gameObject{kind: restCharacter, id: leader}
	at, err := s.locationOfUntilNot(ctx, groupObj, restGroup)
	if err != nil {
		return 0, err
	}
	newAt, err := s.locationOfUntilNot(ctx, gameObject{kind: restCharacter, id: g.p.id}, restGroup)
	if err != nil {
		return 0, err
	}
	oldAt, err := s.locationOfUntilNot(ctx, oldObj, restGroup)
	if err != nil {
		return 0, err
	}
	oldPopularity := s.groupPopularity(ctx, leader, group)
	newPopularity := s.groupPopularity(ctx, g.p.id, group)
	dislike := s.transferDislike(ctx, transferParty{gameObject: oldObj, people: []restMember{{kind: restCharacter, id: leader, amount: 1}}}, transferParty{gameObject: groupObj, people: people, owner: leader})
	factor := 1.
	// Subarea_Location_In receives the resolved area itself on both sides.
	if newAt != at {
		newPopularity *= .33
		factor *= 1.5
	}
	adjustedOld := oldPopularity
	if oldAt != at {
		adjustedOld *= .33
		factor /= 1.5
	}
	factor = factor - oldPopularity*.5 + dislike*.5
	if factor <= 0 {
		return 7, g.text(ctx, 8689, []any{"the previous leader", old.en, g.p.de}, []any{oldTitle, old.de, g.p.de})
	}
	// Prestige_Of sums souls (including direct subgroups). Only direct
	// possessions count for wealth. Loyalty_Check takes an Integer prestige.
	var prestige, wealth float64
	err = s.db.QueryRowContext(ctx, `SELECT coalesce((SELECT sum(cf_prestige) FROM tkey_character JOIN tkey_group ON fi_soul_in_group=id_group WHERE id_group=?1 OR fi_parent_group=?1),0),
 coalesce(sum((dl_amount+dn_fraction)*iif(db_money,dn_money_value,dn_price)),0) FROM trel_group_x_item JOIN tkey_item ON fi_item=id_item WHERE fi_group=?1`, group).Scan(&prestige, &wealth)
	if err != nil {
		return 0, err
	}
	prestige = math.RoundToEven(prestige * .5)
	if -prestige < math.MinInt16 || -prestige > math.MaxInt16 {
		s.record(ctx, true, "mstd_group: Appoint_Leader", "Overflow")
		return 1, nil
	}
	antiCalm := 10000.
	if calm := s.traitValue(ctx, leader, 19); calm > 0 {
		antiCalm = attributeEffect(9 / calm)
	}
	attributes := attributeEffect(s.traitValue(ctx, leader, 16)) * antiCalm
	follower := true
	check := loyaltyArgs{id: leader, wealth: -wealth, prestige: -prestige, urgent: urgent, levelFactor: factor * attributes, stillFollower: &follower,
		verbEn: "to let another one take the lead of the '" + en + "'", verbDe: "die Führung der '" + de + "'"}
	ok, _, _, err := s.loyaltyCheck(ctx, check)
	if err != nil {
		return 0, err
	}
	if ok {
		return 7, g.text(ctx, 8689, []any{"the previous leader", old.en, g.p.en}, []any{oldTitle, old.de, g.p.en})
	}
	var inside bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_character WHERE id_character=? AND fi_group=?)`, leader, group).Scan(&inside); err != nil {
		return 0, err
	}
	remove := func() error {
		removed, err := s.groupRemoveCharacter(ctx, leader, group)
		if err == nil && !removed {
			s.record(ctx, true, "mstd_group: Appoint_New_Leader", "old leading character could not be removed from group")
		}
		inside = !removed
		return err
	}
	he, er := groupPronouns(ctx, s, leader)
	if !follower {
		text := 8685
		if inside {
			text = 8686
		}
		if err := g.text(ctx, text, []any{"the previous leader", old.en, he.personal}, []any{oldTitle, old.de, er.personal}); err != nil {
			return 0, err
		}
		if inside {
			if err := remove(); err != nil {
				return 0, err
			}
		}
	}
	if err := g.text(ctx, 8690, []any{"the previous leader", old.en}, []any{oldTitle, old.de, g.p.de}); err != nil {
		return 0, err
	}
	if s.keepLeader(adjustedOld-newPopularity, factor) {
		return 5, g.text(ctx, 8688, []any{old.en, g.p.en}, []any{old.de, g.p.de})
	}
	if err := g.text(ctx, 8687, nil, nil); err != nil {
		return 0, err
	}
	if inside {
		if prestige > math.MaxInt16 {
			s.record(ctx, true, "mstd_group: Appoint_Leader", "Overflow")
			return 1, nil
		}
		check.prestige, check.levelFactor = prestige, 1.5*attributes
		check.verbEn, check.verbDe = "to stay in the group", "das Verbleiben in der Gruppe"
		ok, _, _, err = s.loyaltyCheck(ctx, check)
		if err != nil {
			return 0, err
		}
		if !ok && !follower {
			if err := g.text(ctx, 8684, []any{old.en, he.personal, he.possessive}, []any{old.de, er.personal, er.possessive}); err != nil {
				return 0, err
			}
			if err := remove(); err != nil {
				return 0, err
			}
		} else if !ok {
			return 7, g.text(ctx, 8683, []any{old.en, he.personal, g.p.en}, []any{old.de, er.personal, g.p.de})
		}
	}
	if !follower {
		return 6, nil
	}
	return 7, nil
}

// Multiple_Successes (mstd_character:1209) counts the initial run, stopping
// on the first opposite result. The source does not clamp 1 +/- factor.
func (s *simulation) keepLeader(difference, factor float64) bool {
	if difference <= -1 || difference >= 1 {
		return difference < 0
	}
	var luck float64
	for _, n := range []int{s.dayOfMonth, s.month} {
		switch n {
		case 17:
			luck += .5
		case 13:
			luck -= .5
		}
	}
	exponent := math.Pow(1.5, luck)
	roll := func() float64 { return math.Pow(s.randomRoll(), exponent) }
	if difference == 0 {
		return roll() <= .5
	}
	chance := 1 - signOf(difference)*factor
	first := roll() <= chance
	run := 1
	for run < 5 && (roll() <= chance) == first {
		run++
	}
	return (first && run >= 3) == (difference > 0)
}
