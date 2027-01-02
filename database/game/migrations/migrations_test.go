package migrations_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"

	"app/bootstrap"
	"app/database/game/migrations"
	"app/internal/engine"
	"app/internal/gameschema"
)

// releasedBaseline is the SHA-256 of the baseline that the first game
// migration installs. Worlds that already ran it never run it again, so change
// the schema with a new migration instead of editing schema.sql.
const releasedBaseline = "1a4fdce5d035d0f85608ea5e88e515f287908ebda5ec433c4fbbf9b92b1982fc"

func TestReleasedBaselineIsFrozen(t *testing.T) {
	sum := sha256.Sum256([]byte(gameschema.Baseline()))
	if got := hex.EncodeToString(sum[:]); got != releasedBaseline {
		t.Fatalf("the released game baseline changed (sha256 %s); restore schema.sql and add a forward migration to database/game/migrations", got)
	}
}

func TestMigratedWorldMatchesDirectCreation(t *testing.T) {
	ctx := t.Context()
	world := openWorld(t, filepath.Join(t.TempDir(), "world.sqlite"))
	if ran, err := migrations.Migrate(ctx, world); err != nil || ran != len(migrations.All) {
		t.Fatalf("first run applied %d migrations (%v), want %d", ran, err, len(migrations.All))
	}
	if ran, err := migrations.Migrate(ctx, world); err != nil || ran != 0 {
		t.Fatalf("second run applied %d migrations (%v), want none", ran, err)
	}

	direct, err := engine.OpenDatabase(ctx, filepath.Join(t.TempDir(), "direct.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer direct.Close()
	if err := engine.CreateSchema(ctx, direct); err != nil {
		t.Fatal(err)
	}
	want := definitions(t, direct)
	if got := definitions(t, world.Pool()); !slices.Equal(got, want) {
		t.Fatalf("migrated world has %d schema objects, direct creation %d, or their definitions differ", len(got), len(want))
	}

	var records, batches int
	if err := world.QueryRowContext(ctx, `select count(*), max(batch) from migrations`).Scan(&records, &batches); err != nil {
		t.Fatal(err)
	}
	if records != len(migrations.All) || batches != 1 {
		t.Errorf("got %d migration records in %d batches, want %d in 1", records, batches, len(migrations.All))
	}
	check(t, world, `pragma integrity_check`, "ok")
	check(t, world, `select count(*) from pragma_foreign_key_check`, "0")
}

func TestMigratedWorldEnforcesConstraintsAndTriggers(t *testing.T) {
	ctx := t.Context()
	world := openWorld(t, filepath.Join(t.TempDir(), "world.sqlite"))
	if _, err := migrations.Migrate(ctx, world); err != nil {
		t.Fatal(err)
	}

	// Every pooled connection, including the one the migration used with
	// foreign keys off, must enforce foreign keys without recursive triggers.
	var conns []*sql.Conn
	for range 3 {
		conn, err := world.Pool().Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conns = append(conns, conn)
	}
	for i, conn := range conns {
		var foreignKeys, recursiveTriggers int
		if err := conn.QueryRowContext(ctx, `select foreign_keys, recursive_triggers from pragma_foreign_keys, pragma_recursive_triggers`).Scan(&foreignKeys, &recursiveTriggers); err != nil {
			t.Fatal(err)
		}
		if foreignKeys != 1 || recursiveTriggers != 0 {
			t.Errorf("connection %d has foreign_keys=%d recursive_triggers=%d, want 1 and 0", i, foreignKeys, recursiveTriggers)
		}
	}
	conn := conns[len(conns)-1]
	exec := func(stmt string) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	reject := func(stmt, reason string) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, stmt); err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("%s: want %q, got %v", stmt, reason, err)
		}
	}

	reject(`insert into tdta_attachment(fi_message) values (9)`, "FOREIGN KEY")
	exec(`insert into tdta_message(id_message) values (9); insert into tdta_attachment(fi_message) values (9)`)
	exec(`insert into tfix_Mystic_Realms_simulation_status values (4, 'Busy');
		insert into tkey_Mystic_Realms_game(id_game, fi_simulation_status) values (7, 4)`)
	reject(`update tkey_Mystic_Realms_game set db_test_mode = 2`, "CHECK")
	reject(`insert into tkey_region(id_region, fi_current_ruler, db_wilderness) values (43, 0, 0)`, "CK tkey_region")

	exec(`insert into tfix_order_type default values;
		insert into tfix_order_additional_parameter_type default values;
		insert into tfix_order(id_order_code) values ('TEST');
		insert into tfix_order_execution_status default values;
		insert into tfix_report_type_output_group default values;
		insert into tfix_report_type default values;
		insert into tdta_report(id_report) values (6);
		insert into tdta_simulation_process(id_simulation_process) values (3)`)
	const order = `insert into tdta_order_to_be_executed(id_order_to_be_executed, fi_game, fi_execution_report,
		fi_order, fi_user_error_type, fi_executing_game_object_type, fi_simulation_process) values `
	reject(order+`(21, 7, 6, 'TEST', null, null, 0)`, "44447")
	exec(order + `(21, 7, 6, 'TEST', null, null, 3)`)
	reject(`delete from tdta_simulation_process where id_simulation_process = 3`, "44445")
	exec(`update tdta_simulation_process set id_simulation_process = 8`)
	check(t, world, `select fi_simulation_process from tdta_order_to_be_executed`, "8")
}

