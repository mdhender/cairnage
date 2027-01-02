package feature_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	gamemigrations "app/database/game/migrations"
	"app/internal/engine"
	"app/models"
)

// worldFixture is a synthetic game 7 whose position 11 waits on gamemaster
// task 1. Every world gets the same IDs, so a write to the wrong world shows.
// Lookup rows satisfy the baseline's triggers, which a live world enforces.
const worldFixture = `
INSERT INTO tfix_Mystic_Realms_simulation_status VALUES(0,'idle'),(1,'running'),(4,'day end');
INSERT INTO tkey_Mystic_Realms_game(id_game,dl_current_module_date,db_current_module_date_updated,dl_move_cycle) VALUES(7,12,1,3);
INSERT INTO tfix_database_parameters(fi_scenario) VALUES(4);
INSERT INTO tkey_Mystic_Realms_scenario(id_scenario,dn_magic_factor,di_magic_fluctuation_seed) VALUES(4,1.25,27);
INSERT INTO tfix_month(id_month) VALUES(1);
INSERT INTO tkey_Mystic_Realms_position(id_position,fi_game,fi_Spielteilnehmer,fi_send_report_mode,fi_receive_move_mode,fi_compression_format,fi_coat_of_arms_option,db_active)
 VALUES(11,7,NULL,NULL,NULL,NULL,NULL,0);
INSERT INTO tfix_report_type_output_group(id_report_type_output_group) VALUES(0);
INSERT INTO tfix_report_type(id_report_type) VALUES(0),(12);
INSERT INTO tfix_order_execution_status(id_order_execution_status) VALUES(0),(7);
INSERT INTO tfix_creation_origin(id_creation_origin) VALUES(3);
INSERT INTO tdta_report(id_report) VALUES(0);
INSERT INTO tdta_report(id_report,fi_report_type,fi_game,fi_player_position,dl_module_day) VALUES(5,0,7,11,12);`

// openRegisteredWorld resolves a game through the registry and opens its world
// the way the application does.
func openRegisteredWorld(t *testing.T, ctx context.Context, identifier string) (*db.DB, string) {
	t.Helper()
	game, err := model.Query[models.Game]().WhereEq("identifier", identifier).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	path, err := game.WorldPath(ctx)
	if err != nil {
		t.Fatal(err)
	}
	world, err := gamemigrations.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { world.Close() })

	return world, path
}

