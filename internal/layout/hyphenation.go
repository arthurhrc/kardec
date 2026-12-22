package layout

import (
	"strings"
	"unicode"

	"github.com/arthurhrc/kardec/internal/hyphenation"
)

// hyphenBreakPoints returns the byte offsets at which word may be
// hyphenated. Only words made of letters qualify: a hyphen inserted into
// a URL, an e-mail or an identifier would change its meaning. Layout asks
// for English breaks today.
func hyphenBreakPoints(word string) []int {
	core := strings.TrimFunc(word, unicode.IsPunct)
	for _, r := range core {
		if !unicode.IsLetter(r) && r != '\'' && r != '’' && r != '-' {
			return nil
		}
	}
	return hyphenation.BreakPoints(word, "en")
}
