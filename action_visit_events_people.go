// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"slices"
	"strings"
)

// Taverns_Get_List_of_Local_Characters (:1895). Materialize both
// snapshots before Hiddeness_Of, in direct then group order (#161).
func (v *tavernVisit) localVisitors(ctx context.Context, town int) error {
	type local struct {
		id, class, group, parent  int
		health, morality, stealth float64
	}
	residents, err := v.tradeRows(ctx, func(rows *sql.Rows, p *local) error {
		return rows.Scan(&p.id, &p.class, &p.group, &p.parent, &p.health, &p.morality, &p.stealth)
	}, `WITH local(id,source) AS (
 SELECT id_character,0 FROM tkey_character WHERE fi_habitation=?1 AND fi_soul_in_habitation=?1
 UNION ALL SELECT id_character,1 FROM tkey_group town JOIN tkey_group g ON town.id_group IN (g.id_group,g.fi_parent_group)
 JOIN tkey_character ON fi_group=g.id_group WHERE town.fi_habitation=?1 AND fi_group=fi_soul_in_group)
 SELECT id_character,fi_social_class,coalesce(fi_soul_in_group,0),coalesce(fi_parent_group,0),coalesce(dd_current_health,0),coalesce(dn_morality,3),coalesce(c.dn_applying_stealth,0)
 FROM local JOIN tkey_character c ON id_character=local.id LEFT JOIN tkey_group ON id_group=fi_soul_in_group WHERE fi_social_class<5 ORDER BY source,id_character`, town)
	if err != nil {
		return err
	}
	a := v.r.actor
	luck := supplyPerson{simulation: v.simulation}
	for _, p := range residents {
		if p.health*randomVariation(.25, v.random.Float64()) <= .4 || luck.luck(ctx, false) < chatUnopposed(p.morality, 6) {
			continue
		}
		if luck.luck(ctx, false) > .1 && p.class == 1 {
			continue
		}
		if a.kind == restCharacter && p.id == a.id || a.kind == restGroup && (a.id == p.group || a.id == p.parent) || a.kind == restSoldier {
			continue
		}
		if p.stealth > 0 {
			f := search{simulation: v.simulation}
			h, err := f.hiddenness(ctx, gameObject{kind: restCharacter, id: p.id})
			if err != nil {
				return err
			}
			if h > 0 {
				continue
			}
		}
		v.locals = append(v.locals, p.id)
	}
	return nil
}

