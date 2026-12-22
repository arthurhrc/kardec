package sfnt

import "encoding/binary"

// Point is a glyph outline point in design units, Y growing upwards.
// Off-curve points are quadratic Bézier control points.
type Point struct {
	X, Y    float64
	OnCurve bool
}

// maxCompositeDepth bounds the nesting of composite glyphs, so a font
// whose components refer to each other cannot recurse forever.
const maxCompositeDepth = 6

// Outline returns the closed contours of a TrueType glyph. Glyphs without
// ink, fonts with CFF outlines and malformed data yield nil.
func (f *Font) Outline(gid uint16) [][]Point { return f.outline(gid, 0) }

func (f *Font) outline(gid uint16, depth int) [][]Point {
	data := f.glyphData(gid)
	if len(data) < 10 || depth > maxCompositeDepth {
		return nil
	}
	contours := int(int16(binary.BigEndian.Uint16(data)))
	if contours < 0 {
		return f.composite(data[10:], depth)
	}
	return simpleOutline(data[10:], contours)
}

// glyphData returns the glyf entry of gid.
func (f *Font) glyphData(gid uint16) []byte {
	be := binary.BigEndian
	var start, end uint32
	if f.longLoca {
		i := int(gid) * 4
		if i+8 > len(f.loca) {
			return nil
		}
		start, end = be.Uint32(f.loca[i:]), be.Uint32(f.loca[i+4:])
	} else {
		i := int(gid) * 2
		if i+4 > len(f.loca) {
			return nil
		}
		start, end = uint32(be.Uint16(f.loca[i:]))*2, uint32(be.Uint16(f.loca[i+2:]))*2
	}
	if start >= end || uint64(end) > uint64(len(f.glyf)) {
		return nil
	}
	return f.glyf[start:end]
}

func simpleOutline(data []byte, contours int) [][]Point {
	be := binary.BigEndian
	if len(data) < contours*2+2 {
		return nil
	}
	ends := make([]int, contours)
	points := 0
	for i := range ends {
		ends[i] = int(be.Uint16(data[i*2:]))
		if ends[i] < points-1 {
			return nil
		}
		points = ends[i] + 1
	}
	pos := contours*2 + 2 + int(be.Uint16(data[contours*2:])) // skip hinting

	const (
		onCurve = 1 << iota
		xShort
		yShort
		repeat
		xSame
		ySame
	)
	flags := make([]byte, 0, points)
	for len(flags) < points {
		if pos >= len(data) {
			return nil
		}
		flag, n := data[pos], 1
		pos++
		if flag&repeat != 0 {
			if pos >= len(data) {
				return nil
			}
			n += int(data[pos])
			pos++
		}
		for ; n > 0 && len(flags) < points; n-- {
			flags = append(flags, flag)
		}
	}
	coordinates := func(short, same byte) []float64 {
		out := make([]float64, points)
		v := 0
		for i, flag := range flags {
			switch {
			case flag&short != 0:
				if pos >= len(data) {
					return nil
				}
				d := int(data[pos])
				pos++
				if flag&same == 0 {
					d = -d
				}
				v += d
			case flag&same == 0:
				if pos+2 > len(data) {
					return nil
				}
				v += int(int16(be.Uint16(data[pos:])))
				pos += 2
			}
			out[i] = float64(v)
		}
		return out
	}
	xs := coordinates(xShort, xSame)
	ys := coordinates(yShort, ySame)
	if xs == nil || ys == nil {
		return nil
	}
	out := make([][]Point, 0, contours)
	start := 0
	for _, end := range ends {
		contour := make([]Point, 0, end+1-start)
		for i := start; i <= end; i++ {
			contour = append(contour, Point{xs[i], ys[i], flags[i]&onCurve != 0})
		}
		out = append(out, contour)
		start = end + 1
	}
	return out
}

// composite assembles a glyph from transformed components, which is how
// most accented letters are stored.
func (f *Font) composite(data []byte, depth int) [][]Point {
	const (
		argsAreWords  = 0x0001
		argsAreOffset = 0x0002
		hasScale      = 0x0008
		more          = 0x0020
		hasXYScale    = 0x0040
		has2x2        = 0x0080
	)
	be := binary.BigEndian
	pos := 0
	next := func() (int16, bool) {
		if pos+2 > len(data) {
			return 0, false
		}
		v := int16(be.Uint16(data[pos:]))
		pos += 2
		return v, true
	}
	var out [][]Point
	for {
		flags, ok1 := next()
		gid, ok2 := next()
		if !ok1 || !ok2 {
			return out
		}
		var dx, dy float64
		if flags&argsAreWords != 0 {
			x, _ := next()
			y, ok := next()
			if !ok {
				return out
			}
			dx, dy = float64(x), float64(y)
		} else {
			v, ok := next()
			if !ok {
				return out
			}
			dx, dy = float64(int8(v>>8)), float64(int8(v))
		}
		if flags&argsAreOffset == 0 {
			dx, dy = 0, 0 // point matching, practically unused
		}
		fixed := func() float64 { v, _ := next(); return float64(v) / 16384 }
		a, b, c, d := 1.0, 0.0, 0.0, 1.0
		switch {
		case flags&hasScale != 0:
			a = fixed()
			d = a
		case flags&hasXYScale != 0:
			a, d = fixed(), fixed()
		case flags&has2x2 != 0:
			a, b, c, d = fixed(), fixed(), fixed(), fixed()
		}
		for _, contour := range f.outline(uint16(gid), depth+1) {
			for i, p := range contour {
				contour[i].X = a*p.X + c*p.Y + dx
				contour[i].Y = b*p.X + d*p.Y + dy
			}
			out = append(out, contour)
		}
		if flags&more == 0 {
			return out
		}
	}
}
