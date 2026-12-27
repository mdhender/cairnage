// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "context"

// The last loop of Check_Trivial_Cases (msim_find:353–383) with all
// b_search_inside_* False: climb from the sought object to from, the
// searcher's physical location, without entering habitations, dungeons or
// buildings. A missing location never reaches a map, so the source loops
// forever (#102).
func (s *simulation) trivialCaseReaches(ctx context.Context, sought, from gameObject) (bool, error) {
	seen := map[gameObject]bool{}
	for p := sought; ; {
		locationCycle(seen, p)
		next, err := s.locationOf(ctx, p)
		if err != nil {
			return false, err
		}
		switch {
		case next == from:
			return true, nil
		case next.kind == gobNone:
			panic("group without location")
		case next.kind == gobMap || next.kind == gobHabitation || next.kind == gobDungeon || next.kind == gobBuilding:
			return false, nil
		}
		p = next
	}
}
