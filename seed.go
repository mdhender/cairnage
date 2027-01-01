// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// SeedPosition owns its account and characters. The first character leads;
// any others start as direct followers at the same location.
type SeedPosition struct {
	ID, Account int
	Login, Name string
	X, Y, Town  int
	Characters  []SeedCharacter
}

// SeedCharacter lists inventory counts and skill XP by catalog ID.
type SeedCharacter struct {
	ID                  int
	Name                string
	Class, TravelWeapon int
	Items, Skills       map[int]int
	Soldiers            []SeedSoldiers `json:",omitempty"`
}

// SeedSoldiers garrisons soldier units at the start in their own group,
// which may start empty.
// The character leads the group without joining it, so the character's
// own orders are unchanged. Food is stored with the group.
type SeedSoldiers struct {
	Group, Food int
	Units       []SeedUnit
}

// SeedUnit is one soldier unit the character owns.
type SeedUnit struct {
	ID, Type, Amount int
}

var seedLogin = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,11}$`)

// SeedWorld provisions an idle, cleaned Game 10 copy without invoking the
// legacy setup download (#68, #71). Each move template is private to its owner.
func SeedWorld(ctx context.Context, source, out string, positions []SeedPosition) (err error) {
	if len(positions) == 0 {
		return errors.New("no positions")
	}
	if err := os.Mkdir(out, 0700); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(out))
		}
	}()
	db, err := copyWorld(ctx, source, filepath.Join(out, "world.db"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var day int
	err = tx.QueryRowContext(ctx, `SELECT dl_current_module_date FROM tkey_Mystic_Realms_game
	 WHERE id_game=10 AND fi_simulation_status=0 AND dl_move_cycle=5 AND dl_report_cycle=5
	 AND NOT EXISTS(SELECT 1 FROM tkey_Mystic_Realms_position)
	 AND NOT EXISTS(SELECT 1 FROM tkey_Spielteilnehmer)`).Scan(&day)
	if err != nil {
		return fmt.Errorf("expected clean, idle five-day Game 10: %w", err)
	}
	for _, p := range positions {
		password := rand.Text()[:12]
		if err := p.createPosition(ctx, tx, day, password); err != nil {
			return fmt.Errorf("position %d: %w", p.ID, err)
		}
		path := filepath.Join(out, fmt.Sprintf("position-%d.txt", p.ID))
		move := fmt.Sprintf("begin_Mys(10,%d,%q,%d,%q)\n\nend_Mys()\n", p.ID, p.Login, p.Account, password)
		if err := os.WriteFile(path, []byte(move), 0600); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (p SeedPosition) createPosition(ctx context.Context, tx *sql.Tx, day int, password string) error {
	if p.ID <= 0 || p.Account <= 0 || !seedLogin.MatchString(p.Login) || strings.TrimSpace(p.Name) == "" || len(p.Characters) == 0 {
		return errors.New("invalid identity or missing main character")
	}
	// Reports follow cached ownership even across maps. Habitations can
	// retain old position IDs after the owning title changes (#43).
	var occupied bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(
	 SELECT 1 FROM tkey_habitation WHERE cf_ordering_game_position=?1
	 UNION ALL SELECT 1 FROM tkey_character WHERE cf_ordering_game_position=?1
	 UNION ALL SELECT 1 FROM tkey_group WHERE cf_ordering_game_position=?1
	 UNION ALL SELECT 1 FROM tkey_building WHERE cf_ordering_game_position=?1
	 UNION ALL SELECT 1 FROM tkey_title WHERE cf_ordering_game_position=?1
	 UNION ALL SELECT 1 FROM tkey_estate WHERE cf_ordering_game_position=?1
	 UNION ALL SELECT 1 FROM tdta_report WHERE fi_player_position=?1
	 UNION ALL SELECT 1 FROM tdta_order_to_be_executed WHERE fi_position=?1)`, p.ID).Scan(&occupied)
	if err != nil {
		return err
	}
	if occupied {
		return errors.New("position ID still referenced by the world")
	}
	var duplicate, valid bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_Spielteilnehmer WHERE ds_login_name=?1)
	 OR EXISTS(SELECT 1 FROM tkey_Mystic_Realms_position WHERE ds_position_name=?2),
	 (?3=0 AND ?4>0 AND ?5>0 AND EXISTS(SELECT 1 FROM tkey_area WHERE fi_map=10 AND id_x_coord=?4 AND id_y_coord=?5))
	 OR (?3>0 AND ?4=0 AND ?5=0 AND EXISTS(SELECT 1 FROM tkey_habitation WHERE id_habitation=?3 AND fi_map=10))`, p.Login, p.Name, p.Town, p.X, p.Y).Scan(&duplicate, &valid)
	if err != nil {
		return err
	}
	if duplicate {
		return errors.New("duplicate login or position name")
	}
	if !valid {
		return errors.New("specify one Perditia area or town")
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO tkey_Adressen(id_Adress_Nr,fi_Land,ds_Vorname,ds_Nachname) VALUES(?,NULL,?,'Tester')`, p.Account, p.Login); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO tkey_Spielteilnehmer(id_Spielteilnehmer,fi_Adresse,fi_Kreditkartenunternehmen,ds_login_name,ds_Kodewort) VALUES(?,?,NULL,?,?)`, p.Account, p.Account, p.Login, password); err != nil {
		return err
	}
	controller := 0
	for _, c := range p.Characters {
		if err := p.createCharacter(ctx, tx, c, controller); err != nil {
			return fmt.Errorf("character %d: %w", c.ID, err)
		}
		controller = p.Characters[0].ID
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO tkey_Mystic_Realms_position(id_position,fi_game,fi_Spielteilnehmer,fi_main_character,dl_play_start_module_date,fi_default_map,ds_position_name)
	 VALUES(?,10,?,?,?,10,?)`, p.ID, p.Account, controller, day, p.Name); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO trel_Mystic_Realms_position_x_file_format(fi_position,fi_file_format,db_get_formatted_report_output) VALUES(?,1,1)`, p.ID)
	return err
}

func (p SeedPosition) createCharacter(ctx context.Context, tx *sql.Tx, c SeedCharacter, controller int) error {
	if c.ID <= 0 || c.Class <= 0 || strings.TrimSpace(c.Name) == "" {
		return errors.New("invalid character identity or class")
	}
	if c.TravelWeapon != 0 && c.Items[c.TravelWeapon] < 1 {
		return errors.New("travel weapon not owned")
	}
	// Equip cannot create the first set (#140). Keep combat and travel distinct.
	var travel int
	err := tx.QueryRowContext(ctx, `INSERT INTO tdta_equipment(id_equipment,fi_clinch_weapon)
	 SELECT (SELECT coalesce(max(id_equipment),0)+1 FROM tdta_equipment),?1
	 WHERE ?1=0 OR EXISTS(SELECT 1 FROM tkey_item WHERE id_item=?1 AND fi_weapon_type>0) RETURNING id_equipment`, c.TravelWeapon).Scan(&travel)
	if err != nil {
		return fmt.Errorf("travel equipment: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO tdta_equipment(id_equipment) VALUES(?)`, travel+1); err != nil {
		return err
	}
	world, usage := 10, 4
	if p.Town != 0 {
		world = 0
	}
	if controller != 0 {
		usage = 3
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO tkey_character(id_character,ds_first_name,cf_name_presented,fi_character_class,dn_class_level,
	 fi_creation_origin,fi_current_usage,fi_controlling_character,cf_ordering_game_position,cf_ordering_game,cf_physical_game,
	 fi_body_map,fi_body_x_coord,fi_body_y_coord,fi_habitation,fi_soul_map,fi_soul_x_coord,fi_soul_y_coord,fi_soul_in_habitation,
	 fi_travel_equipment,fi_current_equipment,fi_combat_equipment)
	 VALUES(?1,?2,?2,?3,3,3,?4,?5,?6,10,10,?7,?8,?9,?10,?7,?8,?9,?10,?11,?11,?12)`, c.ID, c.Name, c.Class, usage, controller, p.ID, world, p.X, p.Y, p.Town, travel, travel+1)
	if err != nil {
		return err
	}
	for item, n := range c.Items {
		if item <= 0 || n <= 0 {
			return errors.New("invalid item or quantity")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO trel_character_x_item(fi_character,fi_item,dl_amount) VALUES(?,?,?)`, c.ID, item, n); err != nil {
			return err
		}
	}
	for skill, xp := range c.Skills {
		if skill <= 0 || xp <= 0 {
			return errors.New("invalid skill or experience")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO trel_character_x_skill(fi_character,fi_skill,dd_experience_points,dn_effective_skill_level) VALUES(?,?,?,?)`, c.ID, skill, xp, skillLearningCurve(float64(xp))); err != nil {
			return err
		}
	}
	for i, g := range c.Soldiers {
		if err := p.createSoldiers(ctx, tx, c, g, i); err != nil {
			return err
		}
	}
	return nil
}

func (p SeedPosition) createSoldiers(ctx context.Context, tx *sql.Tx, c SeedCharacter, g SeedSoldiers, i int) error {
	if g.Group <= 0 || g.Food < 0 {
		return errors.New("invalid garrison")
	}
	// A town group has no map or coordinates.
	world := 10
	if p.Town != 0 {
		world = 0
	}
	en, de := c.Name+"'s soldiers", c.Name+"s Soldaten"
	if i > 0 {
		en, de = fmt.Sprintf("%s (%d)", en, i+1), fmt.Sprintf("%s (%d)", de, i+1)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO tkey_group(id_group,fi_leading_character,fi_parent_group,fi_habitation,fi_map,fi_x_coord,fi_y_coord,
	 ds_group_name,ds_group_name_german,cf_ordering_game_position,cf_ordering_game,cf_physical_game) VALUES(?,?,0,?,?,?,?,?,?,?,10,10)`,
		g.Group, c.ID, p.Town, world, p.X, p.Y, en, de, p.ID); err != nil {
		return err
	}
	for _, u := range g.Units {
		if u.ID <= 0 || u.Amount <= 0 {
			return errors.New("invalid soldier unit")
		}
		var valid bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tkey_soldier_type WHERE id_soldier_type=?1 AND ?1>0)`, u.Type).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return errors.New("unknown soldier type")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO tkey_soldier_unit(id_soldier_unit,fi_group,fi_soldier_type,fi_owning_character,dl_amount) VALUES(?,?,?,?,?)`,
			u.ID, g.Group, u.Type, c.ID, u.Amount); err != nil {
			return err
		}
	}
	if g.Food == 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount) VALUES(?,2,?)`, g.Group, g.Food)
	return err
}
