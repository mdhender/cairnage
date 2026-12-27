// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

//go:build legacy_undefined

package cairnage

import (
	"path/filepath"
	"testing"
)

// #26: the February extraction omits the file filter and prior-day mail
// transition. FindFirst also leaves duplicate filenames unordered.
func TestInferredMoveIntake(t *testing.T) {
	db := simulationDB(t, moveFixture+`
	INSERT INTO tdta_message(id_message) VALUES(1),(2),(3),(4),(5);
	INSERT INTO tdta_incoming(fi_message,fi_game,dl_module_date,fi_incoming_status,ds_move_file_name) VALUES
	(1,7,12,4,NULL),(2,8,12,4,NULL),(3,7,11,4,NULL),(4,0,0,0,'same.txt'),(5,0,0,0,'same.txt');`)
	inbox := writeMoves(t, map[string]string{"same.TXT": "; empty", "skip.dat": "; other"})
	if err := CompileMoves(t.Context(), db, 7, inbox, filepath.Join(t.TempDir(), "backup")); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(fi_incoming_status,',' ORDER BY fi_message) FROM tdta_incoming`, "5,4,4,0,1")
	checkValue(t, db, `SELECT count(*) FROM ttmp_move_file`, "1")
}