// Dislike_Level (mstd_game_object:4358). Use the whole executing party,
// including anyone who decided not to come along for the visit.
func (v *tavernVisit) townDislike(ctx context.Context, town int) (float64, error) {
	type population struct {
		id, people, race, faith int
		size                    float64
	}
	groups, err := v.tradeRows(ctx, func(rows *sql.Rows, g *population) error {
		return rows.Scan(&g.id, &g.people, &g.race, &g.faith, &g.size)
	}, `SELECT id_urban_pop_group,coalesce(fi_people,0),coalesce(fi_race,0),coalesce(fi_faith,0),sum(dl_number_of_individuals)
 FROM tkey_urban_pop_group JOIN trel_urban_pop_subgroup ON id_urban_pop_group=fi_urban_pop_group WHERE fi_habitation=? GROUP BY id_urban_pop_group`, town)
	if err != nil {
		return 0, err
	}
	var total float64
	for _, g := range groups {
		total += g.size
	}
	if total <= 0 {
		v.record(ctx, true, "mstd_special_type: Dislike_Level", "Habitation has no inhabitants")
		return 0, nil
	}
	party, err := v.restMembers(ctx, v.r.actor)
	if err != nil {
		return 0, err
	}
	var leader int
	if v.r.actor.kind == restGroup {
		if err := v.db.QueryRowContext(ctx, `SELECT coalesce(fi_leading_character,0) FROM tkey_group WHERE id_group=?`, v.r.actor.id).Scan(&leader); err != nil {
			return 0, err
		}
		if i := slices.IndexFunc(party, func(p restMember) bool { return p.kind == restCharacter && p.id == leader }); i > 0 {
			party = append([]restMember{party[i]}, slices.Delete(party, i, i+1)...)
		}
	}
	var sum, weight float64
	for _, m := range party {
		weight = float64(m.amount)
		var person dislikePerson
		if m.kind == restCharacter {
			person, _ = v.dislikePerson(ctx, m.id)
			if m.id == leader {
				x := skillUser{supplyPerson: supplyPerson{simulation: v.simulation, id: m.id}}
				weight = x.effective(ctx, 18)
				if x.err != nil {
					return 0, x.err
				}
			}
		} else {
			err := v.db.QueryRowContext(ctx, `SELECT coalesce(fi_origin_people,0),coalesce(fi_race,0) FROM tkey_soldier_unit JOIN tkey_soldier_type ON fi_soldier_type=id_soldier_type WHERE id_soldier_unit=?`, m.id).Scan(&person.people, &person.race)
			if err != nil {
				return 0, err
			}
			if person.people == 0 {
				person.people = v.soldierUnitPeople(ctx, m.id)
			}
		}
		var score float64
		for _, g := range groups {
			var direct sql.NullFloat64
			if m.kind == restCharacter {
				err := v.db.QueryRowContext(ctx, `SELECT max(dn_amount_of_dislike) FROM trel_urban_pop_group_dislike WHERE fi_character=? AND fi_urban_pop_group=?`, m.id, g.id).Scan(&direct)
				if err != nil {
					return 0, err
				}
			}
			d := direct.Float64
			if !direct.Valid {
				d = .8 * v.dislikeRace(ctx, g.race, person.race)
				if m.kind == restCharacter || person.people > 0 {
					d += .5 * v.dislikePeople(ctx, g.people, person.people)
				}
				if m.kind == restCharacter {
					d += .3 * v.dislikeFaith(ctx, g.faith, person.faith)
				}
			}
			score += d * g.size / total
		}
		if v.r.actor.kind != restGroup {
			return calcDislike(score), nil
		}
		sum += weight * calcDislike(score)
	}
	if weight > 0 {
		sum /= weight
	} // last weight, not sum of weights (#160)
	return calcDislike(sum), nil
}

