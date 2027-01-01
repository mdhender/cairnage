// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type restMember struct {
	kind, id, amount                                  int
	time, fresh, constitution                         float64
	dead, hospital, slave, missing, teaching, dungeon bool
	en, de                                            string
}

// Create_Order_Executable_SQL, without the scheduler's date/game filters.
const restActive = `(fi_order_execution_status IN (0,4) OR (fi_order_execution_status=3 AND fi_order IN ('EXDU','EXID'))
 OR (fi_order_execution_status=2 AND dl_retries_left>0) OR (fi_order_execution_status IN (5,6,7) AND dl_repeats_left>0))`

// Cvt_GObject_to_Person_List: time and availability include everyone. Only
// the subsequent healing loop omits hospitalized and enslaved characters.
func (s *simulation) restMembers(ctx context.Context, a executor) ([]restMember, error) {
	rows, err := s.db.QueryContext(ctx, `WITH groups AS (SELECT id_group FROM tkey_group WHERE ?1=12 AND (id_group=?2 OR fi_parent_group=?2))
 SELECT 6,id_character,1,coalesce(dn_time_left,0),coalesce(dd_current_freshness,0),coalesce(dn_constitution,3),
 dd_current_health<=0,db_hospitalized,db_enslaved,0,
 EXISTS(SELECT 1 FROM tdta_teach JOIN tdta_order_to_be_executed ON fi_order_to_be_executed=id_order_to_be_executed WHERE fi_teacher=id_character AND `+restActive+`),
 EXISTS(SELECT 1 FROM tdta_dungeon_adventure WHERE fi_character=id_character),
 coalesce(nullif(cf_name_presented,''),concat_ws(' ',ds_first_name,ds_family_name)),
 coalesce(nullif(cf_name_presented_german,''),concat_ws(' ',ds_first_name,ds_family_name))
 FROM tkey_character WHERE (?1=6 AND id_character=?2) OR fi_soul_in_group IN groups
 UNION ALL SELECT 25,id_soldier_unit,coalesce(dl_amount,0),coalesce(dn_time_left,0),coalesce(dn_freshness,0),coalesce(dn_constitution,3),
 0,0,0,id_race IS NULL,0,0,dl_amount||' '||coalesce(nullif(ds_soldier_type_name,''),'soldiers'),
 dl_amount||' '||coalesce(nullif(ds_soldier_type_name_german,''),'Soldaten')
 FROM tkey_soldier_unit LEFT JOIN tkey_soldier_type ON fi_soldier_type=id_soldier_type LEFT JOIN tkey_race ON fi_race=id_race
 WHERE (?1=25 AND id_soldier_unit=?2) OR fi_group IN groups ORDER BY 1,2`, a.kind, a.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var people []restMember
	for rows.Next() {
		var p restMember
		if err := rows.Scan(&p.kind, &p.id, &p.amount, &p.time, &p.fresh, &p.constitution, &p.dead, &p.hospital, &p.slave, &p.missing, &p.teaching, &p.dungeon, &p.en, &p.de); err != nil {
			return nil, err
		}
		people = append(people, p)
	}
	return people, rows.Err()
}

// Group_Inside_Spirit_Space checks bodies, then souls, then units (#39).
func (s *simulation) restSpirit(ctx context.Context, a executor, outer int) (bool, error) {
	var spirit bool
	err := s.db.QueryRowContext(ctx, `WITH members AS (SELECT id_group FROM tkey_group WHERE id_group=?3 OR fi_parent_group=?3),
 plane AS (SELECT EXISTS(SELECT 1 FROM tkey_map JOIN tkey_plane ON fi_plane=id_plane WHERE id_map=?4 AND db_material) material)
 SELECT CASE WHEN ?1=6 THEN (SELECT iif(db_separated_soul,NOT db_soul_materializing,NOT material) FROM tkey_character WHERE id_character=?2)
 WHEN NOT material THEN 1 ELSE coalesce(
 (SELECT db_separated_soul AND NOT db_soul_materializing FROM tkey_character WHERE fi_group IN members ORDER BY id_character LIMIT 1),
 (SELECT db_separated_soul AND NOT db_soul_materializing FROM tkey_character WHERE fi_soul_in_group IN members ORDER BY id_character LIMIT 1),
 (SELECT db_separated_soul AND NOT db_soul_materializing FROM tkey_soldier_unit JOIN tkey_soldier_type ON fi_soldier_type=id_soldier_type
 WHERE fi_group IN members ORDER BY id_soldier_unit LIMIT 1),0) END FROM plane`, a.kind, a.id, outer, a.worldMap).Scan(&spirit)
	return spirit, err
}

// Get_Optional_Parameters defaults a missing or Null duration to one day.
func actionDays(args []argument) float64 {
	if len(args) < 2 || !args[1].quoted && args[1].text == "" {
		return 1
	}
	days, _ := strconv.ParseFloat(durationPrefix.FindString(strings.TrimSpace(args[1].text)), 64)
	return days
}

func init() {
	playerActions["REST"] = playerAction{routine: "myr_REST", kinds: []int{restCharacter, restGroup, restSoldier}, params: optionalDays, maxParams: 1}
}

// Check_Parameters_Correctness for an optional, nonnegative days value.
func optionalDays(args []argument) bool {
	if len(args) > 1 {
		return false
	}
	if len(args) == 1 {
		prefix := durationPrefix.FindString(strings.TrimSpace(args[0].text))
		if days, err := strconv.ParseFloat(prefix, 64); prefix != "" && (err != nil || days < 0) {
			return false
		}
	}
	return true
}

// The action wrappers check ownership, availability and time before dispatch.
func (s *simulation) executeAction(ctx context.Context, o executionOrder) (orderResult, error) {
	args := o.arguments()
	action := playerActions[o.code]
	if len(args) == 0 || action.maxParams >= 0 && len(args) > 1+action.maxParams {
		r := orderResult{report: o.report}
		err := s.actionFeedback(ctx, o, &r, "Unsupported order arguments.", "Nicht unterstützte Befehlsparameter.")
		return r, err
	}
	name := strings.TrimSpace(args[0].text)
	a, err := s.lookupActor(ctx, o, args)
	r := orderResult{actor: a, status: 2, report: o.report, preparation: o.preparation, executed: true}
	if err != nil {
		return r, err
	}
	owner, err := s.restOwner(ctx, a)
	if err != nil {
		return r, err
	}
	people, err := s.restMembers(ctx, a)
	if err != nil {
		return r, err
	}
	en, de := name, name
	if a.kind == restGroup {
		var leader int
		err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(fi_leading_character),0),coalesce(max(ds_group_name),?1),coalesce(max(ds_group_name_german),max(ds_group_name),?1) FROM tkey_group WHERE id_group=?2`, name, a.id).Scan(&leader, &en, &de)
		if err != nil {
			return r, err
		}
		for i, p := range people {
			if p.kind == restCharacter && p.id == leader {
				people[0], people[i] = people[i], people[0]
				break
			}
		}
	} else if len(people) > 0 {
		en, de = people[0].en, people[0].de
	}
	if owner != o.position || a.kind == 0 {
		err = s.restReport(ctx, o, &r, 68, en, de, 0)
		return r, err
	}
	if action.ownerOnly {
		return action.run(s, ctx, o, r, people, args)
	}
	outer, err := s.restArea(ctx, &r.actor)
	if err != nil {
		return r, err
	}
	var training bool
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tdta_train JOIN tdta_order_to_be_executed ON fi_order_to_be_executed=id_order_to_be_executed
 WHERE CASE ?1 WHEN 6 THEN fi_character WHEN 12 THEN fi_group WHEN 25 THEN fi_soldier_unit END=?2 AND `+restActive+`)`, a.kind, a.id).Scan(&training)
	if err != nil {
		return r, err
	}
	// Both lesson wrappers pass b_check_training=False so they can resume.
	lesson := o.code == "TRN" || o.code == "TEAC"
	if training && !lesson {
		err = s.restReport(ctx, o, &r, 71, en, de, 0)
		return r, err
	}
	size := 0
	available := true
	for _, p := range people {
		if p.teaching && !lesson || p.dungeon {
			text := 70
			if !p.teaching || lesson {
				text = 72
				r.report = 0
				o.position = 0
			}
			if err := s.restReport(ctx, o, &r, text, p.en, p.de, 0); err != nil {
				return r, err
			}
			panic("Is_GOB_Available: teacher or individual dungeon adventurer") // #39
		}
		size += p.amount
		available = available && p.time > 0
	}
	if outer > 0 {
		var groupEn, groupDe string
		var inDungeon bool
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(ds_group_name),''),coalesce(max(ds_group_name_german),''),count(*)>0 FROM tdta_dungeon_adventure JOIN tkey_group ON fi_group=id_group WHERE fi_group=?`, outer).Scan(&groupEn, &groupDe, &inDungeon)
		if err != nil {
			return r, err
		}
		if inDungeon {
			err = s.restReport(ctx, o, &r, 72, groupEn, groupDe, 0)
			return r, err
		}
	}
	if !available {
		r.userError = 1
		return r, nil
	}
	if o.code != "REST" {
		return action.run(s, ctx, o, r, people, args)
	}
	// myr_REST (morg_player_order_code:4445) and Rest (msim_character_actions_healing:83).
	days := actionDays(args)
	// Preparation_Days_Over has a zero threshold here. d_time - d_days
	// is never positive, so Reduce_GOBs_Time_Left exits without a write (#38).
	if days > 0 {
		r.preparation += days
		days = r.preparation
	}
	if days < 0 {
		r.status = 4
		return r, nil
	}
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	var problems []int
	if days == 0 {
		problems = append(problems, []int{1927, 1930, 1931}[int(s.random.Float64()*3)])
	}
	if a.kind == restGroup && size == 0 {
		problems = append(problems, 2211)
	}
	spirit, err := s.restSpirit(ctx, r.actor, outer)
	if err != nil {
		return r, err
	}
	if spirit {
		panic("Check_Constellation_Of_Spheres: spirit space") // #39
	}
	// Are_All_Flag_Status always returns False for these group checks (#40).
	if a.kind == restCharacter && len(people) > 0 {
		if people[0].dead {
			problems = append(problems, 8182)
		} else if people[0].hospital {
			problems = append(problems, 8204)
		}
	}
	if len(problems) > 0 {
		for _, id := range append([]int{90}, problems...) {
			if err := s.restReport(ctx, o, &r, id, en, de, 0); err != nil {
				return r, err
			}
		}
		return r, nil
	}
	var english, german []string
	amount := 0
	for _, p := range people {
		if p.hospital || p.slave {
			continue
		}
		if p.missing {
			s.record(ctx, true, "msim_character_actions_healing: Rest", fmt.Sprintf("No data for soldier unit #%d", p.id))
		} else {
			fresh := min(1, 1-math.Pow(math.Pow(.001, 1.0/86400), days*86400*attributeEffect(p.constitution))*(1-p.fresh))
			query := `UPDATE tkey_character SET dd_current_freshness=? WHERE id_character=?`
			if p.kind == restSoldier {
				query = `UPDATE tkey_soldier_unit SET dn_freshness=? WHERE id_soldier_unit=?`
			}
			if _, err := s.db.ExecContext(ctx, query, fresh, p.id); err != nil {
				return r, err
			}
		}
		english = append(english, p.en)
		german = append(german, p.de)
		amount += p.amount
	}
	if len(english) == 0 {
		panic("Rest: empty name list") // #39
	}
	err = s.restReport(ctx, o, &r, 9213+int(s.random.Float64()*3), strings.Join(english, ", "), strings.Join(german, ", "), amount)
	if err != nil {
		return r, err
	}
	r.status = 7
	s.record(ctx, false, "morg_player_order_execution: Reduce_GOBs_Time_Left", "Possibly no time used in the current character order")
	return r, nil
}
