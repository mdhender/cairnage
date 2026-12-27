// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"cmp"
	"context"
	"database/sql"
	"math"
	"slices"
)

// A mobile stack is itself a traveler, even when nobody rides it. The
// people come first so guide, leadership and charting use their own loads.
type travelTransport struct {
	people                           *walkingParty
	members                          []transportMember
	modes                            map[int]transportMode
	terrain                          map[[3]int]float64 // race, mode, terrain
	rolls                            map[int]float64
	rollX, rollY                     int
	dayControl, nightControl, needed float64
}

type transportMember struct {
	partyWalker
	amount  int
	mounted bool
	allowed [4]bool // open water, coast, navigable river, shallow river
	options []transportOption
}

type transportMode struct {
	id                                      int
	aerial, aquatic, etheral, ignoreTerrain bool
	overload, threshold, weather, variation float64
}

type transportOption struct {
	id    int
	speed float64
}

// Make_Travel_Character, Make_Travel_Group and Load_Character_Mounts
// (msim_movement:2637,2789,2167). Only a matching personal stack counts
// as the mount in current equipment. A soldier type supplies its own stack.
func (j *walkJourney) loadTransport(ctx context.Context, people []restMember) (string, string, error) {
	type item struct {
		kind, owner, group, race, mode                               int
		amount, condition, weight, capacity, control, speed, stealth float64
		mount                                                        bool
		allowed                                                      [4]bool
	}
	items, err := j.tradeRows(ctx, func(rows *sql.Rows, i *item) error {
		return rows.Scan(&i.kind, &i.owner, &i.group, &i.amount, &i.condition, &i.mount, &i.race, &i.mode, &i.speed, &i.weight, &i.capacity, &i.control, &i.stealth, &i.allowed[0], &i.allowed[1], &i.allowed[2], &i.allowed[3])
	}, `WITH groups AS (SELECT id_group FROM tkey_group WHERE ?1 AND (id_group=?2 OR fi_parent_group=?2)),
 stacks(kind,owner,grp,item,amount,cond,mount,bonus) AS (
 SELECT 12,fi_group,fi_group,fi_item,dl_amount+dn_fraction,dn_item_condition,0,0 FROM trel_group_x_item WHERE fi_group IN groups
 UNION ALL SELECT 6,id_character,c.fi_group,x.fi_item,x.dl_amount+x.dn_fraction,x.dn_item_condition,coalesce(e.fi_mount=x.fi_item,0),0
 FROM trel_character_x_item x JOIN tkey_character c ON id_character=x.fi_character LEFT JOIN tdta_equipment e ON id_equipment=c.fi_current_equipment AND id_equipment>0
 WHERE (NOT ?1 AND id_character=?2) OR (id_character>0 AND c.fi_group IN groups)
 UNION ALL SELECT 25,id_soldier_unit,u.fi_group,t.fi_mount,u.dl_amount,1,u.db_travel_mounted,t.di_mounted_speed_bonus
 FROM tkey_soldier_unit u JOIN tkey_soldier_type t ON id_soldier_type=u.fi_soldier_type WHERE u.fi_group IN groups AND u.db_equipped AND t.fi_mount>0)
 SELECT kind,owner,grp,amount,cond,mount,iif(kind=25,0,fi_enslaved_being_race),tkey_item.fi_travel_mode,di_travel_speed+bonus,dn_weight,dn_carrying_capacity,dn_control_needed,
 coalesce(iif(g.dn_applying_stealth<0,g.dn_applying_stealth,max(g.dn_applying_stealth,p.dn_applying_stealth)),0),
 coalesce(s.db_go_open_water,1),coalesce(s.db_go_coast,1),coalesce(s.db_go_navigable_river,1),coalesce(s.db_go_other_river,1)
 FROM stacks JOIN tkey_item ON id_item=item LEFT JOIN tkey_group g ON g.id_group=grp LEFT JOIN tkey_group p ON p.id_group=?2
 LEFT JOIN tfix_ship_type s ON s.id_ship_type=fi_ship_type AND fi_ship_type>0
 WHERE tkey_item.fi_travel_mode>0 OR kind=25 ORDER BY CASE kind WHEN 12 THEN 1 WHEN 6 THEN 2 ELSE 3 END,grp<>?2,owner,item`, j.party != nil, j.id)
	if err != nil {
		return "", "", err
	}
	races := []int{j.race}
	if j.party != nil {
		races = j.party.races
	}
	options := make(map[int][]transportOption)
	for _, i := range items {
		if i.race > 0 && j.party != nil && !slices.Contains(races, i.race) {
			races = append(races, i.race)
		}
	}
	for _, race := range races {
		opts, err := j.tradeRows(ctx, func(rows *sql.Rows, o *transportOption) error { return rows.Scan(&o.id, &o.speed) }, `SELECT fi_travel_mode,di_standard_speed FROM trel_race_travel_speed WHERE fi_race=? ORDER BY fi_travel_mode`, race)
		if err != nil {
			return "", "", err
		}
		options[race] = opts
	}
	t := &travelTransport{people: j.party, modes: make(map[int]transportMode), terrain: make(map[[3]int]float64), rolls: make(map[int]float64)}
	if j.party == nil {
		w := partyWalker{race: j.race, home: j.home, guide: 1, nocturnal: j.nocturnal, ability: j.ableness, hindrance: j.hindrance, capacity: 7 * j.strength, scout: walkingSkill{j.scoutLevel, j.physScout}, chart: walkingSkill{j.chartLevel, j.physChart}}
		w.itemBonus = j.duty - 2*min(1, math.Abs(j.stealth))
		w.bonus = w.itemBonus + walkLog(j.conRel) + walkLog(max(w.ability, walkZero)) + walkLog(max(w.hindrance, walkZero))
		if err := j.db.QueryRowContext(ctx, `SELECT dn_weight,dn_intelligence FROM tkey_character WHERE id_character=?`, j.id).Scan(&w.passengerWeight, &w.control); err != nil {
			return "", "", err
		}
		w.control = mentalHandicap(w.control, 3)
		carried, weight, err := j.walkCarried(ctx, j.id)
		if err != nil {
			return "", "", err
		}
		w.carried = carried
		w.passengerWeight += weight
		t.people = &walkingParty{members: []partyWalker{w}, persons: 1}
	}
	owners := make(map[[2]int]int, len(people))
	for k, w := range t.people.members {
		owners[[2]int{people[k].kind, people[k].id}] = k
		t.members = append(t.members, transportMember{partyWalker: w, amount: people[k].amount, options: options[w.race]})
		if w.nocturnal {
			t.nightControl += w.control
		} else {
			t.dayControl += w.control
		}
	}
	for _, i := range items {
		// The missing stealth_apply field causes a bare Resume loop (#136).
		if i.kind == restSoldier && i.group != j.id {
			return "Travel with mounted soldiers in a subgroup is not supported.", "Reisen mit berittenen Soldaten in einer Untergruppe werden nicht unterstützt.", nil
		}
		w := partyWalker{group: i.group, race: i.race, passengerWeight: i.amount * i.weight, ability: i.condition, capacity: i.capacity, control: i.control}
		if j.party != nil {
			w.capacity *= i.amount
			w.control *= i.amount
		}
		w.itemBonus = -2 * min(1, math.Abs(i.stealth))
		if k, ok := owners[[2]int{i.kind, i.owner}]; ok {
			if i.mount {
				t.members[k].mounted = true
			}
			w.itemBonus = t.members[k].itemBonus
		}
		w.bonus = w.itemBonus + walkLog(max(i.condition, walkZero))
		m := transportMember{partyWalker: w, amount: int(math.RoundToEven(i.amount)), allowed: i.allowed}
		if i.race > 0 {
			if j.party == nil { // missing rs!fi_race exits Make_Travel_Character (#136)
				t.members = append(t.members, transportMember{})
				break
			}
			m.options = options[i.race]
			t.people.persons += m.amount
		} else if i.mode > 0 {
			m.options = []transportOption{{i.mode, i.speed}}
		}
		t.members = append(t.members, m)
		t.needed += w.control
	}
	modes, err := j.tradeRows(ctx, func(rows *sql.Rows, m *transportMode) error {
		return rows.Scan(&m.id, &m.aerial, &m.aquatic, &m.etheral, &m.ignoreTerrain, &m.overload, &m.threshold, &m.weather, &m.variation)
	}, `SELECT id_travel_mode,db_aerial,db_aquatic,db_etheral,db_ignore_terrain_costs,dn_overload_per_speed_penalty,dn_bad_weather_threshold,dn_bad_weather_speed_bonus,dn_random_speed_variation FROM tfix_travel_mode WHERE id_travel_mode>0`)
	if err != nil {
		return "", "", err
	}
	for _, m := range modes {
		t.modes[m.id] = m
	}
	for _, race := range races {
		type terrainBonus struct {
			mode, terrain int
			bonus         float64
		}
		bonuses, err := j.tradeRows(ctx, func(rows *sql.Rows, b *terrainBonus) error {
			return rows.Scan(&b.mode, &b.terrain, &b.bonus)
		}, `SELECT fi_travel_mode,fi_terrain_type,di_speed_bonus FROM trel_race_terrain_speed_bonus WHERE fi_race=?`, race)
		if err != nil {
			return "", "", err
		}
		for _, b := range bonuses {
			t.terrain[[3]int{race, b.mode, b.terrain}] = b.bonus
		}
	}
	j.transport = t
	return "", "", nil
}