func TestWorldsKeepTheRollbackJournal(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	path := filepath.Join(dir, "world.sqlite")
	world := openWorld(t, path)
	if _, err := migrations.Migrate(ctx, world); err != nil {
		t.Fatal(err)
	}
	check(t, world, `pragma journal_mode`, "delete")
	if _, err := os.Stat(path + "-wal"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an open world has a WAL file: %v", err)
	}

	// An engine-created world must not change just by being opened and read.
	direct := filepath.Join(dir, "direct.sqlite")
	engineDB, err := engine.OpenDatabase(ctx, direct)
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.CreateSchema(ctx, engineDB); err != nil {
		t.Fatal(err)
	}
	engineDB.Close()
	before, err := os.ReadFile(direct)
	if err != nil {
		t.Fatal(err)
	}
	opened := openWorld(t, direct)
	check(t, opened, `select count(*) > 0 from sqlite_schema`, "1")
	opened.Close()
	after, err := os.ReadFile(direct)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("opening an engine-created world changed its file")
	}
}

func TestFailedWorldMigrationRollsBack(t *testing.T) {
	ctx := t.Context()
	world := openWorld(t, filepath.Join(t.TempDir(), "world.sqlite"))
	late := errors.New("late failure")
	failing := db.Migrator{DB: world, Migrations: []db.Migration{{
		Name: migrations.All[0].Name,
		Run: func(ctx context.Context) error {
			if err := migrations.All[0].Run(ctx); err != nil {
				return err
			}
			return late
		},
	}}}
	if ran, err := failing.Migrate(ctx); !errors.Is(err, late) || ran != 0 {
		t.Fatalf("got %d migrations and %v, want the late failure", ran, err)
	}
	check(t, world, `select group_concat(name) from sqlite_schema where name not like 'sqlite\_%' escape '\'`, "migrations")
	check(t, world, `select count(*) from migrations`, "0")

	if ran, err := migrations.Migrate(ctx, world); err != nil || ran != len(migrations.All) {
		t.Fatalf("retry applied %d migrations (%v), want %d", ran, err, len(migrations.All))
	}
}

func TestAdoptionKeepsHistoricalState(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "world.sqlite")
	historicalWorld(t, path, func(tx *sql.Tx) error {
		// The attachment precedes its message, as only deferred foreign keys
		// allow, and the game row is one a trigger would have checked.
		_, err := tx.Exec(`insert into tdta_attachment(id_attachment, fi_message, ds_file_name_in_email) values (5, 9, 'orders.txt');
			insert into tdta_message(id_message, ds_subject) values (9, 'Turn 231');
			insert into tfix_Mystic_Realms_simulation_status values (1, 'Ready');
			insert into tkey_Mystic_Realms_game(id_game, fi_simulation_status, dl_current_module_date) values (10, 1, 226)`)
		return err
	})
	before := contents(t, path)

	const later = "2099_01_01_000000_add_world_notes"
	original := migrations.All
	migrations.All = append(slices.Clone(original), db.Migration{Name: later, Run: func(ctx context.Context) error {
		_, err := db.Exec(ctx, "create table world_notes (id integer primary key)")
		return err
	}})
	t.Cleanup(func() { migrations.All = original })

	world := openWorld(t, path)
	if ran, err := migrations.Adopt(ctx, world); err != nil || ran != 2 {
		t.Fatalf("adoption recorded %d migrations (%v), want the baseline and one later migration", ran, err)
	}
	check(t, world, `select group_concat(migration || ':' || batch, ' ') from (select * from migrations order by id)`, migrations.All[0].Name+":1 "+later+":1")
	check(t, world, `select count(*) from world_notes`, "0")
	check(t, world, `pragma integrity_check`, "ok")
	check(t, world, `select count(*) from pragma_foreign_key_check`, "0")
	check(t, world, `select ds_subject from tdta_message join tdta_attachment on fi_message = id_message`, "Turn 231")
	world.Close()
	if after := contents(t, path); !maps.Equal(after, before) {
		t.Fatalf("adoption changed game rows:\nbefore %v\nafter  %v", before, after)
	}

	adopted, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if ran, err := migrations.Adopt(ctx, openWorld(t, path)); err != nil || ran != 0 {
		t.Fatalf("repeat adoption recorded %d migrations (%v), want none", ran, err)
	}
	if again, err := os.ReadFile(path); err != nil || !bytes.Equal(again, adopted) {
		t.Errorf("repeat adoption changed the world (%v)", err)
	}
}

