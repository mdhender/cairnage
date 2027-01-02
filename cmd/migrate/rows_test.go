package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mdhender/cairnage/internal/engine"
)

func TestSetupDump(t *testing.T) {
	dir := t.TempDir()
	db, err := engine.OpenDatabase(t.Context(), filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`CREATE TABLE example(dc_cost INT, do_picture BLOB, description TEXT, other TEXT) STRICT`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "setup.sql")
	dump := "CREATE TABLE `example` (\nINSERT INTO `example` VALUES (-3.0123, 0x0042ff, 'Caf\xe9, it''s\\r\\nready', NULL);\nDROP TABLE example;\n"
	if err := os.WriteFile(path, []byte(dump), 0600); err != nil {
		t.Fatal(err)
	}
	if err := copyDump(tx, path, false, map[string]int{}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(`SELECT count(*) FROM example WHERE dc_cost=-30123 AND do_picture=x'0042ff'
		AND description=? AND other IS NULL`, "Café, it's\r\nready").Scan(&n); err != nil || n != 1 {
		t.Fatalf("expected one matching setup row, got %d (%v)", n, err)
	}
}
