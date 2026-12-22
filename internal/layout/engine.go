package layout

import (
	"fmt"
	"time"

	"github.com/arthurhrc/kardec"
)

// Engine is the layout entry point. The Algorithm field selects the
// line-breaking strategy used by paragraph and table-cell layout —
// the zero value (LineBreakFirstFit) keeps the legacy first-fit
// behaviour with hyphenation; LineBreakOptimal switches to the
// Knuth-Plass DP optimum-fit breaker.
//
// Language selects the hyphenation patterns, as a BCP-47 code.
type Engine struct {
	Algorithm LineBreakAlgorithm
	Language  string
}

// LineBreakAlgorithm selects the paragraph line-breaking strategy.
// The values mirror kardec.LineBreakAlgorithm; the layout package
// keeps a private copy so internals do not transitively expose the
// public enum to other internal callers.
type LineBreakAlgorithm uint8

const (
	// LineBreakFirstFit is the v0.1-era greedy breaker plus the
	// v0.4 Knuth-Liang hyphenation fallback. Predictable, fast, and
	// the default.
	LineBreakFirstFit LineBreakAlgorithm = iota
	// LineBreakOptimal runs the Knuth-Plass DP optimum-fit
	// algorithm: lines are chosen to minimise summed badness² so
	// whitespace distributes more evenly and rivers in justified
	// paragraphs shrink. O(n²) in space count; sub-millisecond for
	// paragraph-sized inputs.
	LineBreakOptimal
)

// NewEngine returns a layout engine using the default first-fit
// breaker. Callers that want Knuth-Plass set Algorithm to
// LineBreakOptimal after construction (or rely on the package-level
// Layout function to read kardec.Document.LineBreakAlgorithm()).
func NewEngine() Engine { return Engine{Algorithm: LineBreakFirstFit} }

// headingRoleFor maps a heading level (1..6) to the matching PDF/UA
// BlockRole. Levels outside the range collapse to H6 — the most
// permissive valid heading role per PDF spec.
func headingRoleFor(level int) BlockRole {
	switch level {
	case 1:
		return BlockRoleH1
	case 2:
		return BlockRoleH2
	case 3:
		return BlockRoleH3
	case 4:
		return BlockRoleH4
	case 5:
		return BlockRoleH5
	default:
		return BlockRoleH6
	}
}

// breakLines breaks tokens into lines no wider than available, using the
// configured algorithm for the text between forced breaks.
func (e Engine) breakLines(tokens []token, available float64) []line {
	algorithm := breakLines
	if e.Algorithm == LineBreakOptimal {
		algorithm = breakLinesOptimal
	}
	var out []line
	start := 0
	for i := 0; i <= len(tokens); i++ {
		if i < len(tokens) && !tokens[i].hardBreak {
			continue
		}
		lines := algorithm(splitOversized(tokens[start:i], available, e.Language), available, e.Language)
		if i < len(tokens) {
			if len(lines) == 0 {
				lines = []line{{}} // blank line
			}
			lines[len(lines)-1].forced = true
		}
		out = append(out, lines...)
		start = i + 1
	}
	return out
}

// Layout walks the document and returns the laid-out pages. Errors are
// returned only for unrecoverable conditions (a block taller than a whole
// page with no way to split, or a nil FontProvider). Most input shapes
// produce a clean slice of pages.
func (e Engine) Layout(doc *kardec.Document, fonts FontProvider) ([]Page, error) {
	if doc == nil {
		return nil, fmt.Errorf("layout: nil document")
	}
	if fonts == nil {
		return nil, fmt.Errorf("layout: nil font provider")
	}
	if err := doc.Err(); err != nil {
		return nil, err
	}

	// {{date}} follows the pinned creation date, keeping output
	// reproducible.
	date, ok := doc.CreationDate()
	if !ok {
		date = time.Now()
	}

	var pages []Page
	for secIdx, sec := range doc.Sections() {
		secPages, err := e.layoutSection(doc, sec, fonts)
		if err != nil {
			return nil, err
		}
		// Propagate the section's background image onto every
		// page it produced — the renderer paints it behind body
		// content. Empty BackgroundImage leaves Page.BackgroundImage
		// nil so the writer skips the underlying-image emission.
		for i := range secPages {
			secPages[i].BackgroundImage = sec.BackgroundImage
		}
		// Stamp section chrome (header / footer) on each page that
		// the section produced, with per-page tokens already
		// substituted. First-page and even-page variants override
		// the default Header/Footer when set.
		// {{totalPages}} stays as a marker until the post-pass below.
		if sectionHasAnyChrome(sec) {
			chromeStyle := styleFromKardec(doc.ResolveStyle(kardec.StyleHeader))
			for i := range secPages {
				h, f := chromeForPage(sec, i)
				stampSectionChromeRuns(&secPages[i], sec, h, f, chromeStyle, fonts, chromeTokens{
					page: len(pages) + i + 1, section: secIdx + 1, date: date,
				})
			}
		}
		pages = append(pages, secPages...)
	}
	// Final pass: now that we know the grand page count, replace any
	// {{totalPages}} placeholders left in header / footer items, and
	// patch TOC page-number placeholders against the laid-out
	// heading positions.
	SubstituteTotalPages(pages, len(pages))
	patchTOCsAcrossSections(pages, doc)
	patchRefPagesAcrossSections(pages)
	return pages, nil
}

