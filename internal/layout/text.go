package layout

import (
	"math"

	"github.com/arthurhrc/kardec"
	"github.com/arthurhrc/kardec/internal/typography"
)

// placeTextBlock lays out a paragraph- or heading-shaped block. It runs
// the line breaker, reserves SpaceBefore/SpaceAfter, advances Y line by
// line and emits one PlacedItem per visible token.
//
// When the block does not fit on the current page, the breaker is
// re-invoked: lines that fit are emitted on the current page, then flush
// is called and the remainder continues on the fresh page. Headings that
// don't fit at the top of a page are still emitted (oversized headings
// degrade gracefully rather than loop forever).
func (e Engine) placeTextBlock(cur *pageCursor, flush func(), doc *kardec.Document, runs []kardec.Run, style blockStyle, fonts FontProvider) error {
	if len(runs) == 0 {
		// Empty paragraph still consumes its inter-block spacing so the
		// layout matches what the user authored.
		applySpaceBefore(cur, flush, style.spaceBeforePt)
		emitMarker(cur, line{}, style)
		cur.cursorY += style.lineHeight * style.sizePt
		cur.cursorY += style.spaceAfterPt
		return nil
	}

	applySpaceBefore(cur, flush, style.spaceBeforePt)

	var mathFont typography.MathFont
	if doc != nil {
		mathFont = doc.MathFont()
	}
	tokens := shapeRuns(runs, fonts, style, kardec.Pt(style.sizePt), style.color, mathFont)
	if len(tokens) == 0 {
		cur.cursorY += style.spaceAfterPt
		return nil
	}

	lines := e.breakLines(tokens, cur.availableWidth())

	for i, ln := range lines {
		height, _ := lineBox(ln, style)
		if cur.remainingHeight() < height+cur.noteCost(lineRefs(ln)) && !cur.atTop() {
			flush()
		}
		if i == 0 {
			emitMarker(cur, ln, style)
		}
		isLast := i == len(lines)-1
		emitLine(cur, ln, style, isLast || ln.forced)
	}
	cur.cursorY += style.spaceAfterPt
	return nil
}

// emitMarker draws the block's marker, if any, to the left of its first
// line and on the same baseline.
func emitMarker(cur *pageCursor, first line, style blockStyle) {
	if len(style.marker) == 0 {
		return
	}
	if len(first.tokens) == 0 {
		first.tokens = style.marker
	}
	_, baseline := lineBox(first, style)
	emitInlineTokens(cur, style.marker, cur.x0-tokensWidth(style.marker), cur.cursorY+baseline)
}

// lineBox returns the height of a line and the distance from its top to
// the baseline. The leading is split evenly above and below the text, so
// glyphs stay inside the strip the line reserves. Text larger than the
// block's own size, and tall inline math, make the line taller.
func lineBox(ln line, style blockStyle) (height, baseline float64) {
	size := style.sizePt
	var ascent, descent float64
	hasMath := false
	for _, t := range ln.tokens {
		size = math.Max(size, t.sizePt)
		ascent = math.Max(ascent, t.ascentPt)
		descent = math.Max(descent, t.descentPt)
		hasMath = hasMath || t.mathBox != nil
	}
	height = style.lineHeight * size
	if hasMath {
		height = math.Max(height, ascent+descent)
	}
	return height, (height-ascent-descent)/2 + ascent
}

// lineRefs returns the footnotes referenced from ln.
func lineRefs(ln line) []int {
	var refs []int
	for _, t := range ln.tokens {
		if t.footnoteRef > 0 {
			refs = append(refs, t.footnoteRef)
		}
	}
	return refs
}

// applySpaceBefore advances the cursor by spaceBefore, paginating if that
// would push past the bottom margin.
func applySpaceBefore(cur *pageCursor, flush func(), spaceBefore float64) {
	if spaceBefore <= 0 {
		return
	}
	// SpaceBefore at the very top of a page is conventionally swallowed,
	// matching Word's "remove space if at top of page" behaviour.
	if cur.atTop() {
		return
	}
	if spaceBefore > cur.remainingHeight() {
		flush()
		return
	}
	cur.cursorY += spaceBefore
}

