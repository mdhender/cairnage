//go:build legacy_undefined

// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

// #58: the two units compete for a single purse with no ORDER BY in VBA.
func TestPayHiresSharedGroupOrder(t *testing.T) {
	s := paymentSimulation(t, `INSERT INTO tkey_soldier_unit(id_soldier_unit,fi_soldier_type,fi_group,dl_amount,dn_daily_pay)
	 VALUES(2,1,1,8,4),(1,1,1,8,2);
	 INSERT INTO trel_group_x_item(fi_group,fi_item,dl_amount) VALUES(1,1,5);`)
	if err := s.payHires(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, s.db, `SELECT dl_amount FROM trel_group_x_item`, "3")
}