// patchTOCsAcrossSections walks every TOC block the document
// declared and patches the corresponding `{{tocpage:hN}}` markers
// on the laid-out pages. Multiple TOCs with different maxLevel
// values are tolerated — each receives its own pass.
func patchTOCsAcrossSections(pages []Page, doc *kardec.Document) {
	for _, sec := range doc.Sections() {
		for _, b := range sec.Blocks {
			toc, ok := b.(kardec.TableOfContents)
			if !ok {
				continue
			}
			patchTOCPlaceholders(pages, doc, toc.MaxLevel())
		}
	}
}

// sectionHasAnyChrome reports whether the section carries any
// header or footer runs (default, first-page, or even-page). The
// engine skips chrome stamping entirely when none are set.
func sectionHasAnyChrome(sec *kardec.Section) bool {
	if len(sec.Header) > 0 || len(sec.Footer) > 0 {
		return true
	}
	if sec.HasFirstPageHeader || sec.HasFirstPageFooter {
		return true
	}
	if sec.HasEvenPageHeader || sec.HasEvenPageFooter {
		return true
	}
	return false
}

// chromeForPage returns the header / footer runs that should print
// on page index i (zero-based within the section). First-page and
// even-page overrides take precedence over the section default
// when their `Has*` flags are true (so an explicitly empty
// override suppresses the default).
func chromeForPage(sec *kardec.Section, i int) (header, footer []kardec.Run) {
	header = sec.Header
	footer = sec.Footer
	if i == 0 {
		if sec.HasFirstPageHeader {
			header = sec.FirstPageHeader
		}
		if sec.HasFirstPageFooter {
			footer = sec.FirstPageFooter
		}
		return
	}
	// Page number within the section is i+1 (1-based). Even pages
	// are 2, 4, 6, … so i is odd (1, 3, 5, …) here.
	if i%2 == 1 {
		if sec.HasEvenPageHeader {
			header = sec.EvenPageHeader
		}
		if sec.HasEvenPageFooter {
			footer = sec.EvenPageFooter
		}
	}
	return
}

// stampSectionChromeRuns paints the supplied header / footer runs
// onto an already-laid-out page. The page's pageCursor is
// reconstructed from setup so chrome emission can reuse the shared
// shapeRuns/PlacedItem path.
func stampSectionChromeRuns(
	page *Page,
	sec *kardec.Section,
	header, footer []kardec.Run,
	style blockStyle,
	fonts FontProvider,
	tokens chromeTokens,
) {
	cur := startPage(sec.Setup)
	cur.curRole = BlockRoleArtifact
	cur.items = page.Items
	emitSectionChrome(cur, header, footer, style, fonts, tokens)
	page.Items = cur.items
}

