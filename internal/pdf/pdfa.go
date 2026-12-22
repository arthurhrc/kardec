package pdf

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// emitXMPMetadata writes the XMP metadata stream the catalog references as
// /Metadata and returns its object ID.
func emitXMPMetadata(ow *objectWriter, doc Document, now time.Time) int {
	xmp := buildXMPPacket(doc, now)
	id := ow.allocID()
	dict := fmt.Sprintf("/Type /Metadata /Subtype /XML /Length %d", len(xmp))
	ow.writeStreamObject(id, dict, []byte(xmp))
	return id
}

// pdfuaSchema declares the pdfuaid namespace. PDF/A only accepts
// properties outside its predefined schemas when the file describes them.
const pdfuaSchema = `<rdf:Description rdf:about=""` +
	` xmlns:pdfaExtension="http://www.aiim.org/pdfa/ns/extension/"` +
	` xmlns:pdfaSchema="http://www.aiim.org/pdfa/ns/schema#"` +
	` xmlns:pdfaProperty="http://www.aiim.org/pdfa/ns/property#">` +
	`<pdfaExtension:schemas><rdf:Bag><rdf:li rdf:parseType="Resource">` +
	`<pdfaSchema:schema>PDF/UA identification schema</pdfaSchema:schema>` +
	`<pdfaSchema:namespaceURI>http://www.aiim.org/pdfua/ns/id/</pdfaSchema:namespaceURI>` +
	`<pdfaSchema:prefix>pdfuaid</pdfaSchema:prefix>` +
	`<pdfaSchema:property><rdf:Seq><rdf:li rdf:parseType="Resource">` +
	`<pdfaProperty:name>part</pdfaProperty:name>` +
	`<pdfaProperty:valueType>Integer</pdfaProperty:valueType>` +
	`<pdfaProperty:category>internal</pdfaProperty:category>` +
	`<pdfaProperty:description>PDF/UA part number</pdfaProperty:description>` +
	`</rdf:li></rdf:Seq></pdfaSchema:property>` +
	`</rdf:li></rdf:Bag></pdfaExtension:schemas></rdf:Description>`

// buildXMPPacket assembles the XMP packet: the PDF/A and PDF/UA
// identifiers that apply, plus the document metadata, which must match
// the /Info dictionary.
func buildXMPPacket(doc Document, now time.Time) string {
	createDate := now.UTC().Format("2006-01-02T15:04:05Z")
	title := xmpEscape(doc.Title)
	author := xmpEscape(doc.Author)
	subject := xmpEscape(doc.Subject)
	keywords := xmpEscape(doc.Keywords)
	var b strings.Builder
	b.WriteString("<?xpacket begin=\"\xEF\xBB\xBF\" id=\"W5M0MpCehiHzreSzNTczkc9d\"?>")
	b.WriteString(`<x:xmpmeta xmlns:x="adobe:ns:meta/" x:xmptk="Kardec PDF Writer">`)
	b.WriteString(`<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">`)
	b.WriteString(`<rdf:Description rdf:about=""`)
	b.WriteString(` xmlns:dc="http://purl.org/dc/elements/1.1/"`)
	b.WriteString(` xmlns:pdf="http://ns.adobe.com/pdf/1.3/"`)
	b.WriteString(` xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/"`)
	b.WriteString(` xmlns:pdfuaid="http://www.aiim.org/pdfua/ns/id/"`)
	b.WriteString(` xmlns:xmp="http://ns.adobe.com/xap/1.0/">`)
	if doc.PDFA {
		b.WriteString(`<pdfaid:part>2</pdfaid:part>`)
		b.WriteString(`<pdfaid:conformance>B</pdfaid:conformance>`)
	}
	if doc.Tagged {
		b.WriteString(`<pdfuaid:part>1</pdfuaid:part>`)
	}
	b.WriteString(`<pdf:Producer>` + producer + `</pdf:Producer>`)
	if keywords != "" {
		b.WriteString(`<pdf:Keywords>` + keywords + `</pdf:Keywords>`)
	}
	b.WriteString(`<xmp:CreateDate>` + createDate + `</xmp:CreateDate>`)
	b.WriteString(`<xmp:CreatorTool>Kardec</xmp:CreatorTool>`)
	if title != "" {
		b.WriteString(`<dc:title><rdf:Alt><rdf:li xml:lang="x-default">`)
		b.WriteString(title)
		b.WriteString(`</rdf:li></rdf:Alt></dc:title>`)
	}
	if author != "" {
		b.WriteString(`<dc:creator><rdf:Seq><rdf:li>`)
		b.WriteString(author)
		b.WriteString(`</rdf:li></rdf:Seq></dc:creator>`)
	}
	if subject != "" {
		b.WriteString(`<dc:description><rdf:Alt><rdf:li xml:lang="x-default">`)
		b.WriteString(subject)
		b.WriteString(`</rdf:li></rdf:Alt></dc:description>`)
	}
	b.WriteString(`</rdf:Description>`)
	if doc.PDFA && doc.Tagged {
		b.WriteString(pdfuaSchema)
	}
	b.WriteString(`</rdf:RDF></x:xmpmeta>`)
	b.WriteString(`<?xpacket end="w"?>`)
	return b.String()
}

// emitOutputIntent writes the ICC profile and the /OutputIntents array
// PDF/A requires, and returns the array's object ID. Without a profile
// from the caller it uses the built-in sRGB one, which matches the RGB
// colors the writer emits.
func emitOutputIntent(ow *objectWriter, doc Document) int {
	profile, n := doc.ICCProfile, doc.ICCProfileN
	if len(profile) == 0 {
		profile, n = srgbProfile(), 3
	}
	if n == 0 {
		n = 3
	}
	// 1. ICC stream object
	iccID := ow.allocID()
	iccDict := fmt.Sprintf("/N %d /Length %d", n, len(profile))
	ow.writeStreamObject(iccID, iccDict, profile)

	// 2. OutputIntent dict referencing the ICC stream
	intentID := ow.allocID()
	intentBody := fmt.Sprintf(
		"<< /Type /OutputIntent /S /GTS_PDFA1 "+
			"/OutputConditionIdentifier (sRGB IEC61966-2.1) "+
			"/RegistryName (http://www.color.org) "+
			"/Info (sRGB IEC61966-2.1) "+
			"/DestOutputProfile %s >>",
		ref(iccID),
	)
	ow.writeObject(intentID, intentBody)

	// 3. /OutputIntents array on the catalog: a 1-element array
	// referencing the dict above.
	arrID := ow.allocID()
	ow.writeObject(arrID, fmt.Sprintf("[%s]", ref(intentID)))
	return arrID
}

// xmpEscape escapes the four characters XML packets cannot carry
// raw inside element bodies. Attribute values would also need
// quote escaping; the helper currently only handles element-body
// contexts since dc:title / dc:creator land there.
func xmpEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		"\"", "&quot;",
	)
	return r.Replace(s)
}

// stableDocumentID derives a 16-byte hex pair the trailer's /ID
// array carries. Inputs are doc.Title + doc.Author + the supplied
// timestamp, MD5'd to produce a stable hash. Two renders of the
// same document with the same SetCreationDate yield byte-identical
// IDs, preserving the reproducibility guarantee shipped in v0.3.
func stableDocumentID(doc Document, now time.Time) (string, string) {
	seed := doc.Title + "\x00" + doc.Author + "\x00" + now.UTC().Format(time.RFC3339Nano)
	sum := md5.Sum([]byte(seed))
	hexed := strings.ToUpper(hex.EncodeToString(sum[:]))
	return hexed, hexed
}
