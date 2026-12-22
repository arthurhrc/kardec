package layout

import (
	"math"

	"github.com/arthurhrc/kardec"
)

// tableLayout carries what every row of a table shares while it is
// placed.
type tableLayout struct {
	engine      Engine
	cur         *pageCursor
	flush       func()
	tbl         kardec.Table
	cols        []kardec.Column
	widths      []float64
	totalWidth  float64
	padH, padV  float64
	headerStyle blockStyle
	cellStyle   blockStyle
	fonts       FontProvider
}

// placeTable lays out a kardec.Table. Each cell is line-broken inside its
// column; a row is as tall as its tallest cell. A row that does not fit
// the space left moves to the next page, and one taller than a whole page
// is split across pages. With RepeatHeader, row 0 is reprinted after
// every break.
//
// Borders and shading are emitted before the glyphs so the renderer
// paints them under the text.
func (e Engine) placeTable(cur *pageCursor, flush func(), tbl kardec.Table, headerStyle, cellStyle blockStyle, fonts FontProvider) {
	cols := tbl.Columns()
	if len(cols) == 0 {
		return
	}
	applySpaceBefore(cur, flush, cellStyle.spaceBeforePt)

	t := &tableLayout{
		engine: e, cur: cur, flush: flush, tbl: tbl, cols: cols,
		widths:      computeColumnWidths(cols, cur.availableWidth()),
		headerStyle: headerStyle, cellStyle: cellStyle, fonts: fonts,
	}
	h, v := tbl.CellPadding()
	t.padH, t.padV = h.Points(), v.Points()
	for _, w := range t.widths {
		t.totalWidth += w
	}

	// Tag every cell glyph with a fresh table ID so the render
	// adapter can build a /Table > /TR > /TD/TH hierarchy for
	// PDF/UA strict mode.
	cur.nextTableID++
	prevTableID := cur.curTableID
	cur.curTableID = cur.nextTableID
	for i := range tbl.Rows() {
		t.placeRow(i)
	}
	if len(tbl.Rows()) > 0 {
		t.closeBottom()
	}
	cur.curTableID = prevTableID
	cur.cursorY += cellStyle.spaceAfterPt
}

// emitRowShading paints a background rectangle covering the row's
// horizontal extent. Called before cell text emission so the renderer
// paints the rectangle under the glyphs.
func emitRowShading(cur *pageCursor, x, y, width, height float64, color kardec.Color) {
	cur.add(PlacedItem{
		X: kardec.Pt(x),
		Y: kardec.Pt(y),
		Rect: &PlacedRect{
			Width:     kardec.Pt(width),
			Thickness: kardec.Pt(height),
			Color:     color,
		},
	})
}

// emitHorizontalLine paints a 1-pt-tall rectangle simulating a thin
// horizontal rule. Width is the line's horizontal extent.
func emitHorizontalLine(cur *pageCursor, x, y, width float64) {
	cur.add(PlacedItem{
		X: kardec.Pt(x),
		Y: kardec.Pt(y),
		Rect: &PlacedRect{
			Width:     kardec.Pt(width),
			Thickness: kardec.Pt(0.6),
			Color:     kardec.Color{R: 80, G: 80, B: 80},
		},
	})
}

// emitVerticalLine paints a 1-pt-wide rectangle simulating a thin
// vertical rule. Height is the line's vertical extent.
func emitVerticalLine(cur *pageCursor, x, y, height float64) {
	cur.add(PlacedItem{
		X: kardec.Pt(x),
		Y: kardec.Pt(y),
		Rect: &PlacedRect{
			Width:     kardec.Pt(0.6),
			Thickness: kardec.Pt(height),
			Color:     kardec.Color{R: 80, G: 80, B: 80},
		},
	})
}

// styleFor returns the text style of a row.
func (t *tableLayout) styleFor(rowIdx int) blockStyle {
	if rowIdx == 0 && t.tbl.RepeatHeader() {
		return t.headerStyle
	}
	return t.cellStyle
}

// planRow resolves the cells of a row and breaks their text into lines.
func (t *tableLayout) planRow(rowIdx int) []rowCellPlan {
	row := t.tbl.Rows()[rowIdx]
	style := t.styleFor(rowIdx)
	plan := planRowCells(row, t.cols, t.widths)
	for i := range plan {
		if i >= len(row.Cells) {
			break
		}
		tokens := shapeRuns(row.Cells[i].Runs, t.fonts, style, kardec.Pt(style.sizePt), style.color, nil)
		plan[i].lines = t.engine.breakLines(tokens, max(plan[i].width-2*t.padH, 0))
	}
	return plan
}