// pageCursor tracks the geometry of the page currently being filled.
//
// Multi-column layouts treat (x0, y0)–(x1, y1) as the bounds of the
// *current* column rather than the page as a whole. columnIdx tracks
// which column is active; pageX0 / pageX1 retain the full content
// width so chrome (header/footer/section borders) and the post-pass
// can still address the page-level coordinate space.
type pageCursor struct {
	setup        kardec.PageSetup
	items        []PlacedItem
	headings     []HeadingMark
	anchors      []AnchorMark
	footnoteRefs []int   // 1-based numbers, in encounter order, deduped
	x0, y0       float64 // top-left of the active column
	x1, y1       float64 // bottom-right of the active column
	cursorY      float64 // current Y position, top-left origin

	// indent is the horizontal offset nested content (list items) adds
	// to the column's left edge. It is part of x0, and kept separately
	// so it survives column and page breaks.
	indent float64

	// notes measures and draws footnotes; nil disables them. columnRefs
	// lists the notes referenced from the active column and noteHeight
	// the space reserved for them at its bottom.
	notes      *footnotes
	columnRefs []int
	noteHeight float64

	// curRole is the PDF/UA role of the block currently being
	// placed. placeBlock sets it before dispatching to the
	// type-specific placeXxx; the place methods stamp it on every
	// PlacedItem they emit so the writer can wrap each role's
	// items in their own marked-content sequence.
	curRole BlockRole

	// curAlt is the text alternative of the block being placed, and
	// blockID its identity: consecutive paragraphs share a role but
	// must stay separate for assistive technology.
	curAlt  string
	blockID int

	// curTableID / curRowIdx / curColIdx: current table-nesting
	// markers. placeTable sets curTableID per table; placeTableRow
	// sets curRowIdx; the cell loop sets curColIdx. Items emitted
	// through emitTableCellLine carry these markers so render can
	// group them into a /Table > /TR > /TD/TH hierarchy.
	//
	// nextTableID is monotonic per page so two tables in the
	// same page produce distinct hierarchies.
	curTableID  int
	curRowIdx   int
	curColIdx   int
	nextTableID int

	// Multi-column state. columns == 1 keeps single-column geometry
	// (pageX0 == x0, pageX1 == x1).
	columns        int
	columnIdx      int     // 0-based index of the active column
	columnGap      float64 // horizontal gap between columns
	columnWidth    float64 // width of one column
	pageX0, pageX1 float64 // full content area horizontals (margins applied)
}

// startPage builds a fresh cursor positioned at the top of the first
// column for the section's page setup.
func startPage(setup kardec.PageSetup) *pageCursor {
	w, h := pageDimensions(setup)
	left := float64(setup.Margins.Left)
	top := float64(setup.Margins.Top)
	right := w - float64(setup.Margins.Right)
	bottom := h - float64(setup.Margins.Bottom)

	columns := setup.Columns
	if columns < 1 {
		columns = 1
	}
	columnGap := float64(setup.ColumnGap)
	if columns > 1 && columnGap <= 0 {
		columnGap = defaultColumnGapPt
	}
	contentWidth := right - left
	columnWidth := contentWidth
	if columns > 1 {
		columnWidth = (contentWidth - float64(columns-1)*columnGap) / float64(columns)
	}

	return &pageCursor{
		setup:       setup,
		x0:          left,
		y0:          top,
		x1:          left + columnWidth,
		y1:          bottom,
		cursorY:     top,
		columns:     columns,
		columnIdx:   0,
		columnGap:   columnGap,
		columnWidth: columnWidth,
		pageX0:      left,
		pageX1:      right,
	}
}

// defaultColumnGapPt is the gutter between columns when ColumnGap is
// zero. ~12pt is the typographic norm for body-size text.
const defaultColumnGapPt = 12.0

// advanceColumn moves the cursor to the next column on the current
// page, resetting cursorY to the top. Returns true when the move
// succeeded; false when the cursor was already in the last column,
// signalling the caller to flush and start a new page instead.
func (c *pageCursor) advanceColumn() bool {
	if c.columnIdx+1 >= c.columns {
		return false
	}
	c.closeColumn()
	c.columnIdx++
	left := c.pageX0 + float64(c.columnIdx)*(c.columnWidth+c.columnGap)
	c.x0 = left + c.indent
	c.x1 = left + c.columnWidth
	c.cursorY = c.y0
	return true
}

// add appends an item, tagging it with the block being placed.
func (c *pageCursor) add(it PlacedItem) {
	if it.Role == "" {
		it.Role = c.curRole
	}
	it.Alt = c.curAlt
	it.BlockID = c.blockID
	c.items = append(c.items, it)
}

// shift moves the left edge by delta until it is shifted back.
func (c *pageCursor) shift(delta float64) {
	c.indent += delta
	c.x0 += delta
}

