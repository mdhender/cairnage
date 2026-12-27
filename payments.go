// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"math"
)

type hire struct {
	kind, id, payer, sex      int
	monthly, balance, loyalty float64
	en, de                    string
}

// Do_Payments_For_Hired_GOBs (msim_day_end:1314). Characters pay out of
// their own purses, units out of the group's. Resolve competing claims by
// primary key within each pass (#58).
func (s *simulation) payHires(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT 6,id_character,id_character,fi_sex,dn_monthly_pay,dn_payments_made,0,
	 coalesce(cf_name_presented,''),coalesce(cf_name_presented_german,'') FROM tkey_character
	 WHERE cf_ordering_game=?1 AND id_character>0 AND dn_monthly_pay<>0
	 UNION ALL SELECT 12,id_soldier_unit,fi_group,0,30*dn_daily_pay,dn_payments_made,dn_loyalty,
	 dl_amount||' '||coalesce(ds_soldier_type_name,'soldiers'),dl_amount||' '||coalesce(ds_soldier_type_name_german,'Soldaten')
	 FROM tkey_soldier_unit JOIN tkey_soldier_type ON id_soldier_type=fi_soldier_type JOIN tkey_group ON id_group=fi_group
	 WHERE dn_daily_pay<>0 AND cf_ordering_game=?1 ORDER BY 1,2`, s.game)
	if err != nil {
		return err
	}
	defer rows.Close()
	var hires []hire
	for rows.Next() {
		var h hire
		if err := rows.Scan(&h.kind, &h.id, &h.payer, &h.sex, &h.monthly, &h.balance, &h.loyalty, &h.en, &h.de); err != nil {
			return err
		}
		hires = append(hires, h)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, h := range hires {
		h.monthly = float64(float32(h.monthly))
		h.balance = float64(float32(h.balance - h.monthly/30))
		quit := s.payHire(ctx, &h)
		switch {
		case h.kind == 6:
			_, err = s.db.ExecContext(ctx, `UPDATE tkey_character SET dn_payments_made=? WHERE id_character=?`, h.balance, h.id)
		case quit:
			_, err = s.db.ExecContext(ctx, `UPDATE tkey_soldier_unit SET dn_payments_made=?,fi_group=0 WHERE id_soldier_unit=?`, h.balance, h.id)
		default:
			_, err = s.db.ExecContext(ctx, `UPDATE tkey_soldier_unit SET dn_payments_made=? WHERE id_soldier_unit=?`, h.balance, h.id)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Do_Payments_For_Hired_GOBs_Kernel: only a successful credit clears
// payments_made. A successful debit leaves the full debt in place (#57).
func (s *simulation) payHire(ctx context.Context, h *hire) bool {
	if h.balance > 0 && h.monthly < 0 {
		ok, err := s.giveMoney(ctx, h.kind, h.payer, h.balance)
		if err != nil {
			s.record(ctx, true, "msim_economy: Give_Money_To", err.Error())
		}
		if ok {
			h.balance = 0
		}
		return false
	}
	if h.balance >= 0 {
		return false
	}
	ok, err := s.getMoney(ctx, h.kind, h.payer, -h.balance)
	if err != nil {
		s.record(ctx, true, "msim_economy: Get_Money_From", err.Error())
	}
	if ok || h.balance >= -h.monthly {
		return false
	}
	if h.kind == 6 {
		quit, err := s.hireLoyalty(ctx, *h)
		if err != nil {
			s.record(ctx, true, "mstd_character: Loyalty_Check", err.Error())
		}
		if !quit {
			return false
		}
	} else {
		// Personal_Luck() <= Unopposed_Skill_Test_Prob: success means desertion.
		var luck float64
		for _, n := range []int{s.dayOfMonth, s.month} {
			switch n {
			case 17:
				luck += .5
			case 13:
				luck -= .5
			}
		}
		roll := math.Pow(s.random.Float64(), math.Pow(1.5, luck))
		prob := .5 + math.Atan((h.loyalty+h.balance/4+1)*math.Tan(1.4*math.Pi))/math.Pi
		if roll > prob {
			return false
		}
	}
	var r orderResult
	err = s.db.QueryRowContext(ctx, `INSERT INTO tdta_report(fi_report_type,fi_game,dl_module_day,db_non_proportional_font)
	 VALUES(10,?,?,coalesce((SELECT db_use_non_proportional_font FROM tfix_report_type WHERE id_report_type=10),0)) RETURNING id_report`, s.game, s.date).Scan(&r.report)
	if err == nil {
		r.actor = executor{kind: h.kind, id: h.payer}
		err = s.restLink(ctx, executionOrder{}, &r, true)
	}
	if err == nil {
		err = s.restReport(ctx, executionOrder{}, &r, 79+int(2*s.random.Float64()), h.en, h.de, h.sex)
	}
	if err != nil {
		s.record(ctx, true, "msim_day_end: Do_Payments_For_Hired_GOBs_Kernel", err.Error())
	}
	return true
}
