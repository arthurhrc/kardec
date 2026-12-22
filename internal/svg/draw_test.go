package svg

import (
	"math"
	"strings"
	"testing"

	"github.com/arthurhrc/kardec/chart"
)

func ops(t *testing.T, src string) string {
	t.Helper()
	_, _, out, err := Convert([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func wrap(body string) string { return `<svg width="100" height="100">` + body + `</svg>` }

func TestArcStaysOnTheCircle(t *testing.T) {
	// Three quarters of a circle of radius 10 around (50, 50).
	segs := arcToCubics(60, 50, 10, 10, 0, true, true, 50, 40)
	if len(segs) != 3 {
		t.Fatalf("%d segments, want 3", len(segs))
	}
	x, y := 60.0, 50.0
	for _, s := range segs {
		// The middle of a cubic: (p0 + 3p1 + 3p2 + p3) / 8.
		mx, my := (x+3*s[0]+3*s[2]+s[4])/8, (y+3*s[1]+3*s[3]+s[5])/8
		if r := math.Hypot(mx-50, my-50); math.Abs(r-10) > 0.01 {
			t.Errorf("arc passes at distance %.3f from the centre, want 10", r)
		}
		x, y = s[4], s[5]
	}
	if x != 50 || y != 40 {
		t.Errorf("arc ends at (%v, %v)", x, y)
	}
}

func TestPathCommands(t *testing.T) {
	for d, want := range map[string]string{
		"M0 0 S1 1 2 2":              "MC",
		"M0 0 Q1 1 2 0 T4 0":         "MQQ",
		"M0 0 a5 5 0 01.5.5 h1e1 z":  "MCHZ",
		"M0 0 A5 5 0 0 1 5 5 L 9 9":  "MCL",
		"M0 0 C0 0 1 1 2 2 s1 1 2 2": "MCC",
	} {
		cmds, err := parsePath(d)
		if err != nil {
			t.Errorf("%s: %v", d, err)
			continue
		}
		got := ""
		for _, c := range cmds {
			got += string(c.op)
		}
		if got != want {
			t.Errorf("%s parsed as %s, want %s", d, got, want)
		}
	}
	if _, err := parsePath("1 2 3"); err == nil {
		t.Error("coordinates without a command should be rejected")
	}
}

func TestTextIsDrawn(t *testing.T) {
	plain := ops(t, wrap(`<text x="10" y="20" font-size="10">Olá</text>`))
	if strings.Count(plain, " c\n") < 10 {
		t.Fatalf("text produced no outlines:\n%s", plain)
	}
	if ops(t, wrap(`<text x="10" y="20" font-size="10" font-weight="bold">Olá</text>`)) == plain {
		t.Error("bold text should use another face")
	}
	if ops(t, wrap(`<g font-size="10"><text x="10" y="20">O<tspan>lá</tspan></text></g>`)) != plain {
		t.Error("inherited size and tspan content should give the same drawing")
	}
}

func TestTransformAndStyle(t *testing.T) {
	out := ops(t, wrap(`<g transform="translate(5,6) scale(2)"><rect width="1" height="1" style="fill:#ff0000"/></g>`))
	for _, want := range []string{"2.000000 0.000000 0.000000 2.000000 5.000000 6.000000 cm", "1.000000 0.000000 0.000000 rg"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Count(out, "q\n") != strings.Count(out, "Q\n") {
		t.Error("unbalanced graphics state")
	}
}

func TestPieChartHasSectors(t *testing.T) {
	for name, slices := range map[string][]chart.PieSlice{
		"three": {{Label: "a", Value: 65}, {Label: "b", Value: 20}, {Label: "c", Value: 15}},
		"one":   {{Label: "all", Value: 1}},
	} {
		src := chart.Pie(chart.PieChart{Slices: slices}).Render(300, 200)
		// Drop the legend, whose glyphs are curves as well.
		body := string(src)
		if i := strings.Index(body, "<text"); i > 0 {
			body = body[:i] + "</svg>"
		}
		if got := strings.Count(ops(t, body), " c\n"); got < 4 {
			t.Errorf("%s: circle drawn with %d curves, want at least 4", name, got)
		}
	}
}
