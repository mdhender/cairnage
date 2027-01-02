// Command migrate assembles a private game snapshot from the GAE archive inventory.
package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mdhender/cairnage/internal/engine"
)

var (
	game10   = flag.Bool("game10", false, "recover Game 10 positions with synthetic test accounts")
	archives = flag.String("archives", "../channing", "root of the private archive")
	catalog  = flag.String("catalog", "../gae/reference/schemas", "GAE inventory directory")
	bakdump  = flag.String("bakdump", "bakdump", "Shadowcairn SQL Server 2000 reader")
)

func main() {
	flag.Parse()
	if flag.NArg() != 1 || filepath.Ext(flag.Arg(0)) != ".db" {
		fmt.Fprintln(os.Stderr, "usage: migrate [flags] NEW.db")
		flag.PrintDefaults()
		os.Exit(2)
	}
	if err := migrate(flag.Arg(0)); err != nil {
		fmt.Fprintln(os.Stderr, "migration aborted:", err)
		os.Exit(1)
	}
}

func inventory(name string) ([][]string, error) {
	f, err := os.Open(filepath.Join(*catalog, name+".tsv"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma = '\t'
	if _, err := r.Read(); err != nil {
		return nil, err
	}
	return r.ReadAll()
}

func extract(dir, spec, digest string) (string, error) {
	archive, member, _ := strings.Cut(spec, "!")
	z, err := zip.OpenReader(filepath.Join(*archives, archive))
	if err != nil {
		return "", err
	}
	defer z.Close()
	src, err := z.Open(member)
	if err != nil {
		return "", err
	}
	defer src.Close()
	path := filepath.Join(dir, filepath.Base(member))
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), src)
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != digest {
		return "", fmt.Errorf("archive member does not match inventory: %s", member)
	}
	return path, closeErr
}

func migrate(out string) error {
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		return fmt.Errorf("need a new database path: %s", out)
	}
	// Keep all raw exports private. Publish only the checked, closed database,
	// using a same-filesystem link so even a concurrent writer cannot be replaced.
	dir, err := os.MkdirTemp(filepath.Dir(out), ".cairnage-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	snapshots, err := inventory("snapshots")
	if err != nil {
		return err
	}
	files := map[string]string{}
	for _, r := range snapshots {
		switch r[0] {
		case "engine", "SeaJay", "Myr_Setup_front", "Myr_Pics", "NM_orig-2008", "Mail-2008", "Setup-2008", "Website-2020":
			path, err := extract(dir, r[1], r[3])
			if err != nil {
				return err
			}
			if filepath.Ext(path) == ".BAK" {
				cmd := exec.Command(*bakdump, "export", path, path+".db")
				cmd.Stderr = os.Stderr
				if err := cmd.Run(); err != nil {
					return fmt.Errorf("export %s: %w", r[0], err)
				}
				path += ".db"
			}
			files[r[0]] = path
		}
	}
	if len(files) != 8 {
		return fmt.Errorf("incomplete source inventory")
	}
	path := filepath.Join(dir, "game.db")
	ctx := context.Background()
	db, err := engine.OpenDatabase(ctx, path)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := os.Chmod(path, 0600); err != nil {
		return err
	}
	if err := engine.CreateSnapshot(ctx, db, func(tx *sql.Tx) error {
		return load(tx, files)
	}); err != nil {
		return err
	}
	if err := verify(db); err != nil {
		return err
	}
	if err := db.Close(); err != nil {
		return err
	}
	return os.Link(path, out)
}

func load(tx *sql.Tx, files map[string]string) error {
	coverage, err := inventory("coverage")
	if err != nil {
		return err
	}
	for alias, src := range map[string]string{"world": "NM_orig-2008", "mail": "Mail-2008"} {
		if _, err := tx.Exec("ATTACH DATABASE ? AS "+alias, files[src]); err != nil {
			return err
		}
	}
	counts := map[string]int{}
	for _, r := range coverage {
		source, table := r[0], r[1]
		if r[5] == "NM1-2005" || source == "Myr_Setup" || source == "Myr_Website" {
			continue
		}
		var n int
		switch source {
		case "Myr_NM1":
			n, err = copySQL(tx, "world", table)
		case "Myr_Mail":
			n, err = copySQL(tx, "mail", table)
		default:
			n, err = copyAccess(tx, files[r[3]], table)
		}
		if err != nil {
			return fmt.Errorf("%s.%s: %w", source, table, err)
		}
		counts[table] = n
	}
	for _, src := range []string{"Setup-2008", "Website-2020"} {
		if err := copyDump(tx, files[src], src == "Website-2020", counts); err != nil {
			return fmt.Errorf("%s: %w", src, err)
		}
	}
	if len(counts) != 564 {
		return fmt.Errorf("expected 564 source tables, found %d", len(counts))
	}
	total := 0
	for _, t := range slices.Sorted(maps.Keys(counts)) {
		want := counts[t]
		var got int
		if err := tx.QueryRow(`SELECT count(*) FROM main.[` + t + `]`).Scan(&got); err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("%s: got %d rows, expected %d", t, got, want)
		}
		fmt.Printf("%s\t%d\n", t, got)
		total += got
	}
	fmt.Printf("reconciled %d rows across %d tables\n", total, len(counts))
	if *game10 {
		return recoverGame10(tx, filepath.Join(*archives, "mysproj/Backup/SEAJAY2001_IN_DM.MDB"))
	}
	return nil
}

func columns(tx *sql.Tx, table string) ([]string, error) {
	rows, err := tx.Query(`SELECT * FROM ` + table + ` LIMIT 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return rows.Columns()
}

func copySQL(tx *sql.Tx, store, table string) (int, error) {
	src, dst := store+".["+table+"]", "main.["+table+"]"
	cols, err := columns(tx, src)
	if err != nil {
		return 0, err
	}
	target, err := columns(tx, dst)
	if err != nil {
		return 0, err
	}
	// The May world lacks the February creation-origin field. The older
	// default is scenario (1), also used by ID 0 in the other world tables.
	if table == "tkey_building" {
		if len(cols) < 2 {
			return 0, fmt.Errorf("missing building columns")
		}
		cols = slices.Insert(cols, 2, "fi_creation_origin")
	}
	if !slices.EqualFunc(cols, target, strings.EqualFold) {
		return 0, fmt.Errorf("source and destination columns disagree")
	}
	for i, c := range cols {
		switch {
		case table == "tkey_building" && c == "fi_creation_origin":
			cols[i] = "1"
		case table == "trel_order_x_order_parameter" && c == "fi_order_code":
			cols[i] = "rtrim(fi_order_code, ' ')"
		default:
			cols[i] = "[" + c + "]"
		}
	}
	query := `SELECT ` + strings.Join(cols, ",") + ` FROM ` + src
	if _, err := tx.Exec(`INSERT INTO ` + dst + ` ` + query); err != nil {
		return 0, err
	}
	var n, missing int
	if err := tx.QueryRow(`SELECT count(*) FROM ` + src).Scan(&n); err != nil {
		return 0, err
	}
	if err := tx.QueryRow(`SELECT count(*) FROM (` + query + ` EXCEPT SELECT * FROM ` + dst + `)`).Scan(&missing); err != nil {
		return 0, err
	}
	if missing != 0 {
		return 0, fmt.Errorf("%d source rows failed round-trip", missing)
	}
	return n, nil
}