func (m transportMode) compatible(water bool) bool { return m.aerial || m.aquatic == water }

// Select_Travel_Modes (4170). When a compatible preference is unavailable
// the fallback loop exits on its FIRST match, not the fastest (#134).
func (j *walkJourney) selectTransport(a walkingArea) []transportOption {
	t := j.transport
	preferred := t.modes[j.mode]
	if preferred.etheral {
		if j.enforce {
			return nil
		}
		preferred = transportMode{}
	}
	compatible := preferred.compatible(a.water)
	if preferred.id != 0 && !compatible && j.enforce {
		return nil
	}
	choices := make([]transportOption, len(t.members))
	for i, w := range t.members {
		// Ship_Can_Go_Here is skipped in fastest mode.
		if a.water && preferred.id > 0 && i >= len(t.people.members) && !w.allowed[a.waterway] {
			break
		}
		best := transportOption{speed: -15}
		for _, o := range w.options {
			mode := t.modes[o.id]
			if mode.id == 0 || !mode.compatible(a.water) {
				continue
			}
			o.speed += w.footBonus + t.terrain[[3]int{w.race, o.id, a.terrain}] + a.temperature
			if !mode.ignoreTerrain {
				o.speed += a.cost
			}
			if a.weather < mode.threshold {
				o.speed += mode.weather
			}
			if o.id == preferred.id {
				best = o
				break
			}
			if preferred.id > 0 && compatible {
				if !j.enforce && best.id == 0 {
					best = o
				}
			} else if o.speed > best.speed {
				best = o
				if a.water && preferred.id > 0 {
					break
				}
			}
		}
		choices[i] = best
	}
	return choices
}

