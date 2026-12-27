// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"math"
	"math/rand/v2"
	"slices"
)

// Taverns_Choose_And_Start_Tavern and Taverns_Main_Event_Handling
// (msim_character_actions_information:2001,3453). A generic visit can
// still randomly select a famous tavern, after admission and payment.
type tavernType struct {
	rate                       float64
	weights                    [10]float64
	entry, rumor, folks, items []int
}

var tavernTypes = [...]tavernType{
	{1.5, [10]float64{5, 5, 5, 5, 5, 5, 5, 5, 5, 5}, []int{2627, 2628, 2630, 2633, 2634, 2639, 2635}, []int{2642, 2644, 2645, 2647, 2648, 2649, 2654}, []int{2724, 2725, 2726, 2727, 2728, 2729, 2730}, []int{2732, 2733, 2734, 2735, 2736, 2737}},
	{2, [10]float64{5, 5, 5, 5, 5, 5, 5, 5, 5, 5}, nil, nil, []int{2724, 2725, 2727, 2728, 2729, 2730}, []int{2732, 2733, 2735, 2736, 2737, 2738}},
	{3, [10]float64{5, 3, 7, 8, 9, 9, 2, 1, 1, 5}, []int{2627, 2630, 2633, 2634, 2640}, []int{2642, 2645, 2646, 2649, 2652, 2654}, []int{2724, 2725, 2726, 2727, 2728, 2730, 2731}, []int{2732, 2733, 2734, 2738}},
	{.5, [10]float64{4, 2, 8, 7, 9, 5, 2, 4, 1, 2}, []int{2627, 2632, 2636, 2638, 2641}, []int{2643, 2646, 2648, 2651, 2653}, []int{2724, 2726, 2728, 2731}, []int{2732, 2737, 2738}},
	{1, [10]float64{7, 5, 3, 3, 5, 5, 9, 7, 6, 6}, []int{2629, 2631, 2635, 2639, 2640}, []int{2642, 2647, 2648, 2649, 2650, 2652}, []int{2724, 2727, 2728, 2729, 2730, 2731}, []int{2732, 2734, 2735, 2737}},
	{1, [10]float64{9, 4, 4, 3, 4, 6, 6, 7, 9, 4}, []int{2629, 2631, 2637, 2638}, []int{2643, 2644, 2650, 2652}, []int{2724, 2726, 2730, 2731}, []int{2732, 2733, 2735, 2737, 2738}},
	{1, [10]float64{3, 5, 2, 3, 5, 8, 7, 1, 6, 8}, []int{2628, 2629, 2631, 2637}, []int{2642, 2644, 2645, 2647, 2650}, []int{2724, 2727, 2729, 2730}, []int{2732, 2733, 2735, 2736, 2738}},
	{2, [10]float64{6, 6, 7, 6, 7, 7, 5, 4, 4, 7}, []int{2627, 2630, 2632, 2635, 2638, 2639, 2641}, []int{2643, 2645, 2648, 2651, 2654}, []int{2724, 2725, 2728, 2731}, []int{2732, 2733, 2734, 2736}},
	{3, [10]float64{4, 2, 3, 7, 9, 8, 6, 8, 4, 5}, []int{2630, 2632, 2636, 2639, 2641}, []int{2643, 2646, 2648, 2651, 2653, 2654}, []int{2724, 2725, 2726, 2727, 2731}, []int{2732, 2733, 2734, 2737, 2738}},
}

type tavernVisit struct {
	*simulation
	o                executionOrder
	r                *orderResult
	visitors         []restMember
	kind, background int
	locals           []int
	rumors           []tavernRumor
	seduced          map[int]int
}

func (v *tavernVisit) say(ctx context.Context, id int, en, de []any) error {
	return v.orderText(ctx, v.o, v.r, id, en, de)
}

func (v *tavernVisit) pick(ids []int) int { return ids[v.randomSelect(0, len(ids))] }

func (v *tavernVisit) enter(ctx context.Context, location gameObject) error {
	var water, minority bool
	var inns []int
	if location.kind == gobHabitation {
		err := v.db.QueryRowContext(ctx, `SELECT coalesce(db_on_river_or_lake OR db_on_coast,0),coalesce(fi_background_information,0),
 EXISTS(SELECT 1 FROM tkey_urban_pop_group JOIN trel_urban_pop_subgroup ON fi_urban_pop_group=id_urban_pop_group WHERE fi_habitation=?1)
 FROM tkey_habitation WHERE id_habitation=?1`, location.id).Scan(&water, &v.background, &minority)
		if err != nil {
			return err
		}
		var n int
		for _, p := range v.visitors {
			n += p.amount
		}
		inns, err = v.tradeRows(ctx, tradeID, `SELECT id_building FROM tkey_building JOIN tfix_building_type ON fi_building_type=id_building_type
 WHERE fi_habitation=? AND db_public AND db_working AND db_inhabitated AND db_serve_intoxicants AND db_entertainment AND dl_maximum_visitors>=? ORDER BY id_building`, location.id, n)
		if err != nil {
			return err
		}
	}
	for {
		v.kind = v.randomSelect(0, len(tavernTypes))
		if !(v.kind == 1 && len(inns) == 0 || v.kind == 2 && !water || v.kind == 8 && location.kind != gobHabitation) {
			break
		}
	}
	if v.kind == 1 {
		var entry int
		if err := v.db.QueryRowContext(ctx, `SELECT coalesce(fi_entry_text,0) FROM tkey_building WHERE id_building=?`, v.pick(inns)).Scan(&entry); err != nil {
			return err
		}
		if entry > 0 {
			v.random.Float64() // picture roll; reports are text-only
			return v.say(ctx, entry, nil, nil)
		}
	} else if v.kind == 8 {
		if minority {
			v.random.Float64()
		} else {
			v.kind = 0
		} // selected race/people are unused
	}
	ids := tavernTypes[v.kind].entry
	if ids == nil {
		ids = tavernTypes[0].entry
	}
	return v.say(ctx, v.pick(ids), nil, nil)
}

