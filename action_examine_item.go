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

func init() {
	playerActions["EXAI"] = playerAction{routine: "myr_EXAmine_Item", kinds: []int{restCharacter}, maxParams: 2, run: (*simulation).examineItem,
		params: func(a []argument) bool {
			return len(a) >= 1 && len(a) <= 2 && marketItemSyntax(a[0]) && checkBool(a, 1, true)
		}}
}

type itemExam struct {
	skillUser
	item, available, seconds, status int
	race, faith                      int
	intelligence, size               float64
	en, de                           []string
}

func (x *itemExam) say(en, de string) {
	x.en = append(x.en, en)
	x.de = append(x.de, de)
}

// Examine_Item_Exceeds_Time charges the first unfinished step too (#150).
func (x *itemExam) spend(n int) bool {
	x.seconds += n
	if x.seconds > x.available {
		x.status = 6
		x.say("Not enough time to finish examining the item.", "Die Zeit für die Untersuchung reichte nicht aus.")
		return false
	}
	return true
}

func (x *itemExam) failed(ctx context.Context, reason string) {
	// Examine_Item_Err resumes at Exit with the unassigned Integer result (#150).
	x.record(ctx, true, "msim_character_actions_examine: Examine_Item", reason)
	x.status = 0
}

// myr_EXAmine_Item (morg_player_order_code:1701) defaults to detailed,
// contrary to the player help. Examine_Item (msim_character_actions_examine:341).
func (s *simulation) examineItem(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	p := people[0]
	x := itemExam{skillUser: skillUser{supplyPerson: supplyPerson{simulation: s, id: p.id}}, available: int(math.RoundToEven(p.time * 36000)), status: 7}
	var err error
	x.item, err = s.marketItem(ctx, o, argument{text: optionalString(args, 1, "")})
	if err != nil {
		if _, ok := errors.AsType[marketReject](err); !ok {
			return r, err
		}
	}
	var name, german string
	var appearance, picture int
	var age, maturity float64
	var blind bool
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(ds_item_name,''),coalesce(ds_item_name_german,ds_item_name,''),tkey_item.fi_appearance_text,tkey_item.fi_appearance_picture,
 c.fi_race,c.fi_faith,c.fi_current_equipment,c.dn_intelligence,coalesce(c.dn_size,3),c.dd_age,coalesce(r.dn_maturity_age,0),
 EXISTS(SELECT 1 FROM trel_character_x_ailment WHERE fi_character=c.id_character AND fi_ailment=50 AND NOT db_momentarily_ineffective)
 FROM tkey_item JOIN tkey_character c ON c.id_character=? LEFT JOIN tkey_race r ON r.id_race=c.fi_race WHERE id_item=? AND id_item>0`, p.id, x.item).Scan(&name, &german, &appearance, &picture, &x.race, &x.faith, &x.equipment, &x.intelligence, &x.size, &age, &maturity, &blind)
	if errors.Is(err, sql.ErrNoRows) {
		err = s.actionFeedback(ctx, o, &r, "EXAI requires a known item.", "EXAI erfordert einen bekannten Gegenstand.")
		return r, err
	}
	if err != nil {
		return r, err
	}
	spirit, err := s.restSpirit(ctx, r.actor, 0)
	if err != nil {
		return r, err
	}
	if spirit {
		panic("Check_Constellation_Of_Spheres: spirit space")
	} // #39, even for magical items
	ability, err := s.currentAbleness(ctx, p.id, true, true, spirit)
	if err != nil {
		return r, err
	}
	if p.dead || ability < .1 {
		id := 8185
		if p.dead {
			id = 8182
		}
		err = s.orderText(ctx, o, &r, id, []any{p.en}, []any{p.de})
		return r, err
	}
	if err = s.actionFeedback(ctx, o, &r, p.en+" examines "+name+".", p.de+" untersucht "+german+"."); err != nil {
		return r, err
	}
	place, err := s.locationOf(ctx, gameObject{kind: restCharacter, id: p.id})
	if err != nil {
		return r, err
	}
	var personal, shared bool
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM trel_character_x_item WHERE fi_character=?1 AND fi_item=?2 AND dl_amount+dn_fraction>0),
 EXISTS(SELECT 1 FROM trel_group_x_item WHERE fi_group=?3 AND fi_item=?2 AND dl_amount+dn_fraction>0)`, p.id, x.item, place.id).Scan(&personal, &shared)
	if err != nil {
		return r, err
	}
	detailed := optionalBool(args, 2, true)
	switch {
	case !personal && !(place.kind == restGroup && shared):
		x.status = 2
		x.say("Neither the character nor their group carries this item.", "Weder die Figur noch ihre Gruppe besitzt diesen Gegenstand.")
	case age < maturity*randomVariation(.1, x.luck(ctx, false)):
		x.status = 2
		x.say("Too young to examine it.", "Zu jung für die Untersuchung.")
	case x.intelligence < 1.5*randomVariation(.2, x.luck(ctx, false)):
		x.status = 5
		x.say("Not intelligent enough to examine it.", "Nicht intelligent genug für die Untersuchung.")
	case blind:
		x.status = 5
		x.say("Blindness prevents examination.", "Blindheit verhindert die Untersuchung.")
	case x.spend(10):
		if appearance != 0 {
			if err = s.orderText(ctx, o, &r, appearance, nil, nil); err != nil {
				return r, err
			}
		}
		if x.spend(1) {
			if picture > 0 {
				if _, err = s.db.ExecContext(ctx, `INSERT INTO trel_report_x_picture(fi_report,fi_picture,ds_caption,ds_caption_german) VALUES(?,?,?,?) ON CONFLICT DO NOTHING`, r.report, picture, name, german); err != nil {
					return r, err
				}
				x.say(fmt.Sprintf("(Picture #%d, %s)", picture, name), fmt.Sprintf("(Bild #%d, %s)", picture, german))
			}
			if detailed {
				x.details(ctx, personal)
			}
		}
	}
	if x.err != nil {
		return r, x.err
	}
	if x.status == 6 || detailed && x.status == 7 {
		minutes := x.seconds / 60
		if x.status == 6 {
			minutes = x.seconds
		} // #150
		x.say(fmt.Sprintf("Examination time: %d min.", minutes), fmt.Sprintf("Untersuchungszeit: %d Min.", minutes))
	}
	if len(x.en) > 0 {
		if err = s.actionFeedback(ctx, o, &r, strings.Join(x.en, " "), strings.Join(x.de, " ")); err != nil {
			return r, err
		}
	}
	r.status = x.status
	err = s.reduceTime(ctx, people, float64(x.seconds)/36000, p.time, r.status)
	return r, err
}

func (x *itemExam) test(ctx context.Context, skill int, difficulty float64) bool {
	return x.luck(ctx, false) <= chatUnopposed(x.effective(ctx, skill), difficulty)
}

// Only called after the corresponding recognition and time checks.
func (x *itemExam) identify(ctx context.Context, kind string, id int, en, de string) {
	table := "tfix_" + kind
	if kind == "item" || kind == "faith" || kind == "race" {
		table = "tkey_" + kind
	}
	var a, b string
	err := x.db.QueryRowContext(ctx, `SELECT coalesce(ds_`+kind+`_name,''),coalesce(ds_`+kind+`_name_german,ds_`+kind+`_name,'') FROM `+table+` WHERE id_`+kind+`=?`, id).Scan(&a, &b)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		x.err = err
		return
	}
	x.say(en+": "+a+".", de+": "+b+".")
}
