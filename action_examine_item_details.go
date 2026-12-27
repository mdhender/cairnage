// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
	"math"
	"strings"
)

// msim_character_actions_examine:537–809. Race is examined only after
// deciding whether the item is nonliving. Length is never assigned (#149).
func (x *itemExam) details(ctx context.Context, personal bool) {
	var animal, edible, intoxicant, degradable, divisible, magical bool
	var race, material, ship, weapon, attack int
	var recognition, spoil, weight, fragility float64
	x.err = x.db.QueryRowContext(ctx, `SELECT db_animal,fi_enslaved_being_race,coalesce(dn_recognition_level,0),fi_main_material,db_edible,db_intoxicant,dn_spoil_chance,
 fi_ship_type,tkey_item.dn_weight,db_degradable,db_divisible,fi_weapon_type,dn_break_chance,tkey_item.db_magical,fi_special_attack
 FROM tkey_item LEFT JOIN tkey_race ON id_race=fi_enslaved_being_race WHERE id_item=?`, x.item).Scan(&animal, &race, &recognition, &material, &edible, &intoxicant, &spoil, &ship, &weight, &degradable, &divisible, &weapon, &fragility, &magical, &attack)
	if x.err != nil {
		return
	}
	if animal {
		if !x.spend(30) {
			return
		}
		x.say("An animal.", "Ein Tier.")
	} else {
		x.say("A nonliving object.", "Ein unbelebter Gegenstand.")
	}
	if race > 0 {
		if !x.spend(180) {
			return
		}
		x.say("An enslaved being.", "Ein versklavtes Wesen.")
		if race == x.race || x.luck(ctx, false) <= chatUnopposed(max(x.effective(ctx, 2), x.effective(ctx, 4)), recognition) {
			x.identify(ctx, "race", race, "Race", "Volk")
		}
	}
	if material > 0 {
		x.identify(ctx, "item", material, "Material", "Material")
	}
	if edible {
		if !x.spend(20) {
			return
		}
		x.say("Edible.", "Essbar.")
		if intoxicant {
			if !x.spend(300) {
				return
			}
			if x.luck(ctx, false) <= chatUnopposed(max(x.effective(ctx, 15), x.effective(ctx, 13)), 2) {
				x.say("Intoxicating.", "Berauschend.")
			}
		}
		if !x.spend(300) {
			return
		}
		if spoil == 0 {
			x.failed(ctx, "Division by zero")
			return
		}
		scale := math.Pow(10, -math.Floor(math.Log10(1/spoil)))
		days := math.RoundToEven(math.Round(randomVariation(max(0, 1-x.effective(ctx, 13)/5), x.luck(ctx, false))/spoil*scale) / scale)
		if days > math.MaxInt32 {
			x.failed(ctx, "Overflow")
			return
		}
		if days < 2 {
			x.say("Spoils quickly.", "Verdirbt schnell.")
		} else {
			x.say(fmt.Sprintf("Spoils in about %.0f days.", days), fmt.Sprintf("Verdirbt in etwa %.0f Tagen.", days))
		}
	}
	if ship > 0 {
		if !x.spend(300) {
			return
		}
		x.say("A ship.", "Ein Schiff.")
		if x.effective(ctx, 28) > 0 {
			if !x.spend(1800) {
				return
			}
			if x.luck(ctx, false) <= chatUnopposed(28, 2) { // skill ID, not level (#149)
				x.identify(ctx, "ship_type", ship, "Ship type", "Schiffstyp")
			}
		}
	}
	if !x.spend(13) {
		return
	}
	x.weight(weight, "Weight", "Gewicht")
	if !animal {
		if !x.spend(30) {
			return
		}
		if degradable {
			table := "rs_group_x_item"
			if personal {
				table = "rs_character_x_item"
			}
			x.record(ctx, true, "mod_database_functionality: QDLookup", "Unknown table "+table)
		} else {
			x.say("Not degraded.", "Nicht abgenutzt.")
		}
		if divisible {
			x.say("Divisible.", "Teilbar.")
		} else {
			x.say("Indivisible.", "Unteilbar.")
		}
	}
	if weapon > 0 {
		if !x.spend(15) {
			return
		}
		x.identify(ctx, "weapon_type", weapon, "Weapon type", "Waffentyp")
		if fragility > .9 {
			if !x.spend(30) {
				return
			}
			x.say("Extremely fragile.", "Äußerst zerbrechlich.")
		} else if x.effective(ctx, 38) > 0 {
			if !x.spend(600) {
				return
			}
			if x.luck(ctx, false) <= chatUnopposed(38, 2.5) { // #149
				if fragility >= .5 {
					x.say("Very fragile.", "Sehr zerbrechlich.")
				} else if fragility < .05 {
					x.say("Quite sturdy.", "Ziemlich stabil.")
				}
			}
		}
	}
	if !magical && attack > 0 && x.luck(ctx, false) <= chatUnopposed(max(x.effective(ctx, 2), x.effective(ctx, 5)), 2) {
		if x.spend(300) {
			x.failed(ctx, "Field not found: fi_special_atack")
		}
		return
	}
	if x.err == nil {
		x.clothing(ctx)
	}
	if x.err == nil && x.status == 7 {
		x.magic(ctx, magical, weapon > 0, attack > 0)
	}
	if x.err == nil && x.status == 7 {
		x.appraise(ctx)
	}
}

