package pdf

import (
	"fmt"
	"strings"

	"github.com/arthurhrc/kardec/internal/sfnt"
)

// emitCFFFont writes the indirect-object set required for a Type 0
// composite font with CFF outlines:
//
//  1. FontFile3 stream — the raw 'CFF ' table bytes from the OTF
//     SFNT, with /Subtype /CIDFontType0C so PDF readers know the
//     stream is a Compact Font Format dictionary (PDF 9.9 Table
//     127, row 3).
//  2. FontDescriptor — same shape as the TrueType path, but
//     references FontFile3 instead of FontFile2.
//  3. CIDFont (Type 0) — the descendant font that owns the
//     glyph data. /CIDSystemInfo declares the Adobe / Identity / 0
//     ROS so /Encoding /Identity-H on the parent maps CIDs ↔
//     glyph IDs without a separate CIDToGIDMap.
//  4. Type 0 wrapper — the resource the content stream references.
//     /Encoding /Identity-H, /DescendantFonts [<CIDFont>],
//     /ToUnicode <CMap> for faithful text extraction.
//
// The math font path (Latin Modern Math) is the canonical user.
// Generic OTF fonts callers register via Document.RegisterFont
// flow through the same code.
func emitCFFFont(ow *objectWriter, idx int, font EmbeddedFont, metrics *sfnt.Font, psName string) (*fontHandle, error) {
	if len(metrics.CFFData) == 0 {
		return nil, fmt.Errorf("pdf: font %q: OTTO scaler but no 'CFF ' table found", font.Name)
	}

	// 1. FontFile3 stream carrying the raw CFF table bytes.
	cff := metrics.CFFData
	compressed := flateAlways(cff)
	streamID := ow.allocID()
	streamDict := fmt.Sprintf(
		"/Length %d /Length1 %d /Subtype /CIDFontType0C /Filter /FlateDecode",
		len(compressed), len(cff),
	)
	ow.writeStreamObject(streamID, streamDict, compressed)

	// 2. FontDescriptor.
	flags := computeFontFlags(metrics)
	scale := func(v int16) int {
		if metrics.UnitsPerEm == 0 {
			return 0
		}
		return int(float64(v) * 1000.0 / float64(metrics.UnitsPerEm))
	}
	descriptorBody := fmt.Sprintf(
		"<< /Type /FontDescriptor /FontName /%s /Flags %d "+
			"/FontBBox [%d %d %d %d] /ItalicAngle %.1f "+
			"/Ascent %d /Descent %d /CapHeight %d /StemV %d "+
			"/FontFile3 %s >>",
		psName, flags,
		scale(metrics.XMin), scale(metrics.YMin), scale(metrics.XMax), scale(metrics.YMax),
		metrics.ItalicAngle,
		scale(metrics.Ascent), scale(metrics.Descent), scale(metrics.CapHeight),
		metrics.StemV,
		ref(streamID),
	)
	descriptorID := ow.allocAndWrite(descriptorBody)

	// 3. /W array — per-glyph advance widths in 1/1000 em. Type 0
	// fonts use a different format than simple-font /Widths: pairs
	// of `cid [w1 w2 ...]` covering ranges of contiguous glyphs.
	// Fonts with a uniform default width can skip the W array
	// entirely and rely on /DW; our case ships W to keep math
	// glyph spacing accurate.
	widthsArr := buildCFFWidthArray(metrics, scale)

	// 4. CIDFont descendant.
	cidFontBody := fmt.Sprintf(
		"<< /Type /Font /Subtype /CIDFontType0 /BaseFont /%s "+
			"/CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> "+
			"/FontDescriptor %s "+
			"/DW 500 "+
			"/W %s >>",
		psName,
		ref(descriptorID),
		widthsArr,
	)
	cidFontID := ow.allocAndWrite(cidFontBody)

	// 5. ToUnicode CMap so text extraction maps CIDs back to
	// Unicode codepoints. Built from the cmap subtable parsed
	// earlier; the helper writes a chunked beginbfchar block
	// covering every code-point the cmap claimed.
	toUnicodeID := emitCFFToUnicodeCMap(ow, metrics)

	// 6. Type 0 wrapper — what the page's /Resources /Font dict
	// actually points at.
	typeZeroBody := fmt.Sprintf(
		"<< /Type /Font /Subtype /Type0 /BaseFont /%s "+
			"/Encoding /Identity-H /DescendantFonts [%s] "+
			"/ToUnicode %s >>",
		psName,
		ref(cidFontID),
		ref(toUnicodeID),
	)
	fontID := ow.allocAndWrite(typeZeroBody)

	return &fontHandle{
		Name:    fmt.Sprintf("F%d", idx),
		DictID:  fontID,
		Metrics: metrics,
		Kind:    fontKindCFF,
	}, nil
}

// buildCFFWidthArray emits the /W entry for a CIDFontType0 — a
// sparse array describing per-glyph advance widths. The layout
// `cid [w1 w2 w3 ...]` means glyph cid has width w1, cid+1 has w2,
// etc. We emit one such entry per advance-width chunk seen in the
// metrics (typically a single contiguous run from glyph 0).
func buildCFFWidthArray(m *sfnt.Font, scale func(int16) int) string {
	if len(m.AdvanceWidth) == 0 {
		return "[]"
	}
	var b strings.Builder
	b.WriteString("[0 [")
	for i, w := range m.AdvanceWidth {
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%d", scale(int16(w)))
	}
	b.WriteString("]]")
	return b.String()
}

// emitCFFToUnicodeCMap writes a /ToUnicode CMap for a CFF font: it
// inverts the cmap (codepoint → glyph) into a glyph → codepoint
// mapping the PDF reader uses for text extraction. Returns the
// indirect-object ID.
func emitCFFToUnicodeCMap(ow *objectWriter, m *sfnt.Font) int {
	compressed := flateAlways(buildIdentityHToUnicodeCMap(m, nil))
	id := ow.allocID()
	ow.writeStreamObject(id, fmt.Sprintf(
		"/Length %d /Filter /FlateDecode",
		len(compressed),
	), compressed)
	return id
}
