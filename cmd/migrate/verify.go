package main

import (
	"database/sql"
	"fmt"
	"strings"
)

func verify(db *sql.DB) error {
	var integrity string
	if err := db.QueryRow("PRAGMA main.integrity_check").Scan(&integrity); err != nil {
		return err
	}
	if integrity != "ok" {
		return fmt.Errorf("integrity_check: %s", integrity)
	}
	var violations int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_foreign_key_check`).Scan(&violations); err != nil {
		return err
	}
	if violations != 0 {
		return fmt.Errorf("foreign_key_check: %d violations", violations)
	}
	fmt.Println("integrity_check: ok; foreign_key_check: clean")

	// Historical rows did not pass through INSERT triggers. Check each
	// reference against the complete snapshot, including NULL and zero IDs.
	effects, err := inventory("sql-trigger-effects")
	if err != nil {
		return err
	}
	checks, nulls, missing := 0, 0, 0
	for _, r := range effects {
		if r[1] != "INSERT" {
			continue
		}
		checks++
		keys := strings.Split(r[6], ",")
		var join, present []string
		for i, ref := range strings.Split(r[8], ",") {
			join = append(join, "p.["+ref+"] = s.["+keys[i]+"]")
			present = append(present, "s.["+keys[i]+"] IS NOT NULL")
		}
		where := ""
		if r[5] == "require-if-not-null" {
			where = "s.[" + keys[0] + "] IS NOT NULL AND "
		}
		query := fmt.Sprintf(`SELECT count(*), count(*) FILTER (WHERE %s) FROM main.[%s] s
			WHERE %sNOT EXISTS (SELECT 1 FROM main.[%s] p WHERE %s)`,
			strings.Join(present, " AND "), r[0], where, r[7], strings.Join(join, " AND "))
		var n, orphan int
		if err := db.QueryRow(query).Scan(&n, &orphan); err != nil {
			return err
		}
		if n > 0 {
			fmt.Printf("historical reference: %s.%s -> %s: %d NULL, %d missing\n", r[0], r[6], r[7], n-orphan, orphan)
			nulls += n - orphan
			missing += orphan
		}
	}
	fmt.Printf("%d insert checks: %d historical NULL references, %d missing targets\n", checks, nulls, missing)
	if checks != 807 || missing != 0 {
		return fmt.Errorf("incomplete or broken world references")
	}
	for _, q := range []string{
		"tkey_group WHERE fi_leading_character <= 0",
		"tkey_race WHERE dn_attack_value <= 0",
		"tkey_region WHERE fi_current_ruler <= 0 AND db_wilderness <> 1",
	} {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM " + q).Scan(&n); err != nil {
			return err
		}
		fmt.Printf("historical check: %s: %d\n", q, n)
	}
	return nil
}
