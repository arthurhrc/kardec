// Package sfnt reads the TrueType / OpenType tables Kardec needs. Text
// measurement and PDF emission share this parser, so the widths used to
// lay a line out are exactly the widths written to the file.
package sfnt

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Font is the slice of font metadata Kardec needs to measure text and to
// assemble a PDF /FontDescriptor and widths array.
//
// All values are in font design units (1/UnitsPerEm). The Writer scales
// them to 1/1000 em (the unit PDF uses for /Widths and the FontDescriptor)
// at emission time.
type Font struct {
	UnitsPerEm uint16
	XMin       int16
	YMin       int16
	XMax       int16
	YMax       int16

	Ascent    int16 // OS/2 sTypoAscender (preferred) or hhea ascent
	Descent   int16 // OS/2 sTypoDescender (preferred) or hhea descent
	CapHeight int16 // OS/2 sCapHeight (0 if absent)

	// LineAscent, LineDescent and LineGap are the hhea metrics that
	// drive line layout; LineDescent is negative below the baseline.
	LineAscent, LineDescent, LineGap int16

	ItalicAngle  float64 // post.italicAngle, fixed16.16
	StemV        int16   // not in TTF; the writer fills a heuristic
	IsItalic     bool
	IsBold       bool
	IsFixedPitch bool

	// AdvanceWidth maps glyph index -> advance width in design units.
	AdvanceWidth []uint16

	// CmapUnicode maps Unicode codepoint -> glyph index, sourced from a
	// format 4 cmap subtable (platformID=3, encodingID=1) if present.
	// Used to look up widths for WinAnsiEncoding bytes.
	CmapUnicode map[uint32]uint16

	// PostScriptName from the 'name' table (nameID=6); falls back to a
	// sanitized version of EmbeddedFont.Name when absent.
	PostScriptName string

	// IsCFF reports that this font uses CFF outlines (the 'OTTO'
	// SFNT scaler). The emit path uses Type 0 + CIDFontType0 +
	// FontFile3 / Subtype /CIDFontType0C for these instead of the
	// simple TrueType path.
	IsCFF bool

	// CFFData carries the raw bytes of the 'CFF ' table when IsCFF
	// is true. Empty for TrueType fonts. The writer streams these
	// straight into the FontFile3 stream.
	CFFData []byte

	// Outline tables, see Outline.
	glyf, loca []byte
	longLoca   bool
}

