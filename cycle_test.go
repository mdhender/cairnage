// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const offlineFixture = orderDayFixture + reportFixture + `
 INSERT INTO tfix_Mystic_Realms_simulation_status VALUES(4,'day end');
 INSERT INTO tfix_report_type(id_report_type) VALUES(10),(11);
 INSERT INTO tkey_stp_conf_game(id_game) VALUES(7);
 INSERT INTO tkey_text(id_text) VALUES(0);
 INSERT INTO tfix_coastal_form(id_coastal_form) VALUES(0);
 INSERT INTO tfix_climate_zone(id_climate_zone) VALUES(2);
 INSERT INTO tfix_terrain_type(id_terrain_type,ds_terrain_type_name) VALUES(0,'Heath');
 INSERT INTO tkey_region(id_region,cf_map,db_wilderness) VALUES(0,1,1);
 INSERT INTO tfix_game_object(id_game_object,ds_input_letters) VALUES(13,'h');
 INSERT INTO tkey_area(fi_map,id_x_coord,id_y_coord) VALUES(1,4,8),(1,4,9);
 INSERT INTO tkey_habitation(id_habitation,fi_map,fi_x_coord,fi_y_coord,dn_hiddeness,ds_habitation_name)
 VALUES(1,1,4,8,1,'Border'),(2,1,4,9,0,'Outside'),(3,1,3,8,2,'Secret');
 UPDATE tkey_Mystic_Realms_position SET db_active=0 WHERE id_position=12;
 UPDATE tkey_Mystic_Realms_game SET dl_random_seed_used=-7,dl_last_production_module_date=12,dl_production_cycle=5,dn_setup_location_knowledge_radius=1;
 INSERT INTO tdta_Mystic_Realms_game_move_log(fi_game,dl_game_date,dl_moves_sent_out) VALUES(7,13,99);`

const cycleState = `SELECT printf('%d/%d/%d',dl_current_module_date,db_current_module_date_updated,fi_simulation_status) FROM tkey_Mystic_Realms_game WHERE id_game=7`

func reopenCycle(t *testing.T, path string) *sql.DB {
	t.Helper()
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("expected private file %s: %v", path, err)
	}
	db, err := OpenDatabase(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestOfflineDays(t *testing.T) {
	s := restSimulation(t, offlineFixture)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	inbox := writeMoves(t, map[string]string{"local.txt": restMove})
	out := filepath.Join(t.TempDir(), "run")
	if err := RunOffline(t.Context(), source, inbox, out, 7, 2); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, cycleState, "12/1/0")
	checkValue(t, s.db, `SELECT count(*) FROM tdta_order_to_be_executed`, "0")
	for _, path := range []string{filepath.Join(inbox, "local.txt"), filepath.Join(out, "cycle-1/moves/local.txt")} {
		if data, err := os.ReadFile(path); err != nil || string(data) != restMove {
			t.Fatal("move not preserved", err)
		}
	}
	first := reopenCycle(t, filepath.Join(out, "cycle-1/after.db"))
	checkValue(t, first, cycleState, "13/1/0")
	checkValue(t, first, `SELECT dl_random_seed_used FROM tkey_Mystic_Realms_game`, "-7")
	checkValue(t, first, `SELECT count(*) FROM tdta_order_to_be_executed WHERE fi_order_execution_status=7 AND dl_executing_game_object_id=22`, "1")
	checkValue(t, first, `SELECT count(*) FROM tdta_report_area_explored WHERE id_module_date=13`, "2")
	checkValue(t, first, `SELECT group_concat(ds_game_object_sighted_name) FROM tdta_report_area_sighting`, "Border")
	data, err := os.ReadFile(filepath.Join(out, "cycle-1/reports/position-11.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"North was resting", "Heath", "Border"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, reject := range []string{"Outside", "Secret", "Orchid"} {
		if strings.Contains(string(data), reject) {
			t.Errorf("unexpected %q", reject)
		}
	}
	second := reopenCycle(t, filepath.Join(out, "cycle-2/before.db"))
	checkValue(t, second, cycleState, "14/0/0")
	checkValue(t, second, `SELECT dl_random_seed_used>=0 FROM tkey_Mystic_Realms_game`, "1")
	world := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, world, cycleState, "14/1/0")
	checkValue(t, world, `SELECT group_concat(dl_moves_sent_out ORDER BY dl_game_date) FROM tdta_Mystic_Realms_game_move_log`, "1,0")
	checkValue(t, world, `SELECT dl_number_of_moves_sent_in FROM tkey_Mystic_Realms_position WHERE id_position=11`, "1")
	checkValue(t, world, `PRAGMA integrity_check`, "ok")
	checkValue(t, world, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
}

func TestOfflineRetry(t *testing.T) {
	s := restSimulation(t, offlineFixture+`ALTER TABLE tfix_file_format RENAME TO unavailable;`)
	var source string
	if err := s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	out := filepath.Join(base, "failed")
	if err := RunOffline(t.Context(), source, "", out, 7, 2); err == nil || !strings.Contains(err.Error(), "generate reports") {
		t.Fatalf("expected report failure: %v", err)
	}
	failed := reopenCycle(t, filepath.Join(out, "world.db"))
	checkValue(t, failed, cycleState, "13/0/0")
	checkValue(t, failed, `SELECT dl_moves_sent_out FROM tdta_Mystic_Realms_game_move_log`, "99")
	before := filepath.Join(out, "cycle-1/before.db")
	db := reopenCycle(t, before)
	checkValue(t, db, cycleState, "13/0/0")
	if _, err := db.Exec(`ALTER TABLE unavailable RENAME TO tfix_file_format`); err != nil {
		t.Fatal(err)
	}
	retry := filepath.Join(base, "retry")
	if err := RunOffline(t.Context(), before, filepath.Join(out, "cycle-1/moves"), retry, 7, 1); err != nil {
		t.Fatal(err)
	}
	checkValue(t, reopenCycle(t, filepath.Join(retry, "world.db")), cycleState, "13/1/0")
}

func TestCompletionWarnings(t *testing.T) {
	s := restSimulation(t, `UPDATE tkey_Mystic_Realms_game SET dl_current_module_date=13,db_current_module_date_updated=0;
	 UPDATE tkey_Mystic_Realms_position SET db_active=0;
	 CREATE TRIGGER reject_log BEFORE INSERT ON tdta_Mystic_Realms_game_move_log BEGIN SELECT RAISE(ABORT,'log unavailable'); END;`)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "after.db"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.completeDay(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, cycleState, "13/1/0")
	checkValue(t, s.db, `SELECT count(distinct ds_procedure) FROM tdta_simulation_log WHERE db_error AND ds_procedure IN ('msim_main: Log_Move','msim_main: Master_Process')`, "2")
}
