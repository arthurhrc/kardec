package sfnt_test

import (
	"os"
	"testing"

	"github.com/arthurhrc/kardec/internal/sfnt"
)

func load(t testing.TB) ([]byte, *sfnt.Font) {
	t.Helper()
	data, err := os.ReadFile("../typography/embedded/LiberationSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	f, err := sfnt.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return data, f
}

func TestOutline(t *testing.T) {
	_, f := load(t)
	// "é" is a composite: the two contours of "e" plus the accent.
	for r, want := range map[rune]int{'l': 1, 'e': 2, 'é': 3, ' ': 0} {
		if got := len(f.Outline(f.GlyphID(r))); got != want {
			t.Errorf("%q has %d contours, want %d", r, got, want)
		}
	}
	top := func(r rune) (y float64) {
		for _, c := range f.Outline(f.GlyphID(r)) {
			for _, p := range c {
				y = max(y, p.Y)
			}
		}
		return y
	}
	if top('é') <= top('e') {
		t.Error("the accent should sit above the letter")
	}
}

func FuzzParse(f *testing.F) {
	data, _ := load(f)
	f.Add(data[:4096])
	f.Fuzz(func(t *testing.T, data []byte) {
		font, err := sfnt.Parse(data)
		if err != nil {
			return
		}
		for gid := uint16(0); gid < 16; gid++ {
			font.Outline(gid)
			font.Advance(gid)
		}
	})
}
