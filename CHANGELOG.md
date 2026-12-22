# Changelog

All notable changes to Kardec are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project
uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed

- **cli**: `kardec version` prints the version instead of `dev`.

## [1.1.0] — 2026-12-22

> **Signatures made with 1.0.0 are invalid.** They fail verification, and
> some readers cannot open the signed file. Sign those documents again with
> 1.1.0.
>
> **Page content moves down by about one line.** Check documents with a fixed
> layout before upgrading; see "Changed output" below.

This release fixes features that did not work in 1.0.0: signatures did not
verify, tables were drawn one line off, long table rows lost text, and pie
charts were empty. Everyone should upgrade, and 1.0.0 is retracted: `go get`
warns about it, and projects that use it keep building.

Code written for 1.0.0 compiles unchanged. No public identifier was removed
or changed signature.

### Changed output

Same code, different PDF. Review documents with a fixed layout:

- Text moves down by about one line, to where the margins say it starts.
- Headings no longer stay alone at the bottom of a page, and footnotes no
  longer cover the text, so page breaks can move.
- Tables with borders or shading have cell padding (4pt and 2pt).
  `CellPadding(0, 0)` restores the old spacing.
- Fonts are subset. `DisableFontSubsetting` embeds them whole.
- A newline inside a text run breaks the line.
- `EnablePDFA` and `SetEncryption` together produce an encrypted file that
  does not claim PDF/A, with a warning. PDF/A forbids encryption.

### Fixed

- **sign**: signatures verify. The content was hashed twice, and
  `/ByteRange` included the delimiters of `/Contents`.
- **sign**: signing no longer replaces the document catalog. In files with
  more than ten objects it was overwritten with another object, and strict
  readers such as pypdf and veraPDF could not open the result.
- **sign**: signing twice keeps both signatures valid.
- **sign**: encrypted input returns `ErrEncrypted` instead of a corrupt file,
  and truncated input returns an error instead of panicking.
- **tables**: text sits inside its row and header shading behind the header.
- **tables**: a row taller than the page is split instead of cut off.
- **tables**: repeated headers keep the header style.
- **layout**: footnotes reserve their space and wrap.
- **layout**: lists keep their indentation across pages, and wrapped lines
  align with the text.
- **layout**: `KeepTogether` no longer misplaces content in multi-column
  pages.
- **layout**: `Style.KeepWithNext`, `KeepTogether` and `PageBreakBefore` take
  effect.
- **layout**: no line runs past the margin, with either line breaker. Long
  URLs wrap, and are not hyphenated.
- **layout**: page numbers in the table of contents are aligned, and
  `{{totalPages}}` leaves no gap.
- **layout**: headers and footers keep color, links and decorations.
- **layout**: `{{date}}` follows `SetCreationDate`.
- **layout**: footnote markers are superscript.
- **text**: words are spaced as measured. "AVATAR To" printed as "AVATARTo".
- **text**: hyphenation follows the document language.
- **math**: square roots, subscripts and denominators are placed correctly.
- **chart**: pie charts draw their slices, and all charts show their text.
- **chart**: line charts label the axis with the values actually plotted.
- **svg**: text, arcs, smooth curves, transforms, `style` and `rgb()`.
- **images**: grayscale and CMYK JPEGs show the right colors.
- **images**: the page background is painted under borders and shading.
- **PDF/A**: documents with links pass validation, and no external color
  profile is needed.
- **PDF/UA**: tagged documents pass validation, including
  `examples/tagged`.
- **encryption**: bookmark titles and the language are encrypted.
- **metadata**: accented titles and bookmarks use the encoding PDF requires.
- **templates**: the invoice table uses the page width.

### Added

- `sign.Options.Signer`, for keys in smart cards, HSMs and KMS, RSA or ECDSA;
  `sign.ErrEncrypted`
- `EncryptionOptions.Algorithm` with `EncryptAES128` and `EncryptAES256`
- `TableBuilder.CellPadding`, `Table.CellPadding`
- `ImageBuilder.Alt`, `Image.AltText`
- `Document.SetLanguage`, `Document.Language`
- `Document.AddWarning`; `Warnings` reports characters without a glyph and
  what a tagged document lacks
- `Run.WithText`
- `cmd/conformance` and a CI job that checks output with veraPDF, pyHanko,
  QPDF, MuPDF and pypdf

### Performance

- A 100-page report renders in about 0.3 s, down from 2.3 s or more, with a
  quarter of the memory.
- `kardec.New` no longer parses the bundled fonts each time.

### Dependencies

- `tdewolff/canvas` and its 22 indirect modules are gone. Four direct
  dependencies remain, with no indirect ones.
- The minimum Go version is 1.22, tested in CI. 1.0.0 required 1.26.

## [1.0.0] — API freeze

v1.0 is the API freeze. No code changes from v0.26 — this release
exists to mark the public surface as stable: every type, function,
and method exposed at v1.0 is committed to staying signature-
compatible through the v1.x line. Breaking changes require a v2.0
major bump.

### Stability commitments

- **Document API** — `New`, `NewWithSetup`, `Heading`, `Paragraph`,
  `Image`, `Table`, `Math`, `InlineMath`, `Footnote`,
  `KeepTogether`, `TableOfContents`, plus the setter/builder
  surface (`SetTitle`, `SetAuthor`, `SetTagged`, `SetEncryption`,
  `SetWatermark`, `SetLineBreakAlgorithm`, `SetBackgroundImage`,
  `FirstPageHeader` / `EvenPageHeader`, …).
- **Inline runs** — `Text`, `Bold`, `Italic`, `Underline`,
  `Strikethrough`, `Link`, `Colored`, `InlineMath`,
  `Document.Footnote`, `Document.Cite`, `Document.Ref`,
  `Document.RefPage`.
- **Output API** — `Document.Render(path)`, `Document.RenderTo(w)`,
  `Document.Bytes()`.
- **Companion subpackages** — `kardec/render`, `kardec/httpx`,
  `kardec/templates`, `kardec/chart`, `kardec/sign`.
- **PDF output format** — produced PDFs continue to open in
  Acrobat / Foxit / Chrome / Edge / Firefox / pdftotext through
  the v1.x line.
- **Byte-reproducibility** — `Document.SetCreationDate(t)` plus
  identical input produce byte-identical output (excluding the
  `kardec/sign` path, which intentionally carries fresh PKCS#7
  nonces per signature).

### What is NOT promised

The internal packages (`internal/pdf`, `internal/layout`,
`internal/typography`, `internal/svg`, `internal/math`,
`internal/mathlayout`, `internal/hyphenation`) remain unstable —
they have always been and stay so. Callers reaching into
`internal/` get whatever they deserve.

A small set of deprecated friend-package seams stay public
because no architectural alternative exists without a v2 refactor:
`SetRenderImpl`, `Document.FontRegistry()`, `Document.MathFont()`,
`Document.WatermarkResolved()`, `Run.MathSource()`. The
`// Deprecated:` doc comments stay on them.

### Carrying forward from v0.26 unchanged

Everything documented in the [0.26.0], [0.25.0], [0.24.0],
[0.23.0], [0.22.0], [0.21.1], [0.21.0]–[0.1.0] sections below.
The library shipped 27 minor releases between v0.1 and v0.26;
v1.0 freezes that surface.

## [0.26.0]

### Added

- **`kardec/sign` subpackage.** Attaches a PKCS#7 detached
  signature to a kardec-rendered PDF so Adobe Acrobat reports
  the document as "Signed by X". Implements PDF 12.8: emits a
  `/Sig` dict with `/SubFilter /adbe.pkcs7.detached`,
  `/ByteRange` covering the whole file except `/Contents`, plus
  the `/AcroForm` + `/SigFlags 3` catalog wiring readers expect.
