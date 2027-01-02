package feature_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	gamemigrations "app/database/game/migrations"
	"app/internal/engine"
	"app/tests"
)

func newGameClient(t *testing.T) (*laraveltest.Client, string) {
	t.Helper()
	base := t.TempDir()
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": base}))

	return client, filepath.Join(base, "storage", "games")
}

// useGameMigrations replaces the game migration list for one test.
func useGameMigrations(t *testing.T, list []db.Migration) {
	t.Helper()
	original := gamemigrations.All
	gamemigrations.All = list
	t.Cleanup(func() { gamemigrations.All = original })
}

func TestGameCommandsKeepEachWorldsHistory(t *testing.T) {
	client, games := newGameClient(t)
	client.Command("game:create alpha").AssertSuccessful().AssertErrorOutputContains("cannot run a turn")
	client.Command("game:create beta").AssertSuccessful()
	client.AssertDatabaseHas("games", db.Values{"identifier": "alpha"})
	client.AssertDatabaseHas("games", db.Values{"identifier": "beta"})

	baseline := gamemigrations.All[0].Name
	client.Command("game:migrate:status alpha").AssertSuccessful().AssertOutputContains(baseline).AssertOutputContains("ran")
	client.Command("game:migrate alpha").AssertSuccessful().AssertErrorOutputContains("no pending migrations")

	const later = "2099_01_01_000000_add_world_notes"
	useGameMigrations(t, append(slices.Clone(gamemigrations.All), db.Migration{
		Name: later,
		Run: func(ctx context.Context) error {
			_, err := db.Exec(ctx, "create table world_notes (id integer primary key)")
			return err
		},
	}))
	client.Command("game:migrate:status beta").AssertSuccessful().AssertOutputContains(later).AssertOutputContains("pending")
	client.Command("game:migrate beta").AssertSuccessful().AssertErrorOutputContains("Applied 1 migrations to game beta.")
	client.Command("game:migrate:status beta").AssertSuccessful().AssertOutputMissing("pending")
	client.Command("game:migrate:status alpha").AssertSuccessful().AssertOutputContains("pending")

	for game, want := range map[string]int{"alpha": 0, "beta": 1} {
		world := openSQLite(t, filepath.Join(games, game, "world.sqlite"))
		var notes, records int
		if err := world.QueryRow(`select count(*) from sqlite_schema where name = 'world_notes'`).Scan(&notes); err != nil {
			t.Fatal(err)
		}
		if err := world.QueryRow(`select count(*) from migrations`).Scan(&records); err != nil {
			t.Fatal(err)
		}
		if notes != want || records != 1+want {
			t.Errorf("%s has %d world_notes tables and %d migration records, want %d and %d", game, notes, records, want, 1+want)
		}
	}
}

func TestGameCommandsRejectUnsafeTargets(t *testing.T) {
	client, games := newGameClient(t)
	client.Command("game:create alpha").AssertSuccessful()
	world := filepath.Join(games, "alpha", "world.sqlite")
	before, err := os.ReadFile(world)
	if err != nil {
		t.Fatal(err)
	}

	client.Command("game:create alpha").AssertFailed().AssertErrorOutputContains("already registered")
	for _, identifier := range []string{"../alpha", "Alpha", "a/b", "."} {
		client.CommandArgs([]string{"game:create", identifier}).AssertFailed().AssertErrorOutputContains("invalid game identifier")
		client.CommandArgs([]string{"game:migrate", identifier}).AssertFailed().AssertErrorOutputContains("invalid game identifier")
	}
	client.Command("game:migrate ghost").AssertFailed().AssertErrorOutputContains("not registered")
	client.Command("game:migrate:status ghost").AssertFailed().AssertErrorOutputContains("not registered")

	// An unregistered directory is never overwritten or registered.
	stray := filepath.Join(games, "stray")
	if err := os.MkdirAll(stray, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stray, "world.sqlite"), []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	client.Command("game:create stray").AssertFailed().AssertErrorOutputContains("already exists")
	client.AssertDatabaseMissing("games", db.Values{"identifier": "stray"})
	if got, _ := os.ReadFile(filepath.Join(stray, "world.sqlite")); string(got) != "keep me" {
		t.Errorf("game:create changed an existing world to %q", got)
	}

	// A registered game whose world is missing is not recreated.
	if err := os.Rename(world, world+".moved"); err != nil {
		t.Fatal(err)
	}
	client.Command("game:migrate alpha").AssertFailed().AssertErrorOutputContains("has no world")
	client.Command("game:migrate:status alpha").AssertFailed().AssertErrorOutputContains("has no world")
	if _, err := os.Stat(world); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("migrating created a missing world: %v", err)
	}

	// A world without migration history is left for adoption.
	if err := os.WriteFile(world, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	client.Command("game:migrate alpha").AssertFailed().AssertErrorOutputContains("no migration history")
	client.Command("game:migrate:status alpha").AssertFailed().AssertErrorOutputContains("no migration history")
	if info, err := os.Stat(world); err != nil || info.Size() != 0 {
		t.Errorf("rejected commands wrote to an untracked world (%v)", err)
	}

	if err := os.Rename(world+".moved", world); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(world)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(before, after) {
		t.Error("rejected commands changed alpha's world")
	}
}

