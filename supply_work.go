// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Skill_Level and Amateur_Skill_Level use the same attribute product.
func (p *supplyPerson) skill(ctx context.Context, skill int) float64 {
	const attributes = "charisma intelligence supernaturalism willpower morality consistency agility beauty constitution quickness strength perception size"
	var trained float64
	var amateur bool
	var values, exponents [13]float64
	dest := []any{&trained, &amateur}
	columns := ""
	for i, a := range strings.Fields(attributes) {
		columns += ",c.dn_" + a + ",s.dn_" + a + "_factor_exponent"
		dest = append(dest, &values[i], &exponents[i])
	}
	err := p.db.QueryRowContext(ctx, `SELECT coalesce(dn_effective_skill_level,0),db_allow_amateur_level`+columns+`
 FROM tkey_character c JOIN tfix_skill s ON id_skill=?2 LEFT JOIN trel_character_x_skill ON fi_character=id_character AND fi_skill=id_skill AND NOT db_momentarily_forgotten
 WHERE id_character=?1 AND (fi_special_ability_needed=0 OR db_special_ability_only_for_spellcasting OR EXISTS(
 SELECT 1 FROM trel_character_x_special_ability WHERE fi_character=?1 AND fi_special_ability=fi_special_ability_needed AND NOT db_momentarily_ineffective))`, p.id, skill).Scan(dest...)
	if err != nil {
		p.warn(ctx, "Kernel", err)
		return 0
	}
	factor := 1.
	for i, v := range values {
		factor *= math.Pow(attributeEffect(v), exponents[i])
	}
	factor = math.Sqrt(factor)
	if amateur {
		trained = max(trained, min(1, factor/2))
	}
	ability, err := p.ability(ctx, 0)
	p.warn(ctx, "Kernel", err)
	return ability * trained * factor
}

func (p *supplyPerson) luck(ctx context.Context, high bool) float64 {
	level := p.traitValue(ctx, p.id, 11)
	for _, n := range []int{p.dayOfMonth, p.month} {
		switch n {
		case 17:
			level += .5
		case 13:
			level -= .5
		}
	}
	r := p.randomRoll()
	if level == 3 {
		return r
	}
	r = math.Pow(r, math.Pow(1.5, level-3))
	if high {
		return 1 - r
	}
	return r
}

func (p *supplyPerson) ability(ctx context.Context, minAge float64) (float64, error) {
	var age, body, maturity, intelligence, standard float64
	var blocked bool
	err := p.db.QueryRowContext(ctx, `SELECT dd_age,dd_body_age,coalesce(dn_maturity_age,0),c.dn_intelligence,coalesce(r.dn_intelligence,0),
 db_imprisoned OR db_hospitalized OR db_separated_soul OR db_currently_moving OR dd_current_soul_health<=0
 FROM tkey_character c LEFT JOIN tkey_race r ON r.id_race=c.fi_race WHERE id_character=?`, p.id).Scan(&age, &body, &maturity, &intelligence, &standard, &blocked)
	if err != nil || blocked || age < minAge {
		return 0, err
	}
	value := math.Sqrt(p.freshness) * p.health
	if age < maturity {
		value *= age / maturity
	}
	if body < maturity {
		value *= body / maturity
	}
	if intelligence < standard/3 {
		value *= math.Pow(3*intelligence/standard, 2)
	}
	return value, nil
}

