//go:build legacy_undefined

// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

// #23: the Access update gives no precedence to competing children.
func TestMovingChildTie(t *testing.T) {
	db := simulationDB(t, movingChild+`INSERT INTO tkey_group(id_group,fi_parent_group,db_currently_moving,dy_move_direction) VALUES(4,1,1,7);
	 INSERT INTO tdta_movement(fi_group) VALUES(4);`)
	s := simulation{db: db}
	if err := s.setSpeedStatus(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT dy_move_direction FROM tkey_group WHERE id_group=1`, "3")
}