- **`sign.Apply(pdfBytes, Options{...})` API.** Required: an
  `*rsa.PrivateKey` and an `*x509.Certificate`. Optional:
  `CertChain` (intermediate CAs), `Reason` / `Location` /
  `SignerName` (surfaces in Acrobat's signature panel), and a
  `SigningTime` override for partially-deterministic output.
- **`examples/signature`.** End-to-end demo: render a contract,
  generate an ephemeral RSA-2048 self-signed cert, apply the
  signature, write the signed PDF. Production callers swap the
  ephemeral cert for an ICP-Brasil cert loaded from a smart
  card / HSM / encrypted file.

### Implementation

- The incremental-update path (PDF 7.5.6) appends the new signature
  objects + a patched catalog without touching the original PDF
  body — existing xref offsets stay valid via the new xref's
  `/Prev` link.
- PKCS#7 SignedData ASN.1 encoding uses
  `github.com/digitorus/pkcs7` (the maintained fork of
  mozilla-services/pkcs7) — pure Go, well-tested, the right
  trade-off vs writing CMS encoding by hand.

### Notes

Signed-PDF output is **not byte-reproducible** because every
signature carries fresh PKCS#7 nonce + RSA padding. Reprocheck
still passes for the unsigned render; `sign.Apply` is the layer
that introduces randomness. Pass `Options.SigningTime` to fix
at least the timestamp.

## [0.25.0]

### Added

- **`kardec/chart` subpackage.** Pure-Go SVG chart renderer for the
  three most common engineering-report chart types:
  - `chart.Bar(BarChart{...})` — vertical bars with numeric Y axis.
  - `chart.Line(LineChart{...})` — multi-series polylines with legend.
  - `chart.Pie(PieChart{...})` — sectors with side legend + percentages.

  Each `.Render(width, height)` returns SVG bytes that flow through
  `Document.Image` → vector Form XObject. Stays sharp at any
  rendered size. `DefaultPalette` ships 8 printer-safe colors;
  callers override via the `Palette` field.
- **`examples/chart`.** Bar + line + pie demo, ~5 LoC per chart.

### Fixed

- **`.gitignore` PDF leak.** The previous `!examples/**/*.pdf`
  exception undid the `*.pdf` rule, so running an example
  locally and then `git add -A` would commit the rendered PDF.
  Removed the exception. PDFs are build artefacts in a library
  repo; the example's `main.go` is the source of truth, not the
  output PDF.

## [0.24.0]

### Added

- **PDF/UA strict structure tree.** Tagged documents now emit a
  full hierarchical structure tree that strict validators
  (veraPDF, PAC) accept:
  - **`Table` > `TR` > `TD` / `TH`** nesting. Tagged tables
    produce one `Table` container with one `TR` child per row,
    each row carrying one `TD` (body) or `TH` (header) child per
    cell. Replaces the v0.23 flat-by-cell tagging.
  - **`Sect` groupings around H1 boundaries.** Every H1 starts a
    new `Sect` container that absorbs the following blocks
    (P, H2-H6, Figure, Table) until the next H1. Screen readers
    walking the tree can collapse / expand entire chapters.
- **`StructBlock.Children` model.** The flat `pdf.StructBlock`
  gains `Children []StructBlock` and a recursive emit path.
  Inner blocks (Table, TR, Sect) carry only `Children` — no
  MCID. Leaves carry the Item / Image ranges they own. Pre-order
  traversal assigns IDs and MCIDs, so the per-page ParentTree
  keeps resolving correctly.
- **Layout cell metadata.** `pageCursor` gains `curTableID`,
  `curRowIdx`, `curColIdx` markers that flow on every PlacedItem
  emitted inside a table cell. The render adapter folds
  consecutive cells with the same `TableID` into a `Table`
  container, splitting them into TR rows by `RowIdx`.

### Tests

`render/strict_struct_test.go` asserts:
- `/S /Table` = 1, `/S /TR` = 2, `/S /TH` = 2, `/S /TD` = 2 for
  a 2-row, 2-col tagged table.
- `/S /Sect` = 2 for a tagged document with two H1s.
- Untagged output stays leak-free (no `/Table`, `/TR`, `/TH`,
  `/TD`, `/Sect` in the byte stream).

### Notes

Sect groupings are per-page (not yet cross-page). Within a page,
H1 boundaries open / close Sect containers; multi-page chapters
appear as separate Sect containers per spanned page. The
cross-page model lands once the writer surfaces document-level
StructBlock state through the page-emission loop — queued as
v0.24.x.

## [0.23.0]

### Added

- **Hyphenation pt-BR / es / fr.** Three new Liang pattern subsets
  ship alongside the v0.11 English one. `pt-BR` covers open-
  syllable splits + the `ch / lh / nh` digraph exceptions;
  `es` covers `ch / ll`; `fr` covers `ch / ph / th`. Region
  aliases normalise (`pt-BR` → `pt`, `en-US` → `en`), and the
  Register API still merges full pattern sets when callers want
  the upstream `~6000-pattern` table.
- **Section background image.** `Document.SetBackgroundImage(data)`
  paints an image behind every page in the section. Format auto-
  detects (PNG / JPEG / SVG); the bytes are deduped across pages
  so a multi-page section shares one Form XObject. Common use:
  letterhead, decorative borders, certificate watermarks too large
  for `SetWatermark` text stamps.
- **Header / footer variants.** `FirstPageHeader` / `FirstPageFooter`
  and `EvenPageHeader` / `EvenPageFooter` let callers split chrome
  between the cover page, recto pages, and verso pages. Empty
  call suppresses the default — typical "cover with no running
  header" pattern. Internal `Has*` flags distinguish "no override"
  from "explicit empty".
- **QR codes.** `Document.QRCode(data, level, size)` emits a QR
  code as a vector SVG → Form XObject. Stays sharp at any
  rendered size. `QRErrorLevel` (Low / Medium / Quart / High)
  maps to QR spec L/M/Q/H redundancy tiers. Uses `rsc.io/qr`
  (Russ Cox, pure Go, MIT) — the only v0.23 dependency addition.
- **Table cell roles.** `placeTableRow` now tags every cell glyph
  with `BlockRoleTD` (body) or `BlockRoleTH` (header row).
  Validators walking the structure tree see real cell semantics;
  screen readers announce the right role. Flat tagging (no
  /Table > /TR > /TD nesting); full hierarchy deferred to v0.24
  along with cross-page Sect groupings.
- **Templates library.** New top-level `templates` package ships
  three scaffolds:
  - `templates.Invoice(data)` — invoice with line items, tax,
    totals.
  - `templates.Certificate(data)` — one-page completion
    certificate.
  - `templates.Report(data)` — cover + optional TOC + sectioned
    body.

  Each takes a strongly-typed struct and returns
  `*kardec.Document` ready to render. Callers chain
  `SetWatermark` / `SetEncryption` / `SetTagged` on top before
  rendering.

### Examples

- `examples/qrcode` — four error-correction tiers + a PIX-style
  payload.
- `examples/bookstyle` — background-image letterhead + first-page
  suppression + verso/recto running heads.
- `examples/templates_invoice` — invoice from template in 5 lines.

### Notes

Two PDF/UA strict items remain deferred to v0.24:

- Full `/Table > /TR > /TD/TH` nesting. Today's flat-by-role
  tagging is enough for screen readers and most validators but
  not strict PDF/UA-1.
- Nested `Sect` groupings across pages. Requires `StructBlock`
  to gain `Children []StructBlock` and a cross-page hierarchy
  builder.

Neither is a blocker for v1.0 — both polish a tier of strict
validation few users actually run.

## [0.22.0]

### Added

- **Body text Identity-H.** TrueType body fonts now emit as Type 0
  composite fonts with `/Encoding /Identity-H` and a CIDFontType2
  descendant. Every Unicode codepoint the source TTF supports is
  renderable; the v0.16+ "Δ → ?" silent substitution disappears.
  PDF size grows by one byte per glyph in the content stream and
  compresses away under FlateDecode.
- **PDF/UA per-block roles.** `SetTagged(lang)` now emits one
  StructElem per heading / paragraph / figure with the correct
  role (`H1`–`H6`, `P`, `Figure`) instead of the v0.17 lite form
  that wrapped each whole page in one `/P`. Layout's
  `BlockRole` flows through `pdf.Page.StructBlocks` to the writer.
- **Encrypted strings.** `/Encrypt` declares `/StmF /StdCF /StrF
  /StdCF` so AESV2 covers Title, Author, Subject, Keywords, link
  `/URI`s alongside streams. The new `encryptString` helper
  handles per-object key derivation per PDF 7.6.3.4 algorithm
  1.A. Strict regulators that demanded Title confidentiality now
  see a fully encrypted document.
- **Examples for v0.15–v0.21 features.** New runnable examples:
  `examples/encryption`, `examples/watermark`, `examples/svg`,
  `examples/tagged`, `examples/inlinemath`. Each is ~30–50 LoC.
- **Fuzz tests for parsers.** Math (`internal/math`), SVG
  (`internal/svg`), and Markdown (`fuzz_markdown_test.go`)
  parsers all run under `go test -fuzz`. ~180K execs each in a 3s
  sweep, no panics.
- **`MIGRATING.md` v0.22 section.** Lists every removed
  identifier with a sed-style codemod hint.

### Removed

Final removal pass of v0.x-only deprecated identifiers. Each had
a 1:1 replacement and shipped `// Deprecated: … Removed at v1.0`
since v0.10:

- `BordersNone` / `BordersHorizontal` / `BordersAll` →
  `TableBordersNone` / `TableBordersHorizontal` / `TableBordersAll`
- `AlignLeftCol` / `AlignCenterCol` / `AlignRightCol` /
  `AlignDecimalCol` → `WithAlignment(AlignLeft / AlignCenter /
  AlignRight / AlignDecimal)`
- `Cells(runs...)` → `NewCell(runs...)`
- package-level `Footnote(d, body)` and
  `FootnoteWithMarker(d, marker, body...)` → `d.Footnote(body)` and
  `d.FootnoteWith(marker, body...)`
- `Document.NewSectionWithSetup(setup)` →
  `Document.NewSection(setup)`
- `Document.PDFA(on ...bool)` → `Document.EnablePDFA()` /
  `Document.DisablePDFA()`
- `Document.SubsetFonts(on ...bool)` →
  `Document.EnableFontSubsetting()` / `Document.DisableFontSubsetting()`

Internal cleanup: `internal/pdf/winansi.go` and
`internal/pdf/tounicode.go` deleted — the WinAnsi machinery had
no production callers after the Identity-H migration.

### Notes

Friend-package seams (`SetRenderImpl`, `FontRegistry`, `MathFont`,
`WatermarkResolved`, `Run.MathSource`) stay deprecated but
exported because there is no alternative without an
architectural restructure. `// Deprecated:` doc-comments warn
callers in pkg.go.dev.

Strict PDF/UA-1 conformance still wants nested Sect groupings
and table TR/TD/TH; queued for v0.22.x.

## [0.21.1]

### Fixed

Eight visual-rendering bugs that spanned every release from v0.1
through v0.21. Each fix is small; the impact was that every PDF
Kardec ever rendered looked broken in a real reader. The 90+
existing tests asserted byte structure (presence of `/Subtype
/Type0`, `/Encrypt`, `/MarkInfo`, …) but never checked rendered
output, so the bugs went unnoticed across every minor release.

- **Canvas font units.** `canvasFont.face` and `latinModernMath.face`
  passed `sizePt*mmPerPoint` to `canvas.Face`. canvas accepts
  points; the multiplication produced fonts at 1/2.83 the
  requested size. Advance widths followed, so words emitted at
  `/F1 24 Tf` carried `Tj`-positions appropriate for an 8.5-pt
  font and overlapped one another visibly. Empirical probe:
  `Face(24).TextWidth("M")` returns 7.05 mm = 20 pt, matching the
  expected advance for a 24 pt Liberation Sans-Bold "M".
- **`/Dests` dictionary keys.** Emitted `(literal-string)` keys
  where PDF 7.3.7 demands `/Name` objects. Strict parsers
  (poppler) rejected with "Dictionary key must be a name object";
  Acrobat silently skipped the lookup so internal navigation
  links never resolved. New `escapePDFName` helper hex-escapes
  reserved characters per spec 7.3.5.
- **`/A /D` action target.** Same shape mismatch: link
  annotations carried `/D (string)` where the now Name-keyed
  `/Dests` dict needs `/D /name`. Internal links and TOC text
  jumps never resolved.
- **Form XObject `cm` matrix.** Image draws used `cm [W 0 0 H X
  Y]` — correct for raster Image XObjects which sit in the unit
  square, wrong for Form XObjects that already declare their own
  `/BBox`. SVG `/BBox [0 0 60 60]` then ate a further 60× scale,
  putting the drawing thousands of points off-page. Now divides
  by `imageHandle.Width` / `imageHandle.Height` for forms.
- **`layoutGlyphRun` tokenisation.** Iterated rune-by-rune. `\int`
  → `\`, `i`, `n`, `t` → glyph "i", glyph "n", glyph "t" rendered
  as plain text. Same for `\pi`, `\infty`, `\alpha`. New
  `tokeniseGlyphRun` keeps backslash-prefixed commands as a
  single token so `font.GlyphFor` resolves them to the LaTeX
  symbol's Unicode codepoint.
- **`emitMathBox` coordinate convention.** The recursion
  conflated parent-baseline and box-top-left semantics;
  sub/superscripts collapsed onto the base glyph's row.
  Refactored to pure top-left coordinates so the Box convention
  documented in `internal/mathlayout` is followed end-to-end.
- **Inline-math baseline alignment.** `mathTop` formula included
  `line.ascent` inappropriately; math glyphs sat ~10 pt below the
  surrounding text on the same line. Correct anchor is
  `mathTop = baselineY − mathBox.Height`: math baseline aligns
  with surrounding text baseline.
- **Stretchy radical.** The fixed-size √ glyph at sizePt was
  shorter than a radicand carrying sub/superscripts; the glyph
  and the overline were visibly detached. Without OpenType MATH
  stretchy variants, scale the √'s point size up by
  `bodyAscent / radAscent` so its top reaches the overline.
- **Markdown soft-line-break.** `walkInline` honoured the
  `*ast.Text` content but not the soft-break flag goldmark
  records on the same node via `SoftLineBreak()`. CommonMark
  §6.8 says soft breaks render as a space; we silently joined
  the words. Adds a `Text(" ")` run after any text node carrying
  a break flag.

### Notes

Latin-1+ characters (Δ, Ω, Greek capitals, …) still emit as `?`
in plain-text mode because the writer encodes through WinAnsi
(CP1252). The math font already uses Type 0 / Identity-H so math
content is fine; migrating the body-text path needs a wider
refactor and is queued for v1.0 consideration.

## [0.21.0]

### Added

- **Inline math as a Run-level constructor.**
  `kardec.InlineMath(src)` returns a Run carrying a LaTeX
  expression that the layout engine threads through the math
  parser + math layout in inline (non-display) style. The
  resulting glyph stream lives inside a single non-breakable
  token so the math expression sits on the body baseline next
  to surrounding text instead of breaking onto its own line:
  `Paragraph(Text("By Pythagoras, "), InlineMath("a^2+b^2=c^2"),
  Text(" for any right triangle."))`.
- **shapeRuns now resolves the math face.** `placeTextBlock`
  threads the document into shaping so `doc.MathFont()` is read
  exactly once per paragraph; non-paragraph callers (footnotes,
  leaders, table cells, TOC entries, section chrome) pass nil
  since math runs aren't expected in those contexts.

### Notes

v0.21.0 limitations queued for v0.21.x:

- Parse failures inside an `InlineMath` run drop the run
  silently rather than emitting a `[math: <error>]` plain-text
  fallback like display math does.
- Inline-math tokens are non-breakable; very long expressions
  may overflow the column rather than wrapping at internal
  glue points.
- Table cells / footnotes / leaders / TOC entries / section
  chrome can carry InlineMath syntactically but render as no-ops
  because those callsites pass a nil math face. Wiring them
  through is mechanical and lands as needed.

## [0.20.0]

### Added

- **Per-page diagonal watermark with alpha blending.**
  `Document.SetWatermark(text, opts...)` stamps a configurable
  overlay on every page after primary content is drawn — the
  classic "DRAFT" / "CONFIDENTIAL" use case lands in two lines.
  `WatermarkOptions` exposes `Color`, `Opacity`, `AngleDeg`, and
  `FontSize`; defaults give a 30 % gray, 45° diagonal at 60 pt.
  Fully opaque (`Opacity == 1`) skips the `/ExtGState` alpha
  object so the page resource dict stays minimal.
- **Body-text-independent font inclusion.** The watermark face is
  guaranteed to land in every page's `/Font` dict via
  `ensureFontIncluded`, so a stamp on a graph-only page still
  renders the right glyphs instead of `.notdef` boxes.

### Notes

The watermark uses the registry's default body face. A future
v0.20.x will accept an explicit family/weight/style triple plus
optional rendering modes (stroke-only outlines, multi-line
stamps). Watermarks remain document-level only — per-section
overrides land at the same time.

## [0.19.0]

### Added

- **SVG image embed as PDF Form XObject.** SVG payloads are now
  recognised by `Document.Image()` alongside JPEG and PNG and
  embedded as vector Form XObjects (`/Subtype /Form`) so the
  drawing stays sharp at any rendered size. The new
  `internal/svg` package converts the supported subset of SVG
  into the PDF graphics-operator stream the form's content
  stream consumes; sizing, alignment, and KeepTogether-with-
  caption flow through the same `ImageBuilder` callers already
  use for raster images.
- **SVG support — v0.19.0 lite scope.** `<svg>` root with
  `width` / `height` / `viewBox`; `<rect>`, `<circle>`,
  `<ellipse>`, `<line>`, `<polyline>`, `<polygon>`; `<path>`
  with `M/L/H/V/C/Q/Z` (absolute + relative; quadratic
  promoted to cubic); `<g>` nesting with paint inheritance for
  `fill`, `stroke`, `stroke-width`, and the opacity family;
  colours as `#rgb`, `#rrggbb`, `none`, plus a curated
  named-colour palette.

### Notes

Out of scope in v0.19.0 (silently dropped): SVG transforms
(`translate`, `scale`, `rotate`, `matrix`), gradients, patterns,
masks, `clipPath`, `<defs>` / `<use>`, `<text>`, `<image>`, and
arc commands (`A`/`a`). v0.19.x will close gaps as real-world
content asks for them — transforms first, since they're the
single biggest blocker for icons exported by mainstream design
tools.

## [0.18.0]

### Added

- **Knuth-Plass optimum-fit line breaker (behind a feature flag).**
  `Document.SetLineBreakAlgorithm(kardec.LineBreakOptimal)` opts
  paragraph and table-cell layout into the dynamic-programming
  optimum-fit algorithm: every break candidate is scored as
  `(linePenalty + badness)²` and the path of breakpoints with
  the lowest summed cost is chosen. Whitespace distributes more
  evenly, justified text shows fewer rivers, and "loose" last
  lines disappear. Glue model: stretch = width × 1.0, shrink =
  width × 0.33, max ratio 1.0. Default stays `LineBreakFirstFit`
  (greedy + Knuth-Liang hyphenation) so every prior release
  renders byte-for-byte unchanged.
- **`Engine.Algorithm` propagation.** The internal layout engine
  now carries a `LineBreakAlgorithm` field; the package-level
  `Layout(doc, fonts)` reads `doc.LineBreakAlgorithm()` and
  forwards it. `placeTextBlock` and `placeTableRow` dispatch
  through `e.breakLines` so the choice flows through every
  paragraph-shaped block (including table cells).

### Notes

Hyphenation candidates inside long words are not yet woven into
optimal-mode DP — overflowing paragraphs fall back to the greedy
breaker per-paragraph so the existing `tryHyphenate` path still
applies. v0.18.x will add the hyphen penalty path so optimal mode
can break inside long words too.

## [0.17.0]

### Added

- **PDF/UA-1 lite tagging.** `Document.SetTagged(lang)` opts the
  document into structure-tag emission: catalog gains
  `/MarkInfo << /Marked true >>`, `/StructTreeRoot`, and `/Lang
  <lang>`; every `/Page` dict carries `/StructParents` plus
  `/Tabs /S` so screen readers walk annotations in structure
  order. Each page's content stream is wrapped in `/P
  <</MCID 0>> BDC ... EMC` and bound to a per-page `/P`
  StructElem through a freshly emitted ParentTree. Untagged
  documents render exactly as before — none of the new objects
  appear unless `SetTagged` is called.
- **`Document.DisableTagging` / `Document.Tagged()` accessors.**
  Round-trip the language code and let templating layers
  conditionally toggle tagging.

### Notes

v0.17.0 ships the document-level scaffolding only. v0.17.x will
add per-block role classification (H1–H6, Figure with `/Alt`,
Table TR/TD, list items) once the layout engine plumbs per-block
markers through `PlacedItem`. The current tree is enough to
make Acrobat's tagging mode acknowledge the PDF as tagged and
to satisfy validators that only check the catalog markers.

## [0.16.0]

### Added

- **Encryption + permissions (Standard Security Handler V=4 / R=4 /
  AES-128).** New public surface: `EncryptionOptions`,
  `Permissions`, `AllPermissions()`, `ReadOnlyPermissions()`,
  `Document.SetEncryption()`, `Document.Encryption()`. Streams are
  encrypted on the fly with AES-128-CBC, random per-stream IV, and
  PKCS#7 padding; the file key is derived per spec algorithm 3.2
  from the user password, owner hash, /P bits, and the first /ID
  component. The trailer's `/Encrypt` entry plus the `/ID` array
  are emitted whenever encryption is on. `/StrF /Identity` keeps
  document strings (Title, Author, content-stream literals)
  plaintext for now — full string-object encryption lands in
  v0.16.x. Encryption breaks reproducibility-by-bytes by design
  (random IV per stream); the plain-mode reprocheck flow is
  unchanged.

## [0.15.0]

### Added

- **OTF/CFF font embedding (Type 0 + CIDFontType0 + Identity-H).**
  The PDF writer now accepts `OTTO`-scaler SFNT inputs alongside
  classic TrueType. CFF fonts emit as a Type 0 wrapper +
  CIDFontType0 descendant + FontFile3 stream with
  `/Subtype /CIDFontType0C`, plus a per-glyph ToUnicode CMap so
  text extraction round-trips faithfully. Content stream branches
  by `fontHandle.Kind` — single-byte WinAnsi for TrueType,
  two-byte hex glyph IDs for Type 0 / Identity-H.
- **Latin Modern Math actually embedded.** Through v0.14
  `appendMathFontIfUsed` was a stub that returned -1 because the
  writer couldn't handle CFF outlines; math glyphs fell back to
  whichever Liberation Sans glyph happened to share the codepoint.
  v0.15 wires the math font end-to-end: ∑, ∫, √, greek letters
  and the LaTeX symbol set finally render with their own font.
  PDF size jumps ~470 KB on documents that use math (Latin Modern
  Math is ~500 KB; subsetting it lands in v0.15.x).

## [0.14.0]

### Added

- **TOC text clickable.** Every Heading placement also drops an
  auto-anchor named after the slugified title (prefix
  `kardec-toc-`); the TOC's title tokens emit a hyperlink to that
  anchor. Click "Introduction" inside the TOC and the reader jumps
  to the heading — closes the bug the v1.0 readiness recap
  flagged in "open additions" (only the sidebar outline links
  worked through v0.13). Limitation: duplicate-title docs produce
  duplicate slugs; first anchor wins on link resolution.

### Deferred to dedicated minor releases (post-v0.14)

Each of the items below is large enough (600 – 2000 LoC of
low-level binary-format work) that bundling dilutes the attention
each one needs:

- **OTF/CFF font embedding** (Type 0 + CIDFontType0 + Identity-H)
- **Encryption + permissions** (RC4-128 + AES-128 Standard Security
  Handler)
- **PDF/UA tagging** (MarkInfo + StructTreeRoot + per-block
  classification + alt text)
- **Knuth-Plass total-fit line breaker** behind a feature flag
- **SVG image embed** (vector → PDF native)
- **Watermarks** (DRAFT / CONFIDENTIAL diagonal overlay)
- **Run-level inline math** constructor (the proper inline form,
  distinct from the display-mode `Math` block)

The freeze-readiness recap treats these as the v0.14 → v1.0
backlog. v1.0 is held until at least the encryption +
PDF/UA + OTF/CFF trio ships, since those three are what
distinguish "PDF library nice for personal projects" from
"library shippable to corporate / regulated / accessibility-
required environments".

## [0.13.0]

### Added

- **ToUnicode CMap** on every embedded font. Each TTF /Font dict
  now references a `/ToUnicode` stream mapping the WinAnsi byte
  range back to Unicode codepoints, so text extraction (copy/
  paste, find-in-page, accessibility tooling) preserves fidelity
  for ligatures, smart quotes, em dashes, the euro sign, and the
  whole 0x80-0xFF range. Format follows PDF 1.7 §9.10.3 + Adobe
  Tech Note #5411 with chunked `beginbfchar` blocks. Closes the
  PDF/A-2u promise that lit up in the v1.0 readiness recap.

### Deferred

- **Encryption + permissions (RC4-128 + AES-128)** stays scheduled
  for v0.13.x as a dedicated release. The Standard Security Handler
  in PDF 7.6 needs ~600-900 LoC of careful key-derivation + per-
  stream content wrapping that benefits from undivided attention.
  Confidential-document users wait one more minor cycle; the lite
  output continues to be what every consumer reader accepts today.

## [0.12.0]

### Added

- **CI quality gates.** New jobs alongside the existing test +
  build-examples flow: a coverage gate (parses `go tool cover`,
  fails when total falls below `COVERAGE_FLOOR=60` — current actual
  ~66 %), direct `staticcheck` + `ineffassign` + `misspell` lint
  (golangci-lint binaries are still built with Go 1.24 and refuse
  to lint a 1.26 go.mod), and `govulncheck` against the full module
  graph.
- **Cross-OS test matrix.** Test job now fans out to
  `ubuntu-latest`, `macos-latest`, `windows-latest` with
  `defaults.run.shell: bash` for portability. The byte-
  reproducibility claim Kardec ships on is meaningless if only
  Linux is exercised; the matrix lets a Windows-only race surface
  in CI.
- **`cmd/reprocheck` + reproducibility CI step.** Standalone binary
  that builds a canonical document twice with a pinned creation
  date, sha256s each render, and exits 1 on mismatch. Runs in every
  matrix entry — cross-OS nondeterminism now fails the matrix
  rather than corrupting bytes downstream.
- **`.goreleaser.yml` + release workflow with cosign keyless
  signing.** Tag push (`vX.Y.Z`) triggers goreleaser to build
  `cmd/kardec` for linux / darwin / windows × amd64 / arm64,
  package each archive with the canonical docs, emit `SHA256SUMS`,
  and sign the checksums file with cosign keyless OIDC. Releases
  land as drafts for human review. Reproducibility flags
  (`-trimpath`, pinned `mod_timestamp`, static linker flags) keep
  binaries byte-identical across runs.

### Changed

- Eight unused-code findings cleared (dead types / fields / funcs
  in `internal/layout`, `internal/math`, `internal/typography`,
  and the table builder). Friend-package `// Deprecated` calls in
  `render` (`SetRenderImpl`, `FontRegistry`) annotated with
  `//lint:ignore SA1019` documenting their legitimate-caller
  status.

## [0.11.0]

### Added

- **`Document.SetTitle` / `SetAuthor` / `SetSubject` / `SetKeywords`.**
  Public knobs for the PDF /Info dictionary entries; XMP packet
  mirrors them as dc:title / dc:creator / dc:description /
  pdf:Keywords when PDFA is on. Empty fields are omitted.
- **`Document.SetICCProfile(profile, components)` + OutputIntent
  emission.** New `pdf.Document.ICCProfile` plumbing writes a
  `/GTS_PDFA1` OutputIntent referencing the embedded ICC stream
  when both PDFA is enabled and the caller supplied a profile —
  the missing piece between PDF/A "lite" and strict veraPDF-passing
  PDF/A-2b. No bundled profile yet; callers fetch sRGB IEC 61966-2.1
  from color.org / W3C.
- **Knuth-Liang hyphenation.** New `internal/hyphenation/liang.go`
  implements Liang's pattern-based algorithm; ships ~120 curated
  English (en-US) patterns covering high-frequency prefixes,
  suffixes, and consonant-pair splits. New `Register(lang, patterns)`
  hook merges caller-supplied additional patterns (e.g. the full
  hyph-en-us standard set, ~4400 patterns). The v0.4 heuristic
  stays as a structural fallback so behaviour is strictly
  equal-or-better than v0.4 — never worse.

### Deferred

- **OTF/CFF font embedding** stays scheduled for v0.11.x — the
  code path is large enough (~1.5–2.5 KLoC of low-level PDF font-
  encoding work) to justify a dedicated release rather than
  bundling into v0.11.0. Math glyphs continue to fall back to
  TTF rendering until the CFF embed lands.

## [0.10.0]

### Added

- **`Document.EnablePDFA` / `DisablePDFA` and `EnableFontSubsetting`
  / `DisableFontSubsetting`.** Idiomatic toggle pairs replacing the
  variadic-bool `PDFA(on ...bool)` and `SubsetFonts(on ...bool)`
  forms. Old methods stay as `// Deprecated` forwarders.
- **`Document.Footnote(body)` / `Document.FootnoteWith(marker, body...)`.**
  Method form replaces `kardec.Footnote(d, body)` and
  `kardec.FootnoteWithMarker(d, marker, body...)`. Function forms
  forward and are deprecated.
- **`Document.NewSection(setup PageSetup)` + `kardec.SetupOf(size, margins)`.**
  Single section constructor accepting a full PageSetup; common
  path uses `SetupOf` for size + margins with Portrait default.
- **`kardec.NewCell(runs...)`.** Replaces the plural-singular-mismatched
  `Cells(runs...)` (which produced one `Cell`).
- **`kardec.WithAlignment(a Alignment)`.** Single ColumnOption taking
  the Alignment enum, replacing four `AlignXxxCol()` helpers.
- **`kardec.TableBordersNone` / `TableBordersHorizontal` /
  `TableBordersAll`.** Type-prefixed border constants replacing the
  bare `BordersXxx` names.
- **`Document.RegisteredFamilies() []string`.** Introspection
  alternative to `FontRegistry()` that doesn't leak the internal
  `*typography.Registry`.
- **`MIGRATING.md`.** Three-column tables (Old API / New API /
  Codemod hint) covering every rename and removal in this release
  plus the v0.9 ParagraphRef return-type change.

### Removed

- **`Document.AddParagraph` and `kardec.ParagraphBuilder` alias.**
  Deprecated since v0.9.0 when `Paragraph` absorbed the builder via
  `*ParagraphRef`. Removed after one full minor cycle.
- **`Document.MathInline(src)`.** Always a placeholder for proper
  Run-level inline math; the block-flag form is gone. Use `Math(src)`
  for display math; inline math will land as a Run constructor in
  a future release.

### Deprecated

- **`Document.PDFA` / `Document.SubsetFonts`** (variadic-bool toggles)
  → use `Enable*` / `Disable*`.
- **`kardec.Footnote` / `kardec.FootnoteWithMarker`** (package-level
  functions) → use `Document.Footnote` / `Document.FootnoteWith`.
- **`Document.NewSectionWithSetup`** → use `Document.NewSection`.
- **`kardec.Cells`** → use `kardec.NewCell`.
- **`kardec.AlignLeftCol` / `AlignCenterCol` / `AlignRightCol` /
  `AlignDecimalCol`** → use `kardec.WithAlignment(a)`.
- **`kardec.BordersNone` / `BordersHorizontal` / `BordersAll`** →
  use `kardec.TableBordersXxx`.
- **`kardec.SetRenderImpl`** — render-injection seam; only the
  `kardec/render` `init()` should call it. Becomes internal at v1.0.
- **`Document.FontRegistry`** — leaks internal `*typography.Registry`.
  Use `RegisteredFamilies()` for introspection.
- **`(*Run).SetLink`** — markdown-bridge mutation seam. Use
  `kardec.Link(text, url)` for new content.

## [0.9.1]

### Changed

- **`gofmt -s` clean across the tree.** Apply Go's
  simplification pass to all 21 files that carried column-aligned
  struct fields and inline comments gofmt would normalise; rephrase
  the RFC 6266 reference in `httpx/contentDisposition` to dodge Go
  1.19+ doc-comment canonicalisation of `''` into `”`. Single
  source of truth for code formatting now matches the goreportcard
  scoring rule, so the gofmt sub-score moves from 86% to 100%.
  Pure cosmetic; zero behavioural change.

## [0.9.0]

### Added

- **Render benchmarks.** New `render/bench_test.go` ships
  `BenchmarkRenderHello` (single-paragraph baseline),
  `BenchmarkRender100PageReport` (4000-paragraph multi-page sweep),
  `BenchmarkRenderTable100Rows` (table layout cost), and
  `BenchmarkRenderMarkdownIngest` (goldmark + layout end-to-end).
  All four use `b.ReportAllocs()` so allocation regressions
  surface in `benchstat`.
- **Runnable godoc `Example` functions.** New `example_test.go`,
  `httpx/example_test.go`, and `render/example_test.go` cover the
  high-traffic entry points (`New`, `NewWithSetup`, `Paragraph`,
  `Heading`, `Table`, `AppendMarkdown`, `Cite`, `Clause`,
  `KeepTogether`, `Leader`, `SignatureBlock`, `Ref`,
  `httpx.WriteResponse`, `render.Bytes`, `render.ToFile`). Examples
  show up on `pkg.go.dev` next to the symbol they document; the
  runnable `ExampleBytes` asserts the `%PDF-1.7` magic header so
  the doc-side compile checks doubly verify that the renderer
  produces real bytes.
- **`cmd/kardec` CLI.** `go install github.com/arthurhrc/kardec/cmd/kardec`
  ships a one-binary front-end. `kardec render input.md -o out.pdf`
  renders any CommonMark+GFM source through `AppendMarkdown`;
  `kardec render -t tpl.md -d data.json -o out.pdf` executes a Go
  text/template against a JSON data file before rendering. The flag
  parser tolerates flags before *or* after the positional input, so
  the canonical form reads naturally either way.

### Changed

- **`Document.Paragraph` now returns `*ParagraphRef`.** The single
  builder unifies the bare `Paragraph(...)` chain and the deprecated
  `AddParagraph(...)` builder. The ref embeds `*Document` so chained
  doc methods (`Heading`, `Image`, etc.) keep flowing without `Done()`.
  Style overrides — `WithStyle`, `WithNamedStyle`, `Align`, `Justify`,
  `LineHeight` — mutate the just-appended paragraph in place. Callers
  that previously passed the chain return value into a function
  expecting `*Document` (e.g. `render.Bytes(doc)`) need to use
  `doc.Document` once.

### Deprecated

- **`Document.AddParagraph` and `ParagraphBuilder`.** Use
  `Document.Paragraph` and the unified `*ParagraphRef`; the symbols
  remain as a one-line alias / forwarder for source compatibility
  through the v0.x line and will be removed at v1.0.

## [0.8.0]

### Added

- **Two-column section layout.** New `PageSetup.Columns` and
  `PageSetup.ColumnGap` fields. Body content flows top-to-bottom in
  the first column, advances to the next column on overflow, and
  flushes the page only after the last column fills. `PageBreak`
  still forces a new page (not the next column). Header / footer /
  section chrome continue to span the full content width — the
  column setting affects only the body. New `kardec.NewWithSetup`
  constructor accepts a fully-populated `PageSetup` so the multi-
  column layout works from the first section without going through
  `NewSectionWithSetup`. Default gap is 12pt when not specified.
- **Decimal-point column alignment.** New `kardec.AlignDecimalCol()`
  ColumnOption + `kardec.AlignDecimal` Alignment value. Layout splits
  each cell on the first `.` and right-aligns the integer part
  against a pivot positioned at 60% of the column width; cells
  without a `.` fall back to right alignment so an integer row sits
  at the same pivot as its dotted neighbours. Currency and
  measurement columns now read at a glance.
- **Table column groups (colspan).** New `kardec.SpanCell(span, runs...)`
  builds a Cell that absorbs the next `span-1` column widths so a
  single merged header can label a group of underlying columns.
  Layout walks the row's Cell slice with a column cursor that
  advances by Span; BordersAll vertical rules emit at cell
  boundaries instead of column boundaries so spanned cells render
  as one merged region. Span values larger than the remaining
  columns are clamped at the table edge.
- **Bibliography + numeric citations.** `doc.Cite(key)` returns a Run
  carrying `[N]` plus an internal hyperlink to the matching entry;
  numbers are assigned on first reference and reused on repeats.
  `doc.Bibliography(entries...)` emits a "References" heading plus
  one paragraph per entry, sorted in citation order with uncited
  entries appended at the end. Each entry is preceded by a
  `kardec-bib-<N>` anchor so Cite's link resolves correctly.
  `BibEntry` carries Author / Title / Year / Journal / Volume /
  Pages / URL — empty fields drop out of the rendered line.
  `Document.CitedKeys()` reports citation order so callers can
  audit which entries went unreferenced.
- **`Clause(level, runs...)` and `ClauseAt(number, runs...)`.** Auto-
  numbered hierarchical clauses for legal / contract documents.
  `Clause(level, ...)` increments the per-level counter and resets
  any deeper levels (1, 1.1, 1.2, 2, 2.1, ...). `ClauseAt(label, ...)`
  bypasses the auto-counter for explicit numbering schemes. Top-level
  numbers carry a trailing dot (`1. Definitions`); deeper levels do
  not (`1.2 Term`), matching Word's convention.
- **`SignatureBlock(name, role)` and `doc.Signature(name, role)`.** A
  contract-shaped composite: thin horizontal rule, centered name
  paragraph, and an optional italic role line below. Wrapped in
  `KeepTogether` so the rule and the name never split across pages.
  Empty role is supported and skips the second line.
- **`Leader` block.** New `kardec.NewLeader(left, right)` and the
  `doc.Leader(left, right)` builder render a one-line "left ........
  right" row with a dotted fill between the two sides. Reuses the
  TOC's dot-leader emitter for visual consistency. Canonical use
  cases: CV skills bars, financial line items, contract signatories.


## [0.7.0]

### Added

- **`ImageBuilder.Caption(text)` and `CaptionRuns(runs...)`.** Attach a
  centered caption (using `StyleCaption`) below the image. When a label
  is also set, Build prepends the canonical "Figure N: " marker so the
  on-page label matches what `doc.Ref(label)` resolves to. Captioned
  images automatically wrap in a `KeepTogether` group so the figure
  and its caption never split across pages. Captionless, label-less
  images keep emitting as a bare `Image` block, preserving v0.2 layout
  behaviour.
- **Auto figure / table numbering + cross-references.** New
  `ImageBuilder.Label(name)` and `TableBuilder.Label(name)` opt a
  block into the figure / table counter; counters are independent
  and 1-based. `doc.Ref(label)` returns a Run resolving to the
  canonical "Figure 3" / "Table 2" text with an internal hyperlink
  to the auto-anchor placed before the labeled block.
  `doc.RefPage(label)` returns a Run carrying a `{{refpage:label}}`
  placeholder that the layout post-pass replaces with the page
  number on which the matching anchor landed (mirrors the TOC's
  `{{tocpage:hN}}` resolution). Unknown labels resolve to a visible
  `[?ref:<label>]` / `?` so missing references stand out without
  breaking layout.
- **`KeepTogether` block.** New `doc.KeepTogether(blocks...)` and the
  package-level `kardec.NewKeepTogether(blocks...)` group bind a slice
  of inner blocks to a single page. Canonical use: a heading and the
  first paragraph after it never split across pages. The engine uses a
  speculative-place + rollback strategy: snapshot the page state,
  attempt placement, and if a flush fired during the attempt, roll
  back, flush the original page, then re-place on the fresh one.
  Groups that exceed a single page degrade gracefully — they overflow
  naturally instead of looping.
- **Standalone `NewParagraph` / `NewHeading` constructors.** Build a
  Paragraph or Heading without going through the Document chain, the
  ergonomic prerequisite for supplying blocks to `KeepTogether`.
- **`kardec/httpx` subpackage.** New `httpx.WriteResponse(w, doc,
  filename)` and `WriteResponseInline` helpers wire a Kardec
  Document into an `http.ResponseWriter` with the right
  Content-Type, Content-Length, and RFC-6266-shaped
  Content-Disposition. Pure consumer of the public render package;
  importing it adds no behaviour to the rest of Kardec. Pass an
  empty filename to omit the disposition header.
- **`HorizontalRule` block.** A real divider primitive instead of a
  `PageBreak` masquerading as one when Markdown ingests `---`. Defaults
  to a 0.5pt gray line with 6pt of padding above and below; the public
  struct exposes `Thickness`, `Color`, and `Padding` for explicit
  overrides. Rendered as a thin `PlacedRect` so the PDF writer needs no
  changes.
- **Run decorations: `Underline`, `Strikethrough`.** New package-level
  constructors and the `WithUnderline` / `WithStrikethrough` helpers
  for stacking decorations onto an existing `Bold` / `Italic` run.
  Layout emits a thin rect per decorated token: underline below the
  baseline, strikethrough through the x-height. Thickness scales with
  point size with a 0.4pt floor so 8pt body text still reads.

## [0.6.0]

Skipped — scope rolled into v0.10 (API rename sweep) and v0.11
(font embedding, ICC, metadata, Liang hyphenation). See
[docs/ROADMAP_TO_V1.md](docs/ROADMAP_TO_V1.md).

## [0.5.0]

### Added

- **PDF/A-2b conformance markers (lite).** New `Document.PDFA()`
  attaches an XMP metadata stream declaring `pdfaid:part=2` and
  `pdfaid:conformance=B`, references it from `/Catalog /Metadata`,
  and writes a stable `/ID` array in the trailer derived from
  Title + Author + the pinned creation date. Two renders with the
  same `SetCreationDate` produce byte-identical output. Strict
  validators (veraPDF) still flag the missing `OutputIntent` with
  an embedded sRGB ICC profile — that lands in v0.6 — but Acrobat,
  Foxit and Chrome honor the marker as-is.
- **Font subsetting (opt-in).** `Document.SubsetFonts()` enables a
  glyf-table zero-out pass: every glyph not actually referenced by
  the document is wiped from the embedded TTF before the FontFile2
  stream is FlateDecode-compressed. Composite glyphs are recursively
  expanded so accented characters keep their components. Real
  documents drop ~70 % of their PDF size in measured tests
  (433 KB → 126 KB on a one-paragraph hello). The structural tables
  (cmap, loca, hmtx, maxp.numGlyphs) stay intact so the writer
  contract does not change. Off by default — turning it on is a
  single fluent call. Closes recommendation #5 from the strategic
  audit's "table stakes pending" list.

## [0.4.0]

### Added

- **Markdown image embed.** When a paragraph contains only a single
  inline image, `AppendMarkdown` now produces a real `Image` block.
  Callers must opt in via `Document.SetMarkdownBaseDir(dir)` so the
  bridge knows which directory relative paths resolve against;
  remote (`http://`, `https://`, `data:`) sources still warn and
  drop, keeping the bridge network-free. Previously every
  Markdown image was silently dropped with a warning.
- **Word hyphenation.** New `internal/hyphenation` package returns
  candidate break points for English words using a heuristic
  combining known prefixes (`un-`, `re-`, `pre-`, `inter-`, ...) and
  the vowel-consonant-consonant-vowel rule. The line breaker now
  tries hyphenation when a word would otherwise overflow, emitting
  a soft-hyphen split that fits the remaining line. Knuth-Liang
  pattern data is a v0.5 swap — the public surface stays the same.
- **Auto table of contents.** New
  `Document.TableOfContents(maxLevel)` reserves space for one entry
  per heading and patches the page numbers in a post-pass once the
  document is fully laid out. Each entry shows the title, a dotted
  leader, and the resolved page number; nesting indents with depth.
  `maxLevel=0` indexes every heading; pass 1 / 2 / 3 to cap depth.
- **Footnotes.** New `kardec.Footnote(doc, body)` and
  `kardec.FootnoteWithMarker(doc, marker, runs...)` helpers register
  a numbered footnote whose marker shows inline and whose body
  surfaces at the bottom of the page where the marker landed. The
  layout engine tracks markers per page and stamps a thin separator
  followed by the footnote text into the chrome area beneath the
  body. Custom markers (`*`, `†`, etc.) bypass the auto-numbered
  decimals. `Document.Footnotes()` exposes the registered set for
  introspection. Closes the audit DX recommendation that named
  footnotes as a top-3 missing primitive for "real documents".
- **Multi-section page setups.** New `Document.NewSection(size,
  margins)` / `NewSectionWithSetup(setup)` start a new section that
  receives subsequent block / header / footer calls. Each section
  carries its own PageSetup, Header and Footer, so a document may
  interleave a portrait cover, landscape charts and tighter-margin
  appendices in the same `*Document`. `layout.Page` now exposes
  orientation-applied `Width` / `Height` so the renderer emits
  per-page `/MediaBox` values that reflect each section's
  orientation; `render/destinations.go` and `render/outline.go`
  read those fields too so anchors and outline destinations resolve
  through the correct page geometry.
- **Table borders and shading.** New `TableBorderStyle`
  (`BordersNone` / `BordersHorizontal` / `BordersAll`) plus
  `TableBuilder.Borders`, `HeaderShading(color)` and
  `AlternateRowShading(color)` setters. Layout emits the lines and
  backgrounds as `PlacedItem.Rect` entries before the cell glyphs so
  the renderer paints them under text. Reuses the rectangle primitive
  already used by math fraction bars — no PDF-writer change needed.
  `examples/report` adopts the new API.
- **Internal links + anchors.** New `Document.Anchor(name)` block
  registers a named destination at the current flow position. A
  hyperlink whose URL begins with `"#"` (`kardec.Link("Chapter 2",
  "#chapter-2")`) now emits a `/GoTo /D` action targeting that
  destination instead of an external `/URI`. PDF catalogs gain a
  `/Dests` dictionary mapping each anchor name to a
  `[pageRef /XYZ null y null]` array. Closes the "TOC linking to
  sections" use case the DX audit flagged.

## [0.3.0]

### Added

- **`Document.Warnings()` for Markdown silent failures.** The
  `AppendMarkdown` bridge previously dropped unsupported nodes
  silently (autolinks, inline images, raw-HTML blocks, empty link
  destinations). It now records a human-readable advisory through a
  new `Document.warn` helper; callers retrieve them via
  `doc.Warnings() []string`. Clean Markdown produces an empty slice;
  CI pipelines that demand strict fidelity assert
  `len(doc.Warnings()) == 0`. Closes recommendation #5 from the
  strategic audit.
- **Byte-reproducible output.** `Document.SetCreationDate(t)` pins the
  `/Info /CreationDate` entry the renderer writes; two renders of the
  same Document with the same fixed timestamp now produce
  byte-identical PDFs. Without an explicit value the renderer falls
  back to `time.Now()` at emission time, matching the pre-v0.3
  behaviour. `pdf.Writer` gains a `Clock func() time.Time` seam the
  render package wires through. Closes recommendation #4 from the
  strategic audit and concretises the "deterministic Go documents"
  unique-angle play the competitive analysis flagged.
- **Hyperlinks + PDF outline (sidebar bookmarks).**
  - `kardec.Link(text, url)` produces a Run that becomes a clickable
    `/URI` annotation in the rendered PDF. Markdown source links —
    previously rendered as plain text — now flow their destination
    through the same annotation path.
  - Heading blocks build a PDF `/Outlines` tree automatically. H1
    becomes a top-level entry, H2 nests under the closest preceding
    H1, and so on. Catalog `/PageMode /UseOutlines` opens the
    sidebar by default in Acrobat / Chrome / Firefox.
  - Layout's `PlacedItem` gains a `Link` field; render coalesces
    consecutive same-target items into one rectangular annotation
    per page so multi-word links remain a single click target.
  - Closes recommendation #3 from the strategic audit.
- **Section headers and footers + page-number tokens.** New
  `Document.Header(runs...)` / `Document.Footer(runs...)` setters
  attach inline content reprinted at the top and bottom of every
  page in the current section. Token substitution at render time:
  `{{page}}` (1-based), `{{totalPages}}` (resolved in a final
  post-pass), `{{section}}` (1-based), `{{date}}` (UTC YYYY-MM-DD).
  `examples/report` adopts the chrome to demonstrate. Closes
  recommendation #2 from the strategic audit.
- **List block.** New `List` / `ListItem` types plus
  `Document.List()` / `Document.OrderedList()` builders carrying
  fluent `Item(...)` / `Nested(runs, children...)` / `Build()` calls
  and a top-level `SubList` helper for rich nested construction.
  Layout indents nested levels and rotates the unordered marker
  (• / ◦ / ▪) by depth so the level is visually obvious; ordered
  lists carry decimal numerals. `AppendMarkdown` now produces real
  `List` blocks instead of flattening to bullet-prefixed paragraphs
  — the v0.2 limitation explicitly called out in the prior CHANGELOG
  entry is gone.
- **Rectangle primitive in the PDF writer.** `pdf.RectDraw` plus
  content-stream `re`/`f` ops. Layout's `PlacedItem` gains a `Rect`
  field carrying width/thickness/color; the renderer translates it
  to a filled rectangle in PDF user space. Wired through math layout
  so fraction bars and square-root overlines now appear in the
  output PDF (previously a documented limitation in the v0.3 first
  cut).
- **LaTeX math subset.** New `Math` block plus `Document.Math(src)` and
  `Document.MathInline(src)`. Source is parsed from the LaTeX subset
  documented in `internal/math` (greek lowercase + uppercase, fractions
  via `\frac` / `\dfrac`, square roots, nth roots, sub/superscripts,
  big operators `\sum` / `\int` / `\prod` with optional limits, named
  operators / relations / arrows). Layout follows TeXbook conventions:
  display style for the standalone block, inline style with side
  scripts on big operators when `MathInline` is used.
- **`internal/math`** — hand-rolled lexer + recursive-descent parser
  producing a sealed AST (`Atom`, `Op`, `Number`, `Identifier`, `Group`,
  `Frac`, `Sqrt`, `NthRoot`, `SubSup`, `BigOp`) plus a canonical symbol
  table mapping LaTeX commands to Unicode runes and categories.
- **`internal/mathlayout`** — TeXbook-style box layout: atom/group/op
  spacing, sub/superscript scaling (70 % size, 0.30 × down / 0.45 × up),
  fraction (numerator and denominator with rule between), square-root
  with overline, big-op inline / display modes.
- **Math typography subsystem.** New `typography.MathFont` interface
  (`GlyphFor` / `Measure` / `AscentDescent`) plus a Latin Modern Math
  implementation served via `typography.LatinModernMath`. The OTF
  comes from `github.com/go-fonts/latin-modern/lmmath` — no shadow
  copy. Public entry point: `(*Document).MathFont() typography.MathFont`,
  lazy-loaded and memoised per Document.
- **`internal/mathadapter`** — bridges the parser's AST onto the layout
  engine's interfaces and `typography.MathFont` onto `mathlayout.Font`,
  isolating the seam between the three independently-built tracks.
- **`examples/math`** — five display equations plus a greek-letters
  formula.

### Limitations (intentional, lifted later)

- **Math font embedding deferred.** Latin Modern Math ships as
  OpenType/CFF (sfnt header `OTTO`); the current writer only embeds
  TrueType (`0x00010000`). v0.3 routes math glyphs to the default body
  font (Liberation Sans) so PDFs remain valid. Greek letters render
  through Liberation Sans's coverage; large math operators (`∑`, `∫`,
  `∏`, `√`) fall back to the default font's glyph table. CFF support
  lands in v0.3.x.

