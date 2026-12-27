//go:build legacy_undefined

// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

// #106: Get_Characters_Deeds has no ORDER BY; deeds are listed by ID, so
// the midpoint pick int(2*.5)=1 tells deed 6 before deed 5.
func TestActionChatDeedOrder(t *testing.T) {
	s := chatSimulation(t, `INSERT INTO tkey_deed(id_deed,fi_quest_text) VALUES(5,7001),(6,7002);
 INSERT INTO trel_character_rewarding_deed(fi_character,fi_deed) VALUES(24,6),(24,5);`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "CHAT", position: 11, line: `myr_CHAT('c#21',24)`})
	if err != nil || r.status != 7 {
		t.Fatalf("chat: %+v %v", r, err)
	}
	checkValue(t, s.db, chatActorReport, "Met Wren\nNo greeting\nHeard Hail\nHeard the bridge\nBye")
	checkValue(t, s.db, chatOtherReport, "Visitor D'Arcy\nNo greeting\ntwo deed(s)\nBye")
}
