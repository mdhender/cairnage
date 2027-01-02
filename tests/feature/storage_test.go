package feature_test

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	_ "modernc.org/sqlite"

	"app/bootstrap"
	"app/database/migrations"
	"app/internal/gameschema"
	"app/models"
	"app/tests"
)

func TestMigratingTwiceTouchesOnlyTheApplicationDatabase(t *testing.T) {
	base := t.TempDir()
	world := filepath.Join(base, "storage", "games", "alpha", "world.sqlite")
	if err := os.MkdirAll(filepath.Dir(world), 0o700); err != nil {
		t.Fatal(err)
	}
	worldBytes := []byte("not a database the application may open")
	if err := os.WriteFile(world, worldBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	worldTime := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(world, worldTime, worldTime); err != nil {
		t.Fatal(err)
	}

	application := filepath.Join(base, "storage", "application.sqlite")
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"APP_BASE_PATH":     base,
		"APP_ENV":           "testing",
		"APP_KEY":           "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"DATABASE_URL":      "sqlite://" + application,
		"OTEL_SDK_DISABLED": "true",
		"QUEUE_CONNECTION":  "sync",
	}))
	client.Command("migrate --force").AssertSuccessful()
	client.Command("migrate --force").AssertSuccessful()

	appDB := openSQLite(t, application)
	var records, batches int
	if err := appDB.QueryRow(`select count(*), count(distinct batch) from migrations`).Scan(&records, &batches); err != nil {
		t.Fatal(err)
	}
	if records != len(migrations.All) || batches != 1 {
		t.Errorf("got %d migration records in %d batches, want %d in 1", records, batches, len(migrations.All))
	}

	appTables := tableNames(t, appDB)
	if !slices.Contains(appTables, "games") {
		t.Errorf("application tables %v lack the games registry", appTables)
	}
	for _, engineTable := range engineTableNames(t) {
		if slices.ContainsFunc(appTables, func(name string) bool { return strings.EqualFold(name, engineTable) }) {
			t.Errorf("application database has engine table %s", engineTable)
		}
	}

	got, err := os.ReadFile(world)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(world)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, worldBytes) || !info.ModTime().Equal(worldTime) {
		t.Error("migrating the application changed a world file")
	}
	entries, err := os.ReadDir(filepath.Dir(world))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("world directory holds %d entries, want only world.sqlite", len(entries))
	}
}

func TestGameIdentifiersResolveToDistinctPrivateWorlds(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	games, err := filepath.Abs(filepath.Join("..", "..", "storage", "games"))
	if err != nil {
		t.Fatal(err)
	}
	perditia, err := models.Game{Identifier: "perditia"}.WorldPath(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tidepool, err := models.Game{Identifier: "tide-pool-2"}.WorldPath(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if perditia != filepath.Join(games, "perditia", "world.sqlite") || tidepool != filepath.Join(games, "tide-pool-2", "world.sqlite") {
		t.Errorf("got worlds %s and %s, want them under %s", perditia, tidepool, games)
	}

	for _, identifier := range []string{"", ".", "..", "../alpha", "a/b", "Alpha", "-alpha", "alpha-", "al--pha", "alpha.db", string(make([]byte, 65))} {
		if path, err := (models.Game{Identifier: identifier}).WorldPath(ctx); err == nil {
			t.Errorf("identifier %q resolved to %s, want an error", identifier, path)
		}
	}
}

func openSQLite(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	return db
}

func tableNames(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`select name from sqlite_schema where type = 'table' and name not like 'sqlite_%'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	return names
}

func engineTableNames(t *testing.T) []string {
	t.Helper()
	db := openSQLite(t, ":memory:")
	db.SetMaxOpenConns(1)
	tables, _ := gameschema.Split()
	if _, err := db.Exec(tables); err != nil {
		t.Fatal(err)
	}
	names := tableNames(t, db)
	if len(names) == 0 {
		t.Fatal("the game baseline defines no tables")
	}

	return names
}
