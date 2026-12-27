// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"math"
)

// morg_player_order_code:3042,3165. Money may be zero or negative;
// significance, when supplied, must be positive.
func init() {
	for code, routine := range map[string]string{"VBUI": "myr_Visit_BUIlding", "VTAV": "myr_Visit_TAVerns"} {
		playerActions[code] = playerAction{routine: routine, kinds: []int{restCharacter, restGroup}, maxParams: 5, run: (*simulation).visitOrder, params: func(args []argument) bool {
			return len(args) <= 5 && habitationSyntax(args) && checkNumber(args, 1, true, true, false) && (code != "VTAV" || checkNumber(args, 4, true, false, false))
		}}
	}
}

func (s *simulation) visitOrder(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	id, err := s.examinePlaceID(ctx, gobBuilding, args)
	if err != nil {
		return r, err
	}
	current := gobTimeLeft(people)
	over, days, spent := preparationOver(&r, optionalFloat(args, 2, 1), 0)
	if !over {
		r.status = 4
		return r, s.reduceTime(ctx, people, spent-days, current, 4)
	}
	var urgent bool
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(db_default_urgency),0) FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=?`, o.id).Scan(&urgent); err != nil {
		return r, err
	}
	urgent = optionalBool(args, 3, urgent)
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	// Check_An_Accidental_Dungeon_Adventure (:6609) precedes both visits.
	if id > 0 {
		at, err := s.locationOfUntil(ctx, gameObject{kind: r.actor.kind, id: r.actor.id}, gobDungeon)
		if err != nil {
			return r, err
		}
		if at.kind == gobDungeon {
			var entry bool
			if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_dungeon_level_x_building WHERE fi_dungeon=? AND fi_building=? AND db_entry)`, at.id, id).Scan(&entry); err != nil {
				return r, err
			}
			if entry {
				return r, s.actionFeedback(ctx, o, &r, "Dungeon adventures are unavailable.", "Dungeon-Abenteuer sind nicht verfügbar.")
			}
		}
	}
	if o.code == "VTAV" {
		r.status, err = s.visitTaverns(ctx, o, &r, people, id, &days, urgent, optionalFloat(args, 4, -1), optionalLong(args, 5, 0))
	} else {
		r.status, err = s.visitBuilding(ctx, o, &r, people, id, &days, urgent)
	}
	if err != nil {
		return r, err
	}
	return r, s.reduceTime(ctx, people, spent-days, current, r.status)
}

// Visit_Building (msim_character_actions_information:6756). Only ENTB
// disables the second search, and it never demands a magical effect.
func (s *simulation) visitBuilding(ctx context.Context, o executionOrder, r *orderResult, people []restMember, id int, days *float64, urgent bool) (int, error) {
	find := o.code == "VBUI"
	actor := gameObject{kind: r.actor.kind, id: r.actor.id}
	target := gameObject{kind: gobBuilding, id: id}
	name, exists, err := s.examinePlaceName(ctx, target, o.position)
	if err != nil {
		return 2, err
	}
	text := 0
	if !exists || id == 0 {
		text = 1929
	} else {
		if err := s.itemMaterial(ctx, r.actor); err != nil {
			return 2, err
		}
		if *days <= 0 {
			text = [...]int{1927, 1930, 1931}[s.randomSelect(0, 3)]
		} else if find {
			text, err = s.buildingStatus(ctx, r.actor, true)
			if err != nil {
				return 2, err
			}
			if text == 0 {
				s.record(ctx, true, "mstd_character_actions_check: Check_Same_Physical_Location", "Type mismatch")
			} // #95
		}
	}
	if find || text != 0 {
		at, err := s.physicalLocationOf(ctx, actor, true)
		if err != nil {
			return 2, err
		}
		e, d, _, err := s.locationName(ctx, at)
		if err != nil {
			return 2, err
		}
		en, de, err := s.checkGOBName(ctx, actor, o.position)
		if err != nil {
			return 2, err
		}
		a, b, err := s.leadingSentence(ctx, o, at, [2]string{en, de}, name, [2]string{e, d}, [2]string{})
		if err != nil {
			return 2, err
		}
		if err := s.orderText(ctx, o, r, 90, a, b); err != nil || text == 0 {
			return 2, err
		}
		if text == 1929 {
			en, de = name[0], name[1]
		}
		return 2, s.orderText(ctx, o, r, text, []any{en}, []any{de})
	}
	// The visitor list is still empty at the initial tavern capacity check.
	tavern, err := s.tavernBuilding(ctx, 0, id, 0)
	if err != nil {
		return 5, err
	}
	if tavern {
		return s.visitTaverns(ctx, o, r, people, id, days, urgent, -1, 0)
	}
	var online bool
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_online_simulation_site,0)>0 FROM tkey_building WHERE id_building=?`, id).Scan(&online); err != nil {
		return 5, err
	}
	if online {
		return 5, s.actionFeedback(ctx, o, r, "Online sites are unavailable.", "Online-Orte sind nicht verfügbar.")
	}
	visitors, stay, dislike, err := s.admitVisitors(ctx, o, r, people, id, *days)
	if err != nil || len(visitors) == 0 {
		return 5, err
	}
	// Enter_Dungeon_By_Accident (:6654) tests spying before opening
	// the list of entrances. Discovery itself grants no saved knowledge.
	spy, err := s.visitSkill(ctx, visitors, r.actor.worldMap, 40)
	if err != nil {
		return 5, err
	}
	entrances, err := s.tradeRows(ctx, func(rows *sql.Rows, h *float64) error { return rows.Scan(h) }, `SELECT coalesce(dn_hiddeness,0) FROM trel_dungeon_level_x_building WHERE fi_building=? AND db_entry ORDER BY fi_dungeon,fi_dungeon_level`, id)
	if err != nil {
		return 5, err
	}
	guest := supplyPerson{simulation: s}
	for _, hidden := range entrances {
		chance := .5 + math.Atan((spy-2*hidden)*math.Tan(1.4*math.Pi))/math.Pi
		if guest.luck(ctx, false) >= chance {
			continue
		}
		en, de := marketLevel(hidden)
		if guest.luck(ctx, false) <= 1./15 {
			return 5, s.actionFeedback(ctx, o, r, "Found a dungeon entrance. Dungeon adventures are unavailable.", "Dungeon-Eingang entdeckt. Dungeon-Abenteuer sind nicht verfügbar.")
		}
		if err := s.orderText(ctx, o, r, 2976, []any{en}, []any{de}); err != nil {
			return 5, err
		}
	}
	left := stay
	status, err := s.visitEffects(ctx, o, r, visitors, id, &left, dislike)
	// :6845–6863 calculates payment but never transfers it (#159).
	*days -= stay - left
	return status, err
}

// Eff_Skill_Level_GOL with b_use_maximum for building visitors.
func (s *simulation) visitSkill(ctx context.Context, visitors []restMember, world int, skills ...int) (float64, error) {
	var detect float64
	for _, skill := range skills {
		for _, p := range visitors {
			if p.kind == restSoldier {
				if p.missing {
					continue
				}
				v, err := s.soldierSkill(ctx, p, world, skill)
				if err != nil {
					return 0, err
				}
				detect = max(detect, v)
			} else {
				u := skillUser{supplyPerson: supplyPerson{simulation: s, id: p.id}}
				if err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_current_equipment,0) FROM tkey_character WHERE id_character=?`, p.id).Scan(&u.equipment); err != nil {
					return 0, err
				}
				detect = max(detect, u.effective(ctx, skill))
				if u.err != nil {
					return 0, u.err
				}
			}
		}
	}
	return detect, nil
}

