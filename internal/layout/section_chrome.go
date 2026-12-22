// Package-internal helpers responsible for the recurring page chrome:
// the header above the body and the footer below it. v0.3 keeps both
// to a single line of inline runs; multi-line headers and per-edge
// alignment are queued for v0.4.

package layout

import (
	"strings"
	"time"

	"github.com/arthurhrc/kardec"
)

// emitSectionChrome paints the header and footer of a section's page
// using positions derived from the page setup's margins. The header
// baseline sits at half the top margin; the footer at the page bottom
// minus half the bottom margin. Token substitution runs at emission
// time except for {{totalPages}}, which is patched after layout
// finishes.
func emitSectionChrome(
	cur *pageCursor,
	header, footer []kardec.Run,
	style blockStyle,
	fonts FontProvider,
	tokens chromeTokens,
) {
	if len(header) > 0 {
		emitChromeRow(cur, header, style, fonts, chromeHeaderY(cur), tokens)
	}
	if len(footer) > 0 {
		emitChromeRow(cur, footer, style, fonts, chromeFooterY(cur), tokens)
	}
}

// emitChromeRow shapes the runs into tokens and emits them along the
// content area's left edge at the supplied baseline Y. Centering /
// right-alignment of header lines is queued for v0.4 once the public
// surface settles around per-edge configuration.
func emitChromeRow(
	cur *pageCursor,
	runs []kardec.Run,
	style blockStyle,
	fonts FontProvider,
	y float64,
	values chromeTokens,
) {
	substituted := substituteRunTokens(runs, values)
	tokens := shapeRuns(substituted, fonts, style, kardec.Pt(style.sizePt), style.color, nil)
	x := cur.x0
	for _, t := range tokens {
		if t.isSpace {
			x += t.width
			continue
		}
		cur.items = append(cur.items, PlacedItem{
			X:     kardec.Pt(x),
			Y:     kardec.Pt(y),
			Text:  t.text,
			Font:  t.font,
			Size:  kardec.Pt(t.sizePt),
			Color: t.color,
			Link:  t.link,
		})
		emitDecorations(cur, t, x, y)
		x += t.width
	}
}

// chromeHeaderY returns the Y coordinate (top-left origin) at which the
// header baseline should sit. The header rests above cur.y0 (the body's
// top edge) within the top margin band.
func chromeHeaderY(cur *pageCursor) float64 {
	margin := cur.y0 // top margin extent in points
	return margin / 2
}

// chromeFooterY mirrors chromeHeaderY for the bottom margin.
func chromeFooterY(cur *pageCursor) float64 {
	_, pageHeight := pageDimensions(cur.setup)
	margin := pageHeight - cur.y1 // bottom margin extent in points
	return cur.y1 + margin/2
}

// chromeTokens holds the values header and footer tokens resolve to.
type chromeTokens struct {
	page, section int
	date          time.Time
}

// substituteRunTokens walks the runs and replaces {{page}}, {{section}}
// and {{date}} with their resolved values. {{totalPages}} is left in
// place — patched in a post-pass once the page count is final.
func substituteRunTokens(runs []kardec.Run, v chromeTokens) []kardec.Run {
	if len(runs) == 0 {
		return runs
	}
	today := v.date.UTC().Format("2006-01-02")
	out := make([]kardec.Run, 0, len(runs))
	for _, r := range runs {
		text := r.Text()
		text = strings.ReplaceAll(text, "{{page}}", itoa(v.page))
		text = strings.ReplaceAll(text, "{{section}}", itoa(v.section))
		text = strings.ReplaceAll(text, "{{date}}", today)
		out = append(out, r.WithText(text))
	}
	return out
}

// SubstituteTotalPages walks every PlacedItem in pages and replaces
// any remaining {{totalPages}} marker with the supplied count. Called
// from the public Layout entry once the page slice is final, so
// header / footer placeholders pick up the correct grand total.
//
// Exported because the renderer track also calls it after appending a
// final page in the rare case the layout engine does so without a
// trailing flush — keeps the helper available outside the package
// without exposing the per-page emission internals.
func SubstituteTotalPages(pages []Page, total int) {
	marker := "{{totalPages}}"
	value := itoa(total)
	for i := range pages {
		for j := range pages[i].Items {
			if pages[i].Items[j].Text == "" {
				continue
			}
			if strings.Contains(pages[i].Items[j].Text, marker) {
				replaceText(pages[i].Items, j, strings.ReplaceAll(pages[i].Items[j].Text, marker, value))
			}
		}
	}
}

// replaceText swaps the page placeholder in items[i] for its final text
// and absorbs the difference in width: right-aligned text keeps its right
// edge, anything else pulls or pushes the rest of its line.
func replaceText(items []PlacedItem, i int, text string) {
	it := &items[i]
	if it.Font == nil {
		it.Text = text
		return
	}
	before, _, _ := measurePiece(it.Font, it.Text, it.Size.Points())
	after, _, _ := measurePiece(it.Font, text, it.Size.Points())
	it.Text = text
	delta := kardec.Pt(after - before)
	if it.rightAligned {
		it.X -= delta
		return
	}
	for j := i + 1; j < len(items); j++ {
		next := &items[j]
		if next.Text == "" || next.Y != it.Y || next.X < it.X || next.TableID != it.TableID || next.ColIdx != it.ColIdx {
			break
		}
		next.X += delta
	}
}

// itoa converts a non-negative int to its decimal string form without
// pulling in strconv (keeps the chrome helper free of an extra import
// for what is otherwise a local detail).
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	if n < 0 {
		return "-" + itoa(-n)
	}
	digits := make([]byte, 0, 4)
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
