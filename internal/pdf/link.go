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
//
// In a tagged page each annotation also gets a description and a
// /StructParent key, numbered from firstKey, that leads back to its
// structure element.
func emitLinkAnnots(ow *objectWriter, p Page, tagged bool, firstKey int) []annotRef {
	var refs []annotRef
	for i, ln := range p.Links {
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
		annot := annotRef{id: annotID, link: i + 1, key: firstKey + len(refs)}
		// /F 4 (Print) is mandatory in PDF/A.
		body := fmt.Sprintf(
			"<< /Type /Annot /Subtype /Link /F 4 /Border [0 0 0] "+
				"/Rect [%.4f %.4f %.4f %.4f] /A %s",
			ln.X, ln.Y, ln.X+ln.W, ln.Y+ln.H,
			action,
		)
		if tagged {
			text := ln.Text
			if text == "" {
				text = ln.URI + ln.DestName
			}
			body += fmt.Sprintf(" /Contents %s /StructParent %d", ow.textString(annotID, text), annot.key)
		}
		ow.writeObject(annotID, body+" >>")
		refs = append(refs, annot)
	}
	return refs
}

// annotRef is an emitted link annotation: its object, the 1-based index
// of its LinkAnnot in the page, and its key in the ParentTree.
type annotRef struct {
	id, link, key int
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
func renderAnnotsArray(annots []annotRef) string {
	if len(annots) == 0 {
		return ""
	}
	var buf bytes.Buffer
	buf.WriteString(" /Annots [")
	for i, a := range annots {
		if i > 0 {
			buf.WriteByte(' ')
		}
		buf.WriteString(ref(a.id))
	}
	buf.WriteString("]")
	return buf.String()
}
