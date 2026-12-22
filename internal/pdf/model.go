package pdf

// Document is the writer's local input model. It is deliberately decoupled
// from the public kardec.Document so the layout track can populate it
// without circular imports — the renderer never sees blocks or styles, only
// positioned glyph runs.
type Document struct {
	Title        string
	Author       string
	Subject      string
	Keywords     string
	Pages        []Page
	Fonts        []EmbeddedFont
	Images       []EmbeddedImage
	Outlines     []OutlineEntry
	Destinations []NamedDestination
	// PDFA, when true, makes the writer emit XMP metadata declaring
	// PDF/A-2b conformance, attach a /Metadata catalog entry, and
	// write a stable /ID array in the trailer.
	PDFA bool
	// ICCProfile is the embedded sRGB ICC profile bytes used as the
	// destination color space for the OutputIntent. When non-nil and
	// PDFA is true, the writer emits a /GTS_PDFA1 OutputIntent
	// referencing this profile. nil selects the built-in sRGB profile.
	ICCProfile []byte
	// ICCProfileN is the number of color components in ICCProfile
	// (3 for sRGB, 4 for CMYK). Must match the profile bytes;
	// the writer does not validate.
	ICCProfileN int

	// Encryption, when non-nil, opts the document into the
	// Standard Security Handler V=4 R=4 (AES-128). All streams
	// and string literals in the produced PDF are encrypted with
	// per-object keys derived from the supplied passwords, and
	// the trailer carries the /Encrypt indirect-object reference.
	Encryption *Encryption

	// Watermark, when non-nil, stamps a diagonal overlay text on
	// every page after the page's primary content. The most common
	// use is a "DRAFT" or "CONFIDENTIAL" marker; the rendered
	// glyphs sit underneath any future annotations or interactive
	// content but on top of body text and images.
	Watermark *Watermark

	// Tagged opts the writer into PDF/UA-1 lite tagging: every
	// page's content stream is wrapped in a marked-content
	// sequence, the catalog declares /MarkInfo /Marked true plus
	// /StructTreeRoot, and a flat structure tree is emitted with
	// one /P element per page. Lang is the BCP-47 language code
	// written to the catalog's /Lang entry — required by PDF/UA
	// for screen readers and, when empty, omitted (the resulting
	// file declares structure but not language).
	Tagged bool
	Lang   string
}

// Watermark is the writer's local model for a page-overlay text
// stamp. The renderer translates kardec.Watermark into this struct
// at the conversion boundary.
//
// Text is the literal string painted on every page. FontID indexes
// into Document.Fonts (typically the body font). FontSize is in
// points. Color is the device-RGB fill. Opacity is in [0, 1] and
// activates an /ExtGState resource so the stamp blends with the
// underlying content rather than obscuring it. AngleDeg is the
// counter-clockwise rotation in degrees applied around the page
// centre — 45° for the canonical diagonal "DRAFT" overlay.
type Watermark struct {
	Text     string
	FontID   int
	FontSize float64
	Color    Color
	Opacity  float64
	AngleDeg float64
}

// Encryption configures the PDF Standard Security Handler. UserPwd
// is what a reader prompts for to OPEN the document; OwnerPwd
// authorises bypassing the permissions. Empty UserPwd produces a
// "permissions-only" PDF anyone can open but only the owner
// password can re-edit / re-print.
//
// Permissions is the OR of the AllowXxx bits. Spec §7.6.3.2 Table
// 22 — Kardec follows the bit numbering exactly.
type Encryption struct {
	UserPwd     string
	OwnerPwd    string
	Permissions int32
	AES256      bool // V=5 / R=6 instead of V=4 / R=4
}

