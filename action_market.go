// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

func init() {
	// myr_MARKet_prices (morg_player_order_code:6107) checks only the executor.
	playerActions["MARK"] = playerAction{routine: "myr_MARKet_prices", kinds: []int{restCharacter, restGroup},
		params: func([]argument) bool { return true }, maxParams: -1, run: marketRun((*simulation).marketPrices)}
}

const (
	marketTrading     = 44 // gci_SKILL_TRADING
	marketMathematics = 23 // gci_SKILL_MATHEMATICS
	marketArea        = 4
	marketBuilding    = 5
	marketDungeon     = 8
	marketEstate      = 10
	marketTown        = 13
)

// marketReject explicitly refuses a variant whose mechanics are not ported.
// It must be returned before the order changes anything but its report.
type marketReject struct{ en, de string }

func (e marketReject) Error() string { return e.en }

type marketRunner func(s *simulation, ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error)

func marketRun(run marketRunner) marketRunner {
	return func(s *simulation, ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
		out, err := run(s, ctx, o, r, people, args)
		var reject marketReject
		if errors.As(err, &reject) {
			out.status = 2
			err = s.actionFeedback(ctx, o, &out, reject.en, reject.de)
		}
		return out, err
	}
}

// Random_Variation (mstd_math:869).
func marketVariation(v, r float64) float64 {
	if v > 1 {
		return (v-1/v)*math.Pow(r, v) + 1/v
	}
	return 1 - v + 2*v*r
}

type marketActor struct {
	en, de, theEn, theDe, heEn, heDe, hisEn, hisDe string
	group                                          bool
	gender                                         int
}

// Name_Of, Group_Name and the pronouns used by Buy, Sell and Market_Prices.
func (s *simulation) marketNames(ctx context.Context, a executor, people []restMember) (marketActor, error) {
	var n marketActor
	if a.kind == restGroup {
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_group_name,''),coalesce(nullif(ds_group_name_german,''),ds_group_name,'') FROM tkey_group WHERE id_group=?`, a.id).Scan(&n.en, &n.de)
		n.group, n.gender = true, 1
		n.theEn, n.theDe, n.heEn, n.heDe, n.hisEn, n.hisDe = "the "+n.en, "die "+n.de, "the group", "man", "its", "ihre"
		return n, err
	}
	n.en, n.de = people[0].en, people[0].de
	n.theEn, n.theDe = n.en, n.de
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(fi_sex,0) FROM tkey_character WHERE id_character=?`, a.id).Scan(&n.gender); err != nil {
		return n, err
	}
	switch n.gender {
	case 1:
		n.heEn, n.heDe, n.hisEn, n.hisDe = "she", "sie", "her", "ihre"
	case 2:
		n.heEn, n.heDe, n.hisEn, n.hisDe = "he", "er", "his", "seine"
	default:
		n.heEn, n.heDe, n.hisEn, n.hisDe = "it", "es", "its", "seine"
	}
	return n, nil
}

type marketPlace struct {
	kind, id, x, y int
	en, de         string
}

// Location_Of_Until (mstd_game_object:1039) with Location_Of's search order.
// Climbing past an area ends at its map, which no caller accepts.
func (s *simulation) marketPlace(ctx context.Context, a executor, stops ...int) (marketPlace, error) {
	kind, id := a.kind, a.id
	for range 32 {
		var query string
		switch kind {
		case restCharacter:
			query = `SELECT iif(db_separated_soul,fi_soul_map,fi_body_map),iif(db_separated_soul,fi_soul_x_coord,fi_body_x_coord),iif(db_separated_soul,fi_soul_y_coord,fi_body_y_coord),
 0,iif(db_separated_soul,fi_soul_in_habitation,fi_habitation),iif(db_separated_soul,fi_soul_in_building,fi_building),iif(db_separated_soul,fi_soul_in_dungeon,fi_dungeon),
 iif(db_separated_soul,fi_soul_in_group,fi_group),0 FROM tkey_character WHERE id_character=?`
		case restGroup:
			query = `SELECT fi_map,fi_x_coord,fi_y_coord,fi_parent_group,fi_habitation,fi_building,fi_dungeon,0,0 FROM tkey_group WHERE id_group=?`
		case marketBuilding:
			query = `SELECT fi_map,fi_x_coord,fi_y_coord,0,fi_habitation,0,0,0,fi_estate FROM tkey_building WHERE id_building=?`
		case marketDungeon:
			query = `SELECT fi_map,fi_x_coord,fi_y_coord,0,fi_habitation,fi_building,0,0,0 FROM tkey_dungeon WHERE id_dungeon=?`
		case marketEstate:
			query = `SELECT fi_map,fi_x_coord,fi_y_coord,0,0,0,0,0,0 FROM tkey_estate WHERE id_estate=?`
		case marketTown:
			query = `SELECT fi_map,fi_x_coord,fi_y_coord,0,0,0,0,0,0 FROM tkey_habitation WHERE id_habitation=?`
		default:
			return marketPlace{kind: kind, id: id}, nil
		}
		var world, x, y, parent, town, building, dungeon, group, estate sql.NullInt64
		err := s.db.QueryRowContext(ctx, query, id).Scan(&world, &x, &y, &parent, &town, &building, &dungeon, &group, &estate)
		if errors.Is(err, sql.ErrNoRows) {
			return marketPlace{}, nil
		}
		if err != nil {
			return marketPlace{}, err
		}
		switch {
		case parent.Int64 > 0:
			kind, id = restGroup, int(parent.Int64)
		case world.Int64 > 0:
			kind, id = marketArea, int(world.Int64)
		case town.Int64 > 0:
			kind, id = marketTown, int(town.Int64)
		case building.Int64 > 0:
			kind, id = marketBuilding, int(building.Int64)
		case dungeon.Int64 > 0:
			kind, id = marketDungeon, int(dungeon.Int64)
		case group.Int64 > 0:
			kind, id = restGroup, int(group.Int64)
		case estate.Int64 > 0:
			kind, id = marketEstate, int(estate.Int64)
		default:
			return marketPlace{}, nil
		}
		p := marketPlace{kind: kind, id: id, x: int(x.Int64), y: int(y.Int64)}
		if kind == marketArea || slices.Contains(stops, kind) {
			return p, s.marketPlaceName(ctx, &p)
		}
	}
	return marketPlace{}, errors.New("Location_Of_Until: location cycle")
}

