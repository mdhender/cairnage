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
	"strconv"
	"strings"
)

func init() {
	playerActions["FOR"] = playerAction{routine: "myr_FORage", kinds: []int{restGroup, restCharacter}, maxParams: 4, params: forageParams, run: (*simulation).forageAction}
}

// myr_FORage compile code (morg_player_order_code:4962–4966).
func forageParams(args []argument) bool {
	return len(args) <= 4 && checkNumber(args, 0, true, true, false) && checkBool(args, 1, true) && checkBool(args, 2, true) && checkBool(args, 3, true)
}

// forageRun carries Forage's working state.
type forageRun struct {
	o                 executionOrder
	r                 *orderResult
	people            []restMember
	group             bool
	id                int
	size              int
	days              float64
	en, de            string // txt_name
	pronounEn         string // txt_personal_pronoun
	pronounDe         string
	theyEn, theyDe    string // txt_personal_pronoun2
	reportEn          string // txt_report
	reportDe          string
	dateEn, dateDe    string
	world, x, y, town int
	building, dungeon int
}

func (f *forageRun) add(en, de string) {
	f.reportEn, f.reportDe = forageJoin(f.reportEn, en), forageJoin(f.reportDe, de)
}

// myr_FORage (morg_player_order_code:4931–5030). Preparation_Days_Over has
// no threshold; Forage zeroes d_days unless it returns a user error, so the
// wrapper charges the requested days, or nothing.
func (s *simulation) forageAction(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	current := gobTimeLeft(people)
	over, days, spent := preparationOver(&r, optionalFloat(args, 1, 1), 0)
	if !over {
		r.status = 4
		return r, s.reduceTime(ctx, people, spent-days, current, 4)
	}
	var urgent bool
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(db_default_urgency),0) FROM tdta_order_to_be_executed WHERE id_order_to_be_executed=?`, o.id).Scan(&urgent); err != nil {
		return r, err
	}
	urgent = optionalBool(args, 2, urgent)
	fields := optionalBool(args, 3, false)
	legal := optionalBool(args, 4, false)
	f := &forageRun{o: o, r: &r, people: people, group: r.actor.kind == restGroup, id: r.actor.id, days: days}
	status, err := s.forage(ctx, f, urgent, fields, legal)
	if err != nil {
		return r, err
	}
	r.status = status
	return r, s.reduceTime(ctx, people, spent-f.days, current, status)
}

// Location_Of_Until(forager, habitation, area, building, dungeon).
func (s *simulation) forageLocation(ctx context.Context, f *forageRun) error {
	var group int
	var err error
	if f.group {
		group = f.id
	} else {
		err = s.db.QueryRowContext(ctx, `SELECT fi_soul_in_group,fi_soul_in_habitation,fi_soul_in_building,fi_soul_in_dungeon,
 iif(db_separated_soul,fi_soul_map,fi_body_map),iif(db_separated_soul,fi_soul_x_coord,fi_body_x_coord),iif(db_separated_soul,fi_soul_y_coord,fi_body_y_coord)
 FROM tkey_character WHERE id_character=?`, f.id).Scan(&group, &f.town, &f.building, &f.dungeon, &f.world, &f.x, &f.y)
		if err != nil {
			return err
		}
	}
	seen := map[int]bool{}
	for group > 0 && !seen[group] {
		seen[group] = true
		err = s.db.QueryRowContext(ctx, `SELECT fi_parent_group,fi_habitation,fi_building,fi_dungeon,fi_map,fi_x_coord,fi_y_coord FROM tkey_group WHERE id_group=?`, group).
			Scan(&group, &f.town, &f.building, &f.dungeon, &f.world, &f.x, &f.y)
		if err != nil {
			return err
		}
	}
	return nil
}

// Forage (msim_character_actions:376–860), hunting on land.
func (s *simulation) forage(ctx context.Context, f *forageRun, urgent, fields, legal bool) (int, error) {
	o, r := f.o, f.r
	reject := func(en, de string) (int, error) {
		return 2, s.actionFeedback(ctx, o, r, en, de)
	}
	if err := s.forageLocation(ctx, f); err != nil {
		return 0, err
	}
	area := f.town == 0 && f.building == 0 && f.dungeon == 0
	var water bool
	if area {
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(t.fi_terrain_type_category,0)<>1 FROM tkey_area a LEFT JOIN tfix_terrain_type t ON t.id_terrain_type=a.fi_terrain_type
 WHERE a.fi_map=? AND a.id_x_coord=? AND a.id_y_coord=?`, f.world, f.x, f.y).Scan(&water)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
	}
	// Can_Breathe_Underwater and the navigation branch are not ported.
	if water {
		return reject("FOR cannot yet forage on water.", "FOR kann noch nicht auf dem Wasser nach Nahrung suchen.")
	}
	for _, p := range f.people {
		if p.kind == restSoldier {
			// Soldier_Unit_Eff_Skill_Level is not ported.
			return reject("FOR cannot yet forage with soldier units.", "FOR kann noch nicht mit Soldateneinheiten nach Nahrung suchen.")
		}
	}
	f.size = 0
	for _, p := range f.people {
		f.size += p.amount
	}
	var err error
	if f.dateEn, f.dateDe, err = s.restDate(ctx); err != nil {
		return 0, err
	}
	if f.group {
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(ds_group_name,''),coalesce(nullif(ds_group_name_german,''),ds_group_name,'') FROM tkey_group WHERE id_group=?`, f.id).Scan(&f.en, &f.de)
		if err != nil {
			return 0, err
		}
		f.pronounEn, f.pronounDe, f.theyEn, f.theyDe = "the group", "man", "they", "sie"
	} else {
		var sex int
		if err := s.db.QueryRowContext(ctx, `SELECT fi_sex FROM tkey_character WHERE id_character=?`, f.id).Scan(&sex); err != nil {
			return 0, err
		}
		f.en, f.de = f.people[0].en, f.people[0].de
		f.pronounEn, f.pronounDe = foragePronoun(sex)
		f.theyEn, f.theyDe = f.pronounEn, f.pronounDe
	}
	ok, err := s.forageEnsure(ctx, f, area)
	if err != nil || !ok {
		return 2, err
	}
	if f.x == 0 || f.y == 0 {
		s.record(ctx, true, "msim_character_actions: Forage", fmt.Sprintf("Game object #%d is at location (%d,%d)", f.id, f.x, f.y))
		return 1, nil
	}
	var terrain, region, zone int
	var fertility, weather, timber float64
	var terrainEn, terrainDe string
	var wilderness bool
	err = s.db.QueryRowContext(ctx, `SELECT a.fi_terrain_type,a.fi_region,a.dn_fertility,a.dn_harvest_weather,a.fi_climate_zone,a.dd_timber,
 coalesce(t.ds_terrain_type_name,''),coalesce(t.ds_terrain_type_name_german,''),coalesce((SELECT db_wilderness FROM tkey_region WHERE id_region=a.fi_region),0)
 FROM tkey_area a JOIN tfix_terrain_type t ON t.id_terrain_type=a.fi_terrain_type WHERE a.fi_map=? AND a.id_x_coord=? AND a.id_y_coord=?`, f.world, f.x, f.y).
		Scan(&terrain, &region, &fertility, &weather, &zone, &timber, &terrainEn, &terrainDe, &wilderness)
	if err != nil {
		return 0, err
	}
	p := &supplyPerson{simulation: s, id: f.people[0].id, freshness: f.people[0].fresh}
	p.loc.world = f.world
	season, err := p.seasonData(ctx)
	if err != nil {
		return 0, err
	}
	var growth float64
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(dn_growth_factor),0) FROM trel_climate_zone_x_season WHERE fi_season=? AND fi_climate_zone=?`, season.season, zone).Scan(&growth); err != nil {
		return 0, err
	}
	if growth < 1 {
		growth *= growth // cd_FORAGE_GROWTH_FACTOR_WINTER_EXPONENT
	}
	var estates, towns, bases float64
	err = s.db.QueryRowContext(ctx, `SELECT (SELECT total(dn_size) FROM tkey_estate WHERE fi_map=?1 AND fi_x_coord=?2 AND fi_y_coord=?3),
 (SELECT total(dn_size) FROM tkey_habitation WHERE fi_map=?1 AND fi_x_coord=?2 AND fi_y_coord=?3),
 (SELECT total(dd_food_base) FROM tkey_estate WHERE fi_map=?1 AND fi_x_coord=?2 AND fi_y_coord=?3)`, f.world, f.x, f.y).Scan(&estates, &towns, &bases)
	if err != nil {
		return 0, err
	}
	estates, towns = math.RoundToEven(estates*1e6)/1e6, math.RoundToEven(towns*1e6)/1e6
	if math.RoundToEven((estates+towns)*1e4)/1e4 > 1 {
		s.record(ctx, true, "msim_character_actions: Forage", "Sum of area of estates and habitations exceeds 100%; using normalized value for the Forage routine")
		estates /= estates + towns
		towns /= estates + towns // uses the normalized estate share (#124)
	}
	if towns > .8*(.9+.2*s.randomRoll()) {
		return 2, s.orderText(ctx, o, r, 829, []any{f.en}, []any{f.de})
	}
	var ability, encumbrance, hindrance float64
	if f.group {
		if float64(f.size) > 100*(.9+.2*s.random.Float64()) {
			return 2, s.orderText(ctx, o, r, 807, []any{f.en, f.dateEn}, []any{f.de, f.dateDe})
		}
	} else {
		var travel int
		if err := s.db.QueryRowContext(ctx, `SELECT fi_travel_equipment FROM tkey_character WHERE id_character=?`, f.id).Scan(&travel); err != nil {
			return 0, err
		}
		if encumbrance, err = s.forageEncumbrance(ctx, f.id, travel); err != nil {
			return 0, err
		}
		if hindrance, err = s.forageHindrance(ctx, f.id, travel); err != nil {
			return 0, err
		}
		if ability, err = s.forageAbleness(ctx, f.id, false, false, false); err != nil {
			return 0, err
		}
	}
	if fields {
		large := estates > .2*(.8+.4*s.random.Float64())
		rich := bases > 100*(.5+s.randomRoll())
		if large && rich {
			// The illegal fields branch needs Forage_Create_Warrant.
			return reject("FOR cannot yet take food from other people's fields.", "FOR kann noch keine Nahrung von fremden Feldern nehmen.")
		}
		en, de := s.forageText(ctx, s.forageSelect(898, 2), nil, nil)
		f.add(en, de)
	}
	game := math.Pow(timber+.5, .75)
	if wilderness {
		game *= 1.5
	} else if legal {
		game *= .75
	}
	var skill float64
	if f.group {
		total := 0.
		for _, m := range f.people {
			v, rejected, err := s.forageMemberSkill(ctx, m)
			if err != nil {
				return 0, err
			}
			if rejected {
				return reject("FOR cannot yet use magic foraging utensils.", "FOR kann noch keine magischen Hilfsmittel zum Nahrungssuchen verwenden.")
			}
			total += v
		}
		if f.size > 0 {
			skill = total / float64(f.size)
		}
	} else {
		level, err := s.forageSkillLevel(ctx, f.id, 13)
		if err != nil {
			return 0, err
		}
		utensils, rejected, err := s.forageUtensils(ctx, p, 13, 0)
		if err != nil {
			return 0, err
		}
		if rejected {
			return reject("FOR cannot yet use magic foraging utensils.", "FOR kann noch keine magischen Hilfsmittel zum Nahrungssuchen verwenden.")
		}
		skill = float64(float32(ability * encumbrance * hindrance * level * utensils))
	}
	var verbEn, verbDe string
	var danger float64
	legality := 0
	if wilderness {
		verbEn, verbDe = "to hunting in the wilderness", "in der Wildnis jagen zu gehen"
		if alone := s.random.Float64() < .5; f.size == 1 && alone {
			verbEn, verbDe = verbEn+", especially alone", verbDe+", besonders alleine"
		}
		danger = 1
		if float64(f.size) <= 5*(.5+s.randomRoll()) {
			danger = 2
		}
		danger /= max(skill, .5)
	} else {
		if float64(f.size) <= 5*(.5+s.randomRoll()) {
			danger = 1 / max(skill, .5)
		}
		if estates > .2 {
			verbEn, verbDe = "to go hunting in the local ruler's hunting grounds", "in des örtlichen Herrscher's Jagdrevieren jagen zu gehen"
			if !legal {
				legality = 1
			}
		} else {
			verbEn, verbDe = "to go hunting here", "hier zu jagen"
		}
	}
	willing := 0
	for _, m := range f.people {
		morality := s.random.Float64() < .1
		loyalty := s.random.Float64() < .1
		agreed, en, de, err := s.forageLoyalty(ctx, forageCheck{id: m.id, danger: danger, legality: legality, wealth: .75, urgent: urgent,
			verbEn: verbEn, verbDe: verbDe, keepMorality: !morality, keepLoyalty: !loyalty})
		if err != nil {
			return 0, err
		}
		if agreed {
			willing += m.amount
		} else {
			f.add(en, de)
		}
	}
	if float64(willing) < float64(f.size)/2 {
		return 5, s.forageDone(ctx, f, 0)
	}
	f.size = willing
	chance := (math.Atan((skill-.8+1)*math.Tan(1.4*math.Pi)) + math.Pi/2) / math.Pi // Unopposed_Skill_Test_Prob
	var success bool
	if f.group {
		success = s.randomRoll() < chance
	} else {
		success = p.luck(ctx, false) < chance
	}
	food := 0.
	if success {
		food = fertility * growth * game * skill * f.days * 3 * float64(f.size)
		var d float64
		if f.group {
			d = (s.random.Float64() + s.random.Float64()) / 2 // Bell_Rnd(0.5, 2)
		} else {
			d = p.luck(ctx, true)
		}
		food = math.RoundToEven(food*((3-1./3)*math.Pow(d, 3)+1./3)*100) / 100
	}
	if food <= 0 {
		en, de := s.forageText(ctx, s.forageSelectOf(832, 826), []any{f.en, terrainEn, f.theyEn}, []any{f.de, terrainDe, f.theyDe, f.size})
		f.add(en, de)
		return 5, s.forageDone(ctx, f, 0)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE tkey_area SET dn_fertility=dn_fertility-? WHERE fi_map=? AND id_x_coord=? AND id_y_coord=?`, food/5000, f.world, f.x, f.y); err != nil {
		return 0, err
	}
	test := float64(float32(1 / (fertility * growth * game)))
	if f.group {
		for _, m := range f.people {
			if m.kind == restCharacter {
				if err := s.forageExperience(ctx, m.id, 13, test, 1/float64(f.size)); err != nil {
					return 0, err
				}
			}
		}
	} else if err := s.forageExperience(ctx, f.id, 13, test, 1); err != nil {
		return 0, err
	}
	daysEn, daysDe := forageDuration(f.days)
	amountEn, amountDe := forageAmount(food)
	ratio := food / (f.days * float64(f.size))
	status := 6
	if ratio <= .2*(.75+.5*s.random.Float64()) {
		status = 5
	} else if ratio > .9+.2*s.random.Float64() {
		status = 7
	}
	switch status {
	case 7, 6:
		en, de := s.forageSuccessText(ctx, f, terrain, food < 2, daysEn, daysDe, amountEn, amountDe)
		f.add(en, de)
		if status == 6 {
			f.reportEn = strings.ReplaceAll(f.reportEn, "successful", "almost succesful")
			f.reportDe = strings.ReplaceAll(f.reportDe, "erfolgreich", "nahezu erfolgreich")
			en, de = s.forageText(ctx, s.forageSelect(827, 2), nil, nil)
			f.add(en, de)
			if wrong := s.random.Float64() < .5; wrong && growth <= .6 {
				en, de = s.forageText(ctx, 831, nil, nil)
				f.add(en, de)
			}
		}
	}
	// Select Case Forage compares the status with the threshold 0.2, so an
	// unsuccessful hunt adds no text 822 (#124).
	return status, s.forageDone(ctx, f, food)
}

// Forage_Done: food goes to the forager, then the collected report.
func (s *simulation) forageDone(ctx context.Context, f *forageRun, food float64) error {
	if food > 0 {
		if f.group {
			p := &supplyPerson{simulation: s}
			if err := p.giveFood(ctx, "group", f.id, food, 1); err != nil {
				return err
			}
		} else if err := s.forageGiveCharacter(ctx, f.id, 2, food); err != nil {
			return err
		}
	}
	f.days = 0
	if f.reportEn == "" && f.reportDe == "" {
		return nil
	}
	return s.actionFeedback(ctx, f.o, f.r, f.reportEn, f.reportDe)
}

// Add_Character_Possession_List keeps the condition of an existing row.
func (s *simulation) forageGiveCharacter(ctx context.Context, id, item int, amount float64) error {
	var whole int
	var fraction float64
	err := s.db.QueryRowContext(ctx, `SELECT dl_amount,dn_fraction FROM trel_character_x_item WHERE fi_character=? AND fi_item=?`, id, item).Scan(&whole, &fraction)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(?,?,0)`, id, item); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	whole, fraction = transferChange(whole, fraction, amount)
	_, err = s.db.ExecContext(ctx, `UPDATE trel_character_x_item SET dl_amount=?,dn_fraction=? WHERE fi_character=? AND fi_item=?`, whole, fraction, id, item)
	return err
}