func TestFailedGameCreationLeavesNoRegistryEntryOrWorld(t *testing.T) {
	client, games := newGameClient(t)
	useGameMigrations(t, append(slices.Clone(gamemigrations.All), db.Migration{
		Name: "2099_01_01_000000_fail",
		Run:  func(context.Context) error { return errors.New("late failure") },
	}))

	client.Command("game:create alpha").AssertFailed().AssertErrorOutputContains("late failure")
	client.AssertDatabaseMissing("games", db.Values{"identifier": "alpha"})
	if _, err := os.Stat(filepath.Join(games, "alpha")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("failed creation left the world directory: %v", err)
	}
}

func TestGameAdoptVerifiesAndRegistersHistoricalWorlds(t *testing.T) {
	client, games := newGameClient(t)

	// The gamemaster copies a read-only import into place, as the plan says.
	source := filepath.Join(t.TempDir(), "start.db")
	conn, err := engine.OpenDatabase(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	err = engine.CreateSnapshot(t.Context(), conn, func(tx *sql.Tx) error {
		_, err := tx.Exec(worldFixture)
		return err
	})
	conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(source, 0o400); err != nil {
		t.Fatal(err)
	}
	imported := readFile(t, source)
	install := func(game string, contents []byte) string {
		t.Helper()
		world := filepath.Join(games, game, "world.sqlite")
		if err := os.MkdirAll(filepath.Dir(world), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(world, contents, 0o600); err != nil {
			t.Fatal(err)
		}
		return world
	}

	historical := install("perditia", imported)
	client.Command("game:migrate perditia").AssertFailed().AssertErrorOutputContains("not registered")
	client.Command("game:adopt perditia").AssertSuccessful().
		AssertErrorOutputContains("Adopted game perditia and recorded 1 migrations.").
		AssertErrorOutputContains("Registered game perditia.")
	client.AssertDatabaseHas("games", db.Values{"identifier": "perditia"})
	client.Command("game:migrate:status perditia").AssertSuccessful().AssertOutputContains(gamemigrations.All[0].Name).AssertOutputContains("ran")
	client.Command("game:migrate perditia").AssertSuccessful().AssertErrorOutputContains("no pending migrations")
	world := openSQLite(t, historical)
	var position, day string
	if err := world.QueryRow(`select group_concat(id_position), (select dl_current_module_date from tkey_Mystic_Realms_game) from tkey_Mystic_Realms_position`).Scan(&position, &day); err != nil || position != "11" || day != "12" {
		t.Errorf("the adopted world has positions %q on day %q (%v), want 11 on day 12", position, day, err)
	}
	world.Close()

	adopted := readFile(t, historical)
	client.Command("game:adopt perditia").AssertSuccessful().AssertErrorOutputContains("already has migration history")
	if !slices.Equal(readFile(t, historical), adopted) {
		t.Error("repeat adoption changed the world")
	}

	// An incompatible world stays unchanged and unregistered.
	changed := install("changed", imported)
	raw := openSQLite(t, changed)
	if _, err := raw.Exec(`create table notes (id integer primary key)`); err != nil {
		t.Fatal(err)
	}
	raw.Close()
	before := readFile(t, changed)
	client.Command("game:adopt changed").AssertFailed().AssertErrorOutputContains("table notes is not in the baseline")
	client.AssertDatabaseMissing("games", db.Values{"identifier": "changed"})
	if !slices.Equal(readFile(t, changed), before) {
		t.Error("a rejected adoption changed the world")
	}

	client.Command("game:adopt ghost").AssertFailed().AssertErrorOutputContains("has no world")
	client.AssertDatabaseMissing("games", db.Values{"identifier": "ghost"})
	if _, err := os.Stat(filepath.Join(games, "ghost")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("adopting a missing world created it: %v", err)
	}
	client.CommandArgs([]string{"game:adopt", "../perditia"}).AssertFailed().AssertErrorOutputContains("invalid game identifier")

	if !slices.Equal(readFile(t, source), imported) {
		t.Error("the read-only import changed")
	}
}