## [0.2.0]

### Added

- **Image embedding.** New `Image` block + `ImageBuilder` fluent API
  (`doc.Image(bytes).Width(...).Center().Build()`, plus `ImageFile(path)`
  for the common case). JPEG payloads pass through into the PDF via
  `/Filter /DCTDecode` — no decode, no recompression. PNG payloads are
  decoded with stdlib `image/png`, alpha is composited over white, and
  the result is written as packed 8-bit RGB through `/Filter /FlateDecode`.
  Layout chooses target dimensions by combining `Width()` / `Height()` /
  natural aspect ratio, scales down to fit the available width, and
  paginates when the image does not fit on the remaining page.
- **`examples/image`** — generates a gradient PNG in-process and embeds
  it into the rendered PDF, demonstrating the pipeline end-to-end.
- **Markdown table support.** GFM-style pipe tables in source passed to
  `AppendMarkdown` now produce real `Table` blocks (instead of being
  rendered as inline text). Header cells become bold runs, the column
  alignment syntax (`:---`, `:---:`, `---:`) is honoured, and the
  resulting table opts in to `RepeatHeader` so multi-page tables keep
  their column titles visible. Powered by the upstream `extension.Table`
  parser; the bridge lives in `markdown.go`.
- **Real tables.** New `Table` block, `TableBuilder` fluent API
  (`doc.Table().Columns(...).Row(...).Build()`), `Col` / `Width` /
  `AlignLeftCol` / `AlignCenterCol` / `AlignRightCol` column-option
  helpers, and a `Cells` helper for rich-content cells. Layout supports
  fractional / fixed / auto column widths, multi-line cells, page split
  with optional `RepeatHeader`. Replaces the v0.1 `"TODO table"` stub.
