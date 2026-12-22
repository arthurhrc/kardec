package kardec

// SetTagged opts the document into PDF/UA-1 tagging: headings, paragraphs,
// tables, figures, formulas and links are described in a structure tree
// that screen readers follow, and headers, footers, borders and
// watermarks are marked as decoration to be skipped.
//
// lang is a BCP-47 language code (e.g. "en", "pt-BR"). Conformance also
// needs a title (SetTitle) and a text alternative for every image
// (ImageBuilder.Alt); Warnings lists what is missing after rendering.
//
// Calling SetTagged("") with the document already untagged is a
// no-op; calling it on a previously tagged document with lang ==
// "" disables tagging entirely.
func (d *Document) SetTagged(lang string) *Document {
	if d.err != nil {
		return d
	}
	if lang == "" && !d.tagged {
		return d
	}
	d.tagged = true
	d.taggedLang = lang
	return d
}

// SetLanguage declares the document's language as a BCP-47 code (e.g.
// "en", "pt-BR"). It is written to the PDF and selects the hyphenation
// patterns: English, Portuguese, Spanish and French are bundled, and other
// languages use the English ones. SetTagged sets it too.
func (d *Document) SetLanguage(lang string) *Document {
	if d.err != nil {
		return d
	}
	d.language = lang
	return d
}

// Language returns the code given to SetLanguage or, failing that, to
// SetTagged.
func (d *Document) Language() string {
	if d.language != "" {
		return d.language
	}
	return d.taggedLang
}

// DisableTagging removes any prior SetTagged opt-in. Convenience for
// the rare callers that build documents through a templating layer
// that conditionally tags.
func (d *Document) DisableTagging() *Document {
	if d.err != nil {
		return d
	}
	d.tagged = false
	d.taggedLang = ""
	return d
}

// Tagged reports whether SetTagged was called and returns the
// configured language code. The render bridge consults this to
// populate pdf.Document.Tagged / pdf.Document.Lang.
func (d *Document) Tagged() (lang string, ok bool) {
	if !d.tagged {
		return "", false
	}
	return d.taggedLang, true
}
