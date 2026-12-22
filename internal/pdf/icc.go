package pdf

import (
	"bytes"
	"encoding/binary"
	"math"
	"sync"
)

// srgbProfile returns an ICC v2 display profile for sRGB, built from the
// published primaries (adapted to D50) and transfer curve. Generating it
// avoids redistributing a third-party profile.
var srgbProfile = sync.OnceValue(func() []byte {
	be := binary.BigEndian
	xyz := func(x, y, z float64) []byte {
		b := append([]byte("XYZ "), 0, 0, 0, 0)
		for _, v := range []float64{x, y, z} {
			b = be.AppendUint32(b, uint32(int32(math.Round(v*65536))))
		}
		return b
	}
	const name = "sRGB IEC61966-2.1"
	desc := append([]byte("desc"), 0, 0, 0, 0)
	desc = be.AppendUint32(desc, uint32(len(name)+1))
	desc = append(desc, name...)
	desc = append(desc, make([]byte, 1+4+4+2+1+67)...) // no Unicode or Mac names
	text := append([]byte("text"), 0, 0, 0, 0)
	text = append(text, "No copyright, use freely\x00"...)

	const points = 1024
	curve := append([]byte("curv"), 0, 0, 0, 0)
	curve = be.AppendUint32(curve, points)
	for i := 0; i < points; i++ {
		v := float64(i) / (points - 1)
		if v <= 0.04045 {
			v /= 12.92
		} else {
			v = math.Pow((v+0.055)/1.055, 2.4)
		}
		curve = be.AppendUint16(curve, uint16(math.Round(v*65535)))
	}

	tags := []struct {
		sig  string
		data []byte
	}{
		{"desc", desc},
		{"cprt", text},
		{"wtpt", xyz(0.9642, 1, 0.8249)},
		{"rXYZ", xyz(0.4360747, 0.2225045, 0.0139322)},
		{"gXYZ", xyz(0.3850649, 0.7168786, 0.0971045)},
		{"bXYZ", xyz(0.1430804, 0.0606169, 0.7141733)},
		{"rTRC", curve}, {"gTRC", nil}, {"bTRC", nil}, // nil: shares the previous data
	}
	var table, data bytes.Buffer
	base := 128 + 4 + 12*len(tags)
	offset, size := 0, 0
	table.Write(be.AppendUint32(nil, uint32(len(tags))))
	for _, t := range tags {
		if t.data != nil {
			for data.Len()%4 != 0 {
				data.WriteByte(0)
			}
			offset, size = base+data.Len(), len(t.data)
			data.Write(t.data)
		}
		table.WriteString(t.sig)
		table.Write(be.AppendUint32(nil, uint32(offset)))
		table.Write(be.AppendUint32(nil, uint32(size)))
	}
	for data.Len()%4 != 0 {
		data.WriteByte(0)
	}

	header := make([]byte, 128)
	be.PutUint32(header[0:], uint32(base+data.Len()))
	be.PutUint32(header[8:], 0x02100000) // version 2.1
	copy(header[12:], "mntrRGB XYZ ")
	for i, v := range []uint16{2026, 1, 1, 0, 0, 0} {
		be.PutUint16(header[24+2*i:], v)
	}
	copy(header[36:], "acsp")
	copy(header[68:], xyz(0.9642, 1, 0.8249)[8:]) // D50 illuminant
	return append(append(header, table.Bytes()...), data.Bytes()...)
})
