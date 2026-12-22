package typography

import (
	"fmt"
	"sync"
	"unicode/utf8"

	lmmath "github.com/go-fonts/latin-modern/lmmath"
)

// MathFont is the measurement-side abstraction for a math-quality font face.
// A layout engine uses it to resolve LaTeX command names (or literal runes)
// into glyphs and to size sub/superscripts and choose vertical placement.
//
// The contract is intentionally narrow — only the queries needed to box a
// math atom — and parallels the plain-text Font interface in this package.
// All sizes are in PDF points (1/72 inch) to match the public Length type.
//
// Implementations MUST make GlyphFor / Measure / AscentDescent cheap to
// call (constant-time lookups, no per-call font reload), because the layout
// engine invokes them once per AST atom.
type MathFont interface {
	// GlyphFor returns the glyph metrics for a LaTeX command name
	// (e.g., "\\alpha", "\\sum") or a literal rune (e.g., 'a', '+').
	// The string form accepts either:
	//
	//   - a backslash-prefixed command name like "\\alpha" or "\\sum";
	//   - a single-rune string for ASCII / Unicode pass-through.
	//
	// The boolean is false when the symbol cannot be resolved.
	GlyphFor(symbol string) (MathGlyph, bool)

	// Measure returns the advance width of a single glyph at sizePt.
	Measure(g MathGlyph, sizePt float64) float64

	// AscentDescent returns the vertical extents above and below the
	// baseline at sizePt for a glyph. Descent is reported as a positive
	// number (i.e. an absolute distance below the baseline), in line
	// with Font.Descent.
	AscentDescent(g MathGlyph, sizePt float64) (float64, float64)
}

// MathGlyph carries the minimum information the layout engine needs to
// position a math atom. The exported Rune lets renderers turn the glyph
// back into text for the PDF content stream; remaining metric fields are
// kept unexported so future additions (kerning pairs, italic correction,
// stretchy-glyph variants) can land without breaking call sites.
//
// MathGlyph is a value type; copying is cheap and explicit aliasing of
// the underlying font is unnecessary.
type MathGlyph struct {
	// Rune is the Unicode codepoint that represents this glyph in
	// the math font. Layout writes it into the PDF text run.
	Rune rune
}

// latinModernMath serves Latin Modern Math, the GUST-OFL math companion to
// Latin Modern Roman, through the MathFont interface. The OTF bytes are
// embedded in the github.com/go-fonts/latin-modern/lmmath module.
type latinModernMath struct {
	*face
}

var parsedMath = sync.OnceValues(func() (*latinModernMath, error) {
	f, err := newFace(lmmath.TTF)
	if err != nil {
		return nil, fmt.Errorf("typography: load Latin Modern Math: %w", err)
	}
	return &latinModernMath{f}, nil
})

// LatinModernMath returns the bundled math face, parsed once per process.
func LatinModernMath() (MathFont, error) {
	m, err := parsedMath()
	if err != nil {
		return nil, err
	}
	return m, nil
}

// GlyphFor implements MathFont. The lookup order is:
//
//  1. If symbol starts with '\\', resolve via the LaTeX command table
//     (`lookupLatexSymbol`). Unknown commands return false.
//  2. Otherwise, decode the first rune of symbol and pass it through
//     as a literal glyph (ASCII digits / letters / operators).
func (m *latinModernMath) GlyphFor(symbol string) (MathGlyph, bool) {
	if symbol == "" {
		return MathGlyph{}, false
	}
	if symbol[0] == '\\' {
		r, ok := lookupLatexSymbol(symbol)
		if !ok {
			return MathGlyph{}, false
		}
		return MathGlyph{Rune: r}, true
	}
	r, _ := utf8.DecodeRuneInString(symbol)
	if r == utf8.RuneError {
		return MathGlyph{}, false
	}
	return MathGlyph{Rune: r}, true
}

// Measure implements MathFont.
func (m *latinModernMath) Measure(g MathGlyph, sizePt float64) float64 {
	if g.Rune == 0 {
		return 0
	}
	return m.face.Measure(string(g.Rune), sizePt)
}

// AscentDescent implements MathFont. It returns the font-wide extents,
// enough for sub/superscript placement against a uniform baseline, except
// for the radical: following TeX, that glyph hangs from just above the
// baseline to almost one em below it.
func (m *latinModernMath) AscentDescent(g MathGlyph, sizePt float64) (float64, float64) {
	if g.Rune == '√' {
		return 0.04 * sizePt, 0.96 * sizePt // bounding box in the font
	}
	return m.face.Ascent(sizePt), m.face.Descent(sizePt)
}
