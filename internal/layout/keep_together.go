package layout

import "github.com/arthurhrc/kardec"

// placeKeepTogether places every block in the group while preserving the
// "all on the same page" guarantee. Strategy:
//
//  1. Snapshot the current cursor + the outer pages slice length.
//  2. Wrap flush so we can detect any flush that fires while inner
//     blocks are being placed.
//  3. Place every inner block in order with the wrapped flush.
//  4. If the wrapped flush never fired, the group fit on the current
//     page and we are done.
//  5. If it fired, undo: restore the cursor + pages; flush the original
//     so the group can start fresh on the next page; re-run placement
//     with the real flush so an oversized group can overflow naturally.
//
// Step (5) prevents an infinite loop when the group is taller than a
// full page: the second pass uses the unwrapped flush, so the group
// degrades to ordinary multi-page placement instead of looping.
func (e Engine) placeKeepTogether(
	cur *pageCursor,
	flush func(),
	pageFlush func(),
	doc *kardec.Document,
	sec *kardec.Section,
	group kardec.KeepTogether,
	fonts FontProvider,
	pages *[]Page,
) error {
	blocks := group.Blocks()
	if len(blocks) == 0 {
		return nil
	}

	// The cursor is a value: copying it captures the column, the items
	// and the footnotes. Items appended later may reuse the backing array,
	// but only past the length restored here.
	before, pageCount := *cur, len(*pages)
	flushed := false
	wrapped := func() {
		flushed = true
		flush()
	}

	for _, b := range blocks {
		if err := e.placeBlock(cur, wrapped, pageFlush, doc, sec, b, fonts, pages); err != nil {
			return err
		}
	}
	if !flushed {
		return nil
	}

	// Group spilled across a flush. Roll back, flush the original
	// column/page, and re-place using the real flush so an oversized
	// group can overflow naturally (no second wrapping = no second
	// rollback).
	// At the top of a page another flush would only leave a blank page
	// behind.
	*cur = before
	*pages = (*pages)[:pageCount]
	if !cur.atTop() {
		flush()
	}
	for _, b := range blocks {
		if err := e.placeBlock(cur, flush, pageFlush, doc, sec, b, fonts, pages); err != nil {
			return err
		}
	}
	return nil
}
