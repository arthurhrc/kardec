package typography

import (
	"embed"
	"fmt"
	"sync"

	"github.com/arthurhrc/kardec/internal/sfnt"
)

// FontsFS exposes the bundled TTF files as an embed.FS so callers and tests
// can enumerate or read individual files. The actual font registration is
// performed by LoadBuiltinFonts.
//
// All bundled fonts are licensed under the SIL Open Font License (OFL) 1.1.
// See internal/typography/embedded/README.md for sources and license terms.
//
//go:embed embedded/*.ttf
var FontsFS embed.FS

// Family names for the bundled fonts. These string values are stable and
// part of the public API surface (callers compare against them).
const (
	FamilyLiberationSans  = "Liberation Sans"
	FamilyLiberationSerif = "Liberation Serif"
	FamilyCarlito         = "Carlito"
	FamilyJetBrainsMono   = "JetBrains Mono"
)

// builtinFace describes one bundled (family, weight, italic, file) tuple.
type builtinFace struct {
	family string
	weight Weight
	italic bool
	file   string
}

// builtinFaces is the canonical list of bundled font files. The order is
// stable so the first registered face becomes a deterministic default
// (Liberation Sans Regular).
var builtinFaces = []builtinFace{
	{FamilyLiberationSans, Regular, false, "embedded/LiberationSans-Regular.ttf"},
	{FamilyLiberationSans, Bold, false, "embedded/LiberationSans-Bold.ttf"},
	{FamilyLiberationSans, Regular, true, "embedded/LiberationSans-Italic.ttf"},
	{FamilyLiberationSans, Bold, true, "embedded/LiberationSans-BoldItalic.ttf"},

	{FamilyCarlito, Regular, false, "embedded/Carlito-Regular.ttf"},
	{FamilyCarlito, Bold, false, "embedded/Carlito-Bold.ttf"},
	{FamilyCarlito, Regular, true, "embedded/Carlito-Italic.ttf"},
	{FamilyCarlito, Bold, true, "embedded/Carlito-BoldItalic.ttf"},

	{FamilyLiberationSerif, Regular, false, "embedded/LiberationSerif-Regular.ttf"},
	{FamilyLiberationSerif, Bold, false, "embedded/LiberationSerif-Bold.ttf"},
	{FamilyLiberationSerif, Regular, true, "embedded/LiberationSerif-Italic.ttf"},
	{FamilyLiberationSerif, Bold, true, "embedded/LiberationSerif-BoldItalic.ttf"},

	{FamilyJetBrainsMono, Regular, false, "embedded/JetBrainsMono-Regular.ttf"},
	{FamilyJetBrainsMono, Bold, false, "embedded/JetBrainsMono-Bold.ttf"},
	{FamilyJetBrainsMono, Regular, true, "embedded/JetBrainsMono-Italic.ttf"},
	{FamilyJetBrainsMono, Bold, true, "embedded/JetBrainsMono-BoldItalic.ttf"},
}

// parsedBuiltins parses the bundled faces once per process. Faces are
// immutable, so every Document shares them.
var parsedBuiltins = sync.OnceValues(func() ([]FaceRecord, error) {
	out := make([]FaceRecord, 0, len(builtinFaces))
	for _, b := range builtinFaces {
		data, err := FontsFS.ReadFile(b.file)
		if err != nil {
			return nil, fmt.Errorf("typography: read builtin %s: %w", b.family, err)
		}
		f, err := newFace(data)
		if err != nil {
			return nil, fmt.Errorf("typography: parse builtin %s: %w", b.family, err)
		}
		out = append(out, FaceRecord{Family: b.family, Weight: b.weight, Italic: b.italic, Font: f, Bytes: data})
	}
	return out, nil
})

// LoadBuiltinFonts registers every bundled face into reg.
func LoadBuiltinFonts(reg *Registry) error {
	if reg == nil {
		return fmt.Errorf("typography: nil registry")
	}
	faces, err := parsedBuiltins()
	if err != nil {
		return err
	}
	for _, f := range faces {
		reg.add(f.Family, f.Weight, f.Italic, f.Bytes, f.Font)
	}
	return nil
}

// BuiltinFont returns a bundled face for code that needs its outlines, or
// nil when the family is not bundled.
func BuiltinFont(family string, bold, italic bool) *sfnt.Font {
	faces, err := parsedBuiltins()
	if err != nil {
		return nil
	}
	for _, f := range faces {
		if f.Family == family && (f.Weight == Bold) == bold && f.Italic == italic {
			return f.Font.(*face).f
		}
	}
	return nil
}

// BuiltinFamilies returns the family names of every bundled font, in
// registration order. Useful for tests and diagnostics.
func BuiltinFamilies() []string {
	seen := make(map[string]bool)
	out := make([]string, 0, 4)
	for _, f := range builtinFaces {
		if seen[f.family] {
			continue
		}
		seen[f.family] = true
		out = append(out, f.family)
	}
	return out
}
