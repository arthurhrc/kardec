package sign

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"errors"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	pkcs7 "github.com/digitorus/pkcs7"

	"github.com/arthurhrc/kardec"
	"github.com/arthurhrc/kardec/render"
)

// generateTestKey produces a self-signed RSA-2048 certificate
// suitable for exercising the sign path. Real callers load their
// ICP-Brasil cert + key from a file / HSM; tests use an ephemeral
// pair so CI doesn't need pre-baked secrets.
func generateTestKey(t *testing.T) (*rsa.PrivateKey, *x509.Certificate) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey: %v", err)
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			CommonName:   "Kardec Test Signer",
			Organization: []string{"Kardec CI"},
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageEmailProtection},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("x509.CreateCertificate: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("x509.ParseCertificate: %v", err)
	}
	return priv, cert
}

func renderSamplePDF(t *testing.T) []byte {
	t.Helper()
	doc := kardec.New(kardec.PageA4, kardec.MarginsNormal).
		SetTitle("Contract to be signed").
		Heading(1, kardec.Text("Service contract"))
	doc.Paragraph(kardec.Text("Body of the contract — terms and conditions."))
	out, err := render.Bytes(doc)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return out
}

func TestApplyProducesValidPDFWithSignatureMarkers(t *testing.T) {
	pdf := renderSamplePDF(t)
	priv, cert := generateTestKey(t)
	signed, err := Apply(pdf, Options{
		PrivateKey:  priv,
		Certificate: cert,
		Reason:      "I agree",
		Location:    "São Paulo, BR",
		SignerName:  "Test User",
	})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	// Output must still be a valid PDF.
	if !bytes.HasPrefix(signed, []byte("%PDF-1.7")) {
		t.Errorf("signed output missing %%PDF-1.7 header")
	}
	if !bytes.HasSuffix(signed, []byte("%%EOF\n")) {
		t.Errorf("signed output missing trailing %%EOF")
	}
	// Markers Adobe Acrobat looks for.
	for _, want := range []string{
		"/Type /Sig",
		"/SubFilter /adbe.pkcs7.detached",
		"/Filter /Adobe.PPKLite",
		"/ByteRange [",
		"/AcroForm",
		"/SigFlags 3",
		"/FT /Sig",
	} {
		if !bytes.Contains(signed, []byte(want)) {
			t.Errorf("signed PDF missing required marker %q", want)
		}
	}
	// /Contents zeros placeholder must be replaced — search for
	// a hex digit-only run between < and > that contains at
	// least some non-zero bytes (the signature).
	idx := bytes.Index(signed, []byte("/Contents <"))
	if idx < 0 {
		t.Fatalf("/Contents not found in signed PDF")
	}
	end := bytes.Index(signed[idx:], []byte(">"))
	if end < 0 {
		t.Fatalf("missing > after /Contents")
	}
	body := string(signed[idx+len("/Contents <") : idx+end])
	if strings.Trim(body, "0") == "" {
		t.Errorf("/Contents stayed all-zeros — signature was not patched in")
	}
}

func TestApplyRejectsMissingKey(t *testing.T) {
	_, cert := generateTestKey(t)
	_, err := Apply(renderSamplePDF(t), Options{Certificate: cert})
	if err == nil {
		t.Errorf("Apply without PrivateKey should fail")
	}
}

func TestApplyRejectsMissingCertificate(t *testing.T) {
	priv, _ := generateTestKey(t)
	_, err := Apply(renderSamplePDF(t), Options{PrivateKey: priv})
	if err == nil {
		t.Errorf("Apply without Certificate should fail")
	}
}

func TestApplyRejectsNonPDFInput(t *testing.T) {
	priv, cert := generateTestKey(t)
	_, err := Apply([]byte("not a pdf"), Options{PrivateKey: priv, Certificate: cert})
	if err == nil {
		t.Errorf("Apply with non-PDF input should fail")
	}
}

// verifySignature checks the n-th signature cryptographically, the way
// a PDF reader does: rebuild the covered bytes from /ByteRange, hash
// them and validate the PKCS#7 blob against the result. It returns the
// number of bytes from the start of the file the signature spans.
func verifySignature(t *testing.T, signed []byte, n int) int {
	t.Helper()
	all := regexp.MustCompile(`/ByteRange \[(\d+) (\d+) (\d+) (\d+)\] /Contents <`).FindAllSubmatch(signed, -1)
	if n >= len(all) {
		t.Fatalf("signature %d not found (have %d)", n, len(all))
	}
	var br [4]int
	for i := range br {
		br[i], _ = strconv.Atoi(string(all[n][i+1]))
	}
	gap := signed[br[1]:br[2]]
	if br[0] != 0 || gap[0] != '<' || gap[len(gap)-1] != '>' {
		t.Fatalf("ByteRange %v must exclude exactly the <...> of /Contents", br)
	}
	blob, err := hex.DecodeString(string(gap[1 : len(gap)-1]))
	if err != nil {
		t.Fatalf("decode /Contents: %v", err)
	}
	p7, err := pkcs7.Parse(blob)
	if err != nil {
		t.Fatalf("parse PKCS#7: %v", err)
	}
	p7.Content = append(append([]byte(nil), signed[:br[1]]...), signed[br[2]:br[2]+br[3]]...)
	if err := p7.Verify(); err != nil {
		t.Fatalf("signature %d does not verify: %v", n, err)
	}
	return br[2] + br[3]
}