// placeRow places one row, moving or splitting it when it does not fit.
func (t *tableLayout) placeRow(rowIdx int) {
	cur := t.cur
	style := t.styleFor(rowIdx)
	plan := t.planRow(rowIdx)

	// Space a fresh page offers this row, after a repeated header. A
	// header that would fill most of the page is not worth repeating.
	page := cur.y1 - cur.y0
	var header []rowCellPlan
	headerHeight := 0.0
	if t.tbl.RepeatHeader() && rowIdx > 0 && cur.remainingHeight() < t.rowHeight(plan, style)+cur.noteCost(planRefs(plan)) {
		header = t.planRow(0)
		headerHeight = t.rowHeight(header, t.headerStyle)
		if headerHeight > page/2 {
			header, headerHeight = nil, 0
		}
		page -= headerHeight
	}

	fresh := cur.atTop()
	breakPage := func() {
		if rowIdx > 0 || !cur.atTop() {
			t.closeBottom()
		}
		t.flush()
		if header != nil {
			t.emitRow(header, 0, headerHeight)
		}
		fresh = true
	}

	const slack = 0.01 // absorbs floating-point noise
	for {
		height := t.rowHeight(plan, style)
		available := cur.remainingHeight() - cur.noteCost(planRefs(plan)) + slack
		if height <= available {
			t.emitRow(plan, rowIdx, height)
			return
		}
		if height <= page+slack && !fresh {
			breakPage()
			continue
		}
		// Taller than a page: put down the lines that fit and carry on.
		head, tail := splitRow(plan, style, available-2*t.padV, fresh)
		if head == nil {
			breakPage()
			continue
		}
		t.emitRow(head, rowIdx, t.rowHeight(head, style))
		if tail == nil {
			return
		}
		plan = tail
		breakPage()
	}
}

// rowHeight returns the height of the tallest cell, padding included; an
// empty row is one line tall.
func (t *tableLayout) rowHeight(plan []rowCellPlan, style blockStyle) float64 {
	height := style.lineHeight * style.sizePt
	for _, p := range plan {
		h := 0.0
		for _, ln := range p.lines {
			lh, _ := lineBox(ln, style)
			h += lh
		}
		height = math.Max(height, h)
	}
	return height + 2*t.padV
}

// planRefs lists the footnotes referenced from a planned row.
func planRefs(plan []rowCellPlan) []int {
	var refs []int
	for _, p := range plan {
		for _, ln := range p.lines {
			refs = append(refs, lineRefs(ln)...)
		}
	}
	return refs
}

// splitRow divides every cell at the last line that ends within
// available. head is nil when nothing fits, unless force is set, in which
// case each cell gives up at least one line. tail is nil when nothing is
// left.
func splitRow(plan []rowCellPlan, style blockStyle, available float64, force bool) (head, tail []rowCellPlan) {
	head = append([]rowCellPlan(nil), plan...)
	tail = append([]rowCellPlan(nil), plan...)
	taken, left := 0, 0
	for i, p := range plan {
		n, h := 0, 0.0
		for n < len(p.lines) {
			lh, _ := lineBox(p.lines[n], style)
			if h+lh > available && !(force && n == 0) {
				break
			}
			h += lh
			n++
		}
		head[i].lines, tail[i].lines = p.lines[:n], p.lines[n:]
		taken += n
		left += len(p.lines) - n
	}
	if taken == 0 {
		return nil, plan
	}
	if left == 0 {
		return head, nil
	}
	return head, tail
}

// closeBottom draws the table's bottom border at the cursor.
func (t *tableLayout) closeBottom() {
	if t.tbl.BorderStyle() != kardec.TableBordersNone {
		emitHorizontalLine(t.cur, t.cur.x0, t.cur.cursorY, t.totalWidth)
	}
}

