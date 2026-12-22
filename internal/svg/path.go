package svg

import (
	"fmt"
	"strconv"
	"strings"
)

// pathCmd is one parsed SVG path-data command. op is the canonical
// uppercase command letter (we resolve relative→absolute during
// parse, so the converter only sees absolute coordinates).
type pathCmd struct {
	op     byte
	coords []float64
}

// parsePath tokenises and normalises an SVG <path d="..."> string.
// Relative variants (lowercase letters) are resolved into absolute
// coordinates, S and T into C and Q with their implied control point, and
// arcs (A) into cubic segments, so emitPath in svg.go only handles
// M/L/H/V/C/Q/Z.
func parsePath(d string) ([]pathCmd, error) {
	tokens := tokenisePath(d)
	if len(tokens) == 0 {
		return nil, nil
	}
	var out []pathCmd
	var cx, cy float64               // current point in absolute coords
	var subStartX, subStartY float64 // start of current subpath (for Z)
	var lastCmd byte
	var ctrlX, ctrlY float64 // last control point, for S and T
	var prev byte            // previous command, uppercase
	i := 0
	for i < len(tokens) {
		tk := tokens[i]
		if tk.kind != tkCmd {
			// Implicit command repeat: spec says repeated coordinate
			// sets after a command continue with the same command,
			// except after M which becomes implicit L (or l after m).
			if lastCmd == 'M' {
				lastCmd = 'L'
			} else if lastCmd == 'm' {
				lastCmd = 'l'
			}
			if lastCmd == 0 || lastCmd == 'Z' || lastCmd == 'z' {
				return nil, fmt.Errorf("svg: path %q has coordinates without a command", d)
			}
			tk = pathToken{kind: tkCmd, op: lastCmd}
		} else {
			i++
		}
		op := tk.op
		lastCmd = op
		isRel := op >= 'a' && op <= 'z'
		upper := op
		if isRel {
			upper = op - 32
		}
		argc := pathArgc(upper)
		if argc < 0 {
			// Not a path command: skip its numbers so the rest of the
			// path still renders.
			for i < len(tokens) && tokens[i].kind != tkCmd {
				i++
			}
			continue
		}
		if upper == 'A' {
			tokens = splitArcFlags(tokens, i)
		}
		coords := make([]float64, argc)
		for j := 0; j < argc; j++ {
			if i >= len(tokens) || tokens[i].kind != tkNum {
				return nil, fmt.Errorf("svg: path %q expected coord, got end of stream", d)
			}
			coords[j] = tokens[i].num
			i++
		}
		// Resolve relative → absolute. The math depends on which
		// command — H is 1D in x, V is 1D in y, others are pairs.
		switch upper {
		case 'M', 'L', 'C', 'Q', 'S', 'T':
			if isRel {
				for k := 0; k < len(coords); k += 2 {
					coords[k] += cx
					coords[k+1] += cy
				}
			}
			// S and T start with the reflection of the previous
			// control point, or the current point if there is none.
			if upper == 'S' || upper == 'T' {
				x, y := cx, cy
				if upper == 'S' && (prev == 'C' || prev == 'S') || upper == 'T' && (prev == 'Q' || prev == 'T') {
					x, y = 2*cx-ctrlX, 2*cy-ctrlY
				}
				coords = append([]float64{x, y}, coords...)
			}
			if len(coords) >= 4 {
				ctrlX, ctrlY = coords[len(coords)-4], coords[len(coords)-3]
			}
			// New current point = last coord pair.
			cx = coords[len(coords)-2]
			cy = coords[len(coords)-1]
			if upper == 'M' {
				subStartX, subStartY = cx, cy
			}
		case 'H':
			if isRel {
				coords[0] += cx
			}
			cx = coords[0]
		case 'V':
			if isRel {
				coords[0] += cy
			}
			cy = coords[0]
		case 'A':
			x, y := coords[5], coords[6]
			if isRel {
				x, y = x+cx, y+cy
			}
			for _, seg := range arcToCubics(cx, cy, coords[0], coords[1], coords[2], coords[3] != 0, coords[4] != 0, x, y) {
				out = append(out, pathCmd{op: 'C', coords: append([]float64(nil), seg[:]...)})
			}
			cx, cy, prev = x, y, upper
			continue
		case 'Z':
			cx, cy = subStartX, subStartY
		}
		prev = upper
		switch upper {
		case 'S':
			upper = 'C'
		case 'T':
			upper = 'Q'
		}
		out = append(out, pathCmd{op: upper, coords: coords})
	}
	return out, nil
}