// Effects_Of_Supply_Do_Auto_Odd_Job and the day-end call to Odd_Jobs.
func (p *supplyPerson) oddJobs(ctx context.Context) error {
	days := p.days - 1./24
	lazy := attributeEffect(p.traitValue(ctx, p.id, 14))
	if days < .85/lazy*p.vary(.1) {
		return nil
	}
	// The money threshold uses the trait ID itself, not its value.
	if p.balance(ctx, restCharacter, p.id) > attributeEffect(13)*p.price*30*p.vary(.25) {
		return nil
	}
	ability, err := p.ability(ctx, 5)
	if err != nil || ability < 1 {
		return err
	}
	var report int
	err = p.db.QueryRowContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,fi_player_position,dl_module_day,db_non_proportional_font) SELECT id_report_type,?,0,?,db_use_non_proportional_font FROM tfix_report_type WHERE id_report_type=10 RETURNING id_report`, p.game, p.date).Scan(&report)
	if err != nil {
		return err
	}
	if _, err := p.db.ExecContext(ctx, `INSERT INTO trel_report_x_character(fi_report,fi_character) VALUES(?,?)`, report, p.id); err != nil {
		return err
	}
	var population, level, base, cha, supply, watch float64
	var class, profession int
	var unwanted, harbor, weapons, wealth bool
	err = p.db.QueryRowContext(ctx, `SELECT cf_inhabitants,fi_character_class,coalesce(fi_profession_category,0),dn_class_level,coalesce(dn_odd_job_income_base,0),dn_charisma,
 coalesce(.15*(dn_arms+dn_manufactured_goods+dn_raw_materials+dn_luxury_goods)+.4*dn_food,1),cf_watch_value,
 fi_unwanted_race=c.fi_race OR db_watch_for_foreigners,db_harbor_open,db_ban_wearing_weapons,
 EXISTS(SELECT 1 FROM trel_character_x_karmic_sign WHERE fi_character=c.id_character AND fi_karmic_sign=9 AND NOT db_momentarily_ineffective)
 FROM tkey_character c LEFT JOIN tfix_character_class ON id_character_class=c.fi_character_class JOIN tkey_habitation ON id_habitation=? LEFT JOIN tkey_market m ON m.fi_habitation=id_habitation WHERE id_character=?`, p.loc.town, p.id).Scan(&population, &class, &profession, &level, &base, &cha, &supply, &watch, &unwanted, &harbor, &weapons, &wealth)
	if err != nil || population < 20 || days/lazy <= .5 {
		return err
	}
	arrogance := attributeEffect(p.traitValue(ctx, p.id, 16))
	if class == 19 {
		arrogance *= 1.2
	}
	if unwanted || p.luck(ctx, false) < arrogance-1.2*p.vary(.25) {
		return nil
	}
	bonus := 1.2
	if weapons && (profession == 5 || class == 6 || class == 30 || class == 31) {
		bonus *= .8
	}
	if harbor {
		if class == 17 {
			bonus *= 1.4
		} else {
			bonus *= 1.2
		}
	}
	supply = math.Sqrt(max(1, supply))
	if class == 17 {
		supply *= supply
	}
	criminal := profession == 4 || class == 2 || class == 4 || class == 10 || class == 18 || class == 27 || class == 28 || class == 33
	if criminal {
		bonus *= level * ability / max(watch, .1)
	}
	income := days*level*base*min(3, math.Sqrt(population/10000))*supply*bonus + .5
	if !criminal {
		income *= attributeEffect(cha)
	}
	if wealth {
		income *= 2
	}
	income *= p.vary(1. / 3)
	if _, err := p.giveMoney(ctx, restCharacter, p.id, income); err != nil {
		return err
	}
	p.report = report
	p.note(ctx, fmt.Sprintf("Character #%d earned %.2f from odd jobs.", p.id, income), fmt.Sprintf("Charakter #%d verdiente %.2f mit Gelegenheitsarbeiten.", p.id, income))
	p.report = 0
	_, err = p.db.ExecContext(ctx, `UPDATE tkey_character SET dn_time_left=dn_time_left-? WHERE id_character=?`, days, p.id)
	return err
}

func (p *supplyPerson) seasonData(ctx context.Context) (*estateRegion, error) {
	r := &estateRegion{simulation: p.simulation, world: p.loc.world, days: 1, items: make(map[int]*estateItem)}
	var year, start int
	err := p.db.QueryRowContext(ctx, `SELECT coalesce((SELECT sum(di_number_of_days) FROM tfix_month WHERE id_month>0),0),dl_scenario_starting_day,coalesce((SELECT dn_area_size*dn_area_size*100 FROM tkey_map WHERE id_map=?),0) FROM tkey_Mystic_Realms_scenario WHERE id_scenario=?`, r.world, p.scenario).Scan(&year, &start, &r.area)
	if err != nil {
		return nil, err
	}
	if year > 0 {
		day := (p.date + start - 1) % year
		if day == 0 {
			day = year
		}
		r.seasonDays = float64(year) / 12
		r.season = (day-1)*12/year + 1
		r.elapsed = float64(day) - float64(r.season-1)*r.seasonDays
	}
	return r, nil
}

// Get_Estate_Food_Storage projects reserves without applying production.
func (p *supplyPerson) reserve(ctx context.Context, id int) (float64, error) {
	r, err := p.seasonData(ctx)
	if err != nil {
		return 0, err
	}
	e := estate{estateRegion: r, id: id}
	err = p.db.QueryRowContext(ctx, `SELECT a.fi_region,a.fi_climate_zone,e.dn_size,e.dn_infrastructure,e.dn_special_produce_percentage,coalesce(e.dd_food_base,0),
 coalesce(a.dn_fertility,1),CASE WHEN t.db_use_weather_factor THEN a.dn_harvest_weather ELSE 1 END,
 coalesce(t.db_use_seasonal_productivity,0),coalesce(t.db_use_fertility_as_area_factor,0),coalesce(t.dn_hectars_workable,0),coalesce(t.dn_yield_per_hectar,1)
 FROM tkey_estate e JOIN tkey_area a ON a.fi_map=e.fi_map AND a.id_x_coord=e.fi_x_coord AND a.id_y_coord=e.fi_y_coord LEFT JOIN tfix_tillage_type t ON t.id_tillage_type=e.fi_tillage_type WHERE e.id_estate=?`, id).Scan(&r.region, &e.zone, &e.size, &e.infrastructure, &e.share, &e.base, &e.fertility, &e.weather, &e.seasonal, &e.areaFertility, &e.workable, &e.yield)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if err := e.estatePopulation(ctx); err != nil {
		return 0, err
	}
	if err := e.estateAdvancements(ctx); err != nil {
		return 0, err
	}
	food, err := r.estateItem(ctx, 2)
	if err != nil {
		return 0, err
	}
	climate, err := e.estateHarvest(ctx, food)
	if err != nil {
		return 0, err
	}
	r.neutral *= 1 - e.tax
	return e.estateReserve(climate), nil
}

func (p *supplyPerson) forage(ctx context.Context) error {
	days := p.days + 10./24
	if days <= 0 || p.loc.building > 0 || p.loc.x == 0 || p.loc.y == 0 {
		return nil
	}
	ability, err := p.ability(ctx, 10)
	if err != nil || ability < .1 {
		return err
	}
	r, err := p.seasonData(ctx)
	if err != nil {
		return err
	}
	var fertility, timber, growth, towns, fields, base, weather float64
	var water, wilderness bool
	err = p.db.QueryRowContext(ctx, `SELECT a.dn_fertility,a.dd_timber,coalesce(s.dn_growth_factor,0),t.fi_terrain_type_category<>1,coalesce(r.db_wilderness,0),a.dn_harvest_weather,
 (SELECT total(dn_size) FROM tkey_habitation WHERE fi_map=?1 AND fi_x_coord=?2 AND fi_y_coord=?3),
 (SELECT total(dn_size) FROM tkey_estate WHERE fi_map=?1 AND fi_x_coord=?2 AND fi_y_coord=?3),
 (SELECT total(dd_food_base) FROM tkey_estate WHERE fi_map=?1 AND fi_x_coord=?2 AND fi_y_coord=?3)
 FROM tkey_area a JOIN tfix_terrain_type t ON id_terrain_type=fi_terrain_type LEFT JOIN tkey_region r ON id_region=a.fi_region LEFT JOIN trel_climate_zone_x_season s ON s.fi_climate_zone=a.fi_climate_zone AND s.fi_season=?4 WHERE a.fi_map=?1 AND id_x_coord=?2 AND id_y_coord=?3`, p.loc.world, p.loc.x, p.loc.y, r.season).Scan(&fertility, &timber, &growth, &water, &wilderness, &weather, &towns, &fields, &base)
	if err != nil || towns > .8*p.vary(.1) {
		return err
	}
	if water {
		growth = math.Sqrt(growth)
	}
	if growth < 1 {
		growth *= growth
	}
	amount := 0.
	if p.health < .3*p.vary(.25) && fields > .2*p.vary(.2) && base > 100*p.vary(.5) {
		amount = min(base*.2, fertility*weather*2*growth*max(.8*ability, p.skill(ctx, 13))*days*3*p.vary(.25))
		if _, err := p.db.ExecContext(ctx, `UPDATE tkey_estate SET dd_food_base=dd_food_base*(1-?) WHERE fi_map=? AND fi_x_coord=? AND fi_y_coord=?`, 2*amount/base, p.loc.world, p.loc.x, p.loc.y); err != nil {
			return err
		}
	} else {
		skill, game := p.skill(ctx, 13), math.Pow(timber+.5, .75)
		if water {
			skill, game = p.skill(ctx, 28), 1
		} else if wilderness {
			game *= 1.5
		} else {
			game *= .75
		}
		if p.luck(ctx, false) < .5+math.Atan((skill-.8+1)*math.Tan(.4*math.Pi))/math.Pi {
			amount = fertility * growth * game * skill * days * 3 * (1./3 + 8./3*math.Pow(p.luck(ctx, true), 3))
		}
		amount = math.Round(amount*100) / 100
		if amount > 0 {
			if _, err := p.db.ExecContext(ctx, `UPDATE tkey_area SET dn_fertility=dn_fertility-? WHERE fi_map=? AND id_x_coord=? AND id_y_coord=?`, amount/5000, p.loc.world, p.loc.x, p.loc.y); err != nil {
				return err
			}
		}
	}
	amount = math.Round(amount*100) / 100
	if err := p.giveFood(ctx, "character", p.id, amount, 1); err != nil {
		return err
	}
	if amount >= 1.5 {
		p.note(ctx, fmt.Sprintf("Foraged %g food.", amount), fmt.Sprintf("%g Nahrung gesammelt.", amount))
	}
	_, err = p.db.ExecContext(ctx, `UPDATE tkey_character SET dn_time_left=? WHERE id_character=?`, -10./24, p.id)
	return err
}
