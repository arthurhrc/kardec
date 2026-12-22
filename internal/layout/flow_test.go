package layout

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/arthurhrc/kardec"
)

func mustLayout(t *testing.T, doc *kardec.Document) []Page {
	t.Helper()
	pages, err := Layout(doc, uniformFontProvider{})
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

// locate returns the page index and item of the first occurrence of text.
func locate(t *testing.T, pages []Page, text string) (int, PlacedItem) {
	t.Helper()
	for i, p := range pages {
		for _, it := range p.Items {
			if it.Text == text {
				return i, it
			}
		}
	}
	t.Fatalf("%q is not on any page", text)
	return 0, PlacedItem{}
}

func newA5() *kardec.Document { return kardec.New(kardec.PageA5, kardec.MarginsNormal) }

func fill(doc *kardec.Document, lines int) {
	for i := 0; i < lines; i++ {
		doc.Paragraph(kardec.Text("filler"))
	}
}

// inkInside fails when any glyph of a page leaves the content area.
func inkInside(t *testing.T, doc *kardec.Document, pages []Page) {
	t.Helper()
	setup := doc.Sections()[0].Setup
	w, h := pageDimensions(setup)
	const eps = 0.01
	for i, p := range pages {
		for _, it := range p.Items {
			if it.Text == "" || it.Font == nil {
				continue
			}
			tw, asc, desc := it.Font.Measure(it.Text, it.Size.Points())
			top, bottom := it.Y.Points()-asc, it.Y.Points()+desc
			left, right := it.X.Points(), it.X.Points()+tw
			if top < setup.Margins.Top.Points()-eps || bottom > h-setup.Margins.Bottom.Points()+eps ||
				left < setup.Margins.Left.Points()-eps || right > w-setup.Margins.Right.Points()+eps {
				t.Fatalf("page %d: %.20q at (%.1f, %.1f) leaves the content area", i, it.Text, left, top)
			}
		}
	}
}

func TestTableTextSitsInsideItsRow(t *testing.T) {
	doc := newA5()
	shade := kardec.RGB(200, 200, 200)
	doc.Table().Columns(kardec.Col("a")).HeaderShading(shade).Row("HEAD").Row("BODY").Build()
	pages := mustLayout(t, doc)
	_, head := locate(t, pages, "HEAD")
	_, body := locate(t, pages, "BODY")
	for _, it := range pages[0].Items {
		if it.Rect == nil || it.Rect.Color != shade {
			continue
		}
		top, bottom := it.Y, it.Y+it.Rect.Thickness
		if head.Y <= top || head.Y >= bottom {
			t.Errorf("header baseline %v is outside its shading %v..%v", head.Y, top, bottom)
		}
		if body.Y <= bottom {
			t.Errorf("body baseline %v is inside the header shading, which ends at %v", body.Y, bottom)
		}
		return
	}
	t.Fatal("no header shading")
}

func TestRepeatedHeaderKeepsItsStyle(t *testing.T) {
	doc := newA5()
	big := kardec.Style{Size: kardec.Pt(14), Weight: kardec.WeightBold}
	doc.DefineStyle(kardec.StyleTableHeader, big)
	tb := doc.Table().Columns(kardec.Col("a")).RepeatHeader().Row("HEAD")
	for i := 0; i < 80; i++ {
		tb.Row("x")
	}
	tb.Build()
	seen := 0
	for _, p := range mustLayout(t, doc) {
		for _, it := range p.Items {
			if it.Text == "HEAD" {
				seen++
				if it.Size != big.Size {
					t.Errorf("header %d is %vpt, want %v", seen, it.Size, big.Size)
				}
			}
		}
	}
	if seen < 2 {
		t.Fatalf("header printed %d times", seen)
	}
}

func TestRowTallerThanAPageIsSplitWithoutLoss(t *testing.T) {
	const words = 1500
	for _, repeat := range []bool{false, true} {
		doc := newA5()
		doc.Paragraph(kardec.Text("before"))
		tb := doc.Table().Columns(kardec.Col("a"), kardec.Col("b")).Borders(kardec.TableBordersAll)
		if repeat {
			tb.RepeatHeader()
		}
		tb.Row("HEAD", "h").Row("x", strings.Repeat("word ", words)).Row("LAST", "y").Build()
		pages := mustLayout(t, doc)
		got := 0
		for i, p := range pages {
			if len(p.Items) == 0 {
				t.Errorf("page %d is blank", i)
			}
			for _, it := range p.Items {
				if it.Text == "word" {
					got++
				}
			}
		}
		if got != words {
			t.Errorf("repeat=%v: %d of %d words survived", repeat, got, words)
		}
		if at, _ := locate(t, pages, "x"); at != 0 {
			t.Errorf("the tall row should start on the first page, starts on %d", at)
		}
		locate(t, pages, "LAST")
		inkInside(t, doc, pages)
	}
}

func TestTableIdentitySurvivesPageBreak(t *testing.T) {
	doc := newA5()
	tb := doc.Table().Columns(kardec.Col("a"))
	for i := 0; i < 80; i++ {
		tb.Row("cell")
	}
	tb.Build()
	for i, p := range mustLayout(t, doc) {
		for _, it := range p.Items {
			if it.Text == "cell" && it.TableID != 1 {
				t.Fatalf("cell on page %d has TableID %d", i, it.TableID)
			}
		}
	}
}

func TestFootnotesNeverOverlapTheBody(t *testing.T) {
	doc := newA5()
	for i := 0; i < 60; i++ {
		doc.Paragraph(kardec.Text("body"), doc.Footnote("NOTE "+strings.Repeat("long ", i%30)))
	}
	pages := mustLayout(t, doc)
	inkInside(t, doc, pages)
	notes := 0
	for i, p := range pages {
		lastBody, firstNote := 0.0, math.Inf(1)
		bodies, pageNotes := 0, 0
		for _, it := range p.Items {
			switch it.Text {
			case "body":
				bodies++
				lastBody = math.Max(lastBody, it.Y.Points())
			case "NOTE":
				pageNotes++
				firstNote = math.Min(firstNote, it.Y.Points())
			}
		}
		if firstNote <= lastBody {
			t.Errorf("page %d: note at %.1f above body at %.1f", i, firstNote, lastBody)
		}
		if bodies != pageNotes {
			t.Errorf("page %d: %d references but %d notes", i, bodies, pageNotes)
		}
		notes += pageNotes
	}
	if notes != 60 {
		t.Errorf("%d notes placed, want 60", notes)
	}
}

func TestListKeepsIndentAcrossPagesAndHangs(t *testing.T) {
	doc := newA5()
	l := doc.List()
	for i := 0; i < 40; i++ {
		l.Item(kardec.Text("ITEM " + strings.Repeat("wrap ", 20)))
	}
	l.Build()
	pages := mustLayout(t, doc)
	if len(pages) < 2 {
		t.Fatal("list should span pages")
	}
	_, first := locate(t, pages, "ITEM")
	for i, p := range pages {
		for _, it := range p.Items {
			if it.Text == "•" {
				if it.X >= first.X {
					t.Fatalf("marker at %v is not left of the text at %v", it.X, first.X)
				}
			} else if it.Text != "" && it.X < first.X {
				t.Fatalf("page %d: %q at %v is left of the item text at %v", i, it.Text, it.X, first.X)
			}
		}
	}
}

func TestKeepTogetherAcrossColumnsAndPages(t *testing.T) {
	setup := kardec.SetupOf(kardec.PageA5, kardec.MarginsNormal)
	setup.Columns = 2
	for lines := 0; lines < 90; lines++ {
		doc := kardec.NewWithSetup(setup)
		fill(doc, lines)
		doc.KeepTogether(
			kardec.NewParagraph(kardec.Text("K1")),
			kardec.NewParagraph(kardec.Text("K2")),
			kardec.NewParagraph(kardec.Text("K3")),
		)
		pages := mustLayout(t, doc)
		p1, k1 := locate(t, pages, "K1")
		p3, k3 := locate(t, pages, "K3")
		if p1 != p3 || k1.X != k3.X {
			t.Fatalf("after %d lines the group is split", lines)
		}
		got := 0
		for _, p := range pages {
			for _, it := range p.Items {
				if it.Text == "filler" {
					got++
				}
			}
		}
		if got != lines {
			t.Fatalf("%d of %d filler lines survived the rollback", got, lines)
		}
	}
}

func TestHeadingStaysWithTheNextBlock(t *testing.T) {
	next := map[string]func(*kardec.Document){
		"paragraph": func(d *kardec.Document) { d.Paragraph(kardec.Text("NEXT")) },
		"table":     func(d *kardec.Document) { d.Table().Columns(kardec.Col("a")).Row("NEXT").Build() },
		"group": func(d *kardec.Document) {
			d.KeepTogether(kardec.NewParagraph(kardec.Text("NEXT")), kardec.NewParagraph(kardec.Text("b")))
		},
	}
	for name, add := range next {
		for lines := 0; lines < 40; lines++ {
			doc := newA5()
			fill(doc, lines)
			doc.Heading(1, kardec.Text("H1")).Heading(2, kardec.Text("H2"))
			add(doc)
			pages := mustLayout(t, doc)
			h, _ := locate(t, pages, "H1")
			n, _ := locate(t, pages, "NEXT")
			if h != n {
				t.Fatalf("%s after %d lines: heading on page %d, content on page %d", name, lines, h, n)
			}
			if len(pages[h].Headings) != 2 {
				t.Fatalf("%s: page has %d heading marks, want 2", name, len(pages[h].Headings))
			}
		}
	}
}

func TestPageBreakBeforeStyle(t *testing.T) {
	doc := newA5()
	doc.Paragraph(kardec.Text("one"))
	doc.Paragraph(kardec.Text("two")).WithStyle(kardec.Style{PageBreakBefore: true})
	if at, _ := locate(t, mustLayout(t, doc), "two"); at != 1 {
		t.Errorf("two is on page %d, want 1", at)
	}
}

func TestNewlineBreaksTheLine(t *testing.T) {
	doc := newA5()
	doc.Paragraph(kardec.Text("one\ntwo\r\n\nthree"))
	pages := mustLayout(t, doc)
	_, a := locate(t, pages, "one")
	_, b := locate(t, pages, "two")
	_, c := locate(t, pages, "three")
	step := b.Y - a.Y
	if a.X != b.X || step <= 0 || math.Abs(float64(c.Y-b.Y-2*step)) > 0.01 {
		t.Errorf("baselines %v, %v, %v: want one line, then a blank one", a.Y, b.Y, c.Y)
	}
}

func TestLongWordsWrapUnchanged(t *testing.T) {
	url := "https://example.com/" + strings.Repeat("path/", 40)
	for _, alg := range []kardec.LineBreakAlgorithm{kardec.LineBreakFirstFit, kardec.LineBreakOptimal} {
		doc := newA5().SetLineBreakAlgorithm(alg)
		doc.Paragraph(kardec.Text(url))
		pages := mustLayout(t, doc)
		inkInside(t, doc, pages)
		var got strings.Builder
		for _, it := range pages[0].Items {
			got.WriteString(it.Text)
		}
		if got.String() != url {
			t.Errorf("algorithm %v altered the URL: %s", alg, got.String())
		}
	}
}

func TestAdjacentRunsFormOneWord(t *testing.T) {
	for n := 0; n < 120; n++ {
		doc := newA5()
		doc.Paragraph(kardec.Text(strings.Repeat("a ", n/2)+strings.Repeat("b", 1+n%2)+" "), kardec.Bold("12%"), kardec.Text("."))
		pages := mustLayout(t, doc)
		_, word := locate(t, pages, "12%")
		_, dot := locate(t, pages, ".")
		if word.Y != dot.Y {
			t.Fatalf("n=%d: the period moved to its own line", n)
		}
	}
}

func TestPagePlaceholdersKeepTheirEdges(t *testing.T) {
	doc := newA5()
	doc.Footer(kardec.Text("p {{page}} of {{totalPages}} end"))
	doc.TableOfContents(1)
	for i := 0; i < 12; i++ {
		doc.PageBreak().Heading(1, kardec.Text(fmt.Sprintf("T%d", i)))
	}
	pages := mustLayout(t, doc)
	right := func(it PlacedItem) float64 {
		w, _, _ := it.Font.Measure(it.Text, it.Size.Points())
		return it.X.Points() + w
	}
	_, a := locate(t, pages, "2")
	_, b := locate(t, pages, "13")
	if math.Abs(right(a)-right(b)) > 0.01 {
		t.Errorf("TOC numbers end at %.2f and %.2f", right(a), right(b))
	}
	items := pages[3].Items
	for i, it := range items {
		if it.Text != "13" {
			continue
		}
		space, _, _ := it.Font.Measure(" ", it.Size.Points())
		if gap := items[i+1].X.Points() - right(it); math.Abs(gap-space) > 0.01 {
			t.Errorf("gap after the total is %.2f, want %.2f", gap, space)
		}
	}
}

func TestDateTokenFollowsTheCreationDate(t *testing.T) {
	doc := newA5().SetCreationDate(time.Date(2001, 2, 3, 0, 0, 0, 0, time.UTC))
	doc.Header(kardec.Text("{{date}}")).Paragraph(kardec.Text("x"))
	locate(t, mustLayout(t, doc), "2001-02-03")
}

func TestHeaderRunsKeepColorAndLink(t *testing.T) {
	doc := newA5()
	red := kardec.RGB(255, 0, 0)
	doc.Header(kardec.Colored(kardec.Link("site", "https://example.com"), red)).Paragraph(kardec.Text("x"))
	_, it := locate(t, mustLayout(t, doc), "site")
	if it.Color != red || it.Link == "" {
		t.Errorf("header run lost its style: %+v", it)
	}
}

func TestTextDoesNotTouchTheRuleAbove(t *testing.T) {
	doc := newA5().HorizontalRule()
	doc.Paragraph(kardec.Text("below"))
	pages := mustLayout(t, doc)
	_, it := locate(t, pages, "below")
	_, asc, _ := it.Font.Measure(it.Text, it.Size.Points())
	for _, r := range pages[0].Items {
		if r.Rect != nil && it.Y.Points()-asc < r.Y.Points()+r.Rect.Thickness.Points() {
			t.Errorf("text top %.1f crosses the rule at %.1f", it.Y.Points()-asc, r.Y.Points())
		}
	}
}

func TestCellPadding(t *testing.T) {
	place := func(configure func(*kardec.TableBuilder)) (PlacedItem, []PlacedItem) {
		doc := newA5()
		tb := doc.Table().Columns(kardec.Col("a"))
		configure(tb)
		tb.Row("X").Row("Y").Build()
		pages := mustLayout(t, doc)
		_, x := locate(t, pages, "X")
		return x, pages[0].Items
	}
	plain, _ := place(func(*kardec.TableBuilder) {})
	bordered, _ := place(func(b *kardec.TableBuilder) { b.Borders(kardec.TableBordersAll) })
	custom, _ := place(func(b *kardec.TableBuilder) {
		b.Borders(kardec.TableBordersAll).CellPadding(kardec.Pt(10), kardec.Pt(7))
	})
	if bordered.X != plain.X+4 || bordered.Y != plain.Y+2 {
		t.Errorf("default padding moves text by (%v, %v), want (4, 2)", bordered.X-plain.X, bordered.Y-plain.Y)
	}
	if custom.X != plain.X+10 || custom.Y != plain.Y+7 {
		t.Errorf("custom padding moves text by (%v, %v), want (10, 7)", custom.X-plain.X, custom.Y-plain.Y)
	}
}

func TestFootnoteMarkerIsSuperscript(t *testing.T) {
	doc := newA5()
	doc.Paragraph(kardec.Text("word"), doc.FootnoteWith("†", kardec.Text("note")))
	pages := mustLayout(t, doc)
	_, word := locate(t, pages, "word")
	_, mark := locate(t, pages, "†")
	if mark.Size >= word.Size || mark.Y >= word.Y {
		t.Errorf("marker is %vpt at %v, text is %vpt at %v", mark.Size, mark.Y, word.Size, word.Y)
	}
}

func TestHyphenationFollowsTheLanguage(t *testing.T) {
	if got := hyphenBreakPoints("desenvolvimento", "pt-BR"); len(got) < 4 {
		t.Errorf("pt-BR breaks %v, want one per syllable or so", got)
	}
	for _, lang := range []string{"en", "pt", "es", "fr", "de", ""} {
		for _, word := range []string{"ação", "coração", "constituição", "İİİİİİİİ", "naïveté"} {
			for _, b := range hyphenBreakPoints(word, lang) {
				if !utf8.ValidString(word[:b]) {
					t.Errorf("%s: break at %d splits a letter of %q", lang, b, word)
				}
			}
		}
	}
}

// No line may be wider than its column, whatever the text and the width.
func TestLinesNeverExceedTheColumn(t *testing.T) {
	runs := []kardec.Run{
		kardec.Text("calls, so only the decorative band from SetBackgroundImage shows, "),
		kardec.Bold("internationalisation"), kardec.Text(". See https://example.com/a/very/long/path?x=1 "),
		kardec.Text("Constituição  中文中文中文中文"),
	}
	for _, alg := range []LineBreakAlgorithm{LineBreakFirstFit, LineBreakOptimal} {
		e := Engine{Algorithm: alg, Language: "en"}
		// The widest character of the test font takes 15pt.
		for width := 15.5; width < 500; width += 1.7 {
			tokens := shapeRuns(runs, uniformFontProvider{}, blockStyle{}, kardec.Pt(10), kardec.ColorBlack, nil)
			for _, ln := range e.breakLines(tokens, width) {
				if ln.width > width+0.01 || math.Abs(ln.width-tokensWidth(ln.tokens)) > 0.01 {
					t.Fatalf("algorithm %d, width %.1f: line is %.1f wide, its tokens %.1f", alg, width, ln.width, tokensWidth(ln.tokens))
				}
			}
		}
	}
}