// Set_Item_Nocturnalness (3418): insufficient control uses the larger
// pool. Otherwise at night assign slowest stacks to nocturnal handlers first.
func (t *travelTransport) itemNight(choices []transportOption, night bool) []bool {
	flags := make([]bool, len(choices))
	day, noc, need := t.dayControl, t.nightControl, t.needed
	var order []int
	for i := len(t.people.members); i < len(choices); i++ {
		switch {
		case need > day+noc:
			flags[i] = noc > day
		case night && need <= noc:
			flags[i] = true
		case night && noc > 0:
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(i, k int) int { return cmp.Compare(choices[i].speed, choices[k].speed) })
	for _, i := range order {
		if noc <= 0 || need <= 0 {
			break
		}
		n := t.members[i].control
		need -= n
		if n <= noc {
			flags[i] = true
			noc -= n
		} else {
			noc -= max(0, n-day)
			day = max(0, day-n)
		}
	}
	return flags
}

// Speed_Calculation (:1828). Day wins ties. Explicit day-only travel
// is refused before loading the party (#114).
func (j *walkJourney) speed(a walkingArea) walkSpeed {
	choices := j.selectTransport(a)
	if choices == nil {
		return walkSpeed{standstill: true, total: -15}
	}
	// Get_Area_Data (4777) shares a mode's roll across all travelers,
	// periods, load trials and repeated calculations in the same area.
	t := j.transport
	if a.x != t.rollX || a.y != t.rollY {
		t.rollX, t.rollY = a.x, a.y
		clear(t.rolls)
	}
	for _, o := range choices {
		if _, ok := t.rolls[o.id]; !ok && o.id > 0 && t.modes[o.id].variation != 1 {
			t.rolls[o.id] = j.randomRoll()
		}
	}
	best := j.transportPeriod(a, choices, true)
	if j.night == nil {
		day := j.transportPeriod(a, choices, false)
		if best.standstill || !day.standstill && day.total >= best.total {
			best = day
		}
	}
	best.flying = !best.standstill
	for _, o := range choices {
		if o.id != 0 && !t.modes[o.id].aerial {
			best.flying = false
			break
		}
	}
	return best
}

type transportTrial struct {
	lowest, randomized float64
	enc                []float64
	stopped            bool
}

// Transportation_Effect compares the two load arrangements before applying
// leadership, guides or randomization. Even a stranded trial can win (#135).
func (j *walkJourney) transportPeriod(a walkingArea, choices []transportOption, night bool) walkSpeed {
	t := j.transport
	nocturnal := t.itemNight(choices, night)
	moving := false
	speeds := slices.Clone(choices)
	for i, w := range t.members {
		nocturnal[i] = nocturnal[i] || w.nocturnal
		if !night && nocturnal[i] || i < len(t.people.members) && w.ability < .01 {
			speeds[i].id = 0
		}
		if speeds[i].id == 0 {
			continue
		}
		moving = true
		speeds[i].speed += w.bonus - w.footBonus
		if night && !nocturnal[i] && !w.vision {
			speeds[i].speed -= 2
		}
		if j.party == nil && w.capacity == 0 { // handled division by zero
			return walkSpeed{standstill: true}
		}
	}
	if !moving {
		return walkSpeed{standstill: true, total: -15}
	}
	mounted := j.transportLoad(a, speeds, true)
	foot := j.transportLoad(a, speeds, false)
	best := foot
	if mounted.lowest >= foot.lowest || !mounted.stopped && foot.stopped {
		best = mounted
	}
	if best.stopped {
		return walkSpeed{standstill: true}
	}
	sp := t.people.finishSpeed(a, best.randomized, best.enc)
	if j.party == nil {
		sp.enc = best.enc[0]
	}
	return sp
}

func (j *walkJourney) transportLoad(a walkingArea, speeds []transportOption, mounted bool) transportTrial {
	t := j.transport
	type load struct {
		weight, capacity float64
		carriers         int
	}
	loads := make(map[int]load)
	passenger := func(i int) bool { return speeds[i].id == 0 || mounted && t.members[i].mounted }
	for i, w := range t.members {
		l := loads[w.group]
		if passenger(i) {
			l.weight += w.passengerWeight
		} else {
			l.weight += w.carried
			if w.capacity > 0 {
				l.capacity += w.capacity
				l.carriers += w.amount
			}
		}
		loads[w.group] = l
	}
	trial := transportTrial{lowest: math.Inf(1), randomized: math.Inf(1), enc: make([]float64, len(t.people.members))}
	for _, l := range loads {
		if l.carriers == 0 && (j.party == nil || l.weight > 0) {
			trial.stopped = true
		}
	}
	for i, w := range t.members {
		if passenger(i) {
			continue
		}
		l := loads[w.group]
		mode := t.modes[speeds[i].id]
		speed := speeds[i].speed
		enc := 1.
		if w.capacity > 0 && l.weight > 0 && l.carriers > 0 {
			// Solo shares equally by count; parties share by capacity within
			// each immediate group. Mobile stacks carry no possessions.
			weight := l.weight / l.capacity * w.capacity
			if j.party == nil {
				weight = l.weight / float64(l.carriers)
			}
			enc = currentEncumbranceFactorCalc(w.capacity, weight)
			speed -= max(0, weight/w.capacity-1) * mode.overload
		}
		if i < len(trial.enc) {
			trial.enc[i] = enc
		}
		road := 0.
		if a.onRoad && !mode.ignoreTerrain {
			road = 1
		}
		trial.lowest = min(trial.lowest, speed+road)
		if mode.variation != 1 {
			speed += walkLog(max(walkZero, speed*randomVariation(mode.variation, t.rolls[mode.id])))
		}
		trial.randomized = min(trial.randomized, speed+road)
	}
	if math.IsInf(trial.lowest, 1) {
		trial.lowest, trial.randomized = 0, 0
	}
	return trial
}
