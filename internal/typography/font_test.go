package typography

import (
	"math"
	"sync"
	"testing"
)

func builtin(t *testing.T) *Registry {
	t.Helper()
	reg := NewRegistry()
	if err := LoadBuiltinFonts(reg); err != nil {
		t.Fatal(err)
	}
	return reg
}

// The writer draws strings without kerning. Measuring "AVATAR" with
// kerning made it narrower than drawn and swallowed the next space.
func TestMeasureMatchesUnkernedAdvances(t *testing.T) {
	f, _ := builtin(t).Resolve(FamilyLiberationSans, Regular, false)
	want := 0.0
	for _, r := range "AVATAR" {
		want += f.Measure(string(r), 11)
	}
	if got := f.Measure("AVATAR", 11); math.Abs(got-want) > 1e-9 {
		t.Errorf("Measure = %v, want the sum of advances %v", got, want)
	}
}

func TestRegisteringAFaceTwiceReplacesIt(t *testing.T) {
	data := loadSampleTTF(t)
	reg := NewRegistry()
	for i := 0; i < 2; i++ {
		if err := reg.Register("X", Regular, false, data); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(reg.Faces()); got != 1 {
		t.Errorf("Faces() has %d entries, want 1", got)
	}
}

// Run with -race: documents share the parsed builtin faces.
func TestBuiltinFacesAreSafeForConcurrentUse(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reg := NewRegistry()
			if err := LoadBuiltinFonts(reg); err != nil {
				t.Error(err)
				return
			}
			reg.Default().Measure("concorrência", 11)
		}()
	}
	wg.Wait()
}
