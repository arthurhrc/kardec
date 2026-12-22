package svg

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/arthurhrc/kardec/internal/sfnt"
	"github.com/arthurhrc/kardec/internal/typography"
)

// textStyle carries the inherited font properties. Empty strings mean
// "not set on this element".
type textStyle struct {
	family, weight, slant, anchor string
	size                          float64
}

func (t textStyle) merge(child textStyle) textStyle {
	set := func(dst *string, v string) {
		if v != "" {
			*dst = v
		}
	}
	set(&t.family, child.family)
	set(&t.weight, child.weight)
	set(&t.slant, child.slant)
	set(&t.anchor, child.anchor)
	if child.size > 0 {
		t.size = child.size
	}
	return t
}

func parseTextStyle(attrs map[string]string) textStyle {
	return textStyle{
		family: attrs["font-family"],
		weight: attrs["font-weight"],
		slant:  attrs["font-style"],
		anchor: attrs["text-anchor"],
		size:   parseLength(attrs["font-size"], 0),
	}
}

// font picks the bundled face closest to the requested one.
func (t textStyle) font() *sfnt.Font {
	family := strings.ToLower(t.family)
	name := typography.FamilyLiberationSans
	switch {
	case strings.Contains(family, "mono"), strings.Contains(family, "courier"):
		name = typography.FamilyJetBrainsMono
	case strings.Contains(family, "sans"):
	case strings.Contains(family, "serif"), strings.Contains(family, "times"), strings.Contains(family, "georgia"):
		name = typography.FamilyLiberationSerif
	}
	weight, _ := strconv.Atoi(t.weight)
	bold := weight >= 600 || t.weight == "bold" || t.weight == "bolder"
	italic := t.slant == "italic" || t.slant == "oblique"
	return typography.BuiltinFont(name, bold, italic)
}

// emitText draws a <text> element as filled glyph outlines, so the form
// needs no font resources. Characters the font lacks are skipped.
func emitText(b *strings.Builder, el element, s paintState) {
	text := strings.Join(strings.Fields(el.text), " ")
	f := s.text.font()
	if text == "" || f == nil {
		return
	}
	scale := s.text.size / float64(f.UnitsPerEm)
	x, y := getNum(el.attrs, "x"), getNum(el.attrs, "y")
	width := 0.0
	for _, r := range text {
		width += float64(f.Advance(f.GlyphID(r))) * scale
	}
	switch s.text.anchor {
	case "middle":
		x -= width / 2
	case "end":
		x -= width
	}
	emitPaintPrologue(b, s)
	for _, r := range text {
		gid := f.GlyphID(r)
		if gid != 0 {
			for _, contour := range f.Outline(gid) {
				emitContour(b, contour, func(p sfnt.Point) (float64, float64) {
					return x + p.X*scale, y - p.Y*scale
				})
			}
		}
		x += float64(f.Advance(gid)) * scale
	}
	emitPaintEpilogue(b, s)
}

// emitContour writes one closed TrueType contour. Between two
// consecutive control points lies an implied on-curve midpoint.
func emitContour(b *strings.Builder, c []sfnt.Point, at func(sfnt.Point) (float64, float64)) {
	if len(c) < 2 {
		return
	}
	mid := func(p, q sfnt.Point) sfnt.Point {
		return sfnt.Point{X: (p.X + q.X) / 2, Y: (p.Y + q.Y) / 2, OnCurve: true}
	}
	start, first := c[0], 1
	if !start.OnCurve {
		if last := c[len(c)-1]; last.OnCurve {
			start, first = last, 0
		} else {
			start, first = mid(last, start), 0
		}
	}
	x, y := at(start)
	fmt.Fprintf(b, "%.3f %.3f m\n", x, y)
	quad := func(ctrl, end sfnt.Point) {
		qx, qy := at(ctrl)
		ex, ey := at(end)
		emitQuadratic(b, x, y, qx, qy, ex, ey)
		x, y = ex, ey
	}
	var ctrl *sfnt.Point
	for i := first; i < len(c); i++ {
		p := c[i]
		switch {
		case p.OnCurve && ctrl == nil:
			x, y = at(p)
			fmt.Fprintf(b, "%.3f %.3f l\n", x, y)
		case p.OnCurve:
			quad(*ctrl, p)
			ctrl = nil
		default:
			if ctrl != nil {
				quad(*ctrl, mid(*ctrl, p))
			}
			ctrl = &c[i]
		}
	}
	if ctrl != nil {
		quad(*ctrl, start)
	}
	b.WriteString("h\n")
}

// emitQuadratic promotes a quadratic Bézier to the cubic PDF has.
func emitQuadratic(b *strings.Builder, x0, y0, qx, qy, x, y float64) {
	fmt.Fprintf(b, "%.4f %.4f %.4f %.4f %.4f %.4f c\n",
		x0+(qx-x0)*2/3, y0+(qy-y0)*2/3,
		x+(qx-x)*2/3, y+(qy-y)*2/3,
		x, y)
}

