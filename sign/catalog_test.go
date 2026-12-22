package sign

import (
	"strings"
	"testing"

	"github.com/arthurhrc/kardec"
	"github.com/arthurhrc/kardec/render"
)

// v1.0.0 looked the catalog up by searching for "1 0 obj", which also
// matches "11 0 obj". The catalog is written near the end of the file, so
// in any document with more than ten objects the signature replaced it with
// a copy of some other object, and the PDF no longer opened.
func TestSigningPreservesTheCatalog(t *testing.T) {
	doc := kardec.New(kardec.PageA4, kardec.MarginsNormal).
		SetTitle("Contract").SetTagged("en").EnablePDFA().
		Heading(1, kardec.Text("One")).
		Heading(2, kardec.Text("Two"))
	unsigned, err := render.Bytes(doc)
	if err != nil {
		t.Fatal(err)
	}
	catalogOf := func(pdf []byte) (body string, objects int) {
		f, err := parsePDF(pdf)
		if err != nil {
			t.Fatal(err)
		}
		root, ok := dictRef(f.trailer, "Root")
		if !ok {
			t.Fatal("trailer has no /Root")
		}
		body, err = f.object(root)
		if err != nil {
			t.Fatal(err)
		}
		return body, len(f.offsets)
	}
	before, objects := catalogOf(unsigned)
	if objects <= 11 || strings.Index(string(unsigned), "1 0 obj") == strings.Index(string(unsigned), "\n1 0 obj")+1 {
		t.Fatalf("the sample (%d objects) does not reproduce the ambiguous lookup", objects)
	}

	priv, cert := generateTestKey(t)
	pdf := unsigned
	for i := 1; i <= 2; i++ {
		if pdf, err = Apply(pdf, Options{PrivateKey: priv, Certificate: cert}); err != nil {
			t.Fatal(err)
		}
		after, _ := catalogOf(pdf)
		// Everything the catalog had must still be there.
		kept := strings.TrimSpace(strings.TrimSuffix(before, ">>"))
		if !strings.HasPrefix(after, kept) {
			t.Errorf("after signature %d the catalog is\n%s\nand should extend\n%s", i, after, before)
		}
		if n := strings.Count(after, "/AcroForm"); n != 1 {
			t.Errorf("after signature %d the catalog has %d /AcroForm entries, want 1", i, n)
		}
	}
}
