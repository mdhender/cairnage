// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
	"math"
	"slices"
)

func init() {
	playerActions["ODDJ"] = playerAction{routine: "myr_ODD_Jobs", kinds: []int{restCharacter}, params: optionalDays, maxParams: 1, run: soloAction((*simulation).oddJobs)}
}

// myr_ODD_Jobs (morg_player_order_code:4879–4899). The requested days
// are a threshold, not a cap. Preparation_Days_Over accumulates all the
// available time, but only today's contribution can still be charged.
func (s *simulation) oddJobs(ctx context.Context, o executionOrder, r orderResult, p restMember, args []argument) (orderResult, error) {
	r.preparation += p.time
	if r.preparation < actionDays(args) {
		r.status = 4
	} else {
		spirit, err := s.restSpirit(ctx, r.actor, 0)
		if err != nil {
			return r, err
		}
		if spirit {
			panic("Check_Constellation_Of_Spheres: spirit space") // #39
		}
		status, en, de, err := s.findOddJob(ctx, o, &r, p)
		if err != nil {
			return r, err
		}
		r.status = status
		if err := s.actionFeedback(ctx, o, &r, en, de); err != nil {
			return r, err
		}
		// Only success clears ByRef d_days. On failure d_time-d_days
		// is nonpositive and Reduce_GOBs_Time_Left makes no write.
		if status != 7 {
			if status == 5 {
				s.record(ctx, false, "morg_player_order_execution: Reduce_GOBs_Time_Left", "Possibly no time used in the current character order")
			}
			return r, nil
		}
	}
	_, err := s.db.ExecContext(ctx, `UPDATE tkey_character SET dn_time_left=dn_time_left-? WHERE id_character=?`, p.time, p.id)
	return r, err
}