// emitRow draws a planned row at the cursor and advances past it.
//
// Cells with Span > 1 absorb the next Span-1 column widths, so the plan
// may be shorter than the column list.
func (t *tableLayout) emitRow(plan []rowCellPlan, rowIdx int, height float64) {
	cur, tbl, style := t.cur, t.tbl, t.styleFor(rowIdx)
	rowTop := cur.cursorY

	if rowIdx == 0 {
		if c, ok := tbl.HeaderShading(); ok {
			emitRowShading(cur, cur.x0, rowTop, t.totalWidth, height, c)
		}
	} else if rowIdx%2 == 1 {
		if c, ok := tbl.AlternateRowShading(); ok {
			emitRowShading(cur, cur.x0, rowTop, t.totalWidth, height, c)
		}
	}

	bs := tbl.BorderStyle()
	if bs != kardec.TableBordersNone {
		emitHorizontalLine(cur, cur.x0, rowTop, t.totalWidth)
	}
	if bs == kardec.TableBordersAll {
		// Verticals emit at every cell boundary (not every column
		// boundary) so a spanned cell paints as one merged region.
		emitVerticalLine(cur, cur.x0, rowTop, height)
		for _, p := range plan {
			emitVerticalLine(cur, cur.x0+p.x+p.width, rowTop, height)
		}
	}

	// Tag every cell glyph with TH (row 0) or TD plus its coordinates,
	// so render can group them as /Table > /TR > /TD/TH.
	prevRow, prevCol, prevRole := cur.curRowIdx, cur.curColIdx, cur.curRole
	cur.curRowIdx = rowIdx
	cur.curRole = "TD"
	if rowIdx == 0 {
		cur.curRole = "TH"
	}
	for i, p := range plan {
		cur.curColIdx = i
		col := mergedColumn(t.cols, p.colStart, p.span)
		y := rowTop + t.padV
		if len(p.lines) == 0 {
			// Nothing to draw, but the cell still exists: a table whose
			// rows differ in length is unreadable to a screen reader.
			cur.add(PlacedItem{
				X: kardec.Pt(cur.x0 + p.x), Y: kardec.Pt(y),
				TableID: cur.curTableID, RowIdx: rowIdx, ColIdx: i, ColSpan: p.span,
			})
		}
		for _, ln := range p.lines {
			h, baseline := lineBox(ln, style)
			emitTableCellLine(cur, ln, col, p.span, cur.x0+p.x+t.padH, p.width-2*t.padH, y+baseline)
			y += h
		}
	}
	cur.curRowIdx, cur.curColIdx, cur.curRole = prevRow, prevCol, prevRole
	cur.cursorY = rowTop + height
}

// rowCellPlan captures everything the row emitter needs to know about a
// single visible cell: where it starts, how many columns it spans, the
// resolved x and width, and the lines still to be drawn.
type rowCellPlan struct {
	colStart int
	span     int
	x        float64
	width    float64
	lines    []line
}

// planRowCells walks row.Cells and computes the column range and width
// for each cell. Span clamps at the column boundary so a cell with
// Span larger than the remaining columns simply absorbs what is left.
// The returned x values are relative to the table's left edge (origin
// 0); the caller adds cur.x0 when emitting glyphs.
func planRowCells(row kardec.Row, cols []kardec.Column, widths []float64) []rowCellPlan {
	plan := make([]rowCellPlan, 0, len(row.Cells))
	xCursor := 0.0
	colIdx := 0
	for _, cell := range row.Cells {
		if colIdx >= len(cols) {
			break
		}
		span := cell.Span
		if span < 1 {
			span = 1
		}
		if colIdx+span > len(cols) {
			span = len(cols) - colIdx
		}
		w := 0.0
		for k := 0; k < span; k++ {
			w += widths[colIdx+k]
		}
		plan = append(plan, rowCellPlan{
			colStart: colIdx,
			span:     span,
			x:        xCursor,
			width:    w,
		})
		xCursor += w
		colIdx += span
	}
	// Rows with fewer cells than columns end in empty cells.
	for ; colIdx < len(cols); colIdx++ {
		plan = append(plan, rowCellPlan{colStart: colIdx, span: 1, x: xCursor, width: widths[colIdx]})
		xCursor += widths[colIdx]
	}
	return plan
}

// mergedColumn returns a synthetic Column carrying the alignment of
// the first column the cell straddles. Spanned cells inherit the
// alignment of their leftmost underlying column — the most common
// expectation for merged headers ("Q1 vs Q2" centered above two
// numeric columns means the user picks the leftmost as "header"
// alignment).
func mergedColumn(cols []kardec.Column, colStart, span int) kardec.Column {
	if colStart >= len(cols) {
		return kardec.Column{}
	}
	out := cols[colStart]
	out.Width = 0
	_ = span
	return out
}

