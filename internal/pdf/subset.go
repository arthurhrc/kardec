package pdf

import (
	"encoding/binary"
	"errors"
)

// subsetTrueType returns a font program with only the glyphs in keepGIDs
// and the tables a PDF viewer reads (PDF 9.9, Table 126). Glyph IDs do not
// change: dropped glyphs stay as empty entries.
//
// Components of composite glyphs in keepGIDs are kept as well.
//
// A nil keepGIDs returns the original bytes. Errors come from malformed
// fonts; the caller then embeds the whole file.
func subsetTrueType(ttfBytes []byte, keepGIDs map[uint16]bool) ([]byte, error) {
	if keepGIDs == nil {
		return ttfBytes, nil
	}
	if len(ttfBytes) < 12 {
		return nil, errors.New("pdf/subset: file too short")
	}

	tables, err := readTableDirectory(ttfBytes)
	if err != nil {
		return nil, err
	}

	headStart, headEnd, ok := tables.span("head")
	if !ok || headEnd-headStart < 54 {
		return nil, errors.New("pdf/subset: missing or short head table")
	}
	maxpStart, _, ok := tables.span("maxp")
	if !ok {
		return nil, errors.New("pdf/subset: missing maxp")
	}
	locaStart, locaEnd, ok := tables.span("loca")
	if !ok {
		return nil, errors.New("pdf/subset: missing loca")
	}
	glyfStart, glyfEnd, ok := tables.span("glyf")
	if !ok {
		return nil, errors.New("pdf/subset: missing glyf")
	}

	indexToLocFormat := binary.BigEndian.Uint16(ttfBytes[headStart+50 : headStart+52])
	numGlyphs := int(binary.BigEndian.Uint16(ttfBytes[maxpStart+4 : maxpStart+6]))

	offsets, err := readLocaOffsets(ttfBytes[locaStart:locaEnd], numGlyphs, indexToLocFormat)
	if err != nil {
		return nil, err
	}

	expanded := expandKeepWithComposites(keepGIDs, offsets, ttfBytes, glyfStart, glyfEnd)

	var glyf []byte
	loca := make([]byte, 0, 4*(numGlyphs+1))
	for gid := 0; gid < numGlyphs; gid++ {
		loca = binary.BigEndian.AppendUint32(loca, uint32(len(glyf)))
		start, end := glyfStart+offsets[gid], glyfStart+offsets[gid+1]
		if !expanded[uint16(gid)] || start >= end {
			continue
		}
		if end > glyfEnd {
			return nil, errors.New("pdf/subset: glyph overflows glyf")
		}
		glyf = append(glyf, ttfBytes[start:end]...)
		for len(glyf)%4 != 0 {
			glyf = append(glyf, 0)
		}
	}
	loca = binary.BigEndian.AppendUint32(loca, uint32(len(glyf)))

	head := append([]byte(nil), ttfBytes[headStart:headEnd]...)
	binary.BigEndian.PutUint32(head[8:], 0)  // checksum adjustment, set below
	binary.BigEndian.PutUint16(head[50:], 1) // long loca offsets

	var parts []sfntTable
	for _, tag := range []string{"cvt ", "fpgm", "glyf", "head", "hhea", "hmtx", "loca", "maxp", "prep"} {
		data := []byte(nil)
		switch tag {
		case "glyf":
			data = glyf
		case "loca":
			data = loca
		case "head":
			data = head
		default:
			start, end, ok := tables.span(tag)
			if !ok {
				continue
			}
			data = ttfBytes[start:end]
		}
		parts = append(parts, sfntTable{tag, data})
	}
	return buildSFNT(parts), nil
}

type sfntTable struct {
	tag  string
	data []byte
}