func (x *itemExam) weight(kg float64, en, de string) {
	unit := "kg"
	switch {
	case kg <= 2:
		kg *= 1000
		unit = "g"
	case kg > 2000:
		kg /= 1000
		unit = "t"
	case kg > 100:
		kg = math.Floor(kg/50) * 50
	}
	value := fmt.Sprintf(": %.0f %s.", math.Floor(kg), unit)
	x.say(en+value, de+value)
}

func (x *itemExam) clothing(ctx context.Context) {
	var equip, check bool
	var zone, protection, hindrance int
	var size float64
	x.err = x.db.QueryRowContext(ctx, `SELECT db_equip,fi_body_zone,fi_armor_protection_type,fi_armor_hindrance_type,db_check_size,dn_usage_size FROM tkey_item WHERE id_item=?`, x.item).Scan(&equip, &zone, &protection, &hindrance, &check, &size)
	if x.err != nil || !equip || !x.spend(30) {
		return
	}
	x.say("Wearable.", "Tragbar.")
	if zone > 0 {
		x.identify(ctx, "body_zone", zone, "Worn on", "Körperzone")
	}
	if !x.spend(5) {
		return
	}
	switch {
	case protection == 0 && zone > 0:
		x.failed(ctx, "Field not found: weapon_type")
		return
	case protection == 0:
		x.say("Not armor.", "Keine Rüstung.")
	case zone == 0:
		x.failed(ctx, "Field not found: dn_intellingence")
		return
	default:
		x.identify(ctx, "armor_type", protection, "Armor", "Rüstung")
		if x.luck(ctx, false) <= chatUnopposed(max(x.intelligence*.625, x.effective(ctx, 2)*.625, x.effective(ctx, 31)*.715, x.effective(ctx, 38)), 2) {
			x.identify(ctx, "armor_type", hindrance, "Hindrance", "Behinderung")
		}
	}
	if check && x.spend(60) {
		height := int(size*6) * 10
		x.say(fmt.Sprintf("For a wearer of about %d cm.", height), fmt.Sprintf("Für eine Körpergröße von etwa %d cm.", height))
		if size-x.size > -.1 && size-x.size < .2 {
			x.say("It fits.", "Es passt.")
		} else {
			x.say("It does not fit.", "Es passt nicht.")
		}
	}
}