func TestEngineChangesOnlyTheSelectedWorld(t *testing.T) {
	client, _ := newGameClient(t)
	client.Command("game:create alpha").AssertSuccessful()
	client.Command("game:create beta").AssertSuccessful()
	ctx := client.Context()

	alpha, alphaPath := openRegisteredWorld(t, ctx, "alpha")
	beta, betaPath := openRegisteredWorld(t, ctx, "beta")
	for world, request := range map[*db.DB]string{alpha: "Raise a shrine", beta: "Dig a well"} {
		if _, err := world.Unprepared(ctx, worldFixture); err != nil {
			t.Fatal(err)
		}
		if _, err := world.Exec(ctx, `INSERT INTO tdta_gamemaster_task(id_gamemaster_task,fi_creation_origin,fi_game,fi_ingame_report,dl_module_day,dm_task_text)
 VALUES(1,3,7,5,12,?)`, request); err != nil {
			t.Fatal(err)
		}
	}
	application := databaseRows(t, ctx, db.From(ctx))
	betaBytes := readFile(t, betaPath)

	// The engine runs its own transactions on the raw pool, so a caller inside
	// a Laravel transaction on the same world waits for its own lock.
	err := db.Transaction(alpha.Context(ctx), func(ctx context.Context) error {
		locked, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		defer cancel()
		return engine.CompleteGamemasterTask(locked, alpha.Pool(), 7, 1, 7, 10, "The shrine stands.", "")
	})
	if err == nil {
		t.Fatal("the engine joined a Laravel transaction")
	}

	tasks, err := engine.OpenGamemasterTasks(ctx, alpha.Pool(), 7)
	if err != nil || len(tasks) != 1 || tasks[0].ID != 1 || tasks[0].Position != 11 || tasks[0].Text != "Raise a shrine" {
		t.Fatalf("alpha's open tasks are %+v (%v), want its shrine request", tasks, err)
	}
	if err := engine.CompleteGamemasterTask(ctx, alpha.Pool(), 7, tasks[0].ID, 7, 10, "The shrine stands.", ""); err != nil {
		t.Fatal(err)
	}
	const outcome = `SELECT (SELECT printf('%d/%d/%g',db_task_completed,fi_special_action_execution_status,dn_minutes_spent) FROM tdta_gamemaster_task WHERE id_gamemaster_task=1)
 ||' '||coalesce((SELECT group_concat(printf('%d/%d:%s/%s',fi_player_position,dl_module_day,dm_text,dm_text_german)) FROM tdta_report WHERE fi_report_type=12),'none')`
	checkWorld(t, ctx, alpha, outcome, "1/7/10 11/13:The shrine stands./The shrine stands.")

	const later = "2099_01_01_000000_add_world_notes"
	useGameMigrations(t, append(slices.Clone(gamemigrations.All), db.Migration{
		Name: later,
		Run: func(ctx context.Context) error {
			_, err := db.Exec(ctx, "create table world_notes (id integer primary key)")
			return err
		},
	}))
	client.Command("game:migrate alpha").AssertSuccessful()
	checkWorld(t, ctx, alpha, `SELECT count(*) FROM migrations WHERE migration='`+later+`'`, "1")
	checkWorld(t, ctx, alpha, outcome, "1/7/10 11/13:The shrine stands./The shrine stands.")

	if !slices.Equal(readFile(t, betaPath), betaBytes) {
		t.Error("alpha's engine writes or migration changed beta's world")
	}
	checkWorld(t, ctx, beta, outcome, "0/0/0 none")
	if got := databaseRows(t, ctx, db.From(ctx)); got != application {
		t.Errorf("alpha's engine writes or migration changed application data:\nbefore %s\nafter  %s", application, got)
	}
	for _, world := range []*db.DB{alpha, beta} {
		checkWorld(t, ctx, world, `PRAGMA integrity_check`, "ok")
		checkWorld(t, ctx, world, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
	}

	// Offline simulation runs on a disposable copy and never writes the world.
	alphaBytes := readFile(t, alphaPath)
	out := filepath.Join(t.TempDir(), "alpha")
	if err := engine.RunOffline(ctx, alphaPath, "", out, 7, 1); err != nil {
		t.Fatal(err)
	}
	copied, err := gamemigrations.Open(filepath.Join(out, "world.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer copied.Close()
	checkWorld(t, ctx, copied, `SELECT printf('%d/%d/%d',dl_current_module_date,db_current_module_date_updated,fi_simulation_status) FROM tkey_Mystic_Realms_game WHERE id_game=7`, "13/1/0")
	checkWorld(t, ctx, copied, outcome, "1/7/10 11/13:The shrine stands./The shrine stands.")
	checkWorld(t, ctx, copied, `PRAGMA integrity_check`, "ok")
	checkWorld(t, ctx, copied, `SELECT count(*) FROM pragma_foreign_key_check`, "0")
	if !slices.Equal(readFile(t, alphaPath), alphaBytes) {
		t.Error("offline simulation changed alpha's world")
	}

	// Beta's task is still open, so beta cannot simulate.
	if err := engine.RunOffline(ctx, betaPath, "", filepath.Join(t.TempDir(), "beta"), 7, 1); err == nil || !strings.Contains(err.Error(), "unfinished gamemaster tasks") {
		t.Errorf("simulating beta returned %v, want its unfinished task", err)
	}
	if !slices.Equal(readFile(t, betaPath), betaBytes) {
		t.Error("a refused simulation changed beta's world")
	}
}

func checkWorld(t *testing.T, ctx context.Context, world *db.DB, query, want string) {
	t.Helper()
	var got string
	if err := world.QueryRowContext(ctx, query).Scan(&got); err != nil || got != want {
		t.Errorf("%s: got %q, want %q (%v)", query, got, want, err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

// databaseRows renders every row of every table, in a stable order.
func databaseRows(t *testing.T, ctx context.Context, conn *db.DB) string {
	t.Helper()
	var tables []string
	if err := conn.SelectInto(ctx, &tables, `select name from sqlite_schema where type = 'table' and name not like 'sqlite_%' order by name`); err != nil {
		t.Fatal(err)
	}
	var dump strings.Builder
	for _, table := range tables {
		rows, err := conn.QueryContext(ctx, fmt.Sprintf(`select * from "%s"`, table))
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		var lines []string
		for rows.Next() {
			values := make([]any, len(columns))
			pointers := make([]any, len(columns))
			for i := range values {
				pointers[i] = &values[i]
			}
			if err := rows.Scan(pointers...); err != nil {
				t.Fatal(err)
			}
			lines = append(lines, fmt.Sprint(values))
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			t.Fatal(err)
		}
		slices.Sort(lines)
		fmt.Fprintf(&dump, "%s%q ", table, lines)
	}

	return dump.String()
}
