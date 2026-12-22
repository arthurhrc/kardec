# Migrating Kardec

This guide tracks every breaking-or-renamed identifier across the v0.x
line so callers can update mechanically. Each section names the
release that introduced the change, lists the old API, the new API,
and a sed-style codemod hint where one applies.

The `// Deprecated:` doc-comment on each forwarder also points at the
new name; gopls surfaces the migration target in your editor.

## Unreleased — after v1.0.0

Nothing to rename: code written for v1.0.0 compiles unchanged. The output
does change; see "Changed output" in [CHANGELOG.md](CHANGELOG.md). To keep
the previous look where it was a choice and not a bug:

| Change | To undo it |
|---|---|
| Cell padding in tables with borders or shading | `.CellPadding(0, 0)` |
| Fonts are subset | `doc.DisableFontSubsetting()` |
| Headings stay with the next block | A heading style built without `KeepWithNext`, through `WithNamedStyle` |

Files signed with v1.0.0 do not verify and must be signed again.

## v0.22 — v1.0 freeze cleanup

v0.22 is the last v0.x minor before v1.0. It removes every
deprecated identifier that had a 1:1 replacement and migrates
internal text rendering to Identity-H so all Unicode (Greek, CJK,
Cyrillic, …) is renderable. Encryption now covers strings as well
as streams. PDF/UA tagging emits per-block roles (H1–H6, P,
Figure) instead of the v0.17 lite single-/P-per-page form.

### Removed at v0.22 (no forwarder)

These all carried `// Deprecated: … Removed at v1.0` since v0.10
and shipped a 1:1 substitute. v0.22 finally drops them so the
public surface stays small.

| Old API | New API | Codemod |
|---|---|---|
| `kardec.BordersNone` | `kardec.TableBordersNone` | `s/\bBordersNone\b/TableBordersNone/g` |
| `kardec.BordersHorizontal` | `kardec.TableBordersHorizontal` | `s/\bBordersHorizontal\b/TableBordersHorizontal/g` |
| `kardec.BordersAll` | `kardec.TableBordersAll` | `s/\bBordersAll\b/TableBordersAll/g` |
| `kardec.AlignLeftCol()` | `kardec.WithAlignment(kardec.AlignLeft)` | `s/AlignLeftCol()/WithAlignment(AlignLeft)/g` |
| `kardec.AlignCenterCol()` | `kardec.WithAlignment(kardec.AlignCenter)` | similar |
| `kardec.AlignRightCol()` | `kardec.WithAlignment(kardec.AlignRight)` | similar |
| `kardec.AlignDecimalCol()` | `kardec.WithAlignment(kardec.AlignDecimal)` | similar |
| `kardec.Cells(runs...)` | `kardec.NewCell(runs...)` | `s/\bCells(/NewCell(/g` |
| `kardec.Footnote(d, body)` | `d.Footnote(body)` | `s/Footnote(\(\w+\), /\1.Footnote(/g` |
| `kardec.FootnoteWithMarker(d, marker, body...)` | `d.FootnoteWith(marker, body...)` | `s/FootnoteWithMarker(\(\w+\), /\1.FootnoteWith(/g` |
| `Document.NewSectionWithSetup(setup)` | `Document.NewSection(setup)` | `s/NewSectionWithSetup(/NewSection(/g` |
| `Document.PDFA(on ...bool)` | `Document.EnablePDFA()` / `Document.DisablePDFA()` | `s/\.PDFA()/.EnablePDFA()/g; s/\.PDFA(true)/.EnablePDFA()/g; s/\.PDFA(false)/.DisablePDFA()/g` |
| `Document.SubsetFonts(on ...bool)` | `Document.EnableFontSubsetting()` / `Document.DisableFontSubsetting()` | similar |

### Behaviour changes (no API change)

