// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Effects_Of_Supply, cases 1–5 (msim_day_end:2883). Membership, not
// personal ownership, determines eligibility in a group or subgroup.
const supplyRoster = `SELECT CASE WHEN c.fi_soul_in_group=0 THEN 1 WHEN g.fi_parent_group=0 THEN 2 ELSE 3 END AS pass,
 c.id_character AS id,c.cf_ordering_game_position,c.fi_soul_in_group,1,c.fi_race,c.dd_current_freshness,c.dd_current_health,c.dn_time_left,
 c.db_separated_soul,CASE WHEN c.db_separated_soul THEN c.fi_soul_in_group ELSE c.fi_group END
 FROM tkey_character c LEFT JOIN tkey_group g ON g.id_group=c.fi_soul_in_group
 LEFT JOIN tkey_group p ON p.id_group=g.fi_parent_group
 WHERE c.id_character>0 AND c.dd_current_health>0 AND
 ((c.fi_soul_in_group=0 AND c.cf_ordering_game=?1) OR (g.id_group>0 AND
 ((g.fi_parent_group=0 AND g.cf_ordering_game=?1) OR (p.id_group>0 AND p.cf_ordering_game=?1))))
 UNION ALL SELECT CASE WHEN g.fi_parent_group=0 THEN 4 ELSE 5 END,u.id_soldier_unit,g.cf_ordering_game_position,g.id_group,u.dl_amount,
 t.fi_race,u.dn_freshness,u.dn_unwounded,u.dn_time_left,0,g.id_group
 FROM tkey_soldier_unit u JOIN tkey_soldier_type t ON t.id_soldier_type=u.fi_soldier_type
 JOIN tkey_group g ON g.id_group=u.fi_group LEFT JOIN tkey_group p ON p.id_group=g.fi_parent_group
 WHERE u.id_soldier_unit>0 AND ((g.fi_parent_group=0 AND g.cf_ordering_game=?1) OR (p.id_group>0 AND p.cf_ordering_game=?1)) ORDER BY 1,2`

type supplyPerson struct {
	*simulation
	id, position, group, physicalGroup, race, count int
	soldier, separated                              bool
	freshness, health, days, factor, price, level   float64
	loc                                             recoveryLocation
	stores                                          []foodStore
	reports                                         map[[2]int]int
	report                                          int
}