// Taverns_Meet_Other_Character (:2246). Keep both character reports;
// use names in place of the still unported long descriptions (#110).
func (v *tavernVisit) meet(ctx context.Context, days float64) (float64, error) {
	i := v.randomSelect(0, len(v.locals))
	target, err := v.chatLoad(ctx, v.locals[i])
	if err != nil {
		return 0, err
	}
	other := orderResult{actor: target.exec}
	if err := v.restLink(ctx, executionOrder{}, &other, true); err != nil {
		return 0, err
	}
	if err := v.say(ctx, v.randomSelect(2665, 2), []any{target.en}, []any{target.de}); err != nil {
		return 0, err
	}
	v.random.Float64() // picture roll
	date, datum, err := v.restDate(ctx)
	if err != nil {
		return 0, err
	}
	var en, de []string
	for _, p := range v.visitors {
		en = append(en, p.en)
		de = append(de, p.de)
	}
	if err := v.chatSay(ctx, other.report, 2667, 2, []any{strings.Join(en, ", "), date}, []any{strings.Join(de, ", "), datum}); err != nil {
		return 0, err
	}
	for _, p := range v.visitors {
		if p.kind != restCharacter {
			continue
		}
		var enemy bool
		err := v.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_character_dislike WHERE dn_amount_of_dislike>=4.5 AND
 ((fi_disliking_character=?1 AND fi_disliked_character=?2) OR (fi_disliking_character=?2 AND fi_disliked_character=?1)))`, target.id, p.id).Scan(&enemy)
		if err != nil {
			return 0, err
		}
		if enemy {
			return 0, v.unsupported(ctx, "blood enemy combat", "Kampf gegen einen Todfeind")
		}
	}
	party := transferParty{people: v.visitors}
	stranger := transferParty{people: []restMember{{kind: restCharacter, id: target.id, amount: 1}}}
	d := max(v.transferDislike(ctx, party, stranger), v.transferDislike(ctx, stranger, party))
	if d*randomVariation(.25, v.random.Float64()) >= 3 {
		return 0, v.say(ctx, v.randomSelect(2673, 2), nil, nil)
	}
	v.locals = slices.Delete(v.locals, i, i+1)
	var actor chatPerson
	var listener restMember
	var best float64
	for _, p := range v.visitors {
		if p.kind != restCharacter {
			continue
		}
		c, err := v.chatLoad(ctx, p.id)
		if err != nil {
			return 0, err
		}
		level, err := v.chatUnderstanding(ctx, c, target)
		if err != nil {
			return 0, err
		}
		if level > best {
			actor, listener, best = c, p, level
		}
	}
	if best == 0 {
		return days, v.say(ctx, v.randomSelect(2675, 2), nil, nil)
	}
	// Chat still runs Ensure and Find with the allotted time; it reuses
	// the other character's report and suppresses the introductory date.
	talk, err := v.chatAssess(ctx, actor, target, listener, days)
	if err != nil {
		return 0, err
	}
	if talk.stop != "" || talk.unsupported != "" {
		return days, v.unsupported(ctx, "unavailable conversation", "Gespräch nicht möglich")
	}
	if talk.failed() {
		_, err := v.chatTalk(ctx, v.o, v.r, actor, target, talk, &days)
		return days, err
	}
	if err := talk.find.finish(ctx, v.r.report, false); err != nil {
		return 0, err
	}
	v.random.Float64() // eager IIf also evaluates the dated introduction
	if err := v.say(ctx, v.randomSelect(2984, 2), []any{date, target.en, target.sex}, []any{datum, target.de, target.sex}); err != nil {
		return 0, err
	}
	if !talk.understood {
		return days, v.say(ctx, v.randomSelect(2675, 2), nil, nil)
	}
	trusted, err := v.chatTrust(ctx, actor, target)
	if err != nil {
		return 0, err
	}
	if trusted {
		return days, v.unsupported(ctx, "allied information exchange", "Informationsaustausch mit Verbündeten")
	}
	var special bool
	err = v.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_character_x_rumor WHERE fi_character=? AND fi_secrecy_level<=0)
 OR EXISTS(SELECT 1 FROM trel_character_x_story WHERE fi_character=? AND NOT db_momentarily_forgotten AND fi_secrecy_level<=0)`, target.id, actor.id).Scan(&special)
	if err != nil {
		return 0, err
	}
	if special {
		return days, v.unsupported(ctx, "private rumors and stories", "persönliche Gerüchte und Geschichten")
	}
	for _, g := range []struct{ report, text int }{{v.r.report, target.greeting}, {other.report, actor.greeting}} {
		if g.report == other.report {
			if err := v.chatSay(ctx, g.report, 2887, 2, []any{actor.en}, []any{actor.de}); err != nil {
				return 0, err
			}
		}
		if g.text > 0 {
			a, b, _ := v.getText(ctx, g.text)
			err = v.chatSay(ctx, g.report, 2677, 2, []any{a}, []any{b})
		} else {
			err = v.chatSay(ctx, g.report, 2885, 2, nil, nil)
		}
		if err != nil {
			return 0, err
		}
	}
	deeds, err := v.tradeRows(ctx, tradeID, `SELECT fi_deed FROM trel_character_rewarding_deed WHERE NOT db_momentarily_forgotten AND fi_character=? ORDER BY fi_deed`, target.id)
	if err != nil {
		return 0, err
	}
	left := talk.find.left
	if len(deeds) > 0 {
		if err := v.chatTell(ctx, v.r.report, other.report, actor, target, deeds, &left); err != nil {
			return 0, err
		}
	} else {
		a, b, _ := v.getText(ctx, v.randomSelect(2986, 14))
		if err := v.chatAdd(ctx, v.r.report, a, b); err != nil {
			return 0, err
		}
		if err := v.chatAdd(ctx, other.report, a, b); err != nil {
			return 0, err
		}
	}
	if err := v.chatSay(ctx, v.r.report, 2889, 4, nil, nil); err != nil {
		return 0, err
	}
	return days - min(0, left), v.chatSay(ctx, other.report, 2889, 4, nil, nil)
}