- **Multi-face font embedding.** PlacedItems now flow with their resolved
  family (Style.Family), weight (bold flag) and italic flag through a new
  `*measureAdapter` that the render package reads back when assembling
  the embedded-font table. Bold and italic glyphs land in the PDF as the
  actual TrueType faces from the registry (e.g. LiberationSans-Bold,
  LiberationSerif-Italic), not flat regulars. Only faces actually
  referenced by the document are embedded; the rest of the registry is
  left out so size growth stays proportional to what is used.
- **`typography.Registry.Faces`** + new `FaceRecord` type — exposes the
  registered faces (with their TTF bytes) so the renderer can embed them
  in the PDF without re-reading the bundled FS.
- **`Document.AppendMarkdown`** — feeds raw CommonMark to a document and
  appends the resulting blocks to the current section. Supports headings
  (1–6), paragraphs, bold / italic / bold-italic emphasis, inline code,
  unordered and ordered lists (flattened to bullets in v0.1), thematic
  breaks (mapped to PageBreak), code blocks (rendered with StyleCode),
  blockquotes (rendered with StyleQuote). Backed by `goldmark` v1.8.
- **`Template`** — `kardec.NewTemplate(src, opts...)` compiles a Markdown
  template with `text/template` placeholders. `Template.Render(data)`
  produces a fresh `*Document`. Options: `WithPageSize`, `WithMargins`,
  `WithName`. `MustNewTemplate` provides a panicking variant for init
  blocks. Useful for invoice / certificate / report-per-record flows.
