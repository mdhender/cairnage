// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"math/bits"
	"strings"
)

func init() {
	playerActions["EQUP"] = playerAction{routine: "myr_EQUiP", kinds: []int{restCharacter}, maxParams: -1,
		params: func(args []argument) bool { return checkBool(args, 0, false) }, run: (*simulation).equip}
}

// myr_EQUiP (morg_player_order_code:5060) and Equip (msim_character_actions:1736).
func (s *simulation) equip(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	combat := optionalBool(args, 1, true)
	items := make([]int, max(5, len(args)-2))
	for i := 2; i < len(args); i++ {
		id, err := s.orderItemID(ctx, args[i].text)
		if err != nil {
			return r, err
		}
		items[i-2] = id
	}
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	p := people[0]
	var old, next, sex int
	var quick, agile float64
	err := s.db.QueryRowContext(ctx, `SELECT fi_current_equipment,coalesce(iif(?,fi_combat_equipment,fi_travel_equipment),0),fi_sex,dn_quickness,dn_agility
 FROM tkey_character WHERE id_character=?`, combat, p.id).Scan(&old, &next, &sex, &quick, &agile)
	if err != nil {
		return r, err
	}
	if next == 0 {
		// Equip writes DMax+1 before creating that row. Handle the trigger
		// failure here instead of rolling back the entire simulation (#140).
		s.record(ctx, true, "msim_character_actions: Equip", "T_tkey_character_4UTrig: missing tdta_equipment row")
		r.status = 0
		return r, nil
	}
	date, datum, err := s.restDate(ctx)
	if err != nil {
		return r, err
	}
	set := 1
	if combat {
		set = 2
	}
	if err := s.orderText(ctx, o, &r, s.randomSelect(1300, 2), []any{p.en, date, set, sex}, []any{p.de, datum, set, sex}); err != nil {
		return r, err
	}
	// No items or a sole zero means switch only. Otherwise save even if
	// switching will fail, padding omitted standard slots with item 0 (#145).
	if len(args) > 3 || items[0] != 0 {
		if err := s.saveEquipment(ctx, o, &r, next, sex, items); err != nil {
			return r, err
		}
	}
	// Switch_Equipment with b_force_check (mstd_character:7385). Grouping
	// by item and zone counts every piece once when old == next (#145).
	type change struct{ amount, zone int }
	changes, err := s.tradeRows(ctx, func(rows *sql.Rows, c *change) error { return rows.Scan(&c.amount, &c.zone) },
		`SELECT max(dl_amount)-iif(count(*)=1,0,min(dl_amount)),fi_body_zone FROM trel_equipment_x_item_worn
 WHERE fi_equipment IN (?,?) GROUP BY fi_item,fi_body_zone`, old, next)
	if err != nil {
		return r, err
	}
	seconds := 0.
	for _, c := range changes {
		seconds += 5 * float64(c.amount) * float64(max(1, bits.OnesCount32(uint32(c.zone))))
	}
	if seconds > 0 {
		ability, err := s.currentAbleness(ctx, p.id, true, true)
		if err != nil {
			return r, err
		}
		wearer := supplyPerson{simulation: s, id: p.id}
		seconds *= randomVariation(.2, wearer.luck(ctx, false)) * ability * attributeEffect(quick) * math.Sqrt(attributeEffect(agile))
	}
	const workDay = 36000
	if seconds > p.time*workDay {
		r.status = 5
		return r, s.reduceTime(ctx, people, 0, p.time, r.status)
	}
	// The continuous spell routines make no state changes (#141).
	if _, err := s.db.ExecContext(ctx, `UPDATE tkey_character SET fi_current_equipment=? WHERE id_character=?`, next, p.id); err != nil {
		return r, err
	}
	r.status = 7
	return r, s.reduceTime(ctx, people, seconds/workDay, p.time, r.status)
}

// Equip_Change_Single_Item reports only standard slots. Worn items are
// requested quantities, not limited by ownership until used by travel etc.
func (s *simulation) saveEquipment(ctx context.Context, o executionOrder, r *orderResult, set, sex int, items []int) error {
	var prev [5]int
	err := s.db.QueryRowContext(ctx, `SELECT fi_clinch_weapon,fi_melee_weapon,fi_secondary_melee_weapon,fi_ranged_weapon,fi_mount
 FROM tdta_equipment WHERE id_equipment=?`, set).Scan(&prev[0], &prev[1], &prev[2], &prev[3], &prev[4])
	if err != nil {
		return err
	}
	var zero bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_item WHERE id_item=0)`).Scan(&zero); err != nil {
		return err
	}
	var changed, kept [2][]string
	var fields []string
	var values []any
	for i, slot := range [...]struct{ field, en, de string }{
		{"fi_clinch_weapon", "clinch weapon", "Handgemengewaffe"}, {"fi_melee_weapon", "melee weapon", "Nahkampfwaffe"},
		{"fi_secondary_melee_weapon", "secondary melee weapon", "zweite Nahkampfwaffe"}, {"fi_ranged_weapon", "ranged weapon", "Fernkampfwaffe"},
		{"fi_mount", "mount", "Reittier"},
	} {
		id := items[i]
		if id == 0 && (!zero || prev[i] == 0) {
			continue
		}
		en, de := "nothing", "nichts"
		if id != 0 {
			en, de, err = s.marketItemName(ctx, id, false)
			if err != nil {
				return err
			}
		}
		list := &kept
		if id != prev[i] {
			fields = append(fields, slot.field+"=?")
			values = append(values, id)
			list = &changed
		}
		list[0] = append(list[0], en+" as "+slot.en)
		list[1] = append(list[1], de+" als "+slot.de)
	}
	if len(fields) > 0 {
		if _, err := s.db.ExecContext(ctx, `UPDATE tdta_equipment SET `+strings.Join(fields, ",")+` WHERE id_equipment=?`, append(values, set)...); err != nil {
			return err
		}
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM trel_equipment_x_item_worn WHERE fi_equipment=?`, set); err != nil {
		return err
	}
	for _, id := range items[5:] {
		res, err := s.db.ExecContext(ctx, `INSERT INTO trel_equipment_x_item_worn(fi_equipment,fi_item,fi_body_zone,dl_amount)
 SELECT ?,id_item,fi_body_zone,1 FROM tkey_item WHERE id_item=? AND fi_body_zone IS NOT NULL
 ON CONFLICT(fi_equipment,fi_item,fi_body_zone) DO UPDATE SET dl_amount=dl_amount+1`, set, id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			s.record(ctx, true, "msim_character_actions: Equip", fmt.Sprintf("Item #%d does not exist", id))
		}
	}
	text := 1304
	switch {
	case len(changed[0])+len(kept[0]) == 0:
		return nil
	case len(changed[0]) == 0:
		text, changed = 1303, kept
	case len(kept[0]) == 0:
		text = 1302
	}
	args := func(lang int) []any {
		return []any{sex, strings.Join(changed[lang], ", "), strings.Join(kept[lang], ", ")}
	}
	return s.orderText(ctx, o, r, s.randomSelect(text, 1), args(0), args(1))
}
