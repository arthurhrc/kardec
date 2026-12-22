package pdf

import (
	"bytes"
	"fmt"
	"strings"
)

// emitLinkAnnots writes one annotation object per LinkAnnot on page
// and returns the slice of indirect-object IDs that the page's
// /Annots array should reference. Each annotation is a `/Subtype
// /Link` with a `/URI` action carrying the target URL.
//
// The Border [0 0 0] is set so PDF readers that render annotation
// borders by default do not draw a visible box around the link
// rectangle. The PDF spec defaults to a solid 1pt border which
// otherwise distracts from textual hyperlinks.
//
// When ow.fileKey is set the URI literal is encrypted with the
// annotation's per-object key so confidential URLs (private
// staging hosts, internal tooling links) stay confidential under
// document encryption.
func emitLinkAnnots(ow *objectWriter, p Page) []int {
	if len(p.Links) == 0 {
		return nil
	}
	ids := make([]int, 0, len(p.Links))
	for _, ln := range p.Links {
		// Pre-allocate the annotation ID so the URI's per-object
		// encryption key is derived correctly. allocAndWrite
		// would defer the ID until the body is built; we need it
		// up front to encrypt the URI.
		annotID := ow.allocID()
		var action string
		switch {
		case ln.URI != "":
			action = fmt.Sprintf("<< /Type /Action /S /URI /URI %s >>",
				encryptString(ow.fileKey, annotID, asciiURI(ln.URI)))
		case ln.DestName != "":
			// /GoTo with a Name resolves via the catalog's /Dests
			// dictionary (PDF 12.3.2.3). The dict uses Name keys —
			// see emitDestinations — so the /D entry has to be a
			// Name as well or the lookup misses. (A *string* /D
			// would resolve via /Names /Dests, the modern name
			// tree, which Kardec does not emit.)
			action = fmt.Sprintf("<< /Type /Action /S /GoTo /D %s >>",
				escapePDFName(ln.DestName))
		default:
			// Empty link annotation is degenerate; skip.
			continue
		}
		body := fmt.Sprintf(
			"<< /Type /Annot /Subtype /Link /Border [0 0 0] "+
				"/Rect [%.4f %.4f %.4f %.4f] /A %s >>",
			ln.X, ln.Y, ln.X+ln.W, ln.Y+ln.H,
			action,
		)
		ow.writeObject(annotID, body)
		ids = append(ids, annotID)
	}
	return ids
}

// asciiURI percent-encodes the non-ASCII bytes of uri; a PDF /URI entry is
// restricted to 7-bit ASCII (PDF 12.6.4.7).
func asciiURI(uri string) string {
	var b strings.Builder
	for i := 0; i < len(uri); i++ {
		if c := uri[i]; c < 0x21 || c > 0x7E {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// renderAnnotsArray returns the value of the /Annots entry given the
// list of annotation IDs assembled for a page. Returns the empty
// string when no annotations exist so the page dictionary omits the
// key entirely.
func renderAnnotsArray(ids []int) string {
	if len(ids) == 0 {
		return ""
	}
	var buf bytes.Buffer
	buf.WriteString(" /Annots [")
	for i, id := range ids {
		if i > 0 {
			buf.WriteByte(' ')
		}
		buf.WriteString(ref(id))
	}
	buf.WriteString("]")
	return buf.String()
}