// atTop reports whether nothing has been placed in the active column.
func (c *pageCursor) atTop() bool { return c.cursorY <= c.y0 }

// closeColumn draws the footnotes referenced from the active column.
func (c *pageCursor) closeColumn() {
	if len(c.columnRefs) > 0 {
		c.notes.emit(c)
	}
	c.columnRefs, c.noteHeight = nil, 0
}

// newPage replaces the cursor with one for a fresh page, keeping the
// state of the block being placed: a table, list or paragraph that
// continues must keep its identity and its indentation.
func (c *pageCursor) newPage() {
	next := startPage(c.setup)
	next.notes = c.notes
	next.curRole, next.curAlt, next.blockID = c.curRole, c.curAlt, c.blockID
	next.curTableID, next.curRowIdx, next.curColIdx = c.curTableID, c.curRowIdx, c.curColIdx
	next.nextTableID = c.nextTableID
	next.shift(c.indent)
	*c = *next
}

// pageDimensions returns the (width, height) of a page after applying the
// section's orientation. PageSize stores width as the short side; in
// landscape the engine swaps the two before computing the content box.
func pageDimensions(setup kardec.PageSetup) (float64, float64) {
	w := float64(setup.Size.Width)
	h := float64(setup.Size.Height)
	if setup.Orientation == kardec.Landscape {
		w, h = h, w
	}
	return w, h
}

// availableWidth returns the horizontal extent (in pt) that block content
// is allowed to fill.
func (c *pageCursor) availableWidth() float64 { return c.x1 - c.x0 }

// remainingHeight returns the vertical extent (in pt) still free below the
// cursor, above the space reserved for footnotes.
func (c *pageCursor) remainingHeight() float64 { return c.y1 - c.noteHeight - c.cursorY }

// finish converts the cursor into a Page value. Width/Height capture
// the orientation-applied dimensions so renderers don't need to look
// at Setup.Orientation themselves.
func (c *pageCursor) finish() Page {
	c.closeColumn()
	w, h := pageDimensions(c.setup)
	return Page{
		Size:         c.setup.Size,
		Items:        c.items,
		Headings:     c.headings,
		Anchors:      c.anchors,
		FootnoteRefs: c.footnoteRefs,
		Width:        kardec.Pt(w),
		Height:       kardec.Pt(h),
	}
}

// recordFootnoteRef registers a footnote reference placed in the active
// column and reserves room for the note. A note already on the page is
// not repeated.
func (c *pageCursor) recordFootnoteRef(n int) {
	if n <= 0 || containsInt(c.footnoteRefs, n) {
		return
	}
	c.noteHeight += c.noteCost([]int{n})
	c.footnoteRefs = append(c.footnoteRefs, n)
	if c.notes != nil {
		c.columnRefs = append(c.columnRefs, n)
	}
}

// noteCost returns the extra height the notes in refs would take from
// the active column.
func (c *pageCursor) noteCost(refs []int) float64 {
	if c.notes == nil {
		return 0
	}
	cost := 0.0
	for i, n := range refs {
		if n > 0 && !containsInt(c.footnoteRefs, n) && !containsInt(refs[:i], n) {
			cost += c.notes.height(n, c.columnWidth)
		}
	}
	if cost > 0 && len(c.columnRefs) == 0 {
		cost += c.notes.separatorHeight()
	}
	return cost
}

func containsInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// headingTitle reconstructs the plain-text title of a Heading block by
// concatenating the texts of its runs. Lossy for runs that carry rich
// metadata, but the outline only needs a label.
func headingTitle(h kardec.Heading) string {
	var buf []byte
	for _, r := range h.Runs() {
		buf = append(buf, r.Text()...)
	}
	return string(buf)
}

