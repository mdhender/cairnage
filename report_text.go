// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

// Fill_All_Report_Tables (:640–657) and Fill_Report_GOB_Event_Table (:1734).
// A direct address wins over a conflicting object link (#69). IN avoids
// repeating a report linked to multiple objects. Never require or change an
// output group (#7), and only print presentation lines, not executable orders.
const reportEvents = `WITH p AS (SELECT * FROM tkey_Mystic_Realms_position WHERE id_position=?1 AND fi_game=?2),
linked AS (
 SELECT fi_report FROM trel_report_x_character JOIN tkey_character ON fi_character=id_character
 JOIN p ON cf_ordering_game_position=id_position WHERE db_show_character_data
 UNION ALL SELECT fi_report FROM trel_report_x_group JOIN tkey_group ON fi_group=id_group
 JOIN p ON cf_ordering_game_position=id_position WHERE db_show_group_data
 UNION ALL SELECT fi_report FROM trel_report_x_building JOIN tkey_building ON fi_building=id_building
 JOIN p ON cf_ordering_game_position=id_position WHERE db_show_building_data
), orders AS (
 SELECT fi_execution_report,group_concat(coalesce(CASE WHEN db_alternative_language THEN ds_presentation_line_german END,
 ds_presentation_line),char(10) ORDER BY id_order_to_be_executed) AS lines
 FROM tdta_order_to_be_executed o JOIN p ON o.fi_game=p.fi_game AND o.fi_position=id_position
 WHERE fi_execution_report>0 GROUP BY fi_execution_report
)
SELECT printf('Day %g — %s',dl_module_day,coalesce(CASE WHEN db_alternative_language THEN ds_report_type_name_german END,
 ds_report_type_name,'Event')) || char(10) || coalesce(lines||char(10),'') ||
 coalesce(CASE WHEN db_alternative_language THEN dm_text_german END,dm_text,'')
FROM tdta_report r JOIN p ON r.fi_game=p.fi_game LEFT JOIN tfix_report_type ON id_report_type=fi_report_type
LEFT JOIN orders ON fi_execution_report=id_report
WHERE dl_module_day BETWEEN ?3 AND ?4 AND (db_show_compiler_report OR fi_report_type IS NOT 2)
 AND (fi_player_position=id_position OR (coalesce(fi_player_position,0)=0 AND id_report IN linked))
ORDER BY dl_module_day,id_report`

// Summaries follow the ownership cache and the player's display switches
// (:455–638, :695). Show both locations when the soul is separated.
const reportWorld = `WITH p AS (SELECT * FROM tkey_Mystic_Realms_position WHERE id_position=?1 AND fi_game=?2),
objects(kind,id,line) AS (
 SELECT 1,id_character,printf('Character #%d %s — %s; health %.1f%%, freshness %.1f%%',id_character,
 coalesce(CASE WHEN db_alternative_language THEN cf_name_presented_german END,cf_name_presented,
 trim(coalesce(ds_first_name,'')||' '||coalesce(ds_family_name,''))),
 CASE WHEN fi_body_map>0 THEN printf('map %d (%d,%d)',fi_body_map,fi_body_x_coord,fi_body_y_coord)
 WHEN fi_building>0 THEN 'building #'||fi_building WHEN fi_dungeon>0 THEN 'dungeon #'||fi_dungeon
 WHEN fi_group>0 THEN 'group #'||fi_group WHEN fi_habitation>0 THEN 'habitation #'||fi_habitation ELSE 'unknown' END,
 100*dd_current_health,100*dd_current_freshness) || CASE WHEN db_separated_soul THEN '; soul: ' ||
 CASE WHEN fi_soul_map>0 THEN printf('map %d (%d,%d)',fi_soul_map,fi_soul_x_coord,fi_soul_y_coord)
 WHEN fi_soul_in_building>0 THEN 'building #'||fi_soul_in_building WHEN fi_soul_in_dungeon>0 THEN 'dungeon #'||fi_soul_in_dungeon
 WHEN fi_soul_in_group>0 THEN 'group #'||fi_soul_in_group WHEN fi_soul_in_habitation>0 THEN 'habitation #'||fi_soul_in_habitation ELSE 'unknown' END ELSE '' END
 FROM tkey_character JOIN p ON cf_ordering_game_position=id_position WHERE db_show_character_data
 UNION ALL SELECT 2,id_group,printf('Group #%d %s — %s; leader: %s',id_group,
 coalesce(CASE WHEN db_alternative_language THEN ds_group_name_german END,ds_group_name),
 CASE WHEN fi_parent_group>0 THEN 'parent group #'||fi_parent_group WHEN fi_building>0 THEN 'building #'||fi_building
 WHEN fi_habitation>0 THEN 'habitation #'||fi_habitation WHEN fi_dungeon>0 THEN 'dungeon #'||fi_dungeon
 ELSE printf('map %d (%d,%d)',fi_map,fi_x_coord,fi_y_coord) END,
 CASE WHEN fi_leading_character>0 THEN 'c#'||fi_leading_character ELSE 'none' END)
 FROM tkey_group JOIN p ON cf_ordering_game_position=id_position WHERE db_show_group_data
 UNION ALL SELECT 3,id_building,printf('Building #%d %s — %s',id_building,
 coalesce(CASE WHEN db_alternative_language THEN ds_building_name_german END,ds_building_name),
 CASE WHEN fi_habitation>0 THEN 'habitation #'||fi_habitation WHEN fi_estate>0 THEN 'estate #'||fi_estate
 ELSE printf('map %d (%d,%d)',fi_map,fi_x_coord,fi_y_coord) END)
 FROM tkey_building JOIN p ON cf_ordering_game_position=id_position WHERE db_show_building_data
 UNION ALL SELECT 4,id_habitation,printf('Habitation #%d %s — map %d (%d,%d)',id_habitation,ds_habitation_name,fi_map,fi_x_coord,fi_y_coord)
 FROM tkey_habitation JOIN p ON cf_ordering_game_position=id_position WHERE db_show_habitation_data
 UNION ALL SELECT 5,id_estate,printf('Estate #%d %s — map %d (%d,%d)',id_estate,ds_estate_name,fi_map,fi_x_coord,fi_y_coord)
 FROM tkey_estate JOIN p ON cf_ordering_game_position=id_position WHERE db_show_estate_data
 UNION ALL SELECT 6,id_title,printf('Title #%d %s — holder #%d',id_title,ds_full_title_name,fi_title_holder)
 FROM tkey_title JOIN p ON cf_ordering_game_position=id_position
) SELECT line FROM objects WHERE id>0 ORDER BY kind,id`
