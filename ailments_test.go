// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

func TestAilmentsAndOrphanOrders(t *testing.T) {
	db := simulationDB(t, moveFixture+`
	INSERT INTO tkey_character(id_character,fi_origin_region,fi_body_map,fi_soul_map,cf_physical_game,dd_current_health,dd_current_freshness)
	 VALUES(8,1,1,1,7,0.1,0.2),(9,1,1,1,7,0.7,0.9);
	INSERT INTO tkey_group(id_group,fi_map,cf_physical_game) VALUES(2,1,7);
	INSERT INTO tkey_soldier_unit(id_soldier_unit,fi_group,dl_amount,dn_unwounded,dn_freshness) VALUES(3,2,5,0.6,0.8);
	INSERT INTO tfix_ailment(id_ailment,dn_health_loss,dn_fatigue_reduction) VALUES(4,0.25,0.5);
	INSERT INTO trel_character_x_ailment VALUES(8,4,5,2,0),(9,4,1,1,1);
	INSERT INTO trel_soldier_unit_x_ailment VALUES(3,4,2,0);
	INSERT INTO tdta_order_to_be_executed(id_order_to_be_executed,fi_game,fi_position,fi_order) VALUES
	 (1,7,11,'REST'),(2,7,12,'REST'),(3,7,13,'REST'),(4,8,14,'REST'),(5,7,NULL,'REST');
	INSERT INTO tdta_train(fi_character,fi_order_to_be_executed) VALUES(8,1),(9,3);
	CREATE TRIGGER reject_prune BEFORE DELETE ON tdta_order_to_be_executed WHEN OLD.fi_position=14
	 BEGIN SELECT RAISE(ROLLBACK,'blocked'); END;`)
	s := simulation{db: db, game: 7, simulationDay: simulationDay{date: 13}}
	if err := s.startDay(t.Context()); err == nil {
		t.Fatal("expected trigger rejection")
	}
	checkValue(t, db, `SELECT count(*) FROM tdta_order_to_be_executed`, "5")
	checkValue(t, db, `SELECT count(*) FROM tdta_train`, "2")
	if _, err := db.Exec(`DROP TRIGGER reject_prune`); err != nil {
		t.Fatal(err)
	}
	if err := s.startDay(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(id_order_to_be_executed ORDER BY id_order_to_be_executed) FROM tdta_order_to_be_executed`, "1,2,5")
	checkValue(t, db, `SELECT group_concat(fi_character) FROM tdta_train`, "8")
	// Even a loss that would exhaust freshness and health does not persist (#35).
	checkValue(t, db, `SELECT group_concat(printf('%g/%g/%d',dd_current_health,dd_current_freshness,dl_ailment_duration) ORDER BY id_character)
		FROM tkey_character JOIN trel_character_x_ailment ON fi_character=id_character`, "0.1/0.2/5,0.7/0.9/1")
	checkValue(t, db, `SELECT printf('%g/%g/%d',dn_unwounded,dn_freshness,dl_ailment_duration)
		FROM tkey_soldier_unit JOIN trel_soldier_unit_x_ailment ON fi_soldier_unit=id_soldier_unit`, "0.6/0.8/2")
}