// Permission bits for the standard security handler /P entry.
// Kardec mirrors the spec layout (§7.6.3.2 Table 22) with
// readable Go names. Bits 1-2, 7-8, and 13-32 are reserved-must-
// be-1 per the spec; pdfBaseP folds them in by default so
// hand-constructed P values stay valid.
const (
	pdfBaseP            = -3904 // bits 7, 8, 13-32 set; reserved
	PermissionPrint     = 1 << 2
	PermissionModify    = 1 << 3
	PermissionCopy      = 1 << 4
	PermissionAnnotate  = 1 << 5
	PermissionFillForms = 1 << 8
	PermissionAccess    = 1 << 9
	PermissionAssemble  = 1 << 10
	PermissionPrintHigh = 1 << 11
)

// NamedDestination is one entry in the PDF's /Dests dictionary. Name
// is the lookup key (referenced from /GoTo actions); PageIndex is
// 0-based into Document.Pages; Y is the destination's Y coordinate
// in PDF user space (bottom-left origin).
type NamedDestination struct {
	Name      string
	PageIndex int
	Y         float64
}

// OutlineEntry is one bookmark in the PDF's `/Outlines` tree.
// Children are indented one level under their parent in the reader's
// sidebar. PageIndex is 0-based into Document.Pages; Y is the
// destination's Y coordinate in PDF user space (bottom-left origin).
//
// Most documents derive these from heading blocks: an H1 becomes a
// top-level entry; an H2 nests as a child; deeper headings continue
// the chain. The renderer track shapes the tree before populating
// Document.Outlines.
type OutlineEntry struct {
	Title     string
	PageIndex int
	Y         float64
	Children  []OutlineEntry
}

// Page is one rendered page in PDF user space (1/72 inch). Width and Height
// are in points and become the page's /MediaBox. Items carries text show
// operations; Images carries raster image draws. Both lists are emitted in
// document order — text renders against the same coordinate system as
// images, both with origin at the bottom-left corner.
type Page struct {
	Width, Height float64
	Items         []TextItem
	Images        []ImageDraw
	Rects         []RectDraw
	Links         []LinkAnnot

	// Background is painted before everything else.
	Background *ImageDraw

	// StructBlocks groups adjacent text/image draws into PDF/UA
	// structure blocks. Empty list means "untagged or single-P
	// page" — the writer falls back to wrapping the whole content
	// stream in one /P MCID. When non-empty, the writer emits one
	// marked-content sequence per block, each with its own role
	// and MCID, and structtree.go emits one StructElem per block.
	StructBlocks []StructBlock
}

// StructBlock is one PDF/UA-tagged region inside a page. Role is
// the structure type (P, H1..H6, Figure, Table, TR, TD, TH, Sect,
// …). A leaf block carries the Item / Image ranges it owns; an
// inner block carries Children only (no own MCID — the children
// own theirs). The writer recurses through Children to build the
// PDF /StructElem hierarchy.
//
// Empty image range (Start == End == 0) means "no images". Empty
// item range with non-empty Children means "container element".
type StructBlock struct {
	Role       string
	ItemStart  int
	ItemEnd    int
	ImageStart int
	ImageEnd   int
	Children   []StructBlock

	Alt     string // text alternative for figures and formulas
	ColSpan int    // columns a TD / TH covers; 0 and 1 mean one
	Link    int    // for Link leaves, 1-based index into Page.Links
}

// IsLeaf reports whether the block owns its own MCID range
// (Items or Images) and has no nested children. Leaves emit one
// BDC/EMC sequence in the content stream and one StructElem
// referencing its MCID.
func (b StructBlock) IsLeaf() bool { return len(b.Children) == 0 }

// LinkAnnot is one rectangular hyperlink area on a page. The
// rectangle is in PDF user-space (bottom-left origin). When URI is
// non-empty the link emits a /URI external action; when DestName is
// non-empty it emits a /GoTo /D action targeting a named destination
// from Document.Destinations. URI takes precedence if both are set —
// callers should set exactly one.
type LinkAnnot struct {
	X, Y     float64 // bottom-left of the clickable rectangle
	W, H     float64 // width and height in points
	URI      string  // external URL; mutually exclusive with DestName
	DestName string  // named destination key; resolves through /Dests
	Text     string  // visible text, the annotation's description
}

