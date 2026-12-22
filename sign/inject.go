package sign

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
)

// placeholder is a PDF with room reserved for a signature.
type placeholder struct {
	pdf []byte
	// contents is the offset of the first hex digit of /Contents.
	contents int
	// byteRange is the /ByteRange value: everything except the
	// /Contents value *including* its < and > delimiters, as
	// ISO 32000-1 §12.8.1 requires.
	byteRange [4]int
}

// signedBytes returns the content the signature covers.
func (p *placeholder) signedBytes() []byte {
	br := p.byteRange
	out := make([]byte, 0, br[1]+br[3])
	out = append(out, p.pdf[br[0]:br[0]+br[1]]...)
	return append(out, p.pdf[br[2]:br[2]+br[3]]...)
}

const byteRangePlaceholder = "[0000000000 0000000000 0000000000 0000000000]"

// injectSignaturePlaceholder appends an incremental update (PDF 7.5.6)
// carrying a signature dictionary, its form field, and the catalog, page
// and AcroForm revisions that reference them. The original bytes are
// kept verbatim, so signatures already present stay valid.
func injectSignaturePlaceholder(
	pdfBytes []byte,
	contentsLen int,
	reason, location, signerName string,
	signingTime time.Time,
) (*placeholder, error) {
	f, err := parsePDF(pdfBytes)
	if err != nil {
		return nil, err
	}
	if strings.Contains(f.trailer, "/Encrypt") {
		return nil, ErrEncrypted
	}
	catalogID, ok := dictRef(f.trailer, "Root")
	if !ok {
		return nil, fmt.Errorf("trailer has no /Root")
	}
	nextID, ok := dictInt(f.trailer, "Size")
	if !ok {
		return nil, fmt.Errorf("trailer has no /Size")
	}
	catalog, err := f.object(catalogID)
	if err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}
	pageID, err := f.firstPage(catalog)
	if err != nil {
		return nil, fmt.Errorf("first page: %w", err)
	}
	page, err := f.object(pageID)
	if err != nil {
		return nil, fmt.Errorf("first page: %w", err)
	}

	sigID, fieldID := nextID, nextID+1
	nextID += 2
	fieldRef := fmt.Sprintf("%d 0 R", fieldID)

	// Reuse the form of an earlier signature so its field survives.
	acroID, hasForm := dictRef(catalog, "AcroForm")
	acroForm := "<< /Fields [] /SigFlags 3 >>"
	if hasForm {
		if acroForm, err = f.object(acroID); err != nil {
			return nil, fmt.Errorf("AcroForm: %w", err)
		}
	} else {
		acroID = nextID
		nextID++
		catalog = setEntry(catalog, "AcroForm", fmt.Sprintf("%d 0 R", acroID))
	}
	acroForm = appendToArray(acroForm, "Fields", fieldRef)
	fieldCount := len(regexp.MustCompile(`\d+\s+\d+\s+R`).FindAllString(acroForm, -1))

	var sig bytes.Buffer
	sig.WriteString("<< /Type /Sig /Filter /Adobe.PPKLite /SubFilter /adbe.pkcs7.detached")
	for _, e := range []struct{ key, value string }{
		{"Reason", reason}, {"Location", location}, {"Name", signerName},
	} {
		if e.value != "" {
			fmt.Fprintf(&sig, " /%s %s", e.key, textString(e.value))
		}
	}
	fmt.Fprintf(&sig, " /M (D:%sZ)", signingTime.UTC().Format("20060102150405"))
	byteRangeAt := sig.Len() + len(" /ByteRange ")
	fmt.Fprintf(&sig, " /ByteRange %s /Contents <", byteRangePlaceholder)
	contentsAt := sig.Len()
	sig.WriteString(strings.Repeat("0", contentsLen))
	sig.WriteString("> >>")

	field := fmt.Sprintf(
		"<< /Type /Annot /Subtype /Widget /F 132 /FT /Sig /Rect [0 0 0 0] /T (Signature%d) /P %d 0 R /V %d 0 R >>",
		fieldCount, pageID, sigID)

	out := bytes.NewBuffer(append([]byte(nil), pdfBytes...))
	if !bytes.HasSuffix(pdfBytes, []byte("\n")) {
		out.WriteByte('\n')
	}
	offsets := map[int]int{}
	write := func(id int, body string) (bodyAt int) {
		offsets[id] = out.Len()
		fmt.Fprintf(out, "%d 0 obj\n", id)
		bodyAt = out.Len()
		out.WriteString(body)
		out.WriteString("\nendobj\n")
		return bodyAt
	}
	sigAt := write(sigID, sig.String())
	write(fieldID, field)
	write(acroID, acroForm)
	write(pageID, appendToArray(page, "Annots", fieldRef))
	write(catalogID, catalog)

	xrefAt := out.Len()
	out.WriteString("xref\n0 1\n0000000000 65535 f \n")
	ids := make([]int, 0, len(offsets))
	for id := range offsets {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		fmt.Fprintf(out, "%d 1\n%010d 00000 n \n", id, offsets[id])
	}
	// Start from the previous trailer so /Info and /ID carry over.
	trailer := regexp.MustCompile(`/(Prev|Size)\s+\d+`).ReplaceAllString(f.trailer, "")
	trailer = setEntry(trailer, "Size", fmt.Sprint(nextID))
	trailer = setEntry(trailer, "Prev", fmt.Sprint(f.startXref))
	fmt.Fprintf(out, "trailer\n%s\nstartxref\n%d\n%%%%EOF\n", trailer, xrefAt)

	p := &placeholder{pdf: out.Bytes(), contents: sigAt + contentsAt}
	gapStart := p.contents - 1             // the '<'
	gapEnd := p.contents + contentsLen + 1 // just past the '>'
	p.byteRange = [4]int{0, gapStart, gapEnd, len(p.pdf) - gapEnd}
	br := p.byteRange
	copy(p.pdf[sigAt+byteRangeAt:], fmt.Sprintf("[%010d %010d %010d %010d]", br[0], br[1], br[2], br[3]))
	return p, nil
}

// textString encodes s as a PDF text string (PDF 7.9.2.2): a literal for
// ASCII, UTF-16BE with a byte-order mark for anything else. Raw UTF-8
// would show up as mojibake in the signature panel.
func textString(s string) string {
	ascii := true
	for _, r := range s {
		if r > 0x7E {
			ascii = false
			break
		}
	}
	if ascii {
		return "(" + strings.NewReplacer(
			`\`, `\\`, "(", `\(`, ")", `\)`, "\n", `\n`, "\r", `\r`,
		).Replace(s) + ")"
	}
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, u := range utf16.Encode([]rune(s)) {
		fmt.Fprintf(&b, "%04X", u)
	}
	b.WriteByte('>')
	return b.String()
}