func TestAdoptionRejectsIncompatibleWorlds(t *testing.T) {
	for name, tc := range map[string]struct {
		change, reason string
	}{
		"missing trigger":  {`drop trigger ` + firstTrigger(t), "is missing"},
		"extra table":      {`create table notes (id integer primary key)`, "table notes is not in the baseline"},
		"changed index":    {`drop index ix_tdta_attachment_0; create index ix_tdta_attachment_0 on tdta_attachment (ds_file_name_in_email)`, "index ix_tdta_attachment_0 has a different definition"},
		"broken reference": {`insert into tdta_attachment(fi_message) values (9)`, "1 foreign key violations"},
		// An empty history skips the first check, so the one that records the
		// baseline must reject the world.
		"empty history": {`create table migrations (id integer primary key autoincrement, migration varchar not null, batch integer not null);
			drop trigger ` + firstTrigger(t), "is missing"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "world.sqlite")
			historicalWorld(t, path, nil)
			// Change the world without the foreign keys the engine enforces.
			raw, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			_, err = raw.Exec(tc.change)
			raw.Close()
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			if ran, err := migrations.Adopt(t.Context(), openWorld(t, path)); err == nil || !strings.Contains(err.Error(), tc.reason) || ran != 0 {
				t.Fatalf("got %d migrations and %v, want a rejection containing %q", ran, err, tc.reason)
			}
			if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, before) {
				t.Errorf("a rejected adoption changed the world (%v)", err)
			}
		})
	}
}

func TestGameAndApplicationMigrationsStayApart(t *testing.T) {
	application := bootstrap.Options().Migrations
	for _, game := range migrations.All {
		if slices.ContainsFunc(application, func(m db.Migration) bool { return m.Name == game.Name }) {
			t.Errorf("the default migration list includes game migration %s", game.Name)
		}
	}

	world := openWorld(t, filepath.Join(t.TempDir(), "world.sqlite"))
	if _, err := migrations.Migrate(t.Context(), world); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"users", "sessions", "cache", "jobs", "games"} {
		var found int
		if err := world.QueryRowContext(t.Context(), `select count(*) from sqlite_schema where name = ?`, table).Scan(&found); err != nil {
			t.Fatal(err)
		}
		if found != 0 {
			t.Errorf("the world has application table %s", table)
		}
	}
}

func openWorld(t *testing.T, path string) *db.DB {
	t.Helper()
	world, err := migrations.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { world.Close() })

	return world
}

func check(t *testing.T, world *db.DB, query, want string) {
	t.Helper()
	var got string
	if err := world.QueryRowContext(t.Context(), query).Scan(&got); err != nil || got != want {
		t.Fatalf("%s: want %q, got %q (%v)", query, want, got, err)
	}
}

// definitions lists the game's schema objects, without SQLite internals or
// Laravel's migration history.
func definitions(t *testing.T, conn *sql.DB) []string {
	t.Helper()
	rows, err := conn.QueryContext(t.Context(), `select type, name, coalesce(sql, '') from sqlite_schema
		where name not like 'sqlite\_%' escape '\' and tbl_name <> 'migrations' order by type, name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var defs []string
	for rows.Next() {
		var typ, name, def string
		if err := rows.Scan(&typ, &name, &def); err != nil {
			t.Fatal(err)
		}
		defs = append(defs, typ+"\t"+name+"\t"+def)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	return defs
}

// historicalWorld creates a world the way the historical importer does:
// tables, then rows, then triggers, with no migration history.
func historicalWorld(t *testing.T, path string, load func(*sql.Tx) error) {
	t.Helper()
	conn, err := engine.OpenDatabase(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := engine.CreateSnapshot(t.Context(), conn, load); err != nil {
		t.Fatal(err)
	}
}

// contents summarizes every game table's row count and rows, read-only.
func contents(t *testing.T, path string) map[string]string {
	t.Helper()
	conn, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	rows, err := conn.Query(`select name from sqlite_schema where type = 'table'
		and name not like 'sqlite\_%' escape '\' and name not in ('migrations', 'world_notes')`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	rows.Close()

	summary := map[string]string{}
	for _, table := range tables {
		rows, err := conn.Query(`select rowid, * from [` + table + `] order by rowid`)
		if err != nil {
			t.Fatal(err)
		}
		columns, _ := rows.Columns()
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		hash, count := sha256.New(), 0
		for rows.Next() {
			if err := rows.Scan(pointers...); err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(hash, "%#v\n", values)
			count++
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		if count > 0 {
			summary[table] = fmt.Sprintf("%d rows %x", count, hash.Sum(nil)[:8])
		}
	}
	if len(tables) != 564 {
		t.Fatalf("found %d game tables, want 564", len(tables))
	}

	return summary
}

func firstTrigger(t *testing.T) string {
	t.Helper()
	_, triggers := gameschema.Split()
	_, rest, ok := strings.Cut(triggers, "CREATE TRIGGER ")
	if !ok {
		t.Fatal("the baseline has no trigger")
	}
	name, _, _ := strings.Cut(rest, " ")

	return name
}