func (s *simulation) supplyPeople(ctx context.Context) error {
	var price, level float64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(dn_price),1),coalesce(max(dn_food_supply_value),1) FROM tkey_item WHERE id_item=2`).Scan(&price, &level)
	if err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, supplyRoster, s.game)
	if err != nil {
		return err
	}
	defer rows.Close()
	reports := make(map[[2]int]int)
	var roster []supplyPerson
	for rows.Next() {
		p := supplyPerson{simulation: s, price: price, level: level, reports: reports}
		var pass int
		if err := rows.Scan(&pass, &p.id, &p.position, &p.group, &p.count, &p.race, &p.freshness, &p.health, &p.days, &p.separated, &p.physicalGroup); err != nil {
			return err
		}
		p.soldier = pass >= 4
		roster = append(roster, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range roster {
		if err := roster[i].supply(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.record(ctx, true, "msim_day_end: Effects_Of_Supply_Kernel", err.Error())
		}
	}
	return ctx.Err()
}

func (p *supplyPerson) vary(v float64) float64 { return 1 - v + 2*v*p.random.Float64() }

func (p *supplyPerson) supply(ctx context.Context) error {
	w := recoveryWorker{simulation: p.simulation}
	p.loc = w.location(ctx, recoveryMember{id: p.id, group: p.group, separated: p.separated, soldier: p.soldier})
	if p.loc.building > 0 {
		var err error
		p.loc, _, err = w.mapLocation(ctx, p.loc)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if !p.soldier && p.loc.town > 0 {
		if err := p.oddJobs(ctx); err != nil {
			p.record(ctx, true, "msim_day_end: Effects_Of_Supply_Do_Auto_Odd_Job", err.Error())
		}
	}
	if err := p.possessions(ctx); err != nil {
		return err
	}
	if err := p.db.QueryRowContext(ctx, `SELECT coalesce(max(dn_food_consumption_factor),1) FROM tkey_race WHERE id_race=? AND id_race>0`, p.race).Scan(&p.factor); err != nil {
		return err
	}
	if p.race <= 0 {
		p.record(ctx, true, "msim_economy: Race_Food_Consumption_Factor", "Improper race")
	}
	query := `SELECT db_need_no_food,fi_special_supply,dy_counter FROM tkey_mutation JOIN trel_character_x_mutation ON id_mutation=fi_mutation WHERE fi_character=? AND NOT db_momentarily_ineffective AND id_mutation>0 ORDER BY id_mutation`
	if p.soldier {
		query = `SELECT db_need_no_food,fi_special_supply,1 FROM tkey_mutation JOIN tkey_soldier_type ON id_mutation=fi_mutation JOIN tkey_soldier_unit ON id_soldier_type=fi_soldier_type WHERE id_soldier_unit=? AND id_mutation>0`
	}
	rows, err := p.db.QueryContext(ctx, query, p.id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var exempt bool
	var special [][2]int
	for rows.Next() {
		var noFood bool
		var item, count int
		if err := rows.Scan(&noFood, &item, &count); err != nil {
			return err
		}
		exempt = exempt || noFood
		if item > 0 {
			special = append(special, [2]int{item, count})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !exempt {
		need := p.factor * float64(p.count)
		missing := p.meals(ctx, need)
		p.starve(ctx, missing, need, p.loc.world > 0 && p.loc.town == 0)
	}
	// Only the final special need is penalized, using the original clone
	// rather than the result of ordinary starvation (#59, #60).
	var missing, need float64
	for _, m := range special {
		need = p.factor * float64(m[1])
		missing = p.eat(ctx, m[0], need)
	}
	area := p.loc.world > 0 && p.loc.town == 0 && (!exempt || p.physicalGroup == 0 && p.loc.building == 0)
	p.starve(ctx, missing, need, area)
	return nil
}

func (p *supplyPerson) meals(ctx context.Context, need float64) float64 {
	missing := need
	if need > 0 && !p.soldier && p.physicalGroup == 0 && p.loc.building > 0 {
		var fee float64
		err := p.db.QueryRowContext(ctx, `SELECT coalesce(dn_entry_fee,0) FROM tkey_building JOIN tfix_building_type ON id_building_type=fi_building_type WHERE id_building=? AND (db_lodging OR db_serve_food)`, p.loc.building).Scan(&fee)
		if err == nil {
			paid := fee <= 0
			if !paid {
				paid, err = p.getMoney(ctx, restCharacter, p.id, fee*need)
			}
			if paid {
				missing = 0
			}
		}
		p.warn(ctx, "Kernel", err)
	}
	missing = p.eat(ctx, 0, missing)
	if missing <= need*.333*p.vary(.1) && !p.soldier {
		return 0
	}
	if missing <= 0 {
		return 0
	}
	p.hungerReport(ctx)
	switch {
	case p.loc.town > 0 && !p.soldier:
		bought, err := p.marketFood(ctx, missing+need*4*p.vary(.5))
		p.warn(ctx, "Buy_Food_In_Habitation", err)
		if bought {
			return p.eat(ctx, 0, missing)
		}
		remaining, err := p.tavern(ctx, missing)
		p.warn(ctx, "Have_Meal_At_Tavern", err)
		return remaining
	case p.loc.town == 0 && p.loc.world > 0:
		remaining, err := p.tavern(ctx, missing)
		p.warn(ctx, "Have_Meal_At_Tavern_Rural", err)
		if remaining <= 0 {
			return 0
		}
		p.hungerReport(ctx)
		if p.level <= 0 {
			p.warn(ctx, "Kernel", errors.New("zero food supply level"))
			return remaining
		}
		bought, err := p.estateFood(ctx, remaining+need*4*p.vary(.5)/p.level)
		p.warn(ctx, "Buy_Food_In_Estate", err)
		if bought {
			remaining = p.eat(ctx, 0, remaining)
		}
		if remaining > 0 && !p.soldier {
			p.warn(ctx, "Forage", p.forage(ctx))
			remaining = p.eat(ctx, 0, remaining)
		}
		return remaining
	}
	return missing
}

func (p *supplyPerson) warn(ctx context.Context, proc string, err error) {
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		p.record(ctx, true, "msim_day_end: Effects_Of_Supply_"+proc, err.Error())
	}
}

func (p *supplyPerson) starve(ctx context.Context, missing, need float64, area bool) {
	if missing <= 0 {
		return
	}
	loss := missing / need / 30
	if area {
		var dry bool
		err := p.db.QueryRowContext(ctx, `SELECT db_water_shortage_in_dry_zone FROM tkey_area JOIN tfix_terrain_type ON id_terrain_type=fi_terrain_type WHERE fi_map=? AND id_x_coord=? AND id_y_coord=?`, p.loc.world, p.loc.x, p.loc.y).Scan(&dry)
		p.warn(ctx, "Starving", err)
		if dry {
			loss *= 6
		}
	}
	fresh := max(0, p.freshness-loss*p.vary(.2))
	health := max(0, p.health-loss*p.vary(.2))
	query := `UPDATE tkey_character SET dd_current_freshness=?,dd_current_health=? WHERE id_character=?`
	if p.soldier {
		query = `UPDATE tkey_soldier_unit SET dn_freshness=?,dn_unwounded=? WHERE id_soldier_unit=?`
	}
	_, err := p.db.ExecContext(ctx, query, fresh, health, p.id)
	// Err_Updating_Health_Loss resumes with the report even after rejection.
	p.warn(ctx, "Starving", err)
	if p.report == 0 || health == 0 {
		p.hungerReport(ctx)
	}
	if health == 0 {
		p.supplyText(ctx, 78, "Died of starvation.", "Verhungert.")
	}
}

var supplyChoice = regexp.MustCompile(`<#[R1-3] "[^<>]*">`)