// emitTableCellLine emits one already-broken line for a single cell at
// (x, y). Alignment within the cell is honoured: AlignCenter and
// AlignRight shift x; AlignJustify falls back to left within a cell
// (justified table cells look awkward and rarely match user intent).
// AlignDecimal aligns the integer-part / fractional-part split of
// numeric content on a fixed pivot inside the cell.
func emitTableCellLine(cur *pageCursor, ln line, col kardec.Column, span int, cellX, cellWidth, baselineY float64) {
	extra := cellWidth - ln.width
	if extra < 0 {
		extra = 0
	}
	startX := cellX
	switch col.Alignment {
	case kardec.AlignCenter:
		startX += extra / 2
	case kardec.AlignRight:
		startX += extra
	case kardec.AlignDecimal:
		startX = cellX + decimalAlignOffset(ln, cellWidth)
	}
	x := startX
	for _, t := range ln.tokens {
		if t.isSpace {
			x += t.width
			continue
		}
		cur.add(PlacedItem{
			X:       kardec.Pt(x),
			Y:       kardec.Pt(baselineY - t.risePt),
			Text:    t.text,
			Font:    t.font,
			Size:    kardec.Pt(t.sizePt),
			Color:   t.color,
			Link:    t.link,
			Role:    cur.curRole,
			TableID: cur.curTableID,
			RowIdx:  cur.curRowIdx,
			ColIdx:  cur.curColIdx,
			ColSpan: span,
		})
		emitDecorations(cur, t, x, baselineY)
		cur.recordFootnoteRef(t.footnoteRef)
		x += t.width
	}
}

// decimalPivotFraction is the proportion of cell width allocated to
// the integer side of the decimal pivot. 0.6 keeps three digits +
// thousands separators reasonably visible while still leaving room
// for a fractional part and an optional trailing unit ("R$ 1,234.56").
const decimalPivotFraction = 0.6

// decimalAlignOffset returns the x offset (relative to cellX) that
// places the line so that its decimal point lands at the pivot.
// Cells whose text contains no "." fall back to right alignment so
// an integer mixed in with dotted neighbours still rests at the
// shared pivot.
func decimalAlignOffset(ln line, cellWidth float64) float64 {
	pivot := cellWidth * decimalPivotFraction
	intWidth, hasDot := integerPartWidth(ln)
	if !hasDot {
		// No decimal point — behave like AlignRight so integer rows
		// land at the same pivot as their dotted siblings.
		extra := cellWidth - ln.width
		if extra < 0 {
			extra = 0
		}
		return extra
	}
	offset := pivot - intWidth
	if offset < 0 {
		offset = 0
	}
	if offset+ln.width > cellWidth {
		offset = cellWidth - ln.width
		if offset < 0 {
			offset = 0
		}
	}
	return offset
}

// integerPartWidth sums the widths of tokens up to (but not
// including) the first token that begins with ".". When no token
// carries a dot, the second return is false so the caller can fall
// back to right alignment.
func integerPartWidth(ln line) (float64, bool) {
	var w float64
	for _, t := range ln.tokens {
		if dotPos := indexByte(t.text, '.'); dotPos >= 0 {
			// Add the width of the integer prefix within this
			// token plus everything before it.
			prefix := t.text[:dotPos]
			pw, _, _ := t.font.Measure(prefix, t.sizePt)
			return w + pw, true
		}
		w += t.width
	}
	return 0, false
}

// indexByte returns the first index of c in s, or -1.
// Inlined to keep this file out of the strings dependency graph.
func indexByte(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// computeColumnWidths converts the column descriptors into concrete
// point widths summing to available. Fractional widths in (0, 1] take
// their share of available; fixed widths (>1) are taken as-is. Columns
// with zero or negative width split the remaining space equally.
func computeColumnWidths(cols []kardec.Column, available float64) []float64 {
	out := make([]float64, len(cols))
	used := 0.0
	unsized := 0
	for i, c := range cols {
		switch {
		case c.Width <= 0:
			unsized++
		case c.Width <= 1:
			out[i] = c.Width * available
			used += out[i]
		default:
			out[i] = c.Width
			used += out[i]
		}
	}
	if unsized > 0 {
		share := (available - used) / float64(unsized)
		if share < 0 {
			share = 0
		}
		for i, c := range cols {
			if c.Width <= 0 {
				out[i] = share
			}
		}
	}
	return out
}