// Eff_Skill_Level(member, foraging) with all defaults, for Eff_Skill_Level_GOL.
func (s *simulation) forageMemberSkill(ctx context.Context, m restMember) (float64, bool, error) {
	var equipment, group int
	if err := s.db.QueryRowContext(ctx, `SELECT fi_current_equipment,fi_soul_in_group FROM tkey_character WHERE id_character=?`, m.id).Scan(&equipment, &group); err != nil {
		return 0, false, err
	}
	ability, err := s.forageAbleness(ctx, m.id, false, true)
	if err != nil {
		return 0, false, err
	}
	encumbrance, err := s.forageEncumbrance(ctx, m.id, equipment)
	if err != nil {
		return 0, false, err
	}
	hindrance, err := s.forageHindrance(ctx, m.id, equipment)
	if err != nil {
		return 0, false, err
	}
	level, err := s.forageSkillLevel(ctx, m.id, 13)
	if err != nil {
		return 0, false, err
	}
	p := &supplyPerson{simulation: s, id: m.id}
	utensils, rejected, err := s.forageUtensils(ctx, p, 13, group)
	if err != nil || rejected {
		return 0, rejected, err
	}
	return float64(float32(ability * encumbrance * hindrance * level * utensils)), false, nil
}

// Ensure_Correct_Action_Parameters for Forage: no target, an area as the
// location, minimum ableness 0.1 and age 10. Group flag checks never fail
// (#40) and Check_Constellation_Of_Spheres exits without a target.
func (s *simulation) forageEnsure(ctx context.Context, f *forageRun, area bool) (bool, error) {
	o, r := f.o, f.r
	failed := false
	fail := func(id int, en, de []any) error {
		if !failed {
			date, datum, err := s.restDate(ctx)
			if err != nil {
				return err
			}
			lead := s.fillTemplate(ctx, "<#1> was foraging", false, []any{f.en})
			leitung := s.fillTemplate(ctx, "<#1> nach Nahrung suchen sollte", true, []any{f.de})
			if err := s.orderText(ctx, o, r, 90, []any{date, lead}, []any{datum, leitung}); err != nil {
				return err
			}
			failed = true
		}
		return s.orderText(ctx, o, r, id, en, de)
	}
	if !area {
		return false, fail(2209, []any{"the location"}, []any{"der Ort"})
	}
	if err := s.restLink(ctx, o, r, true); err != nil {
		return false, err
	}
	if f.days <= 0 {
		if err := fail(s.forageSelectOf(1927, 1930, 1931), nil, nil); err != nil {
			return false, err
		}
	}
	if f.group && f.size == 0 {
		if err := fail(2211, []any{f.en}, []any{f.de}); err != nil {
			return false, err
		}
	}
	oldEnough, able := false, false
	for _, p := range f.people {
		if p.kind != restCharacter {
			continue
		}
		age, err := s.forageAge(ctx, p.id)
		if err != nil {
			return false, err
		}
		ability, err := s.forageAbleness(ctx, p.id, true, true)
		if err != nil {
			return false, err
		}
		oldEnough = oldEnough || age >= 10
		able = able || ability >= .1
	}
	if !oldEnough {
		if err := fail(8187, []any{f.en}, []any{f.de}); err != nil {
			return false, err
		}
	}
	if !able {
		if err := fail(8185, []any{f.en}, []any{f.de}); err != nil {
			return false, err
		}
	}
	if !f.group {
		p := f.people[0]
		var imprisoned bool
		if err := s.db.QueryRowContext(ctx, `SELECT db_imprisoned FROM tkey_character WHERE id_character=?`, p.id).Scan(&imprisoned); err != nil {
			return false, err
		}
		// Check_All_Parameters keeps only the last failing status text.
		text := 0
		for _, c := range []struct {
			bad bool
			id  int
		}{{imprisoned, 8190}, {p.hospital, 8204}, {p.dead, 8182}, {p.slave, 8197}} {
			if c.bad {
				text = c.id
			}
		}
		if text > 0 {
			if err := fail(text, []any{f.en}, []any{f.de}); err != nil {
				return false, err
			}
		}
	}
	return !failed, nil
}