func (s *simulation) marketPlaceName(ctx context.Context, p *marketPlace) error {
	query := ""
	switch p.kind {
	case marketTown:
		query = `SELECT coalesce(ds_habitation_name,''),coalesce(ds_habitation_name,'') FROM tkey_habitation WHERE id_habitation=?`
	case marketBuilding:
		query = `SELECT coalesce(ds_building_name,''),coalesce(nullif(ds_building_name_german,''),ds_building_name,'') FROM tkey_building WHERE id_building=?`
	case marketDungeon:
		query = `SELECT coalesce(ds_dungeon_name,''),coalesce(nullif(ds_dungeon_name_german,''),ds_dungeon_name,'') FROM tkey_dungeon WHERE id_dungeon=?`
	case marketArea:
		p.en = fmt.Sprintf("the area (%d,%d)", p.x, p.y)
		p.de = fmt.Sprintf("dem Gebiet (%d,%d)", p.x, p.y)
		return nil
	default:
		p.en, p.de = "somewhere", "irgendwo"
		return nil
	}
	return s.db.QueryRowContext(ctx, query, p.id).Scan(&p.en, &p.de)
}

// marketPreflight rejects executors whose location or abilities depend on
// unported soul and spirit-space rules.
func (s *simulation) marketPreflight(ctx context.Context, r orderResult, people []restMember) error {
	var separated bool
	for _, p := range people {
		if p.kind != restCharacter {
			continue
		}
		var sep bool
		if err := s.db.QueryRowContext(ctx, `SELECT db_separated_soul FROM tkey_character WHERE id_character=?`, p.id).Scan(&sep); err != nil {
			return err
		}
		separated = separated || sep
	}
	spirit, err := s.restSpirit(ctx, r.actor, r.actor.id)
	if err != nil {
		return err
	}
	if separated || spirit {
		return marketReject{"Trading with separated souls or in spirit space is not supported.", "Handel mit getrennten Seelen oder im Geisterraum wird nicht unterstützt."}
	}
	return nil
}

