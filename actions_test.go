// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import "testing"

func TestFillTemplate(t *testing.T) {
	s := restSimulation(t, "")
	for _, tc := range []struct {
		template string
		german   bool
		values   []any
		want     string
	}{
		// A numeric filling selects a list element. Only a period after a
		// lowercase letter starts a new sentence, so the decimal point
		// leaves "it" in lowercase.
		{`<#1> paid <#2>. it was <#3 "cheap","fair","dear">.`, false, []any{"anna", 1.5, 2}, "Anna paid 1.5. it was fair."},
		{`<#1> zahlte <#2>.`, true, []any{"anna", 1.5}, "Anna zahlte 1,5."},
		{`<#1> went. he stayed,, <#2 "alone","together">.`, false, []any{"x", 9}, "X went. He stayed, together."},
		{`<#1 "one","many"> left`, false, []any{"the guard"}, "the guard left"},
	} {
		if got := s.fillTemplate(t.Context(), tc.template, tc.german, tc.values); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.template, got, tc.want)
		}
	}
}