func TestSignatureVerifies(t *testing.T) {
	priv, cert := generateTestKey(t)
	signed, err := Apply(renderSamplePDF(t), Options{PrivateKey: priv, Certificate: cert, SignerName: "test"})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if end := verifySignature(t, signed, 0); end != len(signed) {
		t.Errorf("signature covers %d of %d bytes", end, len(signed))
	}
}

func TestSecondSignatureKeepsTheFirstValid(t *testing.T) {
	priv, cert := generateTestKey(t)
	opts := Options{PrivateKey: priv, Certificate: cert}
	once, err := Apply(renderSamplePDF(t), opts)
	if err != nil {
		t.Fatalf("first Apply: %v", err)
	}
	twice, err := Apply(once, opts)
	if err != nil {
		t.Fatalf("second Apply: %v", err)
	}
	if end := verifySignature(t, twice, 0); end != len(once) {
		t.Errorf("first signature covers %d bytes, want %d", end, len(once))
	}
	if end := verifySignature(t, twice, 1); end != len(twice) {
		t.Errorf("second signature covers %d bytes, want %d", end, len(twice))
	}
	f, err := parsePDF(twice)
	if err != nil {
		t.Fatal(err)
	}
	root, _ := dictRef(f.trailer, "Root")
	catalog, _ := f.object(root)
	formID, _ := dictRef(catalog, "AcroForm")
	form, _ := f.object(formID)
	if got := strings.Count(form, " R"); got != 2 {
		t.Errorf("AcroForm lists %d fields, want 2: %s", got, form)
	}
}

func TestSignerWorksWithoutExposingKey(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{SerialNumber: big.NewInt(7), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	// Hide the concrete type, as an HSM client would.
	signed, err := Apply(renderSamplePDF(t), Options{Signer: struct{ crypto.Signer }{key}, Certificate: cert})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	verifySignature(t, signed, 0)
}

func TestApplyRejectsEncryptedInput(t *testing.T) {
	doc := kardec.New(kardec.PageA4, kardec.MarginsNormal).
		SetEncryption(kardec.EncryptionOptions{UserPassword: "u"}).
		Heading(1, kardec.Text("secret"))
	in, err := render.Bytes(doc)
	if err != nil {
		t.Fatal(err)
	}
	priv, cert := generateTestKey(t)
	if _, err := Apply(in, Options{PrivateKey: priv, Certificate: cert}); !errors.Is(err, ErrEncrypted) {
		t.Errorf("err = %v, want ErrEncrypted", err)
	}
}

func TestApplyRejectsMismatchedCertificate(t *testing.T) {
	priv, _ := generateTestKey(t)
	_, cert := generateTestKey(t)
	if _, err := Apply(renderSamplePDF(t), Options{PrivateKey: priv, Certificate: cert}); err == nil {
		t.Error("a certificate for another key should be rejected")
	}
}

func TestApplyDoesNotPanicOnBrokenInput(t *testing.T) {
	priv, cert := generateTestKey(t)
	valid := renderSamplePDF(t)
	for _, in := range [][]byte{nil, []byte("%PDF"), []byte("%PDF-1.7\n"), valid[:len(valid)/2], valid[:len(valid)-20]} {
		if _, err := Apply(in, Options{PrivateKey: priv, Certificate: cert}); err == nil {
			t.Errorf("Apply accepted %d bytes of broken input", len(in))
		}
	}
}

func TestSignatureMetadataIsUnicodeAndTrailerSurvives(t *testing.T) {
	priv, cert := generateTestKey(t)
	signed, err := Apply(renderSamplePDF(t), Options{PrivateKey: priv, Certificate: cert, Location: "São"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(signed, []byte("/Location <FEFF005300E3006F>")) {
		t.Error("/Location should be UTF-16BE")
	}
	f, err := parsePDF(signed)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.trailer, "/Info") {
		t.Errorf("trailer lost /Info: %s", f.trailer)
	}
}
