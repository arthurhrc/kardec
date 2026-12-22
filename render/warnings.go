package render

import (
	"fmt"
	"sort"
	"strings"

	"github.com/arthurhrc/kardec"
	"github.com/arthurhrc/kardec/internal/layout"
)

// warnMissingGlyphs reports characters that will print as empty boxes
// because the font in use does not have them.
func warnMissingGlyphs(d *kardec.Document, pages []layout.Page) {
	missing := map[string]map[rune]bool{} // by font name
	for _, p := range pages {
		for _, it := range p.Items {
			a, ok := it.Font.(*measureAdapter)
			if !ok {
				continue
			}
			for _, r := range it.Text {
				if a.inner.HasGlyph(r) {
					continue
				}
				name := a.inner.Name()
				if missing[name] == nil {
					missing[name] = map[rune]bool{}
				}
				missing[name][r] = true
			}
		}
	}
	names := make([]string, 0, len(missing))
	for name := range missing {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		runes := make([]rune, 0, len(missing[name]))
		for r := range missing[name] {
			runes = append(runes, r)
		}
		sort.Slice(runes, func(i, j int) bool { return runes[i] < runes[j] })
		const shown = 10
		list := make([]string, 0, shown)
		for _, r := range runes[:min(shown, len(runes))] {
			list = append(list, fmt.Sprintf("%q", r))
		}
		more := ""
		if len(runes) > shown {
			more = fmt.Sprintf(" and %d more", len(runes)-shown)
		}
		d.AddWarning(fmt.Sprintf(
			"font %s has no glyph for %s%s: register a font that covers them with RegisterFont",
			name, strings.Join(list, ", "), more))
	}
}

// warnInaccessible reports what a tagged document needs from the caller
// to satisfy PDF/UA.
func warnInaccessible(d *kardec.Document, pages []layout.Page) {
	if d.Title() == "" {
		d.AddWarning("tagged document has no title: PDF/UA requires one, see SetTitle")
	}
	if lang, _ := d.Tagged(); lang == "" {
		d.AddWarning("tagged document has no language: PDF/UA requires one, see SetTagged")
	}
	for _, p := range pages {
		for _, it := range p.Items {
			if it.Image != nil && it.Alt == "" {
				d.AddWarning("tagged document has an image without alternative text, see ImageBuilder.Alt")
				return
			}
		}
	}
}
