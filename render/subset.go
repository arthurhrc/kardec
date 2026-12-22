package render

import (
	"github.com/arthurhrc/kardec/internal/layout"
	"github.com/arthurhrc/kardec/internal/pdf"
	"github.com/arthurhrc/kardec/internal/sfnt"
)

// applyFontSubset walks the laid-out pages, gathers the rune set
// each embedded face renders, and populates the matching
// EmbeddedFont.KeepGIDs slot. Glyph 0 (.notdef) is always kept so
// the writer has a fallback for missing codepoints.
//
// faceIndex maps each (family, bold, italic) used in the document
// to the index of the matching EmbeddedFont — produced by
// assembleEmbeddedFonts in the same render pass.
func applyFontSubset(embedded []pdf.EmbeddedFont, pages []layout.Page, faceIndex map[fontKey]int, watermark *pdf.Watermark) {
	if len(embedded) == 0 {
		return
	}
	usedRunes := collectRunesPerFont(pages, faceIndex, len(embedded))
	if watermark != nil && watermark.FontID < len(usedRunes) {
		if usedRunes[watermark.FontID] == nil {
			usedRunes[watermark.FontID] = make(map[rune]bool)
		}
		for _, r := range watermark.Text {
			usedRunes[watermark.FontID][r] = true
		}
	}
	for fontID, runes := range usedRunes {
		if len(runes) == 0 {
			continue
		}
		gids := mapRunesToGIDs(embedded[fontID].TTFData, runes)
		if gids == nil {
			continue
		}
		// Always keep the .notdef glyph and the space glyph so
		// content-stream emission has stable fallbacks.
		gids[0] = true
		embedded[fontID].KeepGIDs = gids
	}
}

// collectRunesPerFont walks every PlacedItem and accumulates the
// distinct runes each font ID renders. Items whose Font is not the
// render package's measureAdapter are skipped — those are math
// glyphs, stub markers, or rectangles that never feed back into a
// face the user owns.
func collectRunesPerFont(pages []layout.Page, faceIndex map[fontKey]int, fontCount int) []map[rune]bool {
	out := make([]map[rune]bool, fontCount)
	for _, p := range pages {
		for _, it := range p.Items {
			if it.Text == "" || it.Image != nil || it.Rect != nil {
				continue
			}
			a, ok := it.Font.(*measureAdapter)
			if !ok {
				continue
			}
			id, found := faceIndex[fontKey{family: a.family, bold: a.bold, italic: a.italic}]
			if !found {
				continue
			}
			if out[id] == nil {
				out[id] = make(map[rune]bool)
			}
			for _, r := range it.Text {
				out[id][r] = true
			}
		}
	}
	return out
}

// mapRunesToGIDs returns the glyph IDs covering the supplied runes.
// Runes the font does not cover are skipped; .notdef is handled by the
// caller. A font that fails to parse yields nil, which the writer treats
// as "embed everything".
func mapRunesToGIDs(ttf []byte, runes map[rune]bool) map[uint16]bool {
	f, err := sfnt.Parse(ttf)
	if err != nil {
		return nil
	}
	out := make(map[uint16]bool, len(runes)+1)
	for r := range runes {
		if gid := f.GlyphID(r); gid != 0 {
			out[gid] = true
		}
	}
	return out
}