// layoutSection lays out one section, possibly producing multiple pages.
// Style for each block is resolved through doc.ResolveBlockStyle, so a
// caller's DefineStyle / WithStyle / WithNamedStyle decisions actually
// shape the output.
//
// flush is implemented as an in-place mutation of cur (rather than a
// reassignment) so block-level placement code holding a *pageCursor can
// continue appending after a forced page break and still target the
// correct page. Reassignment alone would leave inner callers writing to
// the just-finished page through their stale pointer.
func (e Engine) layoutSection(doc *kardec.Document, sec *kardec.Section, fonts FontProvider) ([]Page, error) {
	var pages []Page
	cur := startPage(sec.Setup)
	cur.notes = newFootnotes(e, doc, fonts)
	pageFlush := func() {
		pages = append(pages, cur.finish())
		cur.newPage()
	}
	// Standard flush: advance to the next column when the current
	// column ran out, otherwise finish the page and start fresh.
	// Single-column layouts collapse to the page-flush behaviour
	// because cur.advanceColumn always returns false when columns ==
	// 1.
	flush := func() {
		if cur.advanceColumn() {
			return
		}
		pageFlush()
	}

	for i := 0; i < len(sec.Blocks); {
		style := blockFlow(doc, sec.Blocks[i])
		if style.PageBreakBefore && (len(cur.items) > 0 || cur.columnIdx > 0) {
			pageFlush()
		}
		// A block kept with the next one forms a group with it; a run of
		// headings joins the first block after them.
		n := 1
		for ; style.KeepWithNext && i+n < len(sec.Blocks); n++ {
			style = blockFlow(doc, sec.Blocks[i+n])
			if style.PageBreakBefore {
				break
			}
		}
		if err := e.placeGroup(cur, flush, pageFlush, doc, sec, sec.Blocks[i:i+n], fonts, &pages); err != nil {
			return nil, err
		}
		i += n
	}
	pages = append(pages, cur.finish())
	return pages, nil
}

// blockFlow returns the resolved style of the blocks that carry
// pagination flags, and a zero style for the others.
func blockFlow(doc *kardec.Document, b kardec.Block) kardec.Style {
	switch b.(type) {
	case kardec.Paragraph, kardec.Heading:
		return doc.ResolveBlockStyle(b)
	}
	return kardec.Style{}
}

// placeGroup places blocks that are each kept with their successor. If a
// break would leave the leading blocks alone at the bottom of a column,
// the whole group starts on the next one instead.
func (e Engine) placeGroup(
	cur *pageCursor,
	flush func(),
	pageFlush func(),
	doc *kardec.Document,
	sec *kardec.Section,
	blocks []kardec.Block,
	fonts FontProvider,
	pages *[]Page,
) error {
	place := func(onBreak func(), blocks []kardec.Block) error {
		for _, b := range blocks {
			// Style.KeepTogether applies to a single block what
			// Document.KeepTogether applies to a group.
			if blockFlow(doc, b).KeepTogether {
				b = kardec.NewKeepTogether(b)
			}
			if err := e.placeBlock(cur, onBreak, pageFlush, doc, sec, b, fonts, pages); err != nil {
				return err
			}
		}
		return nil
	}
	if len(blocks) == 1 || cur.atTop() {
		return place(flush, blocks)
	}

	before, pageCount := *cur, len(*pages)
	last := len(blocks) - 1
	split := false
	err := place(func() { split = true; flush() }, blocks[:last])
	if err != nil {
		return err
	}
	headPage, headColumn, headItems := len(*pages), cur.columnIdx, len(cur.items)
	err = place(func() {
		// Breaking right after the leading blocks strands them.
		if len(*pages) == headPage && cur.columnIdx == headColumn && len(cur.items) == headItems {
			split = true
		}
		flush()
	}, blocks[last:])
	if err != nil || !split {
		return err
	}
	*cur = before
	*pages = (*pages)[:pageCount]
	flush()
	return place(flush, blocks)
}

