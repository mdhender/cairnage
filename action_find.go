// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

func init() {
	playerActions["FIND"] = playerAction{routine: "myr_FIND", kinds: []int{restCharacter, restGroup}, maxParams: 5,
		params: func(args []argument) bool {
			return len(args) > 0 && len(args) <= 5 && !optionalMissing(args, 0) && habitationSyntax(args) && checkNumber(args, 1, true, true, false)
		}, run: (*simulation).findAction}
}

// myr_FIND (morg_player_order_code:2599). Target lookup is unrestricted
// by position. Only the searcher's own position receives the result.
func (s *simulation) findAction(ctx context.Context, o executionOrder, r orderResult, people []restMember, args []argument) (orderResult, error) {
	who, err := s.lookupObjects(ctx, 0, []int{gobHabitation, gobBuilding, gobDungeon, restGroup, restCharacter, restSoldier}, args[1:])
	if err != nil {
		return r, err
	}
	current := gobTimeLeft(people)
	over, days, base := preparationOver(&r, current, optionalFloat(args, 2, 1))
	if !over {
		r.status = 4
		return r, s.reduceTime(ctx, people, base-days, current, r.status)
	}
	if err := s.restLink(ctx, o, &r, true); err != nil {
		return r, err
	}
	f := search{simulation: s, actor: gameObject{kind: r.actor.kind, id: r.actor.id}, position: o.position, scope: searchScope{optionalBool(args, 3, true), optionalBool(args, 4, true), optionalBool(args, 5, true)}}
	target := gameObject{kind: who.kind, id: who.id}
	fail := func(id int) error {
		a, b, err := s.checkGOBName(ctx, f.actor, o.position)
		if err != nil {
			return err
		}
		x, y, err := s.checkGOBName(ctx, target, o.position)
		if err != nil {
			return err
		}
		en, de, err := s.leadingSentence(ctx, o, f.site, [2]string{a, b}, [2]string{x, y}, [2]string{"somewhere", "irgendwo"}, [2]string{})
		if err != nil {
			return err
		}
		if err := s.orderText(ctx, o, &r, 90, en, de); err != nil {
			return err
		}
		if id == 1929 {
			a, b = x, y
		} else if id == 2204 {
			return s.orderText(ctx, o, &r, id, en[:1], de[:1])
		}
		return s.orderText(ctx, o, &r, id, []any{a}, []any{b})
	}
	if who.kind == 0 {
		err = fail(2204)
		return r, err
	}
	table := findTables[who.kind]
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_`+table+` WHERE id_`+table+`=?)`, who.id).Scan(&exists); err != nil {
		return r, err
	}
	if !exists {
		err = fail(1929)
		return r, err
	}
	f.spirit, err = s.restSpirit(ctx, r.actor, r.actor.id)
	if err != nil {
		return r, err
	}
	if f.actor == target {
		err = fail(8110)
		return r, err
	}
	if len(people) == 0 {
		err = fail(2211)
		return r, err
	}
	for _, p := range people {
		var prisoner bool
		query := `SELECT db_imprisoned FROM tkey_character WHERE id_character=?`
		if p.kind == restSoldier {
			query = `SELECT db_prisoners FROM tkey_soldier_unit WHERE id_soldier_unit=?`
		}
		if err := s.db.QueryRowContext(ctx, query, p.id).Scan(&prisoner); err != nil {
			return r, err
		}
		if f.actor.kind == restCharacter {
			switch {
			case p.slave:
				err = fail(8197)
			case p.dead:
				err = fail(8182)
			case p.hospital:
				err = fail(8204)
			case prisoner:
				err = fail(8190)
			}
			if p.slave || p.dead || p.hospital || prisoner {
				return r, err
			}
		}
		if !prisoner && !p.hospital {
			f.people = append(f.people, p)
		}
	}
	if len(f.people) == 0 {
		r.status = 5
		err = s.orderText(ctx, o, &r, s.randomSelect(9000, 2), nil, nil)
		return r, err
	}
	result, err := f.resolve(ctx, target, days)
	if err != nil {
		return r, err
	}
	if err := result.finish(ctx, r.report, true); err != nil {
		return r, err
	}
	r.status = result.status
	return r, s.reduceTime(ctx, people, base-result.left, current, r.status)
}