- **`examples/markdown`** — end-to-end CommonMark → PDF demo.
- **`examples/invoice`** — three invoices generated from a single
  Markdown template, demonstrating per-record templating.

### Changed

- `internal/layout` linebreaker now passes `Style.Family` and the
  block-style bold/italic flags through to `FontProvider.Resolve`,
  rather than always asking for the empty-string family.

## [0.1.0]

The first usable release. Kardec produces real PDFs (`%PDF-1.7`) from a
fluent Go DSL with no container, no LibreOffice and no system-font
dependency.

### Added

- **DSL primitives** — `Length` (Pt/Mm/Cm/In), `Color` (`HexColor`, named
  primaries, sRGB), `PageSize` presets (A3 / A4 / A5 / Letter / Legal),
  `Margins` (`MarginsNarrow` / `Normal` / `Wide`).
- **Document builder** — `kardec.New(size, margins).Heading(...).Paragraph(...)`
  with deferred-error chain (`Document.Err`).
- **Style system** — `Style` value type, `Weight` enum, 16 built-in named
  styles (Default, H1..H6, Caption, Quote, Code, TableHeader, TableCell,
  Footer, Header, ListItem, Link), `DefineStyle` / `ResolveStyle` /
  `ResolveBlockStyle` with full inheritance chain and cycle detection.