- **Body text emits Type 0 / Identity-H.** Pre-v0.22, characters
  outside CP1252 (Greek `Δ`, Ω, Cyrillic, CJK) silently became `?`
  in the rendered PDF. v0.22 makes every Unicode codepoint the
  source TTF supports renderable. PDF size grows slightly (one
  extra byte per glyph in the content stream) but compresses away
  under FlateDecode.
- **Encryption covers strings.** v0.16 declared `/StrF /Identity`
  in the security handler — Title, Author, link URIs leaked even
  in encrypted documents. v0.22 switches to `/StrF /StdCF` so
  AESV2 covers both streams and strings.
- **PDF/UA tagging is per-block.** `SetTagged(lang)` emits one
  StructElem per heading / paragraph / figure with the correct
  role (`H1`, `H2`, `P`, `Figure`), instead of the v0.17 lite form
  that wrapped each whole page in one `/P` element. Existing code
  needs no change.

### Friend-package seams (still public, still deprecated)

These stay exported because there is no alternative without an
architectural restructure. The `// Deprecated:` doc-comments warn
callers via gopls / pkg.go.dev:

| Identifier | Reason |
|---|---|
| `kardec.SetRenderImpl` | render package's init hook needs it |
| `Document.FontRegistry()` | leaks `*typography.Registry` (internal type) |
| `Document.MathFont()` | leaks `typography.MathFont` (internal type) |
| `Document.WatermarkResolved()` | render's friend access to watermark config |
| `Run.MathSource()` | layout's friend access to inline-math runs |

## v0.10 — API rename sweep (the big one)

v0.10 normalised the public surface ahead of the v1.0 freeze. Every
rename here ships with a deprecated forwarder that keeps the old
name working through the v0.x line; the forwarders are removed at
v1.0. Two changes are immediate removals (no forwarder).

### Removed at v0.10 (no forwarder)

| Old API | New API | Codemod |
|---|---|---|
| `Document.AddParagraph(runs...) *ParagraphBuilder` | `Document.Paragraph(runs...) *ParagraphRef` | `s/\.AddParagraph(/\.Paragraph(/g; s/\.Done()//g` |
| `kardec.ParagraphBuilder` (type alias) | `kardec.ParagraphRef` | type already absorbed; rename only |
| `Document.MathInline(src) *Document` | `Document.Math(src)` (display math); inline math will land as a Run constructor in a future release | drop the call or replace with `Math(src)` |

### Renamed with deprecated forwarders (removed at v1.0)

