// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

// Personal_Pronoun (mstd_grammar:51) in the nominative singular for the
// grammatical gender of a character's sex: female 1, male 2, otherwise
// neuter.
func personalPronoun(sex int) (string, string) {
	switch sex {
	case 1:
		return "she", "sie"
	case 2:
		return "he", "er"
	}
	return "it", "es"
}