// Ensure_Correct_Action_Parameters (mstd_character_actions_check:1164)
// without a target. Check_Constellation_Of_Spheres exits without a target,
// and Are_All_Flag_Status lets every group pass (#40).
// The enslaved and traveling checks are optional: Market_Prices ignores
// both, Buy ignores traveling and Sell checks both.
func (s *simulation) marketEnsure(ctx context.Context, o executionOrder, r *orderResult, people []restMember, n marketActor, place marketPlace, allowed []int, desc [2]string, checkEnslaved, checkTraveling bool) (bool, error) {
	type failure struct {
		id     int
		en, de []any
	}
	var failures []failure
	if allowed != nil && !slices.Contains(allowed, place.kind) {
		if place.kind == 0 {
			failures = append(failures, failure{id: 2210})
		} else {
			failures = append(failures, failure{2209, []any{place.en}, []any{place.de}})
		}
	} else {
		if err := s.restLink(ctx, o, r, true); err != nil {
			return false, err
		}
		size := 0
		for _, p := range people {
			size += p.amount
		}
		if n.group && size == 0 {
			failures = append(failures, failure{2211, []any{n.en}, []any{n.de}})
		}
		if !n.group {
			var imprisoned, hospitalized, dead, enslaved bool
			err := s.db.QueryRowContext(ctx, `SELECT db_imprisoned,db_hospitalized,dd_current_health<=0,db_enslaved FROM tkey_character WHERE id_character=?`, r.actor.id).Scan(&imprisoned, &hospitalized, &dead, &enslaved)
			if err != nil {
				return false, err
			}
			traveling := false
			if checkTraveling {
				if traveling, err = s.marketTraveling(ctx, r.actor.id); err != nil {
					return false, err
				}
			}
			// Check_All_Parameters keeps only the last failing text.
			text := 0
			for _, c := range []struct {
				bad bool
				id  int
			}{{imprisoned, 8190}, {hospitalized, 8204}, {dead, 8182}, {enslaved && checkEnslaved, 8197}, {traveling, 2217}} {
				if c.bad {
					text = c.id
				}
			}
			if text > 0 {
				failures = append(failures, failure{text, []any{n.en}, []any{n.de}})
			}
		}
	}
	if len(failures) == 0 {
		return true, nil
	}
	// Leading_Sentence_For_User_Error (morg_player_order_execution:2130).
	en, de := desc[0], desc[1]
	if en == "" {
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_order_description,''),coalesce(ds_order_description_german,'') FROM tfix_order WHERE id_order_code=?`, o.code).Scan(&en, &de)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		if en == "" {
			en, de = "<#1> was trying to do something, but couldn't remember what it was", "<#1> irgendetwas etwas machen wollte, sich aber nicht mehr daran erinnen konnte, was"
		}
	}
	en = s.fillTemplate(ctx, en, false, []any{n.en, "something"})
	de = s.fillTemplate(ctx, de, true, []any{n.de, "etwas"})
	if slices.Contains([]int{marketDungeon, marketBuilding, marketTown, marketEstate, marketArea}, place.kind) {
		en, de = en+" in "+place.en, "in "+place.de+" "+de
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return false, err
	}
	if err := s.orderText(ctx, o, r, 90, []any{date, en}, []any{datum, de}); err != nil {
		return false, err
	}
	for _, f := range failures {
		if err := s.orderText(ctx, o, r, f.id, f.en, f.de); err != nil {
			return false, err
		}
	}
	return false, nil
}

// Are_All_Traveling (mstd_character_actions_check:669) through
// Current_Speed_Of (msim_movement:395): a character moves with its group,
// a group with its parent. Speed is positive whenever the mover moves.
func (s *simulation) marketTraveling(ctx context.Context, character int) (bool, error) {
	var moving bool
	err := s.db.QueryRowContext(ctx, `SELECT coalesce((SELECT coalesce(p.db_currently_moving,0) FROM tkey_group g JOIN tkey_group p ON p.id_group=iif(coalesce(g.fi_parent_group,0)>0,g.fi_parent_group,g.id_group)
 WHERE g.id_group=c.fi_group),c.db_currently_moving,0) FROM tkey_character c WHERE c.id_character=?`, character).Scan(&moving)
	return moving, err
}

// Eff_Skill_Level_GOB/GOL for a character or the members of a group: the
// maximum, or with average set the mean over persons (soldiers by size).
func (s *simulation) marketGroupSkill(ctx context.Context, people []restMember, skill int, average bool) (float64, error) {
	// Soldier_Unit_Eff_Skill_Level (mstd_soldier:462) is not ported. Check
	// units first so a rejection precedes any utensil breakage.
	for _, p := range people {
		if p.kind != restSoldier {
			continue
		}
		var skilled bool
		err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_soldier_unit u JOIN tkey_soldier_type t ON t.id_soldier_type=u.fi_soldier_type
 JOIN trel_soldier_type_x_skill x ON x.fi_soldier_type=t.fi_soldier_type_category WHERE u.id_soldier_unit=? AND x.fi_skill=?)`, p.id, skill).Scan(&skilled)
		if err != nil {
			return 0, err
		}
		if skilled {
			return 0, marketReject{"Soldier units with this skill cannot trade yet.", "Soldateneinheiten mit dieser Fertigkeit können noch nicht handeln."}
		}
	}
	var best, sum float64
	persons := 0
	for _, p := range people {
		persons += p.amount
		if p.kind == restSoldier {
			continue
		}
		v, _, err := s.marketSkill(ctx, p.id, skill)
		if err != nil {
			return 0, err
		}
		best = max(best, v)
		sum += v
	}
	if !average {
		return best, nil
	}
	if persons == 0 {
		return 0, nil
	}
	return sum / float64(persons), nil
}

const marketAttributes = "charisma intelligence supernaturalism willpower morality consistency agility beauty constitution quickness strength perception size"

// The attribute factor of Skill_Level and Get_Skill_Experience_by_Doing.
func (s *simulation) marketAttributeFactor(ctx context.Context, id, skill int) (factor, intelligence, intelligenceExponent float64, err error) {
	var values, exponents [13]float64
	dest := []any{}
	columns := []string{}
	for i, a := range strings.Fields(marketAttributes) {
		columns = append(columns, "coalesce(c.dn_"+a+",3)", "coalesce(s.dn_"+a+"_factor_exponent,0)")
		dest = append(dest, &values[i], &exponents[i])
	}
	err = s.db.QueryRowContext(ctx, `SELECT `+strings.Join(columns, ",")+` FROM tkey_character c JOIN tfix_skill s ON s.id_skill=? WHERE c.id_character=?`, skill, id).Scan(dest...)
	factor = 1
	for i, v := range values {
		if exponents[i] != 0 {
			factor *= math.Pow(attributeEffect(v), exponents[i])
		}
	}
	return factor, values[1], exponents[1], err
}