// Get_Text counts uses even for repeated entries in one production report.
func (p *supplyPerson) supplyText(ctx context.Context, id int, en, de string, params ...[2]string) {
	if p.report == 0 {
		return
	}
	var text [2]string
	err := p.db.QueryRowContext(ctx, `UPDATE tkey_text SET dl_times_used=dl_times_used+1 WHERE id_text=? RETURNING coalesce(dm_text,''),coalesce(dm_text_german,'')`, id).Scan(&text[0], &text[1])
	if err != nil {
		p.warn(ctx, "Create_Report", err)
		p.note(ctx, en, de)
		return
	}
	for language, t := range text {
		t = supplyChoice.ReplaceAllStringFunc(t, func(tag string) string {
			options := strings.Split(tag[5:len(tag)-2], `","`)
			if tag[2] == 'R' {
				return options[int(p.random.Float64()*float64(len(options)))]
			}
			n := int(tag[2] - '1')
			if n < len(params) && params[n][language] != "1" && len(options) > 1 {
				return options[1]
			}
			return options[0]
		})
		for n, param := range params {
			t = strings.ReplaceAll(t, fmt.Sprintf("<#%d>", n+1), param[language])
		}
		// English shortage texts 673 and 678–680 use the possessive.
		// Both supply labels end in the object's numeric ID.
		if language == 0 && len(params) != 0 {
			t = strings.ReplaceAll(t, "<#1+POSSESSIVE>", params[0][0]+"'s")
		}
		text[language] = t
	}
	p.note(ctx, text[0], text[1])
}

