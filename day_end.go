// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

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