// Eff_Skill_Level (mstd_character:2113) for skills that ignore physical
// handicaps: Current_Ableness, Skill_Level and Skill_Utensil_Factor.
func (s *simulation) marketSkill(ctx context.Context, id, skill int) (effective, level float64, err error) {
	var ignore, amateur, hasRow, forgotten, possessing, separated, materializing, special bool
	var trained, intelligence, fresh, health, soul, age, maturity, standard float64
	err = s.db.QueryRowContext(ctx, `SELECT s.db_ignore_physical_handicap,s.db_allow_amateur_level,x.fi_skill IS NOT NULL,coalesce(x.db_momentarily_forgotten,0),coalesce(x.dn_effective_skill_level,0),
 s.fi_special_ability_needed>0 AND NOT s.db_special_ability_only_for_spellcasting AND NOT EXISTS(SELECT 1 FROM trel_character_x_special_ability
 WHERE fi_character=c.id_character AND fi_special_ability=s.fi_special_ability_needed AND NOT db_momentarily_ineffective),
 EXISTS(SELECT 1 FROM trel_character_x_mutation WHERE fi_possessing_character=c.id_character),c.db_separated_soul,c.db_soul_materializing,
 coalesce(c.dn_intelligence,3),coalesce(c.dd_current_freshness,0),coalesce(c.dd_current_health,0),coalesce(c.dd_current_soul_health,0),coalesce(c.dd_age,0),
 coalesce(r.dn_maturity_age,0),coalesce(r.dn_intelligence,0)
 FROM tkey_character c JOIN tfix_skill s ON s.id_skill=?2 LEFT JOIN trel_character_x_skill x ON x.fi_character=c.id_character AND x.fi_skill=s.id_skill
 LEFT JOIN tkey_race r ON r.id_race=c.fi_race WHERE c.id_character=?1`, id, skill).
		Scan(&ignore, &amateur, &hasRow, &forgotten, &trained, &special, &possessing, &separated, &materializing, &intelligence, &fresh, &health, &soul, &age, &maturity, &standard)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	if !ignore {
		return 0, 0, marketReject{"Skills affected by encumbrance are not supported here.", "Von Belastung abhängige Fertigkeiten werden hier nicht unterstützt."}
	}
	// Current_Ableness (1412) ignoring physical immaturity.
	ability := 1.
	switch {
	case possessing, !separated && health <= 0:
		ability = 0
	default:
		if age < maturity {
			ability *= age / maturity
		}
		if intelligence < standard/3 {
			ability *= math.Pow(intelligence/(standard/3), 2)
		}
		if materializing {
			ability *= math.Sqrt(fresh) * max(soul, 0)
		} else {
			ability *= math.Sqrt(fresh) * max(health, 0)
		}
	}
	// Skill_Level (1966) and Amateur_Skill_Level (1274).
	factor, _, _, err := s.marketAttributeFactor(ctx, id, skill)
	if err != nil {
		return 0, 0, err
	}
	root := math.Sqrt(factor)
	if !special {
		if amateur {
			level = min(root/2, 1) * root
		}
		if hasRow && !forgotten {
			level = max(level, trained*root)
			if trained >= 1 {
				level = trained * root
			}
		}
	}
	level = float64(float32(level))
	utensil, err := s.marketUtensils(ctx, id, skill)
	if err != nil {
		return 0, 0, err
	}
	return float64(float32(ability * level * utensil)), level, nil
}

