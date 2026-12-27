// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

// Current_Alignment (mstd_character:8412).
func currentAlignment(morality float64) float64 {
	a := attributeEffect(morality)
	if a <= 1 {
		return a - 1
	}
	return 1 - 1/a
}
