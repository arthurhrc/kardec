package layout

import "github.com/arthurhrc/kardec"

// footnotes lays out the notes at the bottom of a column. Body placement
// asks it for the height of each note before accepting the line that
// references it, so notes never overlap the text.
type footnotes struct {
	engine Engine
	refs   map[int]kardec.FootnoteRef
	style  blockStyle
	fonts  FontProvider
	lines  map[int][]line // per note, broken at width
	width  float64
}

// newFootnotes returns nil when the document has no footnotes.
func newFootnotes(e Engine, doc *kardec.Document, fonts FontProvider) *footnotes {
	if len(doc.Footnotes()) == 0 {
		return nil
	}
	f := &footnotes{
		engine: e,
		refs:   map[int]kardec.FootnoteRef{},
		style:  styleFromKardec(doc.ResolveStyle(kardec.StyleFooter)),
		fonts:  fonts,
	}
	for _, r := range doc.Footnotes() {
		f.refs[r.Number()] = r
	}
	return f
}

// broken returns note n broken into lines of the given width.
func (f *footnotes) broken(n int, width float64) []line {
	if f.lines == nil || f.width != width {
		f.lines, f.width = map[int][]line{}, width
	}
	if ls, ok := f.lines[n]; ok {
		return ls
	}
	ref, ok := f.refs[n]
	if !ok {
		return nil
	}
	runs := append([]kardec.Run{kardec.Bold(ref.Marker() + " ")}, ref.Body()...)
	tokens := shapeRuns(runs, f.fonts, f.style, kardec.Pt(f.style.sizePt), f.style.color, nil)
	f.lines[n] = f.engine.breakLines(tokens, width)
	return f.lines[n]
}

func (f *footnotes) height(n int, width float64) float64 {
	h := 0.0
	for _, ln := range f.broken(n, width) {
		lh, _ := lineBox(ln, f.style)
		h += lh
	}
	return h
}

// separatorHeight is the space taken by the rule above the notes and the
// gaps around it.
func (f *footnotes) separatorHeight() float64 { return f.style.sizePt }

// emit draws the separator and the notes referenced from the active
// column, in reference order, flush with the bottom margin.
func (f *footnotes) emit(cur *pageCursor) {
	// The notes interrupt whatever block is being placed.
	role, alt, block := cur.curRole, cur.curAlt, cur.blockID
	cur.curRole, cur.curAlt = BlockRoleP, ""
	defer func() { cur.curRole, cur.curAlt, cur.blockID = role, alt, block }()

	left := cur.x0 - cur.indent
	y := cur.y1 - cur.noteHeight
	cur.add(PlacedItem{
		X: kardec.Pt(left),
		Y: kardec.Pt(y + f.separatorHeight()/2),
		Rect: &PlacedRect{
			Width:     kardec.Pt(cur.columnWidth * 0.3),
			Thickness: kardec.Pt(0.4),
			Color:     kardec.Color{R: 120, G: 120, B: 120},
		},
	})
	y += f.separatorHeight()
	for _, n := range cur.columnRefs {
		cur.blockID = -n // cannot clash with a body block
		for _, ln := range f.broken(n, cur.columnWidth) {
			height, baseline := lineBox(ln, f.style)
			x := left
			for _, t := range ln.tokens {
				if !t.isSpace {
					cur.add(PlacedItem{
						X:     kardec.Pt(x),
						Y:     kardec.Pt(y + baseline),
						Text:  t.text,
						Font:  t.font,
						Size:  kardec.Pt(t.sizePt),
						Color: t.color,
						Link:  t.link,
					})
					emitDecorations(cur, t, x, y+baseline)
				}
				x += t.width
			}
			y += height
		}
	}
}
