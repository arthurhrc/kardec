"""Check the files written by cmd/conformance with independent software.

    pip install pyhanko==0.38.2 pikepdf==10.18.5 pymupdf==2.3 pypdf==7.4.2
    python cmd/conformance/check.py out/

veraPDF runs separately, see .github/workflows/ci.yml.
"""
import pathlib
import sys

import pikepdf
import pymupdf
import pypdf
from asn1crypto import x509
from pyhanko.pdf_utils.reader import PdfFileReader
from pyhanko.sign.diff_analysis import ModificationLevel
from pyhanko.sign.validation import validate_pdf_signature
from pyhanko_certvalidator import ValidationContext

out = pathlib.Path(sys.argv[1])
WORDS = 600  # repeated in one table cell taller than a page


def check(condition, message):
    if not condition:
        sys.exit(f"FAIL {message}")
    print(f"ok   {message}")


for path in sorted(out.glob("*.pdf")):
    password = "user" if path.name.startswith("encrypted") else ""
    with pikepdf.open(path, password=password) as pdf:
        check(not pdf.check_pdf_syntax(), f"{path.name}: QPDF finds no syntax errors")
    reader = pypdf.PdfReader(path, strict=True, password=password or None)
    check(len(reader.pages) > 0, f"{path.name}: pypdf finds its pages")
    doc = pymupdf.open(path)
    if password:
        check(doc.needs_pass, f"{path.name}: asks for a password")
        check(not doc.authenticate("wrong"), f"{path.name}: rejects a wrong password")
        check(doc.authenticate(password), f"{path.name}: opens with the user password")
    check(not doc.is_repaired, f"{path.name}: MuPDF opens it without repairs")
    if path.name.startswith("minimal"):
        continue
    text = "".join(page.get_text() for page in doc)
    check(text.count("item42") == WORDS, f"{path.name}: no table text is lost")
    check("\ufffd" not in text, f"{path.name}: every glyph maps back to Unicode")
    check(doc.metadata["title"] == "Relatório de conformidade", f"{path.name}: title survives")
    check("Texto e links" in [title for _, title, _ in doc.get_toc()], f"{path.name}: bookmarks survive")

# Subsetting must not change a single pixel.
subset, whole = (pymupdf.open(out / f"{name}.pdfa.ua.pdf") for name in ("full", "full-whole-fonts"))
check((out / "full.pdfa.ua.pdf").stat().st_size < (out / "full-whole-fonts.pdfa.ua.pdf").stat().st_size,
      "subset fonts make a smaller file")
check(all(a.get_pixmap(dpi=100).samples == b.get_pixmap(dpi=100).samples for a, b in zip(subset, whole, strict=True)),
      "subset and whole fonts render identically")

for path in out.glob("encrypted-*.pdf"):
    doc = pymupdf.open(path)
    check(doc.authenticate("owner") & 4, f"{path.name}: accepts the owner password")

roots = [x509.Certificate.load(p.read_bytes()) for p in out.glob("*.cer")]
for name, count in (("signed-1.pdf", 1), ("signed-2.pdf", 2)):
    with open(out / name, "rb") as f:
        signatures = PdfFileReader(f, strict=True).embedded_signatures
        check(len(signatures) == count, f"{name}: has {count} signature(s)")
        for s in signatures:
            status = validate_pdf_signature(s, ValidationContext(trust_roots=roots))
            allowed = status.modification_level <= ModificationLevel.FORM_FILLING
            check(status.intact and status.valid and status.trusted and allowed,
                  f"{name}: pyHanko accepts {s.field_name} ({status.summary()})")