- **Style-aware builders** — `AddParagraph` / `AddHeading` returning
  fluent builders with `WithStyle`, `WithNamedStyle`, `Justify`,
  `LineHeight`, `Done` rejoining the document chain.
- **Typography** — `internal/typography.Registry` backed by
  `tdewolff/canvas` for OpenType shaping. Bundled fonts via `embed.FS`:
  Liberation Sans, Liberation Serif, Carlito, JetBrains Mono — Regular,
  Bold, Italic, BoldItalic for each (16 faces, ~7 MB, OFL).
- **Layout engine** — `internal/layout` with greedy line breaking,
  page-break logic honoring `Spacer`, `PageBreak`, `KeepWithNext`,
  per-block style resolution via `Document.ResolveBlockStyle`.
- **PDF writer** — `internal/pdf` emits PDF 1.7 (FlateDecode-compressed
  content streams, FontFile2 TrueType embedding, WinAnsiEncoding, xref
  table + trailer).
- **Render orchestrator** — `github.com/arthurhrc/kardec/render` wires
  layout + typography + PDF together. Importing it (blank or otherwise)
  installs `Document.Render` / `RenderTo` / `Bytes`. Public functions
  `render.ToFile`, `render.ToWriter`, `render.Bytes` are also available.
- **Examples** — `examples/hello/` produces a real PDF (~216 KB).
- **CI** — GitHub Actions running `go vet`, `go test -race`, `tidy` check
  and `go build` of every example on `ubuntu-latest`.