// Skill_Utensil_Factor (mstd_character:2160) with Break_Test (#93).
func (s *simulation) marketUtensils(ctx context.Context, id, skill int) (float64, error) {
	type utensil struct {
		item, restriction  int
		used, unused, test float64
		lend, ignoreGroups bool
		magical, effect    bool
		destructible       bool
		chance             float64
		brokenItem         int
	}
	rows, err := s.db.QueryContext(ctx, `SELECT u.fi_item,coalesce(u.fi_location_restriction,0),u.dn_skill_factor_when_used,u.dn_skill_factor_when_not_used,u.dn_breakage_test_prob,
 u.db_lend_use,u.db_ignore_groups_as_location,i.db_magical,coalesce(i.fi_continuous_effect,0)>0,i.db_destructible,coalesce(i.dn_break_chance,0),coalesce(i.fi_broken_item,0)
 FROM trel_skill_utensil u JOIN tkey_item i ON i.id_item=u.fi_item WHERE u.fi_skill=? ORDER BY u.fi_item`, skill)
	if err != nil {
		return 0, err
	}
	var list []utensil
	for rows.Next() {
		var u utensil
		if err := rows.Scan(&u.item, &u.restriction, &u.used, &u.unused, &u.test, &u.lend, &u.ignoreGroups, &u.magical, &u.effect, &u.destructible, &u.chance, &u.brokenItem); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(list) == 0 {
		return 1, err
	}
	for _, u := range list {
		if u.destructible && u.chance > 0 && (u.magical || u.effect) {
			return 0, marketReject{"Breakable magical tools are not supported here.", "Zerbrechliche magische Werkzeuge werden hier nicht unterstützt."}
		}
	}
	direct, err := s.marketPlace(ctx, executor{kind: restCharacter, id: id}, restGroup, marketTown, marketBuilding, marketDungeon, marketEstate)
	if err != nil {
		return 0, err
	}
	outer, err := s.marketPlace(ctx, executor{kind: restCharacter, id: id}, marketTown, marketBuilding, marketDungeon, marketEstate)
	if err != nil {
		return 0, err
	}
	factor := 1.
	for _, u := range list {
		where := direct
		if u.ignoreGroups {
			where = outer
		}
		if u.restriction != 0 && where.kind != u.restriction {
			continue
		}
		owner, ownerID, condition := "character", id, 0.
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(dn_item_condition,1) FROM trel_character_x_item WHERE fi_character=? AND fi_item=?`, id, u.item).Scan(&condition)
		found := err == nil
		if errors.Is(err, sql.ErrNoRows) && u.lend && direct.kind == restGroup {
			err = s.db.QueryRowContext(ctx, `SELECT coalesce(dn_item_condition,1) FROM trel_group_x_item WHERE fi_group=? AND fi_item=? AND dl_amount>0 ORDER BY dn_item_condition DESC LIMIT 1`, direct.id, u.item).Scan(&condition)
			owner, ownerID, found = "group", direct.id, err == nil
			if errors.Is(err, sql.ErrNoRows) {
				order := ""
				if s.random.Float64() < .5 {
					order = " DESC"
				}
				var holders []struct {
					id        int
					condition float64
				}
				hr, qerr := s.db.QueryContext(ctx, `SELECT x.fi_character,coalesce(x.dn_item_condition,1) FROM tkey_character c JOIN trel_character_x_item x ON x.fi_character=c.id_character
 WHERE x.dl_amount>0 AND c.fi_soul_in_group=? AND x.fi_item=? ORDER BY x.dn_item_condition DESC,x.fi_character`+order, direct.id, u.item)
				if qerr != nil {
					return 0, qerr
				}
				for hr.Next() {
					var h struct {
						id        int
						condition float64
					}
					if err := hr.Scan(&h.id, &h.condition); err != nil {
						hr.Close()
						return 0, err
					}
					holders = append(holders, h)
				}
				hr.Close()
				err = hr.Err()
				if len(holders) > 0 {
					// Random_Recordmove: a random record of the snapshot.
					h := holders[min(len(holders)-1, int(s.random.Float64()*float64(len(holders))))]
					owner, ownerID, condition, found = "character", h.id, h.condition, true
				}
			}
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
		if !found {
			factor *= u.unused
			continue
		}
		factor *= math.Pow(u.used, condition)
		luck := supplyPerson{simulation: s, id: id}
		if luck.luck(ctx, false) > u.test && u.destructible && u.chance > 0 && 1-luck.luck(ctx, false) > condition*u.chance {
			if err := s.marketChangeItem(ctx, owner, ownerID, u.item, -1, 1); err != nil {
				return 0, err
			}
			if u.brokenItem > 0 {
				if err := s.marketChangeItem(ctx, owner, ownerID, u.brokenItem, 1, 1); err != nil {
					return 0, err
				}
			}
		}
	}
	return factor, nil
}

// Give_Item_To and Get_Item_From through Change_Item_Amount
// (mstd_item_and_possession_list:664,560). Characters receive no condition.
func (s *simulation) marketChangeItem(ctx context.Context, owner string, id, item int, delta, condition float64) error {
	table := "trel_" + owner + "_x_item"
	where := ` WHERE fi_` + owner + `=? AND fi_item=?`
	var whole, frac, quality float64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(dl_amount,0),coalesce(dn_fraction,0),coalesce(dn_item_condition,1) FROM `+table+where, id, item).Scan(&whole, &frac, &quality)
	if errors.Is(err, sql.ErrNoRows) {
		if delta <= 0 {
			s.record(ctx, true, "mstd_item_and_possession_list: Get_Item_From", fmt.Sprintf("Item #%d not found for %s #%d", item, owner, id))
			return nil
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO `+table+`(fi_`+owner+`,fi_item,dl_amount,dn_fraction) VALUES(?,?,0,0)`, id, item); err != nil {
			return err
		}
		whole, frac, quality = 0, 0, 1
	} else if err != nil {
		return err
	}
	if owner == "group" && delta > 0 {
		quality = newItemCondition(delta, condition, whole+frac, quality)
	}
	w, f := math.Modf(delta)
	whole += w
	frac += f
	if frac >= 1 {
		whole++
		frac--
	} else if frac < 0 {
		whole--
		frac++
	}
	if whole <= -1 {
		whole, frac = 0, 0
	}
	if whole <= 0 && frac <= 0 {
		_, err = s.db.ExecContext(ctx, `DELETE FROM `+table+where, id, item)
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE `+table+` SET dl_amount=?,dn_fraction=?,dn_item_condition=?`+where, whole, frac, quality, id, item)
	return err
}

// Money_Owned_By (mstd_money:28) for a character or group.
func (s *simulation) marketMoney(ctx context.Context, kind, id int) (float64, error) {
	owner := moneyOwner(kind)
	var total float64
	err := s.db.QueryRowContext(ctx, `SELECT total((dl_amount+dn_fraction)*dn_money_value) FROM trel_`+owner+`_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_`+owner+`=? AND db_money`, id).Scan(&total)
	return total, err
}

func marketCurve(experience float64) float64 {
	if experience < 100 {
		return 0
	}
	return math.Sqrt(experience / 100)
}

// Karmic_Indicator (mstd_karmic_effects:42).
func (s *simulation) marketKarma(ctx context.Context, id, sign int) (float64, error) {
	var has, known bool
	var number, first, second, will float64
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_character_x_karmic_sign WHERE fi_character=?1 AND fi_karmic_sign=?2 AND NOT db_momentarily_ineffective),
 EXISTS(SELECT 1 FROM tfix_karmic_sign WHERE id_karmic_sign=?2),coalesce(c.cf_numerological_number,0),coalesce(k.di_numerological_number,0),coalesce(k.di_numerological_number2,0),coalesce(c.dn_willpower,3)
 FROM tkey_character c LEFT JOIN tfix_karmic_sign k ON k.id_karmic_sign=?2 WHERE c.id_character=?1`, id, sign).Scan(&has, &known, &number, &first, &second, &will)
	if err != nil {
		return 0, err
	}
	k := 0.
	if has {
		k = 1
	}
	if !known {
		return k, nil
	}
	if number != 0 && (number == first || number == second) {
		k += .25
	}
	return k * math.Sqrt(attributeEffect(will)), nil
}

// Get_Skill_Experience_by_Doing (mstd_character:4089) for the trading
// skill: no spellcasting, opposition, dungeon or combat factors apply.
func (s *simulation) marketExperience(ctx context.Context, id int, test, factor, days float64) error {
	const proc = "mstd_character: Get_Skill_Experience_by_Doing"
	if factor <= 0 {
		return nil
	}
	var acquire, special, exists bool
	var difficulty, experience, effective float64
	var class int
	err := s.db.QueryRowContext(ctx, `SELECT s.db_acquire_by_doing,coalesce(s.dn_difficulty,1),
 s.fi_special_ability_needed>0 AND NOT s.db_special_ability_only_for_spellcasting AND NOT EXISTS(SELECT 1 FROM trel_character_x_special_ability
 WHERE fi_character=c.id_character AND fi_special_ability=s.fi_special_ability_needed AND NOT db_momentarily_ineffective),
 x.fi_skill IS NOT NULL,coalesce(x.dd_experience_points,0),coalesce(x.dn_effective_skill_level,0),coalesce(c.fi_character_class,0)
 FROM tkey_character c JOIN tfix_skill s ON s.id_skill=?2 LEFT JOIN trel_character_x_skill x ON x.fi_character=c.id_character AND x.fi_skill=s.id_skill
 WHERE c.id_character=?1`, id, marketTrading).Scan(&acquire, &difficulty, &special, &exists, &experience, &effective, &class)
	if errors.Is(err, sql.ErrNoRows) {
		s.record(ctx, true, proc, fmt.Sprintf("Unknown character #%d given", id))
		return nil
	}
	if err != nil || special {
		return err
	}
	if !exists {
		if !acquire {
			return nil
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO trel_character_x_skill(fi_character,fi_skill) VALUES(?,?)`, id, marketTrading); err != nil {
			return err
		}
	} else if !acquire && experience < 100 {
		return nil
	}
	attributes, intelligence, exponent, err := s.marketAttributeFactor(ctx, id, marketTrading)
	if err != nil {
		return err
	}
	mental := 1.
	if intelligence < 1 {
		mental = intelligence * intelligence
	}
	curve := marketCurve(experience)
	gain := 2 * math.Sqrt(attributes) * marketVariation(.2, s.randomRoll()) * max(1, days) * mental * factor * test / max(curve, 1) / difficulty
	if exponent != 0 {
		gain *= math.Pow(attributeEffect(s.traitValue(ctx, id, 5)), exponent*.5)
	}
	var relation int
	var relationFactor float64
	err = s.db.QueryRowContext(ctx, `SELECT x.fi_skill_class_relation,f.dn_difficulty_factor FROM trel_skill_x_character_class x
 JOIN tfix_skill_class_relation_factor f ON f.id_skill_class_relation=x.fi_skill_class_relation WHERE x.fi_character_class=? AND x.fi_skill=?`, class, marketTrading).Scan(&relation, &relationFactor)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		gain /= 4
	case err != nil:
		return err
	default:
		gain /= relationFactor
		if relation == 2 {
			k, err := s.marketKarma(ctx, id, 2)
			if err != nil {
				return err
			}
			gain *= 1 + k*(max(math.Sqrt(curve), 1)-1)
		}
		// The wealth sign adds to the gain instead of multiplying it.
		k, err := s.marketKarma(ctx, id, 9)
		if err != nil {
			return err
		}
		gain += k * (2 - 1)
	}
	if gain <= 0 {
		s.record(ctx, true, proc, fmt.Sprintf("Invalid experience point gain of %g calculated", gain))
		return nil
	}
	variation := 1.
	if curve > 0 {
		variation = effective / curve
	}
	_, err = s.db.ExecContext(ctx, `UPDATE trel_character_x_skill SET dd_experience_points=?,dn_effective_skill_level=? WHERE fi_character=? AND fi_skill=?`,
		experience+gain, float64(float32(variation*marketCurve(experience+gain))), id, marketTrading)
	return err
}

