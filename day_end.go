// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
)

// End_of_Simulation_Day_Checks (msim_day_end:252), stopping before
// Remove_Unused_Training_Records. Each stage handles its own warning.
func (s *simulation) endDayThroughPayments(ctx context.Context) error {
	const proc = "msim_day_end: End_of_Simulation_Day_Checks"
	s.record(ctx, false, proc, "Calculating Game Positions Belonging")
	s.recalculatePositions(ctx)
	s.record(ctx, false, proc, "End of Simulation Day Checks")
	if err := s.effectsOfSupply(ctx); err != nil {
		s.record(ctx, true, "msim_day_end: Effects_Of_Supply", err.Error())
	}
	if err := s.executeEconomy(ctx); err != nil {
		s.record(ctx, true, "msim_day_end: Execute_Economy", err.Error())
	}
	if err := s.payHires(ctx); err != nil {
		s.record(ctx, true, "msim_day_end: Do_Payments_For_Hired_GOBs", err.Error())
	}
	return ctx.Err()
}

// Finish End_of_Simulation_Day_Checks (msim_day_end:268). The offline
// runner writes a fresh report directory each day, so there are no shared
// player directories to delete when a position disappears.
func (s *simulation) finishWorld(ctx context.Context) error {
	if err := s.removeTraining(ctx); err != nil {
		s.record(ctx, true, "msim_day_end: Remove_Unused_Training_Records", err.Error())
	}
	if err := s.removeEmptyItems(ctx); err != nil {
		s.record(ctx, true, "msim_day_end: Remove_Item_Records_Of_Zero_Amount", err.Error())
	}
	if err := s.setSpeedStatus(ctx); err != nil {
		return err
	}
	n, err := s.syncSetup(ctx)
	if err != nil {
		s.record(ctx, true, "morg_download_setups: Synchronize_Setup_DB", err.Error())
	}
	if n > 0 {
		s.record(ctx, false, "msim_day_end: End_of_Simulation_Day_Checks", fmt.Sprintf("Recalculating game positions after downloading %d positions", n))
		s.recalculatePositions(ctx)
	}
	return s.worldChecks(ctx)
}