// Consecration and magic (:917–1183). Success may reveal that a power
// exists, not its spell, effect ID, or exact energy.
func (x *itemExam) magic(ctx context.Context, magical, weapon, attack bool) {
	var faith, flavor, continuous, activated, skill int
	var focus bool
	var energy float64
	x.err = x.db.QueryRowContext(ctx, `SELECT fi_consecration,db_prayer_focus,dd_spell_energy,fi_spell_flavor,fi_continuous_effect,fi_activated_effect,fi_activation_skill FROM tkey_item WHERE id_item=?`, x.item).Scan(&faith, &focus, &energy, &flavor, &continuous, &activated, &skill)
	if x.err != nil {
		return
	}
	hidden := float64(float32(1 + math.Log10(energy+1)))
	if faith > 0 {
		same := faith == x.faith
		known := same
		if same {
			x.say("A religious item.", "Ein religiöser Gegenstand.")
			if !x.spend(20) {
				return
			}
		} else if x.effective(ctx, 33) > 0 {
			if !x.spend(120) {
				return
			}
			known = x.test(ctx, 33, 2)
		}
		if known {
			x.identify(ctx, "faith", faith, "Consecrated to", "Geweiht für")
			if !x.spend(30) {
				return
			}
			recognize := func() bool {
				return x.luck(ctx, false) <= chatUnopposed(max(x.effective(ctx, 33), x.effective(ctx, 4)), hidden)
			}
			if same || recognize() {
				if focus {
					x.strength(energy, "Prayer focus", "Gebetsfokus")
				} else {
					x.say("Not a prayer focus.", "Kein Gebetsfokus.")
				}
			} else if focus {
				if !x.spend(30) {
					return
				}
				if recognize() {
					x.say("A prayer focus of uncertain strength.", "Ein Gebetsfokus unbekannter Stärke.")
				}
			}
		}
	}
	const lore = 4
	if x.effective(ctx, lore) <= 0 || !x.spend(300) || !x.test(ctx, lore, hidden) {
		return
	}
	if !magical {
		x.say("Not magical.", "Nicht magisch.")
		return
	}
	x.say("Magical.", "Magisch.")
	if !x.spend(300) {
		return
	}
	if x.test(ctx, lore, 2.5) && flavor > 0 {
		x.identify(ctx, "spell_flavor", flavor, "Magic", "Magie")
	}
	if weapon {
		if !x.spend(600) {
			return
		}
		if !attack {
			x.say("No magical special attack.", "Kein magischer Spezialangriff.")
		} else if x.test(ctx, lore, 2.5) {
			x.say("Has a magical special attack.", "Hat einen magischen Spezialangriff.")
		}
	}
	if !x.spend(1200) {
		return
	}
	if x.test(ctx, lore, hidden) {
		if continuous > 0 {
			x.say("Has a continuous effect.", "Hat eine Dauerwirkung.")
		} else {
			x.say("No continuous effect.", "Keine Dauerwirkung.")
		}
	}
	if !x.spend(450) {
		return
	}
	if x.test(ctx, lore, 3) {
		if activated > 0 {
			x.say("Can be activated.", "Kann aktiviert werden.")
			if !x.spend(300) {
				return
			}
			if x.test(ctx, lore, 2.5) {
				x.identify(ctx, "skill", skill, "Activation skill", "Aktivierungsfertigkeit")
			}
		} else {
			x.say("Cannot be activated.", "Nicht aktivierbar.")
		}
	}
	if x.spend(600) && x.test(ctx, lore, hidden) {
		if energy <= 0 {
			x.record(ctx, true, "mstd_math: Log10", "Invalid procedure call")
			energy = 1
		}
		x.strength(math.Floor(math.Log10(energy)), "Spell energy", "Zauberenergie")
	}
}

func (x *itemExam) strength(v float64, en, de string) {
	level := 0
	for _, limit := range []float64{1, 2, 3, 4} {
		if v > limit || limit == 1 && v == 1 {
			level++
		}
	}
	x.say(en+": "+[]string{"very low", "low", "moderate", "high", "exceptional"}[level]+".", de+": "+[]string{"sehr niedrig", "niedrig", "mittel", "hoch", "außergewöhnlich"}[level]+".")
}