// ImageDraw positions one previously-embedded image on a page. X and Y are
// the bottom-left of the image in user space; W and H are its rendered
// width and height in points. ImageID indexes into Document.Images.
type ImageDraw struct {
	X, Y    float64
	W, H    float64
	ImageID int
}

// RectDraw paints a filled rectangle on a page. X and Y are the
// bottom-left of the rectangle in user space; W and H are its width and
// height in points. The rectangle is filled (not stroked) with Color in
// the device-RGB color space.
//
// Used by the math layout engine for fraction bars and square-root
// overlines, and available for any other primitive that needs a thin
// horizontal or vertical rule.
type RectDraw struct {
	X, Y  float64
	W, H  float64
	Color Color
}

// TextItem is one show-text operation. X and Y use PDF user space with
// origin at the bottom-left corner of the page; the layout engine — which
// natively works in top-left-origin space — converts via:
//
//	pdfY = pageHeight - layoutY - itemAscent
//
// FontID indexes into Document.Fonts. FontSize is in points.
type TextItem struct {
	X, Y     float64
	Text     string
	FontID   int
	FontSize float64
	Color    Color
}

// Color is the writer's local sRGB triple. The public package mirrors
// kardec.Color one-to-one onto this type at the conversion boundary in
// Document.toPDFModel; keeping a separate type in internal/pdf prevents
// the import cycle that would arise from depending on the root package.
type Color struct {
	R, G, B uint8
}

// EmbeddedFont carries a font's display name and its raw TrueType
// bytes. KeepGIDs (when non-nil) opts the writer into glyf-table
// subsetting: every glyph not in the set is zeroed out before
// embedding so the FontFile2 stream compresses to a fraction of
// the full TTF. nil keeps the legacy "embed the entire font"
// behaviour, which is still the safer choice for documents that
// register a font without a known glyph-usage profile.
type EmbeddedFont struct {
	Name     string
	TTFData  []byte
	KeepGIDs map[uint16]bool
}

// ImageEncoding selects how an EmbeddedImage is written into the PDF.
// JPEG payloads pass through the DCTDecode filter unchanged; raw RGB
// (24-bit per pixel, no alpha) is written through FlateDecode. PNG
// inputs are decoded into raw RGB by the renderer track and embedded
// using ImageRawRGB.
type ImageEncoding uint8

const (
	// ImageJPEG embeds the original JPEG bytes verbatim using
	// /Filter /DCTDecode. Bits-per-component is fixed at 8 and the
	// color space is always /DeviceRGB.
	ImageJPEG ImageEncoding = iota + 1
	// ImageRawRGB embeds packed 8-bit RGB triples (no alpha) using
	// /Filter /FlateDecode. Width and Height describe the pixel grid
	// in Data: len(Data) must equal Width*Height*3.
	ImageRawRGB
	// ImageSVGForm embeds the image as a vector Form XObject
	// (/Subtype /Form). Data contains the PDF graphics-operator
	// stream produced by the SVG converter; WidthPx / HeightPx
	// double as the bounding-box upper-right corner (in PDF user
	// space units, treated as natural points). The writer emits
	// the object with /BBox, /Resources, and the /Length plus
	// optional /FlateDecode filter — no /ColorSpace, no
	// /BitsPerComponent.
	ImageSVGForm
)

// EmbeddedImage carries one raster image's payload and pixel geometry.
// Multiple ImageDraw entries can reference the same EmbeddedImage so a
// document re-using a logo only embeds the bytes once.
type EmbeddedImage struct {
	WidthPx  int
	HeightPx int
	Encoding ImageEncoding
	// Data is either the original JPEG (ImageJPEG) or packed RGB
	// triples (ImageRawRGB). The writer applies the appropriate
	// /Filter when emitting the XObject.
	Data []byte
	// Gray marks a single-channel JPEG.
	Gray bool
}
