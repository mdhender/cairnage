// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "math"

// Random_Variation (mstd_math:869).
func randomVariation(v, r float64) float64 {
	if v > 1 {
		return (v-1/v)*math.Pow(r, v) + 1/v
	}
	return 1 - v + 2*v*r
}

// signOf is VBA Sgn.
func signOf(x float64) float64 {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	}
	return 0
}

// Random_Select(Rnd, first, ..., first+count-1).
func (s *simulation) randomSelect(first, count int) int {
	return first + int(s.random.Float64()*float64(count))
}