// buildSFNT assembles a TrueType file from tables sorted by tag.
func buildSFNT(tables []sfntTable) []byte {
	be := binary.BigEndian
	n := len(tables)
	power, log := 1, 0
	for power*2 <= n {
		power, log = power*2, log+1
	}
	out := be.AppendUint32(nil, 0x00010000)
	for _, v := range []int{n, power * 16, log, (n - power) * 16} {
		out = be.AppendUint16(out, uint16(v))
	}
	offset, headAt := 12+16*n, 0
	for _, t := range tables {
		if t.tag == "head" {
			headAt = offset
		}
		out = append(out, t.tag...)
		out = be.AppendUint32(out, sfntChecksum(t.data))
		out = be.AppendUint32(out, uint32(offset))
		out = be.AppendUint32(out, uint32(len(t.data)))
		offset += (len(t.data) + 3) &^ 3
	}
	for _, t := range tables {
		out = append(out, t.data...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	be.PutUint32(out[headAt+8:], 0xB1B0AFBA-sfntChecksum(out))
	return out
}

// sfntChecksum sums data as big-endian words, zero-padding the tail.
func sfntChecksum(data []byte) uint32 {
	var sum uint32
	for len(data) >= 4 {
		sum += binary.BigEndian.Uint32(data)
		data = data[4:]
	}
	var tail [4]byte
	copy(tail[:], data)
	return sum + binary.BigEndian.Uint32(tail[:])
}

// tableSet maps SFNT tag → (start, end) byte ranges in the input.
// span unpacks the [2]int range into two named ints plus a presence
// flag, which the caller would otherwise need to splat manually.
type tableSet map[string][2]int

func (s tableSet) span(tag string) (start, end int, ok bool) {
	r, found := s[tag]
	return r[0], r[1], found
}

// readTableDirectory parses the SFNT table directory and returns a
// tableSet keyed by tag.
func readTableDirectory(data []byte) (tableSet, error) {
	numTables := int(binary.BigEndian.Uint16(data[4:6]))
	if len(data) < 12+numTables*16 {
		return nil, errors.New("pdf/subset: truncated table directory")
	}
	out := make(tableSet, numTables)
	for i := 0; i < numTables; i++ {
		entry := data[12+i*16 : 12+(i+1)*16]
		tag := string(entry[0:4])
		off := int(binary.BigEndian.Uint32(entry[8:12]))
		ln := int(binary.BigEndian.Uint32(entry[12:16]))
		if off+ln > len(data) {
			return nil, errors.New("pdf/subset: table overflows file")
		}
		out[tag] = [2]int{off, off + ln}
	}
	return out, nil
}

// readLocaOffsets returns the per-glyph offsets within glyf, plus
// one trailing offset that marks the end of the last glyph. Length
// of the returned slice is numGlyphs+1.
func readLocaOffsets(loca []byte, numGlyphs int, indexToLocFormat uint16) ([]int, error) {
	out := make([]int, numGlyphs+1)
	if indexToLocFormat == 0 { // short — uint16 offset / 2
		if len(loca) < 2*(numGlyphs+1) {
			return nil, errors.New("pdf/subset: short loca truncated")
		}
		for i := 0; i <= numGlyphs; i++ {
			out[i] = int(binary.BigEndian.Uint16(loca[i*2:i*2+2])) * 2
		}
	} else { // long — uint32 raw offset
		if len(loca) < 4*(numGlyphs+1) {
			return nil, errors.New("pdf/subset: long loca truncated")
		}
		for i := 0; i <= numGlyphs; i++ {
			out[i] = int(binary.BigEndian.Uint32(loca[i*4 : i*4+4]))
		}
	}
	return out, nil
}

// expandKeepWithComposites walks the kept glyph IDs and adds the
// component glyph IDs of any composite glyph encountered, repeating
// until no more components are discovered. Components of components
// are picked up by the outer fixed-point loop.
func expandKeepWithComposites(initial map[uint16]bool, offsets []int, data []byte, glyfStart, glyfEnd int) map[uint16]bool {
	out := make(map[uint16]bool, len(initial))
	for k := range initial {
		out[k] = true
	}
	frontier := make([]uint16, 0, len(initial))
	for k := range initial {
		frontier = append(frontier, k)
	}
	for len(frontier) > 0 {
		gid := frontier[0]
		frontier = frontier[1:]
		if int(gid)+1 >= len(offsets) {
			continue
		}
		start := glyfStart + offsets[gid]
		end := glyfStart + offsets[gid+1]
		if start == end || end > glyfEnd {
			continue
		}
		// numberOfContours int16; negative means composite.
		numContours := int16(binary.BigEndian.Uint16(data[start : start+2]))
		if numContours >= 0 {
			continue
		}
		components := readCompositeComponents(data, start+10, end)
		for _, comp := range components {
			if !out[comp] {
				out[comp] = true
				frontier = append(frontier, comp)
			}
		}
	}
	return out
}

// readCompositeComponents walks the component-record list of a
// composite glyph entry, returning the referenced glyph IDs. The
// flags layout follows the OpenType "Composite Glyph Description"
// spec — only the subset we need is handled here:
//
//	bit 0  ARG_1_AND_2_ARE_WORDS
//	bit 3  WE_HAVE_A_SCALE
//	bit 5  MORE_COMPONENTS
//	bit 6  WE_HAVE_AN_X_AND_Y_SCALE
//	bit 7  WE_HAVE_A_TWO_BY_TWO
//
// Anything we don't model (instructions, overlap flags) doesn't
// affect glyph-ID enumeration.
func readCompositeComponents(data []byte, start, end int) []uint16 {
	var out []uint16
	cursor := start
	for cursor+4 <= end {
		flags := binary.BigEndian.Uint16(data[cursor : cursor+2])
		gid := binary.BigEndian.Uint16(data[cursor+2 : cursor+4])
		out = append(out, gid)
		cursor += 4
		if flags&0x0001 != 0 {
			cursor += 4 // arg1/arg2 as int16
		} else {
			cursor += 2 // arg1/arg2 as int8
		}
		switch {
		case flags&0x0080 != 0: // 2x2 matrix — 4 F2DOT14
			cursor += 8
		case flags&0x0040 != 0: // x and y scale — 2 F2DOT14
			cursor += 4
		case flags&0x0008 != 0: // single scale — 1 F2DOT14
			cursor += 2
		}
		if flags&0x0020 == 0 { // MORE_COMPONENTS clear → done
			break
		}
	}
	return out
}