// Parse extracts Font from a TrueType / OpenType file. The
// implementation tolerates unknown tables and returns whatever it
// managed to read, defaulting missing fields to safe values — consumer
// code (the writer) survives a partial parse with a less-accurate but
// still-rendering font.
//
// The parser accepts three SFNT scalers:
//   - 0x00010000: classic TrueType (glyf outlines)
//   - 'true':     legacy Apple TrueType
//   - 'OTTO':     OpenType with CFF outlines — populates m.CFFData
//     from the 'CFF ' table so the writer can embed via
//     FontFile3 / Subtype /CIDFontType0C.
//
// m.IsCFF reports whether the scaler indicated CFF outlines, so the
// emit path can choose Type 0 + CIDFontType0 instead of simple
// /Subtype /TrueType.
func Parse(data []byte) (*Font, error) {
	if len(data) < 12 {
		return nil, errors.New("sfnt: file too short for offset table")
	}
	scaler := binary.BigEndian.Uint32(data[0:4])
	const (
		scalerTrueType   = 0x00010000
		scalerTrueLegacy = 0x74727565 // 'true'
		scalerOTTO       = 0x4F54544F // 'OTTO'
	)
	if scaler != scalerTrueType && scaler != scalerTrueLegacy && scaler != scalerOTTO {
		return nil, fmt.Errorf("sfnt: unsupported scaler 0x%08x", scaler)
	}
	isCFF := scaler == scalerOTTO
	numTables := int(binary.BigEndian.Uint16(data[4:6]))
	if len(data) < 12+numTables*16 {
		return nil, errors.New("sfnt: truncated table directory")
	}

	tables := make(map[string][]byte, numTables)
	for i := 0; i < numTables; i++ {
		entry := data[12+i*16 : 12+(i+1)*16]
		tag := string(entry[0:4])
		off := binary.BigEndian.Uint32(entry[8:12])
		ln := binary.BigEndian.Uint32(entry[12:16])
		if uint64(off)+uint64(ln) > uint64(len(data)) {
			return nil, fmt.Errorf("sfnt: table %q overflows file", tag)
		}
		tables[tag] = data[off : off+ln]
	}

	m := &Font{
		StemV:       80, // generic upright sans heuristic
		CmapUnicode: make(map[uint32]uint16),
		IsCFF:       isCFF,
	}
	if isCFF {
		if cff, ok := tables["CFF "]; ok {
			m.CFFData = cff
		}
	}

	m.glyf, m.loca = tables["glyf"], tables["loca"]
	if head, ok := tables["head"]; ok && len(head) >= 54 {
		m.longLoca = binary.BigEndian.Uint16(head[50:52]) != 0
		m.UnitsPerEm = binary.BigEndian.Uint16(head[18:20])
		m.XMin = int16(binary.BigEndian.Uint16(head[36:38]))
		m.YMin = int16(binary.BigEndian.Uint16(head[38:40]))
		m.XMax = int16(binary.BigEndian.Uint16(head[40:42]))
		m.YMax = int16(binary.BigEndian.Uint16(head[42:44]))
		macStyle := binary.BigEndian.Uint16(head[44:46])
		m.IsBold = macStyle&0x01 != 0
		m.IsItalic = macStyle&0x02 != 0
	}
	if m.UnitsPerEm == 0 {
		m.UnitsPerEm = 1000
	}

	var hheaAscent, hheaDescent int16
	var numHMetrics uint16
	if hhea, ok := tables["hhea"]; ok && len(hhea) >= 36 {
		hheaAscent = int16(binary.BigEndian.Uint16(hhea[4:6]))
		hheaDescent = int16(binary.BigEndian.Uint16(hhea[6:8]))
		m.LineAscent, m.LineDescent = hheaAscent, hheaDescent
		m.LineGap = int16(binary.BigEndian.Uint16(hhea[8:10]))
		numHMetrics = binary.BigEndian.Uint16(hhea[34:36])
	}
	m.Ascent = hheaAscent
	m.Descent = hheaDescent

	// OS/2 takes precedence for typographic ascent/descent on Windows;
	// some TTFs disagree between hhea and OS/2 and Acrobat trusts OS/2.
	if os2, ok := tables["OS/2"]; ok && len(os2) >= 78 {
		m.Ascent = int16(binary.BigEndian.Uint16(os2[68:70]))  // sTypoAscender
		m.Descent = int16(binary.BigEndian.Uint16(os2[70:72])) // sTypoDescender
		if len(os2) >= 90 {                                    // version >= 2 carries sCapHeight at offset 88
			m.CapHeight = int16(binary.BigEndian.Uint16(os2[88:90]))
		}
		fsSelection := binary.BigEndian.Uint16(os2[62:64])
		if fsSelection&0x01 != 0 {
			m.IsItalic = true
		}
		if fsSelection&0x20 != 0 {
			m.IsBold = true
		}
	}
	if m.CapHeight == 0 {
		// Common fallback when OS/2 is < v2.
		m.CapHeight = m.Ascent
	}

	if post, ok := tables["post"]; ok && len(post) >= 32 {
		// italicAngle is a Fixed16.16 at offset 4.
		raw := int32(binary.BigEndian.Uint32(post[4:8]))
		m.ItalicAngle = float64(raw) / 65536.0
		m.IsFixedPitch = binary.BigEndian.Uint32(post[12:16]) != 0
	}

	if hmtx, ok := tables["hmtx"]; ok && numHMetrics > 0 {
		// hmtx is numHMetrics longHorMetric records (4 bytes each: advance,
		// lsb), followed by leftSideBearing-only entries for trailing
		// glyphs sharing the last advance width. The writer only needs
		// advance widths.
		need := int(numHMetrics) * 4
		if len(hmtx) >= need {
			m.AdvanceWidth = make([]uint16, numHMetrics)
			for i := 0; i < int(numHMetrics); i++ {
				m.AdvanceWidth[i] = binary.BigEndian.Uint16(hmtx[i*4 : i*4+2])
			}
		}
	}

	if cmap, ok := tables["cmap"]; ok {
		parseCmapFormat4(cmap, m.CmapUnicode)
		parseCmapFormat12(cmap, m.CmapUnicode)
	}

	if name, ok := tables["name"]; ok {
		m.PostScriptName = parsePostScriptName(name)
	}

	return m, nil
}