// pathArgc returns the coordinate count consumed per absolute
// command instance (0 for Z).
func pathArgc(op byte) int {
	switch op {
	case 'M', 'L', 'T':
		return 2
	case 'H', 'V':
		return 1
	case 'C':
		return 6
	case 'Q', 'S':
		return 4
	case 'A':
		return 7
	case 'Z':
		return 0
	}
	return -1
}

// splitArcFlags undoes the compact form in which minifiers write the two
// one-digit flags of an arc, "a1 1 0 01.5.5" for "a1 1 0 0 1 .5 .5".
// i is the index of the arc's first number.
func splitArcFlags(tokens []pathToken, i int) []pathToken {
	for _, at := range []int{i + 3, i + 4} {
		if at >= len(tokens) || tokens[at].kind != tkNum || len(tokens[at].raw) < 2 {
			continue
		}
		raw := tokens[at].raw
		if raw[0] != '0' && raw[0] != '1' || strings.Trim(raw[1:], "0") == "." {
			continue
		}
		rest, err := strconv.ParseFloat(raw[1:], 64)
		if err != nil {
			continue
		}
		split := append([]pathToken(nil), tokens[:at]...)
		split = append(split,
			pathToken{kind: tkNum, num: float64(raw[0] - '0'), raw: raw[:1]},
			pathToken{kind: tkNum, num: rest, raw: raw[1:]})
		tokens = append(split, tokens[at+1:]...)
	}
	return tokens
}

const (
	tkCmd = iota
	tkNum
)

type pathToken struct {
	kind int
	op   byte
	num  float64
	raw  string // source text of a number
}

// tokenisePath splits the path-data string into a flat stream of
// command letters and numbers. Numbers can be embedded back-to-back
// without separators ("10-5" = [10, -5]); the lexer handles that
// the same way splitNums does for points/polygons.
func tokenisePath(d string) []pathToken {
	var out []pathToken
	var cur strings.Builder
	flushNum := func() {
		t := strings.TrimSpace(cur.String())
		cur.Reset()
		if t == "" {
			return
		}
		if v, err := strconv.ParseFloat(t, 64); err == nil {
			out = append(out, pathToken{kind: tkNum, num: v, raw: t})
		}
	}
	for i := 0; i < len(d); i++ {
		c := d[i]
		switch {
		case (c == 'e' || c == 'E') && cur.Len() > 0:
			cur.WriteByte(c) // exponent
		case (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z'):
			flushNum()
			out = append(out, pathToken{kind: tkCmd, op: c})
		case c == ',' || c == ' ' || c == '\t' || c == '\n' || c == '\r':
			flushNum()
		case c == '-' || c == '+':
			s := cur.String()
			// Sign starts a new number unless we're inside an
			// exponent ("1e-3").
			if cur.Len() > 0 && s[len(s)-1] != 'e' && s[len(s)-1] != 'E' {
				flushNum()
			}
			cur.WriteByte(c)
		case c == '.':
			// Two dots in a row signal a new number ("1.5.6" =
			// [1.5, 0.6]).
			s := cur.String()
			if strings.Contains(s, ".") {
				flushNum()
			}
			cur.WriteByte(c)
		default:
			cur.WriteByte(c)
		}
	}
	flushNum()
	return out
}