### Limitations (intentional, lifted later)

- **Single-font embedding.** Every text run renders in Liberation Sans
  Regular even when the resolved style asks for bold or italic.
  Measurement is correct (line breaks are computed against the right
  face), only the embedded glyphs are uniform. Promoted to the
  `0.2.0` roadmap.
- **Stub blocks.** `Table` and `Image` block types accept content but
  emit a `"TODO ..."` placeholder during rendering. Real layout for
  both is `0.2.0`.
- **No hyphenation, no full Knuth–Plass.** The line breaker is greedy.
  Justified paragraphs distribute extra inter-word space; the last
  line falls back to AlignLeft.
- **Single section per document.** Multi-section page-setup changes
  are queued for `0.2.0`.

### Notes

- Module path: `github.com/arthurhrc/kardec`.
- Go: 1.22+ (the project tracks `go.mod`'s declared toolchain version).
- License: MIT for the source, OFL 1.1 for the bundled TTFs.

[Unreleased]: https://github.com/arthurhrc/kardec/compare/v1.1.0...HEAD
[1.1.0]: https://github.com/arthurhrc/kardec/compare/v1.0.0...v1.1.0
[0.15.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.15.0
[0.14.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.14.0
[0.13.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.13.0
[0.12.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.12.0
[0.11.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.11.0
[0.10.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.10.0
[0.9.1]: https://github.com/arthurhrc/kardec/releases/tag/v0.9.1
[0.9.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.9.0
[0.8.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.8.0
[0.7.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.7.0
[0.6.0]: #060
[0.5.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.5.0
[0.4.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.4.0
[0.3.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.3.0
[0.2.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.2.0
[0.1.0]: https://github.com/arthurhrc/kardec/releases/tag/v0.1.0
