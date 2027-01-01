// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

//go:build legacy_undefined

package cairnage

import "testing"

// Set_Parameter_ID_Check takes the first LIKE match of a query without
// ORDER BY (#190). "f" matches "flee" and "fight"; the lowest ID wins.
func TestSetGroupParameterPrefixMatch(t *testing.T) {
	s := setSimulation(t, `INSERT INTO tfix_group_strategy VALUES(1,'flee','fliehen');`)
	if r := setRun(t, s, "SETG", `myr_SET_Group_parameter(Null,'g#Watch',1,'f')`, 1); r.status != 7 {
		t.Fatalf("result %+v", r)
	}
	checkValue(t, s.db, `SELECT fi_strategy FROM tkey_group WHERE id_group=31`, "1")
}