func (p *supplyPerson) hungerReport(ctx context.Context) {
	if p.position <= 0 {
		return
	}
	key := [2]int{p.position, restCharacter}
	en, de := "Character", "Charakter"
	if p.soldier {
		key[1] = restSoldier
		en, de = "Soldier unit", "Soldateneinheit"
	}
	p.report = p.reports[key]
	if p.report == 0 {
		// #7: read only the report type and font, never rewrite its NULL output group.
		err := p.db.QueryRowContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,fi_player_position,dl_module_day,db_non_proportional_font)
 SELECT id_report_type,?,?,?,db_use_non_proportional_font FROM tfix_report_type WHERE id_report_type=10 RETURNING id_report`, p.game, p.position, p.date).Scan(&p.report)
		if err != nil {
			p.warn(ctx, "Create_Report", err)
			return
		}
		p.reports[key] = p.report
		p.supplyText(ctx, 98, "Food shortages", "Nahrungsmangel")
		date, datum, err := p.restDate(ctx)
		p.warn(ctx, "Create_Report", err)
		first := [...]int{77, 91, 92, 93}
		p.supplyText(ctx, first[int(4*p.random.Float64())], "Some of your followers are hungry.", "Einige Eurer Leute hungern.", [2]string{date, datum}, [2]string{"some of your followers", "einige Eurer Leute"}, [2]string{"2", "2"})
	}
	name := [2]string{fmt.Sprintf("%s #%d", en, p.id), fmt.Sprintf("%s #%d", de, p.id)}
	n := strconv.Itoa(p.count)
	entries := [...]int{94, 95, 96, 97, 672, 673, 674, 675, 676, 677, 678, 679, 680, 681}
	p.supplyText(ctx, entries[int(14*p.random.Float64())], name[0]+" needs food.", name[1]+" braucht Nahrung.", name, [2]string{"their", "ihre"}, [2]string{n, n})
}

func (p *supplyPerson) note(ctx context.Context, en, de string) {
	if p.report == 0 {
		return
	}
	_, err := p.db.ExecContext(ctx, `UPDATE tdta_report SET dm_text=coalesce(dm_text||char(10),'')||?,dm_text_german=coalesce(dm_text_german||char(10),'')||? WHERE id_report=?`, en, de, p.report)
	p.warn(ctx, "Create_Report", err)
}

type foodStore struct {
	table string
	id    int
}

func (p *supplyPerson) possessions(ctx context.Context) error {
	leader := p.id
	if !p.soldier {
		p.stores = append(p.stores, foodStore{"character", p.id})
	}
	if p.group > 0 {
		p.stores = append(p.stores, foodStore{"group", p.group})
		var parent, head, owner, pos, parentPos int
		err := p.db.QueryRowContext(ctx, `SELECT g.fi_parent_group,g.fi_leading_character,coalesce(a.fi_leading_character,0),g.cf_ordering_game_position,coalesce(a.cf_ordering_game_position,0) FROM tkey_group g LEFT JOIN tkey_group a ON a.id_group=g.fi_parent_group WHERE g.id_group=?`, p.group).Scan(&parent, &head, &owner, &pos, &parentPos)
		if err != nil {
			return err
		}
		if p.soldier {
			leader = head
		}
		if parent > 0 && (pos > 0 && pos == parentPos || p.allied(ctx, head, owner)) {
			p.stores = append(p.stores, foodStore{"group", parent})
		}
	}
	if p.loc.building > 0 && leader > 0 {
		var pos, owner int
		err := p.db.QueryRowContext(ctx, `SELECT b.cf_ordering_game_position,coalesce(nullif(b.fi_personal_possession,0),t.fi_title_holder,0) FROM tkey_building b LEFT JOIN tkey_title t ON t.id_title=b.fi_titular_possession AND t.id_title>0 WHERE b.id_building=?`, p.loc.building).Scan(&pos, &owner)
		if err != nil {
			return err
		}
		if owner > 0 && (pos > 0 && pos == p.position || p.allied(ctx, leader, owner)) {
			p.stores = append(p.stores, foodStore{"building", p.loc.building})
		}
	}
	return nil
}

func (p *supplyPerson) allied(ctx context.Context, a, b int) bool {
	if a <= 0 || b <= 0 {
		return false
	}
	var ok bool
	err := p.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_alliance JOIN tkey_character a ON id_alliance IN (a.fi_primary_political_affiliation,a.fi_secondary_political_affiliation) JOIN tkey_character b ON id_alliance IN (b.fi_primary_political_affiliation,b.fi_secondary_political_affiliation) WHERE id_alliance>0 AND (db_economic_cooperation OR db_military_cooperation) AND a.id_character=? AND b.id_character=?)`, a, b).Scan(&ok)
	p.warn(ctx, "Read_Possession_Lists", err)
	return ok
}

type foodStack struct {
	item                     int
	amount, condition, value float64
	divisible                bool
}

