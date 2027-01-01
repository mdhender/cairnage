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

// Grammatical cases (mstd_grammar:18).
const (
	caseNominative = 1
	caseGenitive   = 2
	caseDative     = 3
	caseAccusative = 4
)

// Personal_Pronoun (mstd_grammar:51) in the singular. A gender other than
// female 1, male 2 or neuter 3 gives an empty pronoun.
func personalPronounCase(german bool, gender, c int) string {
	if german {
		switch {
		case gender == 1 && (c == caseNominative || c == caseAccusative):
			return "sie"
		case gender == 1:
			return "ihr"
		case gender == 2 && c == caseNominative:
			return "er"
		case gender == 2 && c == caseAccusative:
			return "ihn"
		case gender == 3 && (c == caseNominative || c == caseAccusative):
			return "es"
		case gender == 2 || gender == 3:
			return "ihm"
		}
		return ""
	}
	switch gender {
	case 1:
		return map[int]string{caseNominative: "she", caseAccusative: "her", caseDative: "her", caseGenitive: "of her"}[c]
	case 2:
		return map[int]string{caseNominative: "he", caseAccusative: "him", caseDative: "him", caseGenitive: "of him"}[c]
	case 3:
		return "it"
	}
	return ""
}

// Possessive_Pronoun (mstd_grammar:294) for a singular owner and a singular
// possession of the given German gender.
func possessivePronoun(german bool, gender, c, possession int) string {
	if !german {
		return map[int]string{1: "her", 2: "his", 3: "its"}[gender]
	}
	stem := map[int]string{1: "ihr", 2: "sein", 3: "sein"}[gender]
	if stem == "" {
		return ""
	}
	switch c {
	case caseNominative:
		if possession == 1 {
			return stem + "e"
		}
		return stem
	case caseAccusative:
		switch {
		case possession == 1:
			return stem + "e"
		case gender == 1 || possession == 2:
			return stem + "en"
		}
		return stem
	case caseDative:
		if possession == 1 {
			return stem + "er"
		}
		return stem + "em"
	case caseGenitive:
		if possession == 1 {
			return stem + "er"
		}
		return stem + "es"
	}
	return ""
}
