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
	n.heEn, n.heDe = personalPronoun(n.gender)
	switch n.gender {
	case 1:
		n.hisEn, n.hisDe = "her", "ihre"
	case 2:
		n.hisEn, n.hisDe = "his", "seine"
	default:
		n.hisEn, n.hisDe = "its", "seine"
	}
	return n, nil
}

type marketPlace struct {
	kind, id, x, y int
	en, de         string
}

// Location_Of_Until (mstd_game_object:1039) from an executor. Climbing
// past an area ends at its map, which no caller accepts, so the area
// counts as a stop for the names in the user-error texts.
func (s *simulation) marketPlace(ctx context.Context, a executor, stops ...int) (marketPlace, error) {
	g, err := s.locationOfUntil(ctx, gameObject{kind: a.kind, id: a.id}, append(stops, gobArea)...)
	if err != nil || g.kind == gobNone || g.kind == gobMap || g.kind == gobPlane {
		return marketPlace{}, err
	}
	p := marketPlace{kind: g.kind, id: g.id, x: g.id2, y: g.id3}
	return p, s.marketPlaceName(ctx, &p)
}

func (s *simulation) marketPlaceName(ctx context.Context, p *marketPlace) error {
	query := ""
	switch p.kind {
	case gobHabitation:
		query = `SELECT coalesce(ds_habitation_name,''),coalesce(ds_habitation_name,'') FROM tkey_habitation WHERE id_habitation=?`
	case gobBuilding:
		query = `SELECT coalesce(ds_building_name,''),coalesce(nullif(ds_building_name_german,''),ds_building_name,'') FROM tkey_building WHERE id_building=?`
	case gobDungeon:
		query = `SELECT coalesce(ds_dungeon_name,''),coalesce(nullif(ds_dungeon_name_german,''),ds_dungeon_name,'') FROM tkey_dungeon WHERE id_dungeon=?`
	case gobArea:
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
	en, de, err := s.leadingSentence(ctx, o, gameObject{kind: place.kind}, [2]string{n.en, n.de}, [2]string{"something", "etwas"}, [2]string{place.en, place.de}, desc)
	if err != nil {
		return false, err
	}
	if err := s.orderText(ctx, o, r, 90, en, de); err != nil {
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

// Eff_Skill_Level (mstd_character:2113) for skills that ignore physical
// handicaps: Current_Ableness ignoring physical immaturity, Skill_Level and
// Skill_Utensil_Factor. It also returns Skill_Level.
func (s *simulation) marketSkill(ctx context.Context, id, skill int) (effective, level float64, err error) {
	var ignore bool
	err = s.db.QueryRowContext(ctx, `SELECT s.db_ignore_physical_handicap FROM tkey_character c JOIN tfix_skill s ON s.id_skill=?2 WHERE c.id_character=?1`, id, skill).Scan(&ignore)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	if !ignore {
		return 0, 0, marketReject{"Skills affected by encumbrance are not supported here.", "Von Belastung abhängige Fertigkeiten werden hier nicht unterstützt."}
	}
	ability, err := s.currentAbleness(ctx, id, true, true)
	if err != nil {
		return 0, 0, err
	}
	if level, err = s.skillLevel(ctx, id, skill); err != nil {
		return 0, 0, err
	}
	utensil, rejected, err := s.skillUtensilFactor(ctx, id, skill)
	if err != nil {
		return 0, 0, err
	}
	if rejected {
		return 0, 0, marketReject{"Breakable magical tools are not supported here.", "Zerbrechliche magische Werkzeuge werden hier nicht unterstützt."}
	}
	return float64(float32(ability * level * utensil)), level, nil
}

// Money_Owned_By (mstd_money:28) for a character or group.
func (s *simulation) marketMoney(ctx context.Context, kind, id int) (float64, error) {
	owner := moneyOwner(kind)
	var total float64
	err := s.db.QueryRowContext(ctx, `SELECT total((dl_amount+dn_fraction)*dn_money_value) FROM trel_`+owner+`_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_`+owner+`=? AND db_money`, id).Scan(&total)
	return total, err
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
			if err := s.skillExperienceByDoing(ctx, p.id, marketTrading, test, factor/float64(size), days); err != nil {
				return err
			}
		}
	}
	return nil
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
	place, err := s.marketPlace(ctx, r.actor, gobHabitation)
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
	if place.kind != gobHabitation {
		if err := s.orderText(ctx, o, &r, 8930+int(s.random.Float64()*2), nil, nil); err != nil {
			return r, err
		}
		days -= 15. / 1440
	} else {
		days -= 2. / 24 * randomVariation(.3, s.random.Float64())
		size := 0
		for _, p := range people {
			size += p.amount
		}
		display := min(1, max(0, 2./3*randomVariation(.5, s.random.Float64())*math.Sqrt(float64(size))*max(.75, skill)))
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
		e, d := marketLevel(randomVariation(variation, s.random.Float64()) * v)
		rowEn, rowDe = append(rowEn, e), append(rowDe, d)
	}
	introEn, introDe, _ := s.getText(ctx, 2049+int(s.random.Float64()*2))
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
			values = append(values, formatNumber(s.reportRound(ctx, randomVariation(variation, sinRnd(float64(id)*seeds[i]))*v, exactness), false))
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
		introEn, introDe, _ := s.getText(ctx, 2051+int(s.random.Float64()*2))
		en = append(en, introEn, marketFormatTable([]string{"Item", "Available Amount", "Selling Price", "Buying Price"}, pricesEn))
		de = append(de, introDe, marketFormatTable([]string{"Gegenstand", "Verfügbare Menge", "Verkaufspreis", "Kaufspreis"}, pricesDe))
	}
	return strings.Join(en, "\n"), strings.Join(de, "\n"), true, nil
}