func (p *supplyPerson) food(ctx context.Context, store foodStore, item int) ([]foodStack, error) {
	// CBool(True) sorts as -1 in Jet. Only the final ID tie is new (#60).
	rows, err := p.db.QueryContext(ctx, `SELECT fi_item,dl_amount+dn_fraction,dn_item_condition,dn_food_supply_value,db_divisible FROM trel_`+store.table+`_x_item JOIN tkey_item ON id_item=fi_item WHERE fi_`+store.table+`=?1 AND dn_food_supply_value>0 AND ((?2=0 AND db_edible) OR (?2>0 AND fi_item=?2)) ORDER BY (fi_activated_effect>0),db_divisible,dn_price/dn_food_supply_value/(1+5*dn_spoil_chance),fi_item`, store.id, item)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var stacks []foodStack
	for rows.Next() {
		var f foodStack
		if err := rows.Scan(&f.item, &f.amount, &f.condition, &f.value, &f.divisible); err != nil {
			return nil, err
		}
		stacks = append(stacks, f)
	}
	return stacks, rows.Err()
}

func (p *supplyPerson) eat(ctx context.Context, item int, missing float64) float64 {
	for _, store := range p.stores {
		if missing <= 0 {
			break
		}
		stacks, err := p.food(ctx, store, item)
		p.warn(ctx, "Check_For_Food", err)
		for _, f := range stacks {
			// Int(need+1), not ceiling, and no condition correction (#59).
			take := missing
			if !f.divisible {
				take = math.Floor(missing + 1)
			}
			p.warn(ctx, "Check_For_Food", p.takeFood(ctx, store, f, take))
			if !f.divisible {
				if p.level == 0 {
					p.warn(ctx, "Check_For_Food", errors.New("zero food supply level"))
					return missing
				}
				left := (take - missing) * .5 * f.condition * f.value / p.level
				if !p.soldier {
					p.warn(ctx, "Check_For_Food", p.giveFood(ctx, "character", p.id, left, 1))
				}
				p.hungerReport(ctx)
				p.note(ctx, fmt.Sprintf("Divided item #%d into food.", f.item), fmt.Sprintf("Gegenstand #%d als Nahrung aufgeteilt.", f.item))
			}
			missing = max(0, missing-f.amount*f.condition*f.value)
			if missing == 0 {
				return 0
			}
		}
	}
	return missing
}

func (p *supplyPerson) takeFood(ctx context.Context, store foodStore, f foodStack, take float64) error {
	key := `trel_` + store.table + `_x_item WHERE fi_` + store.table + `=? AND fi_item=?`
	if take >= f.amount {
		_, err := p.db.ExecContext(ctx, `DELETE FROM `+key, store.id, f.item)
		return err
	}
	whole, frac := math.Modf(f.amount - take)
	_, err := p.db.ExecContext(ctx, `UPDATE trel_`+store.table+`_x_item SET dl_amount=?,dn_fraction=? WHERE fi_`+store.table+`=? AND fi_item=?`, whole, frac, store.id, f.item)
	return err
}

func (p *supplyPerson) giveFood(ctx context.Context, table string, id int, amount, condition float64) error {
	if amount <= 0 {
		return nil
	}
	var old, quality float64
	err := p.db.QueryRowContext(ctx, `SELECT dl_amount+dn_fraction,dn_item_condition FROM trel_`+table+`_x_item WHERE fi_`+table+`=? AND fi_item=2`, id).Scan(&old, &quality)
	if errors.Is(err, sql.ErrNoRows) {
		whole, frac := math.Modf(amount)
		_, err = p.db.ExecContext(ctx, `INSERT INTO trel_`+table+`_x_item(fi_`+table+`,fi_item,dl_amount,dn_fraction,dn_item_condition) VALUES(?,2,?,?,?)`, id, whole, frac, condition)
		return err
	}
	if err != nil {
		return err
	}
	whole, frac := math.Modf(old + amount)
	_, err = p.db.ExecContext(ctx, `UPDATE trel_`+table+`_x_item SET dl_amount=?,dn_fraction=?,dn_item_condition=? WHERE fi_`+table+`=? AND fi_item=2`, whole, frac, newItemCondition(old, quality, amount, condition), id)
	return err
}
