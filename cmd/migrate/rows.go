package main

import (
	"bufio"
	"bytes"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

const null = "__CAIRNAGE_MDB_NULL__"

func insert(tx *sql.Tx, table string, cols, row []string) error {
	if len(row) != len(cols) {
		return fmt.Errorf("expected %d fields, got %d", len(cols), len(row))
	}
	args := make([]any, len(row))
	for i, value := range row {
		name := cols[i]
		switch {
		case value == null:
			continue
		case strings.HasPrefix(name, "dc_") || name == "cf_Nettoauszahlung":
			amount, ok := new(big.Rat).SetString(value)
			if !ok {
				return fmt.Errorf("invalid currency in %s", name)
			}
			amount.Mul(amount, big.NewRat(10000, 1))
			if !amount.IsInt() || !amount.Num().IsInt64() {
				return fmt.Errorf("currency outside fixed-point range in %s", name)
			}
			args[i] = amount.Num().Int64()
		case strings.HasPrefix(name, "do_"):
			data, err := hex.DecodeString(strings.TrimPrefix(value, "0x"))
			if err != nil {
				return fmt.Errorf("invalid binary field %s", name)
			}
			args[i] = data
		default:
			args[i] = value
		}
	}
	_, err := tx.Exec(`INSERT INTO main.[`+table+`] VALUES (?`+strings.Repeat(",?", len(args)-1)+`)`, args...)
	return err
}

func copyAccess(tx *sql.Tx, file, table string) (int, error) {
	want, err := exec.Command("mdb-count", file, table).Output()
	if err != nil {
		return 0, fmt.Errorf("mdb-count: %w", err)
	}
	cmd := exec.Command("mdb-export", "-0", null, "-b", "hex", "-D", "%Y-%m-%d", "-T", "%Y-%m-%d %H:%M:%S", file, table)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	defer func() {
		if cmd.ProcessState == nil {
			stdout.Close()
			cmd.Wait()
		}
	}()
	r := csv.NewReader(stdout)
	cols, err := r.Read()
	if err != nil {
		return 0, err
	}
	target, err := columns(tx, "main.["+table+"]")
	if err != nil || !slices.Equal(cols, target) {
		return 0, fmt.Errorf("unexpected Access fields in %s", table)
	}
	n := 0
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, err
		}
		if err := insert(tx, table, cols, row); err != nil {
			return 0, fmt.Errorf("row %d: %w", n+1, err)
		}
		n++
	}
	if err := cmd.Wait(); err != nil {
		return 0, err
	}
	if strings.TrimSpace(string(want)) != strconv.Itoa(n) {
		return 0, fmt.Errorf("mdb-count returned %s, read %d rows", bytes.TrimSpace(want), n)
	}
	return n, nil
}

// Both archived dumps use one positional tuple per INSERT. Parse literals
// only; never execute statements from the dumps against the game database.
var literal = regexp.MustCompile(`^('(?:''|[^'])*'|NULL|0x[0-9a-fA-F]*|-?\d+(?:\.\d+)?)(, |$)`)

func tuple(s string) ([]string, error) {
	var row []string
	for {
		m := literal.FindStringSubmatch(s)
		if m == nil {
			return nil, fmt.Errorf("unsupported dump literal at column %d", len(row)+1)
		}
		v := m[1]
		if v == "NULL" {
			v = null
		} else if v[0] == '\'' {
			v = strings.NewReplacer("''", "'", `\r`, "\r", `\n`, "\n").Replace(v[1 : len(v)-1])
		}
		row = append(row, v)
		if m[2] == "" {
			return row, nil
		}
		s = s[len(m[0]):]
	}
}

func copyDump(tx *sql.Tx, path string, website bool, counts map[string]int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var input io.Reader = f
	if !website {
		input = charmap.Windows1252.NewDecoder().Reader(f)
	}
	scanner := bufio.NewScanner(input)
	scanner.Buffer(nil, 1<<20)
	fields := map[string][]string{}
	for scanner.Scan() {
		line := scanner.Text()
		create := strings.HasPrefix(line, "CREATE TABLE `")
		if !create && !strings.HasPrefix(line, "INSERT INTO `") {
			continue
		}
		_, rest, _ := strings.Cut(line, "`")
		t, values, _ := strings.Cut(rest, "`")
		if website && t != "tdta_move_news" {
			continue
		}
		if t == "tdta_USD_rate" {
			t = "setup_tdta_USD_rate"
		}
		if create {
			if _, exists := counts[t]; exists {
				return fmt.Errorf("duplicate source table %s", t)
			}
			cols, err := columns(tx, "main.["+t+"]")
			if err != nil {
				return err
			}
			fields[t], counts[t] = cols, 0
			continue
		}
		if fields[t] == nil || !strings.HasPrefix(values, " VALUES (") || !strings.HasSuffix(values, ");") {
			return fmt.Errorf("unexpected INSERT in %s", t)
		}
		row, err := tuple(values[len(" VALUES (") : len(values)-2])
		if err == nil {
			err = insert(tx, t, fields[t], row)
		}
		if err != nil {
			return fmt.Errorf("%s row %d: %w", t, counts[t]+1, err)
		}
		counts[t]++
	}
	return scanner.Err()
}
