// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"math"
)

// Report_Round (mstd_report:372) without b_random. A fractional digit
// count snaps to log10(2), log10(5) or the next whole digit, but VBA's Round
// takes its digit count as a Long, so the snapped count is rounded to a
// whole number of places. A negative count raises error 5, which
// Report_Round_Err turns into 0 (#104, #124).
func (s *simulation) reportRound(ctx context.Context, n, digits float64) float64 {
	if n == 0 {
		return 0
	}
	digits = max(digits, 0)
	order := math.Floor(math.Log10(math.Abs(n))) + 1
	whole := math.Floor(digits)
	l2, l5 := math.Log10(2), math.Log10(5)
	switch f := digits - whole; {
	case f < l2/2:
		digits = whole
	case f < (l2+l5)/2:
		digits = whole + l2
	case f < l5+(1-l5)/2:
		digits = whole + l5
	default:
		digits = whole + 1
	}
	places := math.RoundToEven(digits - order)
	if places < 0 {
		s.record(ctx, true, "mstd_report: Report_Round", "Invalid procedure call or argument")
		return 0
	}
	scale := math.Pow(10, places)
	result := math.RoundToEven(math.Abs(n)*scale) / scale
	result = max(result, math.Pow(10, order-1))
	return math.Copysign(math.RoundToEven(result*1e12)/1e12, n)
}