// Get_Skill_Experience_by_Doing_Group via _GOL (mstd_game_object_list:1721).
func (s *simulation) marketGroupExperience(ctx context.Context, group int, test, factor, days float64) error {
	people, err := s.restMembers(ctx, executor{kind: restGroup, id: group})
	if err != nil {
		return err
	}
	size := 0
	for _, p := range people {
		size += p.amount
	}
	for _, p := range people {
		if p.kind == restCharacter {
			if err := s.marketExperience(ctx, p.id, test, factor/float64(size), days); err != nil {
				return err
			}
		}
	}
	return nil
}

// Report_Round (mstd_report:372). VBA Round raises error 5 for negative
// digits, which Report_Round_Err turns into 0 (#104).
func (s *simulation) marketReportRound(ctx context.Context, n, digits float64) float64 {
	if n == 0 {
		return 0
	}
	digits = max(digits, 0)
	order := math.Floor(math.Log10(math.Abs(n))) + 1
	whole := math.Floor(digits)
	l2, l5 := math.Log10(2), math.Log10(5)
	switch f := digits - whole; {
	case f < l2/2:
		digits = whole
	case f < (l2+l5)/2:
		digits = whole + l2
	case f < l5+(1-l5)/2:
		digits = whole + l5
	default:
		digits = whole + 1
	}
	places := math.RoundToEven(digits - order)
	if places < 0 {
		s.record(ctx, true, "mstd_report: Report_Round", "Invalid procedure call or argument")
		return 0
	}
	scale := math.Pow(10, places)
	result := math.RoundToEven(math.Abs(n)*scale) / scale
	result = max(result, math.Pow(10, order-1))
	return math.Copysign(math.RoundToEven(result*1e12)/1e12, n)
}