// placeBlock dispatches a single block onto the current page. Extracted
// from layoutSection so KeepTogether can reuse the same per-block
// placement path for its inner children.
//
// flush is the column-aware overflow flush: in a multi-column layout
// it advances to the next column before falling back to a page break.
// pageFlush forces a new page regardless of column position; it is
// used for explicit PageBreak blocks so the user-facing semantics
// stay "next page, not next column". The pages pointer lets the
// keep-together rollback path snapshot and restore the page count
// without exposing the slice header to other call sites.
func (e Engine) placeBlock(
	cur *pageCursor,
	flush func(),
	pageFlush func(),
	doc *kardec.Document,
	sec *kardec.Section,
	b kardec.Block,
	fonts FontProvider,
	pages *[]Page,
) error {
	cur.curRole, cur.curAlt = BlockRoleP, ""
	cur.blockID++
	switch v := b.(type) {
	case kardec.Paragraph:
		style := styleFromKardec(doc.ResolveBlockStyle(v))
		return e.placeTextBlock(cur, flush, doc, v.Runs(), style, fonts)
	case kardec.Heading:
		style := styleFromKardec(doc.ResolveBlockStyle(v))
		title := headingTitle(v)
		// Auto-anchor each heading so TOC entries can hyperlink
		// to the body. Slug derived from the heading title; the
		// TOC placement constructs the same slug to wire Link
		// targets onto the title tokens.
		cur.anchors = append(cur.anchors, AnchorMark{
			Name: tocHeadingAnchor(title),
			Y:    kardec.Pt(cur.cursorY),
		})
		cur.headings = append(cur.headings, HeadingMark{
			Level: v.Level(),
			Title: title,
			Y:     kardec.Pt(cur.cursorY),
		})
		cur.curRole = headingRoleFor(v.Level())
		return e.placeTextBlock(cur, flush, doc, v.Runs(), style, fonts)
	case kardec.Table:
		cellStyle := styleFromKardec(doc.ResolveStyle(kardec.StyleTableCell))
		headerStyle := styleFromKardec(doc.ResolveStyle(kardec.StyleTableHeader))
		e.placeTable(cur, flush, v, headerStyle, cellStyle, fonts)
		return nil
	case kardec.Image:
		cur.curRole, cur.curAlt = BlockRoleFigure, v.AltText()
		return e.placeImage(cur, flush, v)
	case kardec.Math:
		cur.curRole, cur.curAlt = BlockRoleFormula, v.Source()
		mathStyle := styleFromKardec(doc.ResolveStyle(kardec.StyleDefault))
		return e.placeMath(cur, flush, doc, v, mathStyle)
	case kardec.List:
		itemStyle := styleFromKardec(doc.ResolveStyle(kardec.StyleListItem))
		return e.placeList(cur, flush, doc, v, itemStyle, fonts)
	case kardec.Anchor:
		cur.anchors = append(cur.anchors, AnchorMark{
			Name: v.Name(),
			Y:    kardec.Pt(cur.cursorY),
		})
		return nil
	case kardec.TableOfContents:
		tocStyle := styleFromKardec(doc.ResolveStyle(kardec.StyleDefault))
		e.placeTOC(cur, flush, doc, v, tocStyle, fonts)
		return nil
	case kardec.HorizontalRule:
		e.placeHorizontalRule(cur, flush, v)
		return nil
	case kardec.Leader:
		style := styleFromKardec(doc.ResolveStyle(kardec.StyleDefault))
		e.placeLeader(cur, flush, v, style, fonts)
		return nil
	case kardec.KeepTogether:
		return e.placeKeepTogether(cur, flush, pageFlush, doc, sec, v, fonts, pages)
	case kardec.PageBreak:
		pageFlush()
		return nil
	case kardec.Spacer:
		advance := float64(v.Height)
		if advance > cur.remainingHeight() {
			flush()
			return nil
		}
		cur.cursorY += advance
		return nil
	default:
		placeStub(cur, flush, b, fonts)
		return nil
	}
}

// placeStub emits a debug placeholder for not-yet-implemented block kinds.
// Tables reserve 60pt of vertical space; images 80pt. The fragment carries
// a "TODO ..." text marker so the renderer track can spot it during dry
// runs.
func placeStub(cur *pageCursor, flush func(), b kardec.Block, fonts FontProvider) {
	label, reserve := stubLabel(b)
	if cur.remainingHeight() < reserve {
		flush()
	}
	font := fonts.Resolve("", false, true)
	cur.add(PlacedItem{
		X:     kardec.Pt(cur.x0),
		Y:     kardec.Pt(cur.cursorY),
		Text:  label,
		Font:  font,
		Size:  kardec.Pt(11),
		Color: kardec.ColorGray,
	})
	cur.cursorY += reserve
}

// stubLabel maps an unhandled block kind to a debug label and reserved
// height. Keeping the mapping centralised means new stubs are one line.
func stubLabel(b kardec.Block) (string, float64) {
	// Detect via fmt.Sprintf("%T", b) to avoid taking a hard dependency on
	// future block types here. The exact string is part of the layout
	// contract callers' tests use.
	switch fmt.Sprintf("%T", b) {
	case "kardec.Table":
		return "TODO table", 60
	case "kardec.Image":
		return "TODO image", 80
	default:
		return "TODO " + fmt.Sprintf("%T", b), 24
	}
}