// emitLine places one fully-broken line on the page and advances the
// cursor by the line's height.
//
// Justification (AlignJustify) distributes extra space across whitespace
// gaps proportionally; the very last line of a paragraph falls back to
// AlignLeft so the trailing words don't fan out awkwardly.
func emitLine(cur *pageCursor, ln line, style blockStyle, isLastLine bool) {
	available := cur.availableWidth()
	extra := available - ln.width
	if extra < 0 {
		extra = 0
	}

	height, baseline := lineBox(ln, style)
	baselineY := cur.cursorY + baseline
	x := cur.x0
	switch style.alignment {
	case kardec.AlignCenter:
		x = cur.x0 + extra/2
	case kardec.AlignRight:
		x = cur.x0 + extra
	case kardec.AlignJustify:
		if isLastLine {
			// Last line of a justified paragraph stays left-aligned.
			break
		}
		emitJustifiedLine(cur, ln, available, baselineY)
		cur.cursorY += height
		return
	}

	for _, t := range ln.tokens {
		if t.isSpace {
			x += t.width
			continue
		}
		if t.mathBox != nil {
			// Inline math: emit the math box so its baseline
			// aligns with the surrounding text baseline.
			//
			// In this layout's convention, baselineY is the line's
			// baseline in top-left page coords (the text glyph's
			// PlacedItem.Y stores the same value because the PDF
			// writer's Td positions the BASELINE at PlacedItem.Y).
			// emitMathBox treats originY as the box's top-left, so
			// math baseline-in-top-left = originY + box.Height.
			// We want math baseline = baselineY, hence
			// originY = baselineY − box.Height = baselineY − t.ascentPt.
			mathTop := baselineY - t.ascentPt
			emitMathBox(cur, *t.mathBox, x, mathTop, t.color)
			x += t.width
			continue
		}
		cur.items = append(cur.items, PlacedItem{
			X:     kardec.Pt(x),
			Y:     kardec.Pt(baselineY),
			Text:  t.text,
			Font:  t.font,
			Size:  kardec.Pt(t.sizePt),
			Color: t.color,
			Link:  t.link,
			Role:  cur.curRole,
		})
		emitDecorations(cur, t, x, baselineY)
		cur.recordFootnoteRef(t.footnoteRef)
		x += t.width
	}
	cur.cursorY += height
}

// emitJustifiedLine spreads the surplus available width across whitespace
// tokens. Each whitespace gap receives an equal share of the extra width.
// If the line has no whitespace gaps, it falls back to left alignment.
func emitJustifiedLine(cur *pageCursor, ln line, available, baselineY float64) {
	var spaceCount int
	for _, t := range ln.tokens {
		if t.isSpace {
			spaceCount++
		}
	}
	extraPerSpace := 0.0
	if spaceCount > 0 {
		extraPerSpace = (available - ln.width) / float64(spaceCount)
		if extraPerSpace < 0 {
			extraPerSpace = 0
		}
	}
	x := cur.x0
	for _, t := range ln.tokens {
		if t.isSpace {
			x += t.width + extraPerSpace
			continue
		}
		if t.mathBox != nil {
			emitMathBox(cur, *t.mathBox, x, baselineY-t.ascentPt, t.color)
			x += t.width
			continue
		}
		cur.items = append(cur.items, PlacedItem{
			X:     kardec.Pt(x),
			Y:     kardec.Pt(baselineY),
			Text:  t.text,
			Font:  t.font,
			Size:  kardec.Pt(t.sizePt),
			Color: t.color,
			Link:  t.link,
			Role:  cur.curRole,
		})
		emitDecorations(cur, t, x, baselineY)
		cur.recordFootnoteRef(t.footnoteRef)
		x += t.width
	}
}

// Decoration line geometry, expressed as fractions of the run's point
// size. Underline sits just below the baseline; strikethrough crosses
// the x-height. Thickness is a small fraction of size so the line
// reads as a decoration rather than a divider.
const (
	underlineOffsetFrac     = 0.15
	strikethroughOffsetFrac = -0.30
	decorationThicknessFrac = 0.05
)

// emitDecorations emits zero, one, or two PlacedRect items beside the
// text PlacedItem the caller already pushed. The x argument is the
// left edge of the token's text in top-left-origin coordinates;
// baselineY is the same Y the text PlacedItem carries.
func emitDecorations(cur *pageCursor, t token, x, baselineY float64) {
	if !t.underline && !t.strikethrough {
		return
	}
	thickness := t.sizePt * decorationThicknessFrac
	if thickness < 0.4 {
		thickness = 0.4
	}
	if t.underline {
		cur.items = append(cur.items, PlacedItem{
			X: kardec.Pt(x),
			Y: kardec.Pt(baselineY + t.sizePt*underlineOffsetFrac),
			Rect: &PlacedRect{
				Width:     kardec.Pt(t.width),
				Thickness: kardec.Pt(thickness),
				Color:     t.color,
			},
		})
	}
	if t.strikethrough {
		cur.items = append(cur.items, PlacedItem{
			X: kardec.Pt(x),
			Y: kardec.Pt(baselineY + t.sizePt*strikethroughOffsetFrac),
			Rect: &PlacedRect{
				Width:     kardec.Pt(t.width),
				Thickness: kardec.Pt(thickness),
				Color:     t.color,
			},
		})
	}
}