// Travel, upkeep and value (:1186–1437). Rider count takes no time.
func (x *itemExam) appraise(ctx context.Context) {
	var mode, speed, riders, importance int
	var control, capacity, food, upkeep, value, price float64
	var money bool
	var i townItem
	g, v := &i.good, &i.value
	x.err = x.db.QueryRowContext(ctx, `SELECT fi_travel_mode,di_travel_speed,dl_rider_amount,dn_control_needed,dn_carrying_capacity,dn_food_consumption,dn_upkeep_cost,
 db_money,dn_money_value,dn_price,fi_module_importance,db_arms_good,db_food_good,db_manufactured_good,db_luxury_good,db_raw_material,
 dn_arms_supply_value,dn_food_supply_value,dn_manufactured_supply_value,dn_luxury_supply_value,dn_raw_material_supply_value FROM tkey_item WHERE id_item=?`, x.item).Scan(&mode, &speed, &riders, &control, &capacity, &food, &upkeep, &money, &value, &price, &importance, &g[0], &g[1], &g[2], &g[3], &g[4], &v[0], &v[1], &v[2], &v[3], &v[4])
	if x.err != nil {
		return
	}
	if mode > 0 {
		if !x.spend(30) {
			return
		}
		x.identify(ctx, "travel_mode", mode, "Travel", "Reiseart")
		if speed >= 4 {
			x.say("Fast.", "Schnell.")
		} else if speed < 0 {
			x.say("Slow.", "Langsam.")
		} else {
			x.say("Average speed.", "Normales Tempo.")
		}
	}
	if riders > 0 || speed > 0 {
		x.say(fmt.Sprintf("Riders: %d.", riders), fmt.Sprintf("Reiter: %d.", riders))
	}
	if control > 0 {
		if !x.spend(60) {
			return
		}
		n := max(1, int(control))
		x.say(fmt.Sprintf("Handlers needed: %d.", n), fmt.Sprintf("Benötigte Personen: %d.", n))
	}
	if capacity > 0 {
		if !x.spend(120) {
			return
		}
		x.weight(capacity, "Carrying capacity", "Tragkraft")
	} else if speed > 0 {
		x.say("Cannot carry cargo.", "Kann keine Last tragen.")
	}
	if food > 0 {
		if !x.spend(120) {
			return
		}
		level := 0
		for _, limit := range []float64{.3, .7, 1.5, 2.5} {
			if food > limit || limit == .3 && food == .3 {
				level++
			}
		}
		x.say("Daily food: "+[]string{"a fraction of a ration", "half a ration", "one ration", "two rations", "several rations"}[level]+".", "Tagesbedarf: "+[]string{"ein Bruchteil einer Ration", "eine halbe Ration", "eine Ration", "zwei Rationen", "mehrere Rationen"}[level]+".")
	}
	if upkeep > 0 {
		if !x.spend(300) {
			return
		}
		if randomVariation(.4, x.luck(ctx, false)) < 1 {
			x.say("Upkeep under one shilling.", "Unterhalt unter einem Schilling.")
		} else {
			x.say("Upkeep about one shilling.", "Unterhalt etwa ein Schilling.")
		}
	}
	if money {
		if !x.spend(10) {
			return
		}
		if x.item == 1 {
			x.say("A shilling.", "Ein Schilling.")
		} else {
			spread := .5
			if x.luck(ctx, false) <= chatUnopposed(max(x.intelligence, x.effective(ctx, 2)), 2) {
				spread = .15
			}
			amount := math.Floor(randomVariation(spread, x.luck(ctx, false)) * value * 100)
			if amount > math.MaxInt32 {
				x.failed(ctx, "Overflow")
				return
			}
			x.say(fmt.Sprintf("Currency value: about %.0f hundredths of a shilling.", amount), fmt.Sprintf("Geldwert: etwa %.0f Hundertstel Schilling.", amount))
		}
	}
	const trade = 44
	if x.luck(ctx, false) <= chatUnopposed(max(x.effective(ctx, trade), .75*x.intelligence), 1.5) && (g[0] || g[1] || g[2] || g[4]) {
		if !x.spend(30) {
			return
		}
		var en, de []string
		for j, good := range g {
			if good {
				en = append(en, []string{"weapons", "food", "manufactured goods", "luxuries", "raw materials"}[j])
				de = append(de, []string{"Waffen", "Nahrung", "Fertigwaren", "Luxuswaren", "Rohstoffe"}[j])
			}
		}
		x.say("Traded as: "+strings.Join(en, ", ")+".", "Handelsware: "+strings.Join(de, ", ")+".")
	}
	if !x.spend(300) {
		return
	}
	if price <= 0 {
		x.say("No market price.", "Kein Marktpreis.")
	} else if money {
		spread := .5
		if x.test(ctx, trade, 2) {
			spread = .1
		}
		cost := math.Floor(100 * price * randomVariation(spread, x.luck(ctx, false)))
		if cost > math.MaxInt16 {
			x.failed(ctx, "Overflow")
			return
		}
		x.say(fmt.Sprintf("Material cost: about %.0f hundredths of a shilling.", cost), fmt.Sprintf("Materialwert: etwa %.0f Hundertstel Schilling.", cost))
	} else {
		place, err := x.locationOfUntil(ctx, gameObject{kind: restCharacter, id: x.id}, gobHabitation, gobArea)
		if err != nil {
			x.err = err
			return
		}
		if place.kind == gobHabitation {
			var buy float64
			x.err = x.db.QueryRowContext(ctx, `SELECT coalesce(max(dd_buy_price),0) FROM trel_market_x_item WHERE fi_market=? AND fi_item=?`, place.id, x.item).Scan(&buy)
			if x.err != nil {
				return
			}
			if buy != 0 {
				price = buy
			} else {
				market, err := x.townData(ctx, place.id, 1, true)
				if err != nil {
					x.err = err
					return
				}
				price /= i.average(market.supply, false)
			}
		}
		x.test(ctx, trade, 2) // #149: both results use .1
		worth := math.Floor(float64(float32(price)) * randomVariation(.1, x.luck(ctx, false)))
		if worth > math.MaxInt32 {
			x.failed(ctx, "Overflow")
			return
		}
		x.say(fmt.Sprintf("Estimated price: about %.0f shillings.", worth), fmt.Sprintf("Geschätzter Preis: etwa %.0f Schilling.", worth))
	}
	if importance > 0 {
		n := min(3, importance) - 1
		x.say([]string{"Important.", "Quite important.", "Very important."}[n], []string{"Wichtig.", "Ziemlich wichtig.", "Sehr wichtig."}[n])
	}
}