// Random_Select(Rnd, ids...).
func (s *simulation) forageSelectOf(ids ...int) int {
	return ids[int(s.random.Float64()*float64(len(ids)))]
}

// Forage_Success_Report_Text (msim_character_actions:860).
func (s *simulation) forageSuccessText(ctx context.Context, f *forageRun, terrain int, small bool, daysEn, daysDe, amountEn, amountDe string) (string, string) {
	name, days, amount, date := [2]string{f.en, f.de}, [2]string{daysEn, daysDe}, [2]string{amountEn, amountDe}, [2]string{f.dateEn, f.dateDe}
	var id int
	var order [][2]string
	switch {
	case terrain == 2:
		id = 810
		if !small {
			id = s.forageSelectOf(810, 811)
		}
		order = [][2]string{days, name, amount, date}
	case slices.Contains([]int{3, 14, 15, 25, 28}, terrain):
		if small {
			id = s.forageSelectOf(812, 814)
		} else {
			id = s.forageSelectOf(812, 813, 814)
		}
		order = [][2]string{name, days, amount, date}
	case terrain == 4:
		id, order = 815, [][2]string{name, amount, days, date}
	case terrain == 5 || terrain == 11:
		id, order = 816, [][2]string{name, amount, date, days}
	case terrain == 6 || terrain == 26:
		id, order = 817, [][2]string{name, amount, date, days}
	case terrain == 7 || terrain == 27:
		id, order = 818, [][2]string{name, days, amount, date}
	case terrain == 8:
		id, order = 819, [][2]string{name, amount, date, days}
	case terrain == 9:
		id, order = 820, [][2]string{name, days, date, amount}
	case terrain == 10:
		id, order = 821, [][2]string{name, days, amount, date}
	default:
		id, order = 825, [][2]string{name, amount, days, date}
	}
	var en, de []any
	for _, v := range order {
		en, de = append(en, v[0]), append(de, v[1])
	}
	return s.forageText(ctx, id, en, de)
}