// arcToCubics converts an SVG elliptical arc into cubic Béziers, each
// spanning at most a quarter turn (SVG 1.1 appendix F.6). It returns the
// control and end points of every segment.
func arcToCubics(x1, y1, rx, ry, rotation float64, large, sweep bool, x2, y2 float64) [][6]float64 {
	if x1 == x2 && y1 == y2 {
		return nil
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 {
		return [][6]float64{{x1, y1, x2, y2, x2, y2}}
	}
	sin, cos := math.Sincos(rotation * math.Pi / 180)
	dx, dy := (x1-x2)/2, (y1-y2)/2
	px, py := cos*dx+sin*dy, -sin*dx+cos*dy
	// Radii too small to join the points grow until they do.
	if l := px*px/(rx*rx) + py*py/(ry*ry); l > 1 {
		rx *= math.Sqrt(l)
		ry *= math.Sqrt(l)
	}
	num := rx*rx*ry*ry - rx*rx*py*py - ry*ry*px*px
	k := math.Sqrt(math.Max(0, num/(rx*rx*py*py+ry*ry*px*px)))
	if large == sweep {
		k = -k
	}
	cxp, cyp := k*rx*py/ry, -k*ry*px/rx
	cx, cy := cos*cxp-sin*cyp+(x1+x2)/2, sin*cxp+cos*cyp+(y1+y2)/2

	start := math.Atan2((py-cyp)/ry, (px-cxp)/rx)
	turn := math.Atan2((-py-cyp)/ry, (-px-cxp)/rx) - start
	if sweep && turn < 0 {
		turn += 2 * math.Pi
	} else if !sweep && turn > 0 {
		turn -= 2 * math.Pi
	}

	n := int(math.Ceil(math.Abs(turn)/(math.Pi/2) - 1e-9))
	step := turn / float64(n)
	h := 4.0 / 3 * math.Tan(step/4)
	at := func(ux, uy float64) (float64, float64) {
		return cx + cos*rx*ux - sin*ry*uy, cy + sin*rx*ux + cos*ry*uy
	}
	out := make([][6]float64, n)
	for i := range out {
		s0, c0 := math.Sincos(start + float64(i)*step)
		s1, c1 := math.Sincos(start + float64(i+1)*step)
		var seg [6]float64
		seg[0], seg[1] = at(c0-h*s0, s0+h*c0)
		seg[2], seg[3] = at(c1+h*s1, s1-h*c1)
		seg[4], seg[5] = at(c1, s1)
		out[i] = seg
	}
	out[n-1][4], out[n-1][5] = x2, y2
	return out
}

// parseTransform reads a transform attribute into the PDF matrix
// [a b c d e f]. ok is false when there is nothing to apply.
func parseTransform(s string) (m [6]float64, ok bool) {
	m = [6]float64{1, 0, 0, 1, 0, 0}
	apply := func(t [6]float64) {
		m = [6]float64{
			m[0]*t[0] + m[2]*t[1], m[1]*t[0] + m[3]*t[1],
			m[0]*t[2] + m[2]*t[3], m[1]*t[2] + m[3]*t[3],
			m[0]*t[4] + m[2]*t[5] + m[4], m[1]*t[4] + m[3]*t[5] + m[5],
		}
		ok = true
	}
	for {
		open := strings.IndexByte(s, '(')
		if open < 0 {
			return m, ok
		}
		end := strings.IndexByte(s[open:], ')')
		if end < 0 {
			return m, ok
		}
		name := strings.Trim(s[:open], " ,\t\r\n")
		v := splitNums(s[open+1 : open+end])
		s = s[open+end+1:]
		switch {
		case name == "translate" && len(v) >= 1:
			v = append(v, 0)
			apply([6]float64{1, 0, 0, 1, v[0], v[1]})
		case name == "scale" && len(v) >= 1:
			v = append(v, v[0])
			apply([6]float64{v[0], 0, 0, v[1], 0, 0})
		case name == "rotate" && len(v) >= 1:
			v = append(v, 0, 0)
			sin, cos := math.Sincos(v[0] * math.Pi / 180)
			apply([6]float64{1, 0, 0, 1, v[1], v[2]})
			apply([6]float64{cos, sin, -sin, cos, 0, 0})
			apply([6]float64{1, 0, 0, 1, -v[1], -v[2]})
		case name == "skewX" && len(v) == 1:
			apply([6]float64{1, 0, math.Tan(v[0] * math.Pi / 180), 1, 0, 0})
		case name == "skewY" && len(v) == 1:
			apply([6]float64{1, math.Tan(v[0] * math.Pi / 180), 0, 1, 0, 0})
		case name == "matrix" && len(v) == 6:
			apply([6]float64(v))
		}
	}
}