// Get_Text without adding it to the report.
func (s *simulation) marketGetText(ctx context.Context, id int) (string, string) {
	var en, de string
	err := s.db.QueryRowContext(ctx, `UPDATE tkey_text SET dl_times_used=dl_times_used+1 WHERE id_text=? RETURNING coalesce(dm_text,''),coalesce(dm_text_german,'')`, id).Scan(&en, &de)
	if err != nil {
		s.record(ctx, true, "mstd_string_and_text: Get_Text", fmt.Sprintf("Unknown text #%d", id))
	}
	return en, de
}

// myr_MARKet_prices (morg_player_order_code:6107-6196) and Market_Prices
// (msim_character_actions_examine:1934-2010).
func (s *simulation) marketPrices(ctx context.Context, o executionOrder, r orderResult, people []restMember, _ []argument) (orderResult, error) {
	if err := s.marketPreflight(ctx, r, people); err != nil {
		return r, err
	}
	start := gobTimeLeft(people)
	days := start
	n, err := s.marketNames(ctx, r.actor, people)
	if err != nil {
		return r, err
	}
	place, err := s.marketPlace(ctx, r.actor, marketTown)
	if err != nil {
		return r, err
	}
	if ok, err := s.marketEnsure(ctx, o, &r, people, n, place, nil, [2]string{}, false, false); err != nil || !ok {
		return r, err
	}
	r.status = 5
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return r, err
	}
	if err := s.orderText(ctx, o, &r, 8926+int(s.random.Float64()*2), []any{date, n.en, place.en}, []any{datum, n.de, place.de}); err != nil {
		return r, err
	}
	// Eff_Skill_Level_GOB(gob_main, gci_SKILL_TRADING, True).
	skill, err := s.marketGroupSkill(ctx, people, marketTrading, false)
	if err != nil {
		return r, err
	}
	exactness := skill * .5
	if !n.group {
		bonus, err := s.marketExactness(ctx, r.actor.id)
		if err != nil {
			return r, err
		}
		exactness += bonus
	}
	if place.kind != marketTown {
		if err := s.orderText(ctx, o, &r, 8930+int(s.random.Float64()*2), nil, nil); err != nil {
			return r, err
		}
		days -= 15. / 1440
	} else {
		days -= 2. / 24 * marketVariation(.3, s.random.Float64())
		size := 0
		for _, p := range people {
			size += p.amount
		}
		display := min(1, max(0, 2./3*marketVariation(.5, s.random.Float64())*math.Sqrt(float64(size))*max(.75, skill)))
		en, de, found, err := s.marketTable(ctx, place.id, display, 1+1/max(1, skill*skill), 1+exactness)
		if err != nil {
			return r, err
		}
		id := 8934
		if found {
			id, r.status = 8932, 7
			if display < 1 {
				r.status = 6
			}
		}
		if err := s.orderText(ctx, o, &r, id+int(s.random.Float64()*2), nil, nil); err != nil {
			return r, err
		}
		if found {
			if err := s.actionFeedback(ctx, o, &r, en, de); err != nil {
				return r, err
			}
		}
	}
	return r, s.reduceTime(ctx, people, start-days, start, r.status)
}

// Character_Report_Exactness_Bonus (mstd_character:8655) keeps only the
// mathematics level (#94).
func (s *simulation) marketExactness(ctx context.Context, id int) (float64, error) {
	mathematics, level, err := s.marketSkill(ctx, id, marketMathematics)
	if err != nil {
		return 0, err
	}
	var found bool
	var civilization, people int
	err = s.db.QueryRowContext(ctx, `SELECT p.id_people IS NOT NULL,coalesce(p.fi_civilization,0),coalesce(p.id_people,0) FROM tkey_character c
 LEFT JOIN tkey_people p ON p.id_people=c.fi_people WHERE c.id_character=?`, id).Scan(&found, &civilization, &people)
	if err != nil {
		return 0, err
	}
	if !found {
		s.record(ctx, true, "mstd_character: Character_Report_Exactness_Bonus", fmt.Sprintf("People not found for character #%d", id))
		return 0, nil
	}
	bonus := mathematics
	if (civilization == 2 || people == 0) && mathematics <= 0 && level <= 0 {
		bonus--
	}
	return bonus, nil
}