// GlyphID returns the glyph for r, or 0 (.notdef) when the font does not
// cover it.
func (f *Font) GlyphID(r rune) uint16 { return f.CmapUnicode[uint32(r)] }

// Advance returns the advance width of gid in design units. Glyphs past
// the end of hmtx share the last recorded advance.
func (f *Font) Advance(gid uint16) uint16 {
	n := len(f.AdvanceWidth)
	if n == 0 {
		return 0
	}
	if int(gid) >= n {
		return f.AdvanceWidth[n-1]
	}
	return f.AdvanceWidth[gid]
}

// parseCmapFormat4 walks the cmap header looking for a Windows Unicode BMP
// (platform 3 / encoding 1) format-4 subtable, which is universally
// present in TTFs distributed for Windows. The result populates dst with
// codepoint -> glyph index mappings for the BMP only — characters outside
// U+0000..U+FFFF are not used by WinAnsiEncoding so the omission is safe
// for v0.1.
func parseCmapFormat4(data []byte, dst map[uint32]uint16) {
	if len(data) < 4 {
		return
	}
	numTables := int(binary.BigEndian.Uint16(data[2:4]))
	if len(data) < 4+numTables*8 {
		return
	}
	var subtableOff uint32
	for i := 0; i < numTables; i++ {
		entry := data[4+i*8 : 4+(i+1)*8]
		platformID := binary.BigEndian.Uint16(entry[0:2])
		encodingID := binary.BigEndian.Uint16(entry[2:4])
		off := binary.BigEndian.Uint32(entry[4:8])
		if platformID == 3 && encodingID == 1 {
			subtableOff = off
			break
		}
	}
	if subtableOff == 0 || uint64(subtableOff)+14 > uint64(len(data)) {
		return
	}
	sub := data[subtableOff:]
	if binary.BigEndian.Uint16(sub[0:2]) != 4 {
		return // only format 4 is supported in v0.1
	}
	segCountX2 := int(binary.BigEndian.Uint16(sub[6:8]))
	segCount := segCountX2 / 2
	headerSize := 14
	endOff := headerSize
	startOff := endOff + segCountX2 + 2 // +2 reservedPad
	idDeltaOff := startOff + segCountX2
	idRangeOff := idDeltaOff + segCountX2
	if len(sub) < idRangeOff+segCountX2 {
		return
	}
	for s := 0; s < segCount; s++ {
		end := binary.BigEndian.Uint16(sub[endOff+s*2 : endOff+s*2+2])
		start := binary.BigEndian.Uint16(sub[startOff+s*2 : startOff+s*2+2])
		idDelta := int16(binary.BigEndian.Uint16(sub[idDeltaOff+s*2 : idDeltaOff+s*2+2]))
		idRangeOffsetField := idRangeOff + s*2
		idRangeOffset := binary.BigEndian.Uint16(sub[idRangeOffsetField : idRangeOffsetField+2])
		for c := uint32(start); c <= uint32(end); c++ {
			if c == 0xFFFF {
				continue
			}
			var glyph uint16
			if idRangeOffset == 0 {
				glyph = uint16(int32(c) + int32(idDelta))
			} else {
				// The TrueType-spec described dance: the glyphIdArray
				// pointer is computed relative to the idRangeOffset
				// location itself.
				glyphIDPos := int(idRangeOffset) + 2*int(c-uint32(start)) + idRangeOffsetField
				if glyphIDPos+2 > len(sub) {
					continue
				}
				g := binary.BigEndian.Uint16(sub[glyphIDPos : glyphIDPos+2])
				if g != 0 {
					glyph = uint16(int32(g) + int32(idDelta))
				}
			}
			if glyph != 0 {
				dst[c] = glyph
			}
		}
	}
}

