// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Number_Description (mstd_string_and_text:1225) with explicit zero and one
// words. Negative numbers use Format_Number; a fraction is written as the
// integral part and Fractional_Part_Literal_Description.
func numberDescription(n float64, german bool, zero, one string) string {
	switch {
	case n < 0:
		return formatNumber(n, german)
	case n == 0:
		return zero
	}
	whole := math.Trunc(n)
	if fraction := fractionalPartLiteral(n - whole); fraction != "" {
		if whole == 0 {
			return fraction[1:]
		}
		return strconv.FormatFloat(whole, 'f', -1, 64) + fraction
	}
	words := []string{"two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}
	if german {
		words = []string{"zwei", "drei", "vier", "fünf", "sechs", "sieben", "acht", "neun", "zehn", "elf", "zwölf"}
	}
	switch {
	case whole == 1:
		return one
	case whole <= 12:
		return words[int(whole)-2]
	}
	return strconv.FormatFloat(whole, 'f', -1, 64)
}

// Fractional_Part_Literal_Description (mstd_string_and_text): the nearest
// fraction with a denominator of 2, 3, 4, 5, 6, 8, 10 or 12, with a leading
// space, or "" when none is nearer than zero.
func fractionalPartLiteral(fraction float64) string {
	fraction = math.Abs(fraction - math.Trunc(fraction))
	best, text := fraction, ""
	for _, d := range []int{2, 3, 4, 5, 6, 8, 10, 12} {
		for i := 1; i < d; i++ {
			if e := math.Abs(fraction - float64(i)/float64(d)); e < best {
				best, text = e, " "+strconv.Itoa(i)+"/"+strconv.Itoa(d)
			}
		}
	}
	return text
}

// Get_Text (mstd_string_and_text): count the use of a text and return it
// in both languages. An unknown text warns and gives empty strings and
// ok false.
func (s *simulation) getText(ctx context.Context, id int) (en, de string, ok bool) {
	err := s.db.QueryRowContext(ctx, `UPDATE tkey_text SET dl_times_used=dl_times_used+1 WHERE id_text=? RETURNING coalesce(dm_text,''),coalesce(dm_text_german,'')`, id).Scan(&en, &de)
	if err != nil {
		s.record(ctx, true, "mstd_string_and_text: Get_Text", fmt.Sprintf("Unknown text #%d", id))
	}
	return en, de, err == nil
}

// Fill_Template_Text_List(Get_Text(id), en, de).
func (s *simulation) filledText(ctx context.Context, id int, en, de []any) (string, string) {
	text, german, _ := s.getText(ctx, id)
	return s.fillTemplate(ctx, text, false, en), s.fillTemplate(ctx, german, true, de)
}

// Concat_Sentences (mstd_string_and_text:1470): a space follows closing
// punctuation; otherwise the texts are joined as they are.
func concatSentences(a, b string) string {
	first := strings.TrimRight(a, " ")
	second := strings.TrimLeft(b, " ")
	if first == "" {
		return a + b
	}
	switch last := first[len(first)-1]; {
	case strings.IndexByte(`.;:,!?'"`, last) >= 0:
		return first + " " + second
	case last == ')':
		if second != "" && strings.IndexByte(`.;:,)!?'"`, second[0]) >= 0 {
			return first + second
		}
		return first + " " + second
	}
	return a + b
}

// Concat_Texts (mstd_string_and_text) for one language.
func concatTexts(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + " " + b
}
