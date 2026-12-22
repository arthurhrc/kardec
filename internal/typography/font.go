package typography

import (
	"github.com/arthurhrc/kardec/internal/sfnt"
)

// Font is the measurement-side abstraction the layout engine consumes. A Font
// is independent of the eventual render path; it exposes only the geometric
// queries needed to compute line breaking and page flow.
//
// All sizes are in PDF points (1/72 inch) to match the public Length type.
type Font interface {
	// Name returns the human-readable PostScript-style font name, primarily
	// for logging and debugging.
	Name() string

	// Measure returns the advance width of text rendered at the given size.
	// The returned value matches what the renderer will produce.
	Measure(text string, sizePt float64) float64

	// Ascent returns the typographic ascent in points at the given size,
	// i.e. the height above the baseline used for line layout.
	Ascent(sizePt float64) float64

	// Descent returns the absolute value of the typographic descent in
	// points (always non-negative).
	Descent(sizePt float64) float64

	// LineHeight returns the natural line height in points at the given
	// size, which equals Ascent + Descent + LineGap from the font metrics.
	LineHeight(sizePt float64) float64

	// HasGlyph reports whether the font can draw r.
	HasGlyph(r rune) bool
}

// face implements Font on top of a parsed SFNT. Widths are the sum of the
// glyph advances, which is what the PDF viewer adds up when it draws the
// string: the writer emits no kerning, so measuring with kerning would
// leave the words of a line too close together.
//
// A face is immutable after construction and safe for concurrent use.
type face struct {
	f *sfnt.Font
}

func newFace(ttf []byte) (*face, error) {
	f, err := sfnt.Parse(ttf)
	if err != nil {
		return nil, err
	}
	return &face{f: f}, nil
}

func (c *face) scale(units, sizePt float64) float64 {
	return units * sizePt / float64(c.f.UnitsPerEm)
}

// Name implements Font.
func (c *face) Name() string { return c.f.PostScriptName }

// Measure implements Font.
func (c *face) Measure(text string, sizePt float64) float64 {
	units := 0
	for _, r := range text {
		units += int(c.f.Advance(c.f.GlyphID(r)))
	}
	return c.scale(float64(units), sizePt)
}

// Ascent implements Font.
func (c *face) Ascent(sizePt float64) float64 {
	return c.scale(float64(c.f.LineAscent), sizePt)
}

// Descent implements Font.
func (c *face) Descent(sizePt float64) float64 {
	return c.scale(-float64(c.f.LineDescent), sizePt)
}

// LineHeight implements Font.
func (c *face) LineHeight(sizePt float64) float64 {
	units := int(c.f.LineAscent) - int(c.f.LineDescent) + int(c.f.LineGap)
	return c.scale(float64(units), sizePt)
}

// HasGlyph implements Font.
func (c *face) HasGlyph(r rune) bool { return c.f.GlyphID(r) != 0 }
