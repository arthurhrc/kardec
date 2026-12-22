package render

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/arthurhrc/kardec"
)

func mustBytes(t *testing.T, doc *kardec.Document) []byte {
	t.Helper()
	out, err := Bytes(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMissingGlyphsAreReported(t *testing.T) {
	doc := kardec.New(kardec.PageA4, kardec.MarginsNormal)
	doc.Paragraph(kardec.Text("ação 中文\u200b 中"))
	mustBytes(t, doc)
	w := doc.Warnings()
	if len(w) != 1 || !strings.Contains(w[0], "'中', '文'") {
		t.Errorf("Warnings() = %q, want one entry naming 中 and 文", w)
	}
	mustBytes(t, doc)
	if len(doc.Warnings()) != 1 {
		t.Error("rendering again should not repeat the warning")
	}
}

func TestTaggedDocumentReportsWhatPDFUANeeds(t *testing.T) {
	doc := kardec.New(kardec.PageA4, kardec.MarginsNormal).SetTagged("en")
	doc.Image(makeTestPNG(t, 4, 4)).Build()
	mustBytes(t, doc)
	all := strings.Join(doc.Warnings(), "\n")
	for _, want := range []string{"title", "alternative text"} {
		if !strings.Contains(all, want) {
			t.Errorf("no warning about %s in %q", want, all)
		}
	}
}

func TestListAfterHeadingIsNotTaggedAsHeading(t *testing.T) {
	doc := kardec.New(kardec.PageA4, kardec.MarginsNormal).SetTitle("t").SetTagged("en")
	doc.Heading(1, kardec.Text("Title"))
	doc.List().Item(kardec.Text("a")).Item(kardec.Text("b")).Build()
	out := mustBytes(t, doc)
	if n := bytes.Count(out, []byte("/S /H1")); n != 1 {
		t.Errorf("%d H1 elements, want 1", n)
	}
	if n := bytes.Count(out, []byte("/S /P ")); n != 2 {
		t.Errorf("%d P elements, want one per item", n)
	}
}

func TestConsecutiveParagraphsStaySeparate(t *testing.T) {
	doc := kardec.New(kardec.PageA4, kardec.MarginsNormal).SetTitle("t").SetTagged("en")
	doc.Paragraph(kardec.Text("one"))
	doc.Paragraph(kardec.Text("two"))
	if n := bytes.Count(mustBytes(t, doc), []byte("/S /P ")); n != 2 {
		t.Errorf("%d P elements, want 2", n)
	}
}

func TestHeadersAndBordersAreArtifacts(t *testing.T) {
	doc := kardec.New(kardec.PageA4, kardec.MarginsNormal).SetTitle("t").SetTagged("en")
	doc.Header(kardec.Text("running")).HorizontalRule()
	doc.Paragraph(kardec.Text("body"))
	out := mustBytes(t, doc)
	if n := bytes.Count(out, []byte("/Artifact BMC")); n != 2 {
		t.Errorf("%d artifact sequences, want one for the rule and one for the header", n)
	}
	if n := bytes.Count(out, []byte("/S /P ")); n != 1 {
		t.Errorf("%d P elements, want only the body", n)
	}
}

func TestBackgroundIsPaintedUnderRules(t *testing.T) {
	doc := kardec.New(kardec.PageA4, kardec.MarginsNormal).
		SetBackgroundImage(makeTestPNG(t, 4, 4)).HorizontalRule()
	out := mustBytes(t, doc)
	image, rule := bytes.Index(out, []byte(" Do\n")), regexp.MustCompile(` re\nf`).FindIndex(out)
	if image < 0 || rule == nil || image > rule[0] {
		t.Errorf("background at %d must come before the rule at %v", image, rule)
	}
}