| Old API | New API | Codemod |
|---|---|---|
| `Document.PDFA(on ...bool)` | `Document.EnablePDFA()` / `Document.DisablePDFA()` | `s/\.PDFA()/\.EnablePDFA()/g; s/\.PDFA(true)/\.EnablePDFA()/g; s/\.PDFA(false)/\.DisablePDFA()/g` |
| `Document.SubsetFonts(on ...bool)` | `Document.EnableFontSubsetting()` / `Document.DisableFontSubsetting()` | `s/\.SubsetFonts()/\.EnableFontSubsetting()/g; s/\.SubsetFonts(true)/\.EnableFontSubsetting()/g; s/\.SubsetFonts(false)/\.DisableFontSubsetting()/g` |
| `kardec.Footnote(d, body)` | `d.Footnote(body)` | `s/kardec\.Footnote(\([a-zA-Z_]*\), /\1.Footnote(/g` |
| `kardec.FootnoteWithMarker(d, marker, body...)` | `d.FootnoteWith(marker, body...)` | `s/kardec\.FootnoteWithMarker(\([a-zA-Z_]*\), /\1.FootnoteWith(/g` |
| `Document.NewSection(size, margins)` | `Document.NewSection(setup PageSetup)` plus `kardec.SetupOf(size, margins)` helper | `s/\.NewSection(\(.*\), \(.*\))/\.NewSection(kardec.SetupOf(\1, \2))/g` |
| `Document.NewSectionWithSetup(setup)` | `Document.NewSection(setup)` | `s/\.NewSectionWithSetup(/\.NewSection(/g` |
| `kardec.Cells(runs...)` | `kardec.NewCell(runs...)` | `s/kardec\.Cells(/kardec.NewCell(/g` |
| `kardec.AlignLeftCol()` | `kardec.WithAlignment(kardec.AlignLeft)` | `s/kardec\.AlignLeftCol()/kardec.WithAlignment(kardec.AlignLeft)/g` |
| `kardec.AlignCenterCol()` | `kardec.WithAlignment(kardec.AlignCenter)` | `s/kardec\.AlignCenterCol()/kardec.WithAlignment(kardec.AlignCenter)/g` |
| `kardec.AlignRightCol()` | `kardec.WithAlignment(kardec.AlignRight)` | `s/kardec\.AlignRightCol()/kardec.WithAlignment(kardec.AlignRight)/g` |
| `kardec.AlignDecimalCol()` | `kardec.WithAlignment(kardec.AlignDecimal)` | `s/kardec\.AlignDecimalCol()/kardec.WithAlignment(kardec.AlignDecimal)/g` |
| `kardec.BordersNone` | `kardec.TableBordersNone` | `s/kardec\.BordersNone/kardec.TableBordersNone/g` |
| `kardec.BordersHorizontal` | `kardec.TableBordersHorizontal` | `s/kardec\.BordersHorizontal/kardec.TableBordersHorizontal/g` |
| `kardec.BordersAll` | `kardec.TableBordersAll` | `s/kardec\.BordersAll/kardec.TableBordersAll/g` |

### Marked Deprecated (still callable; will become internal at v1.0)

These three exist on the public surface only because Go has no
friend-package mechanism. They shipped without `// Deprecated:` until
v0.10; the comment was added so gopls steers users away. The
identifiers stay reachable for the v0.x line and become internal at
v1.0.

| API | Why Deprecated | Replacement |
|---|---|---|
| `kardec.SetRenderImpl` | render-injection seam; only the `kardec/render` `init()` should call it | none — user code should never have called it |
| `Document.FontRegistry()` | leaks internal `*typography.Registry` | `Document.RegisteredFamilies() []string` |
| `(*Run).SetLink(url)` | markdown-bridge mutation of an otherwise-immutable Run | `kardec.Link(text, url)` for new content |

## v0.9 — Paragraph / AddParagraph unified

v0.9.0 changed the return type of `Document.Paragraph` from
`*Document` to `*ParagraphRef`. The ref embeds `*Document` so chained
methods (`Heading`, `Image`, etc.) keep flowing; tests / call sites
that captured the result in a `*Document` variable and passed it to
a function expecting `*Document` need `.Document` once:

```go
// before
out, err := render.Bytes(doc)

// after (when doc came from a chain ending in .Paragraph(...))
out, err := render.Bytes(doc.Document)
```

`AddParagraph` lingered as a deprecated alias through v0.9; v0.10
removed it (see above).

## v0.7 — Cross-references introduced (no removals)

No breaking changes. `ImageBuilder.Label(name)` and
`TableBuilder.Label(name)` opt into the figure / table counter;
`doc.Ref(label)` and `doc.RefPage(label)` resolve references.
Existing code without labels keeps the v0.6 behaviour.

## v0.5 → v0.7 (skipped v0.6)

v0.6.0 has no release; the planned scope split between v0.7
(cross-references, KeepTogether), v0.10 (API rename sweep), and v0.11
(font embedding, ICC, metadata, hyphenation). The CHANGELOG entry
for [0.6.0](CHANGELOG.md#060) carries the marker; the tag history
jumps from v0.5.0 to v0.7.0 directly.

## Earlier than v0.5

No public breaking changes. The v0.x line up to v0.5 was strictly
additive — every block type / builder method that landed in v0.1–v0.5
remains callable.
