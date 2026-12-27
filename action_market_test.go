// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"strings"
	"testing"
)

const marketPricesTexts = `
 INSERT INTO tkey_text(id_text,dm_text,dm_text_german) VALUES(8926,'Mark0 <#2> <#3>','Mark0'),(8927,'Mark1 <#2> <#3>','Mark1'),
 (8930,'No market here','Kein Markt'),(8931,'No market here','Kein Markt'),(8932,'Prices','Preise'),(8933,'Prices','Preise'),(8934,'None','Keine'),(8935,'None','Keine'),
 (2049,'Supply','Angebot'),(2050,'Supply','Angebot'),(2051,'Goods','Waren'),(2052,'Goods','Waren');`

func TestActionMarketPrices(t *testing.T) {
	s := marketSimulation(t, marketPricesTexts)
	r, err := s.executeAction(t.Context(), executionOrder{code: "MARK", position: 11, line: `myr_MARKet_prices('D''Arcy')`})
	if err != nil || r.status != 7 || r.actor.id != 21 {
		t.Fatalf("mark: %+v %v", r, err)
	}
	// Two hours x Random_Variation(0.3, 0.5).
	checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.916667")
	// Default supply levels 1 x Random_Variation(1+1/9, 0.5) = 0.9977 are
	// medium, level 3 of 5.
	// Display share min(1, 2/3 x 1 x sqrt(1) x 3) = 1 lists every item. All
	// values share Random_Variation(1+1/9, sin(5 x 501)/2+0.5) = 0.906480 and
	// Report_Round to 2.5 digits: 5 -> 4.53, 8 -> 7.25, 12 -> 10.9.
	report := marketReportOf(t, s, r, 11, "character")
	for _, want := range []string{"Mark1 D'Arcy Tarn\nPrices\nSupply\n", "| 1                     | medium | medium | medium ", "Goods\nItem     | Available Amount | Selling Price | Buying Price\n", "Axe (#5) | 4.53             | 7.25          | 10.9"} {
		if !strings.Contains(report, want) {
			t.Fatalf("report lacks %q:\n%s", want, report)
		}
	}
	// Nothing is bought or sold.
	checkValue(t, s.db, `SELECT printf('%g/%g/%g/%g',dd_amount_stored,dd_sale_price,dd_buy_price,dd_trade_account) FROM trel_market_x_item,tkey_market`, "5/8/12/100")
}

func TestActionMarketPricesOutside(t *testing.T) {
	s := marketSimulation(t, marketPricesTexts+`UPDATE tkey_group SET fi_habitation=0,fi_map=1,fi_x_coord=3,fi_y_coord=8;`)
	r, err := s.executeAction(t.Context(), executionOrder{code: "MARK", position: 11, line: `myr_MARKet_prices('g#31')`})
	if err != nil || r.status != 5 || r.actor.kind != restGroup {
		t.Fatalf("mark: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT printf('%.6f',dn_time_left) FROM tkey_character WHERE id_character=21`, "0.989583") // 15 minutes
	if got := marketReportOf(t, s, r, 11, "group"); got != "Mark1 Watch the area (3,8)\nNo market here" {
		t.Fatalf("report: %q", got)
	}
	r, err = s.executeAction(t.Context(), executionOrder{code: "MARK", position: 12, line: `myr_MARKet_prices('g#31')`})
	if err != nil || r.status != 2 {
		t.Fatalf("wrong owner: %+v %v", r, err)
	}
	checkValue(t, s.db, `SELECT dm_text FROM tdta_report ORDER BY id_report DESC LIMIT 1`, "Not yours: Watch")
}
