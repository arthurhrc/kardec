package layout

import (
	"strings"
	"testing"
)

// hyphenFont is the predictable-advance font the hyphenation tests
// use to assert that a prefix exactly fits a constrained line. The
// FontProvider plumbing isn't needed (these tests drive breakLines
// directly) — callers construct a stubFont via shapeRuns.
type hyphenFont struct{}

func (hyphenFont) Measure(text string, sizePt float64) (float64, float64, float64) {
	return float64(len(text)) * sizePt * 0.5, sizePt * 0.7, sizePt * 0.2
}

// TestBreakLinesHyphenatesOversizedWord checks that when a single
// word would not fit, the breaker emits a hyphenated split rather
// than letting the whole word cascade onto the next line.
func TestBreakLinesHyphenatesOversizedWord(t *testing.T) {
	// "computer" at 12pt is 8 * 6 = 48pt wide. With available=30pt
	// the breaker must split — vowel-CC-vowel rule offers index 3
	// ("com" + "puter"); "com-" = 4 * 6 = 24pt fits in 30.
	tokens := []token{
		{
			text: "computer", width: 48, font: hyphenFont{},
			sizePt: 12, ascentPt: 8, descentPt: 2,
		},
	}
	lines := breakLines(tokens, 30, "en")
	if len(lines) < 2 {
		t.Fatalf("hyphenation should produce at least 2 lines, got %d", len(lines))
	}
	first := lines[0].tokens[0].text
	if !strings.HasSuffix(first, "-") {
		t.Errorf("first line should end in a soft hyphen, got %q", first)
	}
	last := lines[len(lines)-1].tokens[0].text
	if strings.Contains(last, "-") {
		t.Errorf("tail token should not carry a hyphen, got %q", last)
	}
}

// TestBreakLinesNoHyphenWhenWordIsShort verifies the hyphenator
// declines to split words below the 6-character heuristic.
func TestBreakLinesNoHyphenWhenWordIsShort(t *testing.T) {
	tokens := []token{
		{text: "the", width: 18, font: hyphenFont{}, sizePt: 12, ascentPt: 8, descentPt: 2},
	}
	// Too wide for the column and too short to hyphenate: it is cut,
	// and no hyphen is invented.
	got := ""
	for _, ln := range breakLines(tokens, 10, "en") {
		if ln.width > 10 {
			t.Errorf("line %q is %.0fpt wide in a 10pt column", ln.tokens[0].text, ln.width)
		}
		for _, tok := range ln.tokens {
			got += tok.text
		}
	}
	if got != "the" {
		t.Errorf("text came out as %q", got)
	}
}
