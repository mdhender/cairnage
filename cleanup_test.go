// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

func TestDayCleanup(t *testing.T) {
	db := simulationDB(t, schedulerFixture+`
	INSERT INTO tdta_order_to_be_executed(id_order_to_be_executed,fi_game,fi_position,fi_order,fi_order_execution_status,dl_repeats_left) VALUES
	 (1,7,11,'REST',7,0),(2,7,11,'REST',7,1),(3,7,11,'EXDU',3,0),(4,8,11,'REST',7,0);
	INSERT INTO tdta_teach(fi_teacher,fi_order_to_be_executed) VALUES(1,1),(2,2),(3,3),(4,4),(5,5);
	INSERT INTO tdta_train(fi_character,fi_order_to_be_executed) SELECT fi_teacher,fi_order_to_be_executed FROM tdta_teach;
	INSERT INTO trel_building_x_item(fi_building,fi_item,dl_amount,dn_fraction) VALUES(1,2,0,0),(1,3,0,.1);
	INSERT INTO trel_market_x_item(fi_market,fi_item,dd_amount_stored) VALUES(1,2,0);
	INSERT INTO tdta_dungeon_adventure(fi_dungeon,fi_character,dl_module_date_begin) VALUES(2,1,1);
	INSERT INTO trel_dungeon_level_x_item(fi_dungeon,fi_item,dl_amount) VALUES(1,1,0),(2,1,0);`)
	s := simulation{db: db, game: 7}
	if err := s.removeTraining(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.removeEmptyItems(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"tdta_teach", "tdta_train"} {
		checkValue(t, db, `SELECT group_concat(fi_order_to_be_executed ORDER BY fi_order_to_be_executed) FROM `+table, "2,3,4,5")
	}
	checkValue(t, db, `SELECT group_concat(fi_item) FROM trel_building_x_item`, "3")
	checkValue(t, db, `SELECT group_concat(fi_dungeon) FROM trel_dungeon_level_x_item`, "2")
	checkValue(t, db, `SELECT count(*) FROM trel_market_x_item`, "1")
}

const movingChild = `INSERT INTO tkey_group(id_group,fi_map,fi_parent_group,db_currently_moving,dy_move_direction,di_speed_selected)
 VALUES(1,1,0,0,1,1),(2,0,1,1,3,4),(3,1,0,1,5,6);
 INSERT INTO tdta_movement(fi_group) VALUES(2);`

func TestSpeedStatus(t *testing.T) {
	db := simulationDB(t, movingChild+`
	INSERT INTO tkey_character(id_character,fi_group,fi_soul_in_group,db_separated_soul,db_currently_moving,db_soul_currently_moving)
	 VALUES(1,2,2,0,0,0),(2,3,2,1,0,0),(3,3,3,0,1,1),(4,2,3,1,1,1);`)
	s := simulation{db: db}
	if err := s.setSpeedStatus(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkValue(t, db, `SELECT group_concat(printf('%d:%d:%d',db_currently_moving,dy_move_direction,di_speed_selected) ORDER BY id_group) FROM tkey_group`, "1:3:4,1:3:4,0:5:6")
	checkValue(t, db, `SELECT group_concat(printf('%d%d:%d%d',db_currently_moving,db_soul_currently_moving,dy_move_direction,dy_soul_move_direction) ORDER BY id_character) FROM tkey_character`, "11:33,01:13,00:11,10:11")
}