// Paying_For_Building_Visit (:1562). Only generic taverns reach payment
// (#153), with a positive rate and no building account to credit.
func (s *simulation) payVisit(ctx context.Context, visitors []restMember, amount float64) (string, string, error) {
	var en, de string
	take := func(kind, id int, due float64, e, d string) error {
		if due <= 0 {
			return nil
		}
		ok, err := s.getMoney(ctx, kind, id, due)
		if err != nil {
			return err
		}
		text := 650
		a, b := []any{e}, []any{d}
		if ok {
			text = 651
			exact := 2.0
			if kind == restCharacter {
				bonus, err := s.marketExactness(ctx, id)
				if err != nil {
					return err
				}
				exact += bonus
			}
			n := s.reportRound(ctx, due, exact)
			unit, german := "shilling", "Schilling"
			if n > 1 {
				unit, german = "shillings", "Schillinge"
			}
			a = append(a, numberDescription(n, false, "less than one", "one"), unit)
			b = append(b, numberDescription(n, true, "keine", "weniger als einen"), german)
		}
		x, y := s.filledText(ctx, text, a, b)
		en, de = concatTexts(en, x), concatTexts(de, y)
		return nil
	}
	for _, p := range visitors {
		due := amount * float64(p.amount)
		if p.kind == restCharacter {
			own, err := s.marketMoney(ctx, p.kind, p.id)
			if err != nil {
				return "", "", err
			}
			if err := take(p.kind, p.id, min(own, due), p.en, p.de); err != nil {
				return "", "", err
			}
			due -= own
		}
		if due > 0 {
			group, err := s.locationOf(ctx, gameObject{kind: p.kind, id: p.id})
			if err != nil {
				return "", "", err
			}
			if group.kind != restGroup {
				s.record(ctx, true, "msim_character_actions_information: Paying_For_Building_Visit", "Error in calculation of money spent in tavern in Minimum_Money_Possession")
				continue
			}
			var e, d string
			if err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_group_name,''),coalesce(ds_group_name_german,'') FROM tkey_group WHERE id_group=?`, group.id).Scan(&e, &d); err != nil {
				return "", "", err
			}
			if err := take(restGroup, group.id, due, e, d); err != nil {
				return "", "", err
			}
		}
	}
	return en, de, nil
}

// Correct_Time (:3674) rounds up the request and down the affordable stay.
func (s *simulation) visitTime(ctx context.Context, r *orderResult, days, rate, increment float64) (float64, error) {
	if increment > 0 {
		days = math.Ceil(days/increment) * increment
	}
	if rate <= 0 {
		return days, nil
	}
	funds, err := s.tavernFunds(ctx, r.actor)
	if err != nil {
		return 0, err
	}
	spent := min(days, funds/rate)
	if increment > 0 {
		spent = math.Floor(spent/increment) * increment
	}
	if spent <= tavernMinimum {
		return spent, s.chatSay(ctx, r.report, 2602, 2, []any{"money"}, []any{"Geld"})
	}
	if spent < days {
		return spent, s.chatSay(ctx, r.report, 2663, 2, []any{formatNumber(spent*24, false) + " hours"}, []any{formatNumber(spent*24, true) + " Stunden"})
	}
	return spent, nil
}
