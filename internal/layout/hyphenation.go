package layout

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/arthurhrc/kardec/internal/hyphenation"
)

// hyphenBreakPoints returns the byte offsets at which word may be
// hyphenated. Only words made of letters qualify: a hyphen inserted into
// a URL, an e-mail or an identifier would change its meaning. lang is
// a BCP-47 code; languages without patterns use the English ones.
func hyphenBreakPoints(word, lang string) []int {
	core := strings.TrimFunc(word, unicode.IsPunct)
	for _, r := range core {
		if !unicode.IsLetter(r) && r != '\'' && r != '’' && r != '-' {
			return nil
		}
	}
	var out []int
	for _, b := range hyphenation.BreakPoints(word, hyphenationLanguage(lang)) {
		// Lowercasing can shift offsets in a few scripts.
		if b < len(word) && utf8.RuneStart(word[b]) {
			out = append(out, b)
		}
	}
	return out
}

// hyphenationLanguage maps a document language to a bundled pattern set.
func hyphenationLanguage(lang string) string {
	primary, _, _ := strings.Cut(strings.ToLower(lang), "-")
	switch primary {
	case "pt":
		return "pt-BR"
	case "es", "fr":
		return primary
	}
	return "en"
}
