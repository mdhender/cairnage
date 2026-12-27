// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

// Effects_Of_Supply (msim_day_end:2883). The four False arguments
// exclude additional NPCs, not player-controlled estates and towns.
func (s *simulation) effectsOfSupply(ctx context.Context) error {
	if err := s.supplyPeople(ctx); err != nil {
		return err
	}
	return s.supplyPopulation(ctx)
}