// parseCmapFormat12 adds the mappings of a full-Unicode subtable, which is
// where characters outside the BMP (rare ideographs, emoji) live.
func parseCmapFormat12(data []byte, dst map[uint32]uint16) {
	be := binary.BigEndian
	if len(data) < 4 {
		return
	}
	for i := 0; i < int(be.Uint16(data[2:4])); i++ {
		rec := 4 + i*8
		if rec+8 > len(data) {
			return
		}
		platform, encoding := be.Uint16(data[rec:]), be.Uint16(data[rec+2:])
		off := uint64(be.Uint32(data[rec+4:]))
		if !(platform == 3 && encoding == 10) && platform != 0 || off+16 > uint64(len(data)) {
			continue
		}
		sub := data[off:]
		if be.Uint16(sub) != 12 {
			continue
		}
		groups := uint64(be.Uint32(sub[12:]))
		if 16+groups*12 > uint64(len(sub)) {
			return
		}
		for g := uint64(0); g < groups; g++ {
			rec := sub[16+g*12:]
			start, end, gid := be.Uint32(rec), be.Uint32(rec[4:]), be.Uint32(rec[8:])
			if end < start || end > 0x10FFFF {
				continue
			}
			for cp := start; cp <= end; cp++ {
				if id := gid + cp - start; id > 0 && id <= 0xFFFF {
					dst[cp] = uint16(id)
				}
			}
		}
		return
	}
}

// parsePostScriptName extracts the PostScript-name string (nameID=6) from
// the 'name' table. Prefers the Windows Unicode BMP record (platform 3,
// encoding 1, language 0x0409); falls back to Macintosh Roman (platform 1,
// encoding 0). Returns "" if neither is present.
func parsePostScriptName(data []byte) string {
	if len(data) < 6 {
		return ""
	}
	count := int(binary.BigEndian.Uint16(data[2:4]))
	storageOff := int(binary.BigEndian.Uint16(data[4:6]))
	recordsStart := 6
	if len(data) < recordsStart+count*12 {
		return ""
	}
	type cand struct {
		platform, encoding, length, offset int
	}
	var win, mac *cand
	for i := 0; i < count; i++ {
		rec := data[recordsStart+i*12 : recordsStart+(i+1)*12]
		platformID := int(binary.BigEndian.Uint16(rec[0:2]))
		encodingID := int(binary.BigEndian.Uint16(rec[2:4]))
		nameID := int(binary.BigEndian.Uint16(rec[6:8]))
		length := int(binary.BigEndian.Uint16(rec[8:10]))
		offset := int(binary.BigEndian.Uint16(rec[10:12]))
		if nameID != 6 {
			continue
		}
		c := &cand{platformID, encodingID, length, offset}
		if platformID == 3 && encodingID == 1 && win == nil {
			win = c
		} else if platformID == 1 && encodingID == 0 && mac == nil {
			mac = c
		}
	}
	pick := win
	if pick == nil {
		pick = mac
	}
	if pick == nil {
		return ""
	}
	start := storageOff + pick.offset
	end := start + pick.length
	if end > len(data) {
		return ""
	}
	raw := data[start:end]
	if pick.platform == 3 {
		// UTF-16BE -> ASCII (PostScript names are ASCII per spec).
		var buf []byte
		for i := 0; i+1 < len(raw); i += 2 {
			lo := raw[i+1]
			if raw[i] == 0 && lo >= 32 && lo < 127 {
				buf = append(buf, lo)
			}
		}
		return string(buf)
	}
	return string(raw)
}