// Levels_as_Standard_Text with gci_TEXT_LEVELS_BAD_TO_GOOD, 0 to 2, 5 texts.
func marketLevel(level float64) (string, string) {
	level = min(2, max(0, level))
	i := min(5, max(1, int(float32(level/2)*5)+1))
	return []string{"quite bad", "bad", "medium", "good", "quite good"}[i-1], []string{"sehr schlecht", "schlecht", "mittelmäßig", "gut", "sehr gut"}[i-1]
}

func marketFormatTable(header []string, rows [][]string) string {
	width := make([]int, len(header))
	for _, row := range append([][]string{header}, rows...) {
		for i, c := range row {
			width[i] = max(width[i], len([]rune(c)))
		}
	}
	var b strings.Builder
	for _, row := range append([][]string{header}, rows...) {
		for i, c := range row {
			if i > 0 {
				b.WriteString(" | ")
			}
			b.WriteString(c + strings.Repeat(" ", width[i]-len([]rune(c))))
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// Habitation_Print_Market_Prices (mstd_habitation:436). Both languages use
// one set of random draws, so the two tables list the same goods.
func (s *simulation) marketTable(ctx context.Context, town int, display, variation, exactness float64) (string, string, bool, error) {
	var en, de []string
	var fairEn, fairDe string
	var frequency float64
	var levels [5]float64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(i.ds_item_name,''),coalesce(nullif(i.ds_item_name_german,''),i.ds_item_name,''),coalesce(m.dn_fair_annual_frequency,0),
 coalesce(m.dn_arms,0),coalesce(m.dn_food,0),coalesce(m.dn_manufactured_goods,0),coalesce(m.dn_raw_materials,0),coalesce(m.dn_luxury_goods,0)
 FROM tkey_market m LEFT JOIN tkey_item i ON i.id_item=m.fi_fair_good WHERE m.fi_habitation=?`, town).Scan(&fairEn, &fairDe, &frequency, &levels[0], &levels[1], &levels[2], &levels[3], &levels[4])
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	rowEn := []string{fairEn, formatNumber(frequency, false)}
	rowDe := []string{fairDe, formatNumber(frequency, true)}
	for _, v := range levels {
		e, d := marketLevel(marketVariation(variation, s.random.Float64()) * v)
		rowEn, rowDe = append(rowEn, e), append(rowDe, d)
	}
	introEn, introDe := s.marketGetText(ctx, 2049+int(s.random.Float64()*2))
	en = append(en, introEn, marketFormatTable([]string{"Fair Good", "Fair Annual Frequency", "Arms", "Food", "Manufactured Goods", "Raw Materials", "Luxury Goods"}, [][]string{rowEn}))
	de = append(de, introDe, marketFormatTable([]string{"Jahresmarktgut", "Jahresmarkthäufigkeit", "Waffen", "Nahrung", "Gebrauchsgüter", "Rohmaterialien", "Luxusgüter"}, [][]string{rowDe}))
	var seeds [4]float64 // Random_Integer(Rnd,1,1000): amount, sale, buy, selection
	for i := range seeds {
		seeds[i] = math.Floor(1000*s.random.Float64() + 1)
	}
	sinRnd := func(x float64) float64 { return math.Sin(x)/2 + .5 }
	rows, err := s.db.QueryContext(ctx, `SELECT i.id_item,coalesce(i.ds_item_name,''),coalesce(nullif(i.ds_item_name_german,''),i.ds_item_name,''),
 coalesce(x.dd_amount_stored,0),coalesce(x.dd_sale_price,0),coalesce(x.dd_buy_price,0) FROM trel_market_x_item x JOIN tkey_item i ON i.id_item=x.fi_item
 WHERE x.fi_market=? ORDER BY i.id_item`, town)
	if err != nil {
		return "", "", false, err
	}
	var pricesEn, pricesDe [][]string
	for rows.Next() {
		var id int
		var nameEn, nameDe string
		var stored, sale, buy float64
		if err := rows.Scan(&id, &nameEn, &nameDe, &stored, &sale, &buy); err != nil {
			rows.Close()
			return "", "", false, err
		}
		if sinRnd(float64(id)*seeds[3]) >= display && id != 2 {
			continue
		}
		var values []string
		for i, v := range []float64{max(stored, 0), sale, buy} {
			values = append(values, formatNumber(s.marketReportRound(ctx, marketVariation(variation, sinRnd(float64(id)*seeds[i]))*v, exactness), false))
		}
		pricesEn = append(pricesEn, append([]string{fmt.Sprintf("%s (#%d)", nameEn, id)}, values...))
		german := []string{fmt.Sprintf("%s (Nr. %d)", nameDe, id)}
		for _, v := range values {
			german = append(german, strings.Replace(v, ".", ",", 1))
		}
		pricesDe = append(pricesDe, german)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", "", false, err
	}
	if len(pricesEn) > 0 {
		introEn, introDe := s.marketGetText(ctx, 2051+int(s.random.Float64()*2))
		en = append(en, introEn, marketFormatTable([]string{"Item", "Available Amount", "Selling Price", "Buying Price"}, pricesEn))
		de = append(de, introDe, marketFormatTable([]string{"Gegenstand", "Verfügbare Menge", "Verkaufspreis", "Kaufspreis"}, pricesDe))
	}
	return strings.Join(en, "\n"), strings.Join(de, "\n"), true, nil
}
