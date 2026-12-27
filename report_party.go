// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Fill_All_Report_Tables (morg_player_report_generate_all:490–570). A
// roster entry grants no access to the member's character cross tables.
const reportParty = `WITH p AS (SELECT * FROM tkey_Mystic_Realms_position WHERE id_position=?1 AND fi_game=?2),
characters AS (SELECT id_character,fi_current_equipment,fi_travel_equipment,fi_combat_equipment
 FROM tkey_character JOIN p ON cf_ordering_game_position=id_position
 WHERE db_show_character_data AND id_character>0),
groups_visible AS (SELECT id_group FROM tkey_group JOIN p ON cf_ordering_game_position=id_position
 WHERE db_show_group_data AND id_group>0),
items AS (SELECT id_item,coalesce(CASE WHEN db_alternative_language THEN ds_item_name_german END,ds_item_name,'') AS name,
 db_money,dn_money_value,db_edible,dn_food_supply_value FROM tkey_item,p WHERE id_item>0),
stores(owner,id,fi_item,amount,condition) AS (
 SELECT 'c',id_character,fi_item,dl_amount+dn_fraction,dn_item_condition FROM characters JOIN trel_character_x_item ON fi_character=id_character
 UNION ALL SELECT 'g',id_group,fi_item,dl_amount+dn_fraction,dn_item_condition FROM groups_visible JOIN trel_group_x_item ON fi_group=id_group
), sets AS (
 SELECT id_character,fi_current_equipment,0 AS mode,fi_travel_equipment AS equip FROM characters
 UNION ALL SELECT id_character,fi_current_equipment,1,fi_combat_equipment FROM characters
), equipment AS MATERIALIZED (
 SELECT * FROM tdta_equipment WHERE id_equipment IN (SELECT equip FROM sets WHERE equip>0)
), slots(equip,slot,item,amount,zone) AS (
 SELECT id_equipment,'clinch',fi_clinch_weapon,1,0 FROM equipment
 UNION ALL SELECT id_equipment,'melee',fi_melee_weapon,1,0 FROM equipment
 UNION ALL SELECT id_equipment,'secondary',fi_secondary_melee_weapon,1,0 FROM equipment
 UNION ALL SELECT id_equipment,'ranged',fi_ranged_weapon,1,0 FROM equipment
 UNION ALL SELECT id_equipment,'mount',fi_mount,1,0 FROM equipment
 UNION ALL SELECT fi_equipment,'worn',fi_item,dl_amount,fi_body_zone FROM equipment JOIN trel_equipment_x_item_worn ON fi_equipment=id_equipment
), contents AS (
 SELECT equip,group_concat(printf('%s%s: #%d %s × %d',slot,
 iif(slot='worn',' '||coalesce(CASE WHEN db_alternative_language THEN ds_body_zone_name_german END,
 ds_body_zone_name,'zone #'||zone),''),item,name,amount),'; ' ORDER BY slot,item,zone) AS gear
 FROM slots JOIN items ON id_item=item LEFT JOIN tfix_body_zone ON id_body_zone=zone,p GROUP BY equip
), details(owner,id,kind,seq,label,value,condition) AS (
 SELECT 'g',id_group,'member',id_character,printf('member c#%d %s%s; health',id_character,
 coalesce(CASE WHEN db_alternative_language THEN cf_name_presented_german END,cf_name_presented,
 trim(coalesce(ds_first_name,'')||' '||coalesce(ds_family_name,''))),iif(db_imprisoned,' (prisoner)','')),dd_current_health,NULL
 FROM groups_visible JOIN tkey_character c ON id_group=fi_soul_in_group OR (db_separated_soul AND id_group=c.fi_group),p WHERE id_character>0
 UNION ALL SELECT 'g',id_group,'soldiers',id_soldier_unit,printf('so#%d: %d %s%s; unwounded',id_soldier_unit,dl_amount,
 coalesce(CASE WHEN db_alternative_language THEN ds_soldier_type_name_german END,ds_soldier_type_name,'soldiers'),
 iif(db_prisoners,' (prisoners)','')),dn_unwounded,NULL
 FROM groups_visible JOIN tkey_soldier_unit u ON u.fi_group=id_group LEFT JOIN tkey_soldier_type ON id_soldier_type=u.fi_soldier_type,p
 WHERE id_soldier_unit>0
 UNION ALL SELECT owner,id,'item',fi_item,printf('item #%d %s%s%s',fi_item,name,
 iif(db_money,printf(' (money: %g each)',dn_money_value),''),iif(id_item=2 OR (db_edible AND dn_food_supply_value>0),' (provisions)','')),amount,condition
 FROM stores JOIN items ON id_item=fi_item
 UNION ALL SELECT 'c',id_character,'skill',fi_skill,printf('skill #%d %s',fi_skill,
 coalesce(CASE WHEN db_alternative_language THEN ds_skill_name_german END,ds_skill_name)),dn_effective_skill_level,NULL
 FROM characters JOIN trel_character_x_skill ON fi_character=id_character JOIN tfix_skill ON id_skill=fi_skill,p WHERE db_momentarily_forgotten=0
 UNION ALL SELECT 'c',id_character,'equipment',mode,printf('%s (%d): %s%s%s',iif(mode=0,'travel','combat'),mode,
 iif(id_equipment IS NULL,'missing','set #'||id_equipment),iif(id_equipment=fi_current_equipment,' (current)',''),
 coalesce('; '||gear,'')),NULL,NULL
 FROM sets LEFT JOIN equipment ON id_equipment=sets.equip LEFT JOIN contents USING(equip)
) SELECT owner,id,kind,label,coalesce(value,0),coalesce(condition,0) FROM details ORDER BY owner,id,kind,seq`

// Materialize before Report_Round, which can write a warning (#124).
func (s *simulation) writePartyReport(ctx context.Context, b *strings.Builder, position int) error {
	type detail struct {
		owner, kind, label string
		id                 int
		value, condition   float64
	}
	rows, err := s.tradeRows(ctx, func(r *sql.Rows, d *detail) error {
		return r.Scan(&d.owner, &d.id, &d.kind, &d.label, &d.value, &d.condition)
	}, reportParty, position, s.game)
	if err != nil || len(rows) == 0 {
		return err
	}
	b.WriteString("\nParty details\n")
	for _, d := range rows {
		fmt.Fprintf(b, "%s#%d %s", d.owner, d.id, moveHeader.ReplaceAllString(d.label, "$1(****)"))
		switch d.kind {
		case "member", "soldiers":
			fmt.Fprintf(b, " %d%%", 25*s.populationRound(4*d.value))
		case "skill":
			fmt.Fprintf(b, ": %g", s.reportRound(ctx, d.value, 2.2))
		case "item":
			if d.owner == "c" {
				d.value = roundEven(d.value, 4)
			}
			fmt.Fprintf(b, ": %g; condition %.0f%%", s.reportRound(ctx, d.value, 3), 100*roundEven(d.condition, 2))
		}
		b.WriteByte('\n')
	}
	return nil
}
