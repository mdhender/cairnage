// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

// Loaded into the local pbemd test package by tools/test_exchange.py.
package main

import (
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mdhender/pbem/internal/apiclient"
)

func TestCairnageExchange(t *testing.T) {
	s := newSite(t)
	admin := s.signUp("admin@example.com", "Admin", rand.Text(), true)
	gm := s.signUp("gm@example.com", "GM", rand.Text(), false)
	admin.post("/admin/games/new", "name", "Perditia", "slug", "perditia")
	admin.post("/admin/roles/gamemasters/assign", "game_id", "1", "email", "gm@example.com")
	players := map[string]*browser{}
	for _, p := range []string{"21", "22"} {
		email := "player" + p + "@example.com"
		players[p] = s.signUp(email, "Player "+p, rand.Text(), false)
		inv := gm.post("/gm/1/players/invite", "email", email, "identifier", p, "display_name", "House "+p, "days", "7")
		players[p].post("/invitations/accept", "token", tokenOf(t, inv.body)).want(t, 200, "/dashboard?notice=invitation-accepted")
	}
	token := extractAPIToken(t, gm.post("/account/tokens", "label", "Game 10", "game_id", "1", "days", "1").body)
	client := apiclient.New(s.url, token)
	root := t.TempDir()
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "go", append([]string{"run"}, args...)...)
		cmd.Dir = os.Getenv("CAIRNAGE_ROOT")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	seed := filepath.Join(root, "seed")
	run("./cmd/seed", "-source", "games/perditia/start.db", "-positions", "cmd/seed/example.json", "-out", seed)
	source := filepath.Join(seed, "world.db")
	for i, day := range []string{"226", "231", "236"} {
		turn, err := client.CreateTurn(t.Context(), "perditia", day, "")
		if err != nil {
			t.Fatal(err)
		}
		id := int64Str(turn.ID)
		if _, err := client.OpenTurn(t.Context(), "perditia", id); err != nil {
			t.Fatal(err)
		}
		inbox := filepath.Join(root, "inbox"+day)
		moves := map[string]string{}
		days := "1"
		if i == 2 {
			// The actual holder uploads a file claiming the other position.
			fields := map[string]string{"position_id": "1", "turn_id": id}
			players["21"].postFiles("/games/1/orders", fields, "files", []uploadFile{
				{name: "orders.txt", data: "begin_Mys(10,22,invalid,0,invalid)\n"},
			}).want(t, 200, "/games/1?notice=orders-uploaded")
		}
		if i == 1 {
			days = "5"
			for index, p := range []string{"21", "22"} {
				fields := map[string]string{"position_id": strconv.Itoa(index + 1), "turn_id": id}
				players[p].postFiles("/games/1/orders", fields, "files", []uploadFile{{name: "orders.txt", data: "superseded"}})
				template := read(filepath.Join(seed, "position-"+p+".txt"))
				moves[p] = strings.Replace(template, "\n\n", "\r\nrest(c#10000"+p[1:]+",0.317)\r\n", 1)
				players[p].postFiles("/games/1/orders", fields, "files", []uploadFile{{name: "orders.txt", data: moves[p]}}).want(t, 200, "/games/1?notice=orders-replaced")
			}
		}
		if _, err := client.LockTurn(t.Context(), "perditia", id); err != nil {
			t.Fatal(err)
		}
		exchange := func(url, action, dir, want string) {
			t.Helper()
			cmd := exec.CommandContext(t.Context(), "python3", "tools/exchange.py", action, dir,
				"--db", filepath.Join(filepath.Dir(s.filesDir), "pbem.db"), "--port", strings.TrimPrefix(url, "http://127.0.0.1:"), "--turn", id, "--day", day)
			cmd.Dir = os.Getenv("CAIRNAGE_ROOT")
			cmd.Env = append(os.Environ(), "PBEM_LOCAL_TOKEN="+token)
			out, err := cmd.CombinedOutput()
			if (err != nil) != (want != "") || !strings.Contains(string(out), want) {
				t.Fatalf("%s: %v: %s", action, err, out)
			}
		}
		if i == 2 {
			exchange(s.url, "pull", inbox, "Wrong move header")
			if _, err := os.Stat(inbox); !os.IsNotExist(err) {
				t.Fatal("rejected submission left an inbox")
			}
			continue
		}
		broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/orders.zip") || strings.HasSuffix(r.URL.Path, "/publish") {
				// Finish the real operation, then lose the response in transit.
				s.srv.ServeHTTP(httptest.NewRecorder(), r)
				w.Header().Set("Content-Length", "1000")
				_, _ = w.Write([]byte("PK"))
				return
			}
			s.srv.ServeHTTP(w, r)
		}))
		t.Cleanup(broken.Close)
		exchange(broken.URL, "pull", inbox, "Incomplete or oversized transfer")
		exchange(s.url, "pull", inbox, "")
		exchange(s.url, "pull", inbox, "Use a fresh inbox")
		for p, data := range moves {
			if read(filepath.Join(inbox, "position-"+p+".txt")) != data {
				t.Fatal("order bytes changed")
			}
		}
		out := filepath.Join(root, day)
		run("./cmd/simulate", "-source", source, "-game", "10", "-days", days, "-out", out, "-inbox", inbox)
		source = filepath.Join(out, "world.db")
		reports := filepath.Join(out, "cycle-"+days, "reports")
		exchange(s.url, "publish", reports, "inventory mismatch")
		exchange(s.url, "stage", reports, "")
		exchange(s.url, "stage", reports, "")
		exchange(broken.URL, "publish", reports, "Incomplete or oversized transfer")
		detail, err := client.TurnDetail(t.Context(), "perditia", id)
		if err != nil || detail.Summary.PublishedFiles != 2 {
			t.Fatal("expected two published reports before retry")
		}
		exchange(s.url, "publish", reports, "")
		for p, player := range players {
			path := regexp.MustCompile(`/games/1/reports/[0-9]+/download`).FindString(player.get("/games/1").body)
			want := read(filepath.Join(reports, "position-"+p+".txt"))
			if path == "" || player.get(path).body != want || (i == 1 && !strings.Contains(want, "(c#10000"+p[1:]+",0.317) OK")) {
				t.Fatalf("day %s: missing or incorrect private result for %s", day, p)
			}
			for other, b := range players {
				if other != p && b.get(path).status != http.StatusForbidden {
					t.Fatal("cross-player download was not denied")
				}
			}
		}
	}
}