func (v *tavernVisit) weighted(weights []float64) int {
	var total float64
	for _, w := range weights {
		total += w
	}
	r := v.random.Float64() * total
	for i, w := range weights {
		r -= w
		if r < 0 {
			return i
		}
	}
	return len(weights) - 1
}

func (s *simulation) tavernEvents(ctx context.Context, o executionOrder, r *orderResult, visitors []restMember, location gameObject, buildingID int, spent, hidden float64, significance int) error {
	v := tavernVisit{simulation: s, o: o, r: r, visitors: visitors}
	if buildingID > 0 {
		return v.unsupported(ctx, "specific taverns", "bestimmte Tavernen")
	}
	if location.kind == gobHabitation {
		if err := v.localVisitors(ctx, location.id); err != nil {
			return err
		}
	}
	if significance > 0 {
		if err := v.listen(ctx, location, spent*.4, significance); err != nil {
			return err
		}
	}
	if significance != 0 {
		spent *= .6
	}
	// Random_Reset: 100 event streams per location. Do not consume the
	// scheduler's stream for each line of the report.
	old := s.random
	old.Float64()
	s.random = rand.New(rand.NewPCG(uint64((100000+location.id)*100+s.randomSelect(0, 100)), 0))
	defer func() { s.random = old }()
	var dislike float64
	if location.kind == gobHabitation {
		var err error
		dislike, err = v.townDislike(ctx, location.id)
		if err != nil {
			return err
		}
	}
	if err := v.enter(ctx, location); err != nil {
		return err
	}
	if !slices.ContainsFunc(visitors, func(p restMember) bool { return p.kind == restCharacter }) {
		return v.say(ctx, s.randomSelect(2655, 2), nil, nil)
	}
	t := tavernTypes[v.kind]
	for i, factor := range [...]float64{.55, .9, 1.5, 1, 1, 1, .7, 1.5, .65, .85} {
		t.weights[i] *= math.Pow(factor, dislike)
	}
	limit := min(5, int(math.RoundToEven(t.rate*spent*randomVariation(2, s.random.Float64()))))
	// Post-tested loop, including when limit is zero (#160). Flush all
	// outstanding rumors even after the time or event budget expires.
	for count := 0; ; count++ {
		event := 1
		if spent > 0 && count <= limit {
			for {
				event = 1 + v.weighted(t.weights[:])
				if !(event == 1 && len(v.rumors) == 0 || event == 2 && len(v.locals) == 0) {
					break
				}
			}
		}
		minutes := [...]float64{0, 0, 30, 15, 120, 15, 5, 240, 20, 120, 60}
		if event == 2 {
			used, err := v.meet(ctx, 30.0/1440*randomVariation(4, s.random.Float64()))
			if err != nil {
				return err
			}
			spent -= used
		} else {
			if err := v.event(ctx, event); err != nil {
				return err
			}
			spent -= minutes[event] / 1440 * randomVariation(4, s.random.Float64())
		}
		if len(v.rumors) == 0 && (spent <= 0 || count+1 >= limit) {
			first := 2659
			if count+1 <= 2 {
				first = 2657
			}
			if err := v.say(ctx, s.randomSelect(first, 2), nil, nil); err != nil {
				return err
			}
			return v.afterSeduction(ctx)
		}
	}
}

func (v *tavernVisit) unsupported(ctx context.Context, en, de string) error {
	return v.actionFeedback(ctx, v.o, v.r, "Tavern event not supported yet: "+en+".", "Tavernenereignis noch nicht unterstützt: "+de+".")
}

func (v *tavernVisit) event(ctx context.Context, event int) error {
	t := tavernTypes[v.kind]
	switch event {
	case 1:
		return v.tell(ctx)
	case 3:
		return v.unsupported(ctx, "fight", "Kampf")
	case 4:
		return v.contest(ctx)
	case 5:
		if v.random.Float64() < .04 && v.background > 0 {
			en, de, _ := v.getText(ctx, v.background)
			return v.say(ctx, v.randomSelect(2779, 2), []any{en}, []any{de})
		}
		return v.say(ctx, v.pick(t.folks), nil, nil)
	case 6:
		return v.say(ctx, v.pick(t.items), []any{1}, []any{1})
	case 7:
		return v.gamble(ctx)
	case 8:
		return v.unsupported(ctx, "robbery", "Diebstahl")
	case 9:
		return v.seduce(ctx)
	default:
		return v.unsupported(ctx, "quest", "Auftrag")
	}
}