// Odd_Jobs (msim_character_actions:1051–1439,1687–1699), legal orders.
// Unlike the automatic day-end action, location traversal stops at a group
// or building, and the character must be directly in a habitation.
func (s *simulation) findOddJob(ctx context.Context, o executionOrder, result *orderResult, p restMember) (int, string, string, error) {
	days := result.preparation
	var town, class, profession int
	var health, age, maturity, intelligence, standard, level, base, charisma, will, sign float64
	var illusion, blocked, monster bool
	err := s.db.QueryRowContext(ctx, `SELECT c.fi_soul_in_habitation,c.db_illusion,iif(c.db_soul_materializing,c.dd_current_soul_health,c.dd_current_health),c.dd_age,coalesce(r.dn_maturity_age,15),
 c.dn_intelligence,coalesce(r.dn_intelligence,3),c.db_imprisoned OR c.db_currently_moving OR
 EXISTS(SELECT 1 FROM trel_character_x_mutation WHERE fi_possessing_character=c.id_character),coalesce(r.db_monster_type,0),
 c.fi_character_class,coalesce(fi_profession_category,0),c.dn_class_level,coalesce(dn_odd_job_income_base,0),c.dn_charisma,c.dn_willpower,
 EXISTS(SELECT 1 FROM trel_character_x_karmic_sign WHERE fi_character=c.id_character AND fi_karmic_sign=9 AND NOT db_momentarily_ineffective)
 + CASE WHEN c.cf_numerological_number<>0 AND c.cf_numerological_number IN (di_numerological_number,di_numerological_number2) THEN .25 ELSE 0 END
 FROM tkey_character c LEFT JOIN tkey_race r ON id_race=c.fi_race LEFT JOIN tfix_character_class ON id_character_class=c.fi_character_class
 LEFT JOIN tfix_karmic_sign ON id_karmic_sign=9 WHERE c.id_character=?`, p.id).
		Scan(&town, &illusion, &health, &age, &maturity, &intelligence, &standard, &blocked, &monster, &class, &profession, &level, &base, &charisma, &will, &sign)
	if err != nil {
		return 0, "", "", err
	}
	if illusion {
		panic("Check_Constellation_Of_Spheres: no material body") // mstd_character_actions_check:561
	}
	if town <= 0 {
		return 2, "Odd jobs require a character directly in a settlement.", "Gelegenheitsarbeiten erfordern einen Charakter direkt in einer Siedlung.", nil
	}
	// Have_Minimum_Ableness calls Current_Ableness with its defaults:
	// physical immaturity is ignored. Age_Of(..., True) normalizes to 15.
	ability := math.Sqrt(p.fresh) * health
	if age < maturity {
		ability *= age / maturity
	}
	if intelligence < standard/3 {
		ability *= math.Pow(3*intelligence/standard, 2)
	}
	if blocked || p.dead || p.hospital || p.slave || age*15 < 5*maturity || ability < .1 {
		return 2, p.en + " cannot work.", p.de + " kann nicht arbeiten.", nil
	}
	var population, supply, watch, dislike float64
	var anarchy, harbor, unwanted, heathen, magic, weapons, exempt bool
	err = s.db.QueryRowContext(ctx, `SELECT h.cf_inhabitants,h.cf_watch_value,h.fi_government_type=1,h.db_harbor_open,
 coalesce(.15*(m.dn_arms+m.dn_manufactured_goods+m.dn_raw_materials+m.dn_luxury_goods)+.4*m.dn_food,1),
 h.fi_unwanted_race=c.fi_race OR h.db_watch_for_foreigners,
 h.db_watch_for_heathens AND c.fi_faith<>0 AND NOT EXISTS(SELECT 1 FROM tkey_urban_pop_group WHERE fi_habitation=?1 AND fi_faith=c.fi_faith),
 h.db_ban_magic,h.db_ban_wearing_weapons,
 (?3>0 AND coalesce(h.cf_ordering_game_position,0)=?3) OR EXISTS(
 SELECT 1 FROM trel_habitation_law_exemption e WHERE e.fi_habitation=?1 AND e.db_exempt_from_tolls AND e.db_exempt_from_other_laws AND
 (e.fi_character=?2 OR (e.fi_alliance>0 AND (e.fi_alliance IN (c.fi_primary_political_affiliation,c.fi_secondary_political_affiliation) OR
 (e.fi_alliance=c.fi_pretential_political_affiliation AND EXISTS(SELECT 1 FROM trel_character_false_allegiance_revealed WHERE fi_character=?2 AND fi_alliance=e.fi_alliance)))))),
 coalesce((SELECT sum(u.dl_number_of_individuals*coalesce(d.dn_amount_of_dislike,.5*coalesce(pd.dn_amount_of_dislike,0)+.8*coalesce(rd.dn_amount_of_dislike,0)))
 /sum(u.dl_number_of_individuals) FROM tkey_urban_pop_group g JOIN trel_urban_pop_subgroup u ON u.fi_urban_pop_group=g.id_urban_pop_group
 LEFT JOIN trel_urban_pop_group_dislike d ON d.fi_urban_pop_group=g.id_urban_pop_group AND d.fi_character=?2
 LEFT JOIN trel_people_dislike pd ON pd.fi_disliking_people=g.fi_people AND pd.fi_disliked_people=c.fi_people
 LEFT JOIN trel_racial_dislike rd ON rd.fi_disliking_race=g.fi_race AND rd.fi_disliked_race=c.fi_race WHERE g.fi_habitation=?1),0)
 FROM tkey_habitation h JOIN tkey_character c ON c.id_character=?2 LEFT JOIN tkey_market m ON m.fi_habitation=h.id_habitation
 WHERE h.id_habitation=?1`, town, p.id, o.position).
		Scan(&population, &watch, &anarchy, &harbor, &supply, &unwanted, &heathen, &magic, &weapons, &exempt, &dislike)
	if err != nil {
		return 0, "", "", err
	}
	if population < 100*.2 {
		return 5, "The settlement is too small for odd jobs.", "Die Siedlung ist zu klein für Gelegenheitsarbeiten.", nil
	}
	worker := supplyPerson{simulation: s, id: p.id, health: health, freshness: p.fresh}
	if monster {
		chance := .5 + math.Atan((worker.skill(ctx, 42)-2*watch)*math.Tan(1.4*math.Pi))/math.Pi
		if worker.luck(ctx, false) >= chance {
			return 2, "Monsters cannot find work here.", "Monster finden hier keine Arbeit.", nil
		}
	}
	laziness := attributeEffect(s.traitValue(ctx, p.id, 14))
	if days/laziness <= .5 {
		return 2, "Not enough time for odd jobs.", "Nicht genug Zeit für Gelegenheitsarbeiten.", nil
	}
	arrogance := attributeEffect(s.traitValue(ctx, p.id, 16))
	if class == 19 {
		arrogance *= 1.2
	}
	if worker.luck(ctx, false) < arrogance-1.2*worker.vary(.25) {
		return 5, p.en + " refused menial work.", p.de + " lehnte einfache Arbeit ab.", nil
	}
	if laziness > 1.35*worker.vary(.2) {
		if err := s.actionFeedback(ctx, o, result, p.en+" was reluctant to work.", p.de+" arbeitete nur ungern."); err != nil {
			return 0, "", "", err
		}
	}
	// Calc_Dislike compresses the weighted score above three. Only
	// recorded relations are included, not inferred cultural differences.
	if dislike > 3 {
		dislike = 3 + math.Log(dislike-2)/math.Log(9)
	}
	if worker.luck(ctx, false) < .1*math.Pow(max(0, .1*dislike-2), 2) {
		return 5, "The locals refused to hire " + p.en + ".", "Die Einwohner wollten " + p.de + " nicht einstellen.", nil
	}
	warrior := profession == 5 || class == 6 || class == 30 || class == 31
	bonus := 1.2
	if anarchy {
		if warrior {
			bonus *= 1.2
		} else {
			bonus *= .8
		}
	} else {
		if !exempt && (unwanted || heathen) {
			return 5, "Local laws prevent legal work here.", "Die örtlichen Gesetze verhindern legale Arbeit.", nil
		}
		if unwanted {
			bonus = 1 // exempt but not entitled to the usual race bonus
		}
		// VBA's Or applies to the profession regardless of the magic ban.
		if profession == 1 || magic && slices.Contains([]int{3, 7, 8, 13, 18, 21, 23, 24, 26, 32, 33}, class) {
			bonus *= .8
		}
		if weapons && warrior && !exempt {
			bonus *= .8
		}
		// Odd_Jobs selects criminal work by class even with the illegal
		// flag off. Do not substitute legal earnings for the crime branch.
		if profession == 4 || slices.Contains([]int{2, 4, 10, 18, 27, 28, 33}, class) {
			return 2, "Criminal odd jobs are not supported.", "Kriminelle Gelegenheitsarbeiten werden nicht unterstützt.", nil
		}
	}
	supply = math.Sqrt(max(1, supply))
	if class == 17 {
		supply *= supply
	}
	if harbor {
		if class == 17 {
			bonus *= 1.4
		} else {
			bonus *= 1.2
		}
	}
	// Under_Siege is an empty function (msim_military:47). Only the
	// report rounds the income; Give_Money_To receives the full amount.
	income := days*level*base*min(3, math.Sqrt(population/10000))*supply*bonus + .5
	income *= attributeEffect(charisma) * (1 + sign*math.Sqrt(attributeEffect(will))) * worker.vary(1./3)
	if _, err := s.giveMoney(ctx, restCharacter, p.id, income); err != nil {
		return 0, "", "", err
	}
	if income > 10 {
		income = math.RoundToEven(income)
	} else {
		income = math.RoundToEven(income*10) / 10
	}
	return 7, fmt.Sprintf("%s earned %g from odd jobs in %g days.", p.en, income, days),
		fmt.Sprintf("%s verdiente %g mit Gelegenheitsarbeiten in %g Tagen.", p.de, income, days), nil
}