// Minutes_To_Time_Description, simplified to days or hours.
func forageDuration(days float64) (string, string) {
	if days >= 1 {
		if days == 1 {
			return "one day", "einen Tag"
		}
		n := strconv.FormatFloat(math.RoundToEven(days*100)/100, 'f', -1, 64)
		return n + " days", strings.Replace(n, ".", ",", 1) + " Tage"
	}
	hours := math.RoundToEven(days * 24)
	if hours <= 1 {
		return "one hour", "eine Stunde"
	}
	n := strconv.FormatFloat(hours, 'f', -1, 64)
	return n + " hours", n + " Stunden"
}

// Report_Round(x, 3) for whole digits. A negative digit count makes VBA's
// Round raise an error, and the handler returns zero (#124).
func forageReportRound(x float64) float64 {
	if x == 0 {
		return 0
	}
	order := math.Floor(math.Log10(math.Abs(x))) + 1
	digits := 3 - order
	if digits < 0 {
		return 0
	}
	scale := math.Pow(10, digits)
	result := math.RoundToEven(math.Abs(x)*scale) / scale
	return max(result, math.Pow(10, order-1))
}

// Forage_Food_Amount_Report_Text (msim_character_actions:832).
func forageAmount(food float64) (string, string) {
	var en, de string
	switch math.RoundToEven((food - math.Floor(food)) * 10) {
	case 1, 9:
		en, de = "approximately ", "ungefähr "
	case 2, 3, 4:
		en, de = "little more than ", "etwas mehr als "
	case 5, 6, 7, 8:
		en, de = "nearly ", "fast "
	}
	n := math.RoundToEven(forageReportRound(food))
	switch {
	case n <= 0:
		return "not even one day", "nicht mal einen Tag"
	case n == 1:
		return en + "one day", de + "einen Tag"
	}
	v := strconv.FormatFloat(n, 'f', -1, 64)
	return en + v + " days", de + v + " Tage"
}
