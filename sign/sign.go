// Package sign attaches a PKCS#7 detached signature to a
// kardec-rendered PDF, producing a document Adobe Acrobat (and
// every other PDF reader that respects signatures) reports as
// "Signed by <X>".
//
// The package implements PDF 1.7 §12.8 "Digital Signatures": a
// /AcroForm with one /Sig field, a /SubFilter /adbe.pkcs7.detached
// /Contents holding the PKCS#7 SignedData blob, and a /ByteRange
// covering the entire file except the /Contents value. The blob
// itself is built via github.com/digitorus/pkcs7 — a maintained
// fork of mozilla-services/pkcs7 — so the ASN.1 stays correct
// without reinventing CMS encoding.
//
// Typical usage:
//
//	priv, cert := loadKeyAndCert(...)  // crypto/x509 + crypto/rsa
//	doc.Render("contract.pdf")          // emit the unsigned PDF
//	raw, _ := os.ReadFile("contract.pdf")
//	signed, err := sign.Apply(raw, sign.Options{
//	    PrivateKey: priv,
//	    Certificate: cert,
//	    Reason: "I agree",
//	    Location: "São Paulo, BR",
//	    SignerName: "Arthur Carvalho",
//	})
//	os.WriteFile("contract-signed.pdf", signed, 0644)
//
// The signed file's bytes are NOT byte-reproducible — every
// signature carries a fresh signing timestamp and PKCS#7 nonce
// per the spec. The unsigned-render reprocheck still holds; the
// signature step is the layer that adds randomness.
package sign

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	pkcs7 "github.com/digitorus/pkcs7"
)

// Options configures the signature operation. Certificate and one of
// PrivateKey / Signer are required; everything else is optional and shows
// up in the /Sig dict.
type Options struct {
	// PrivateKey signs the document with an in-memory RSA key.
	PrivateKey *rsa.PrivateKey

	// Signer signs the document without exposing the key, which is
	// how smart cards, HSMs and cloud KMS clients work. RSA and ECDSA
	// keys are supported. Takes precedence over PrivateKey.
	Signer crypto.Signer

	// Certificate is the signer's X.509 cert. Embedded in the
	// PKCS#7 blob so verifiers can check the chain without
	// out-of-band lookups.
	Certificate *x509.Certificate

	// CertChain holds intermediate CA certificates. Optional but
	// recommended — without them, readers that don't have the CA
	// pre-installed warn the user "signature valid but chain
	// untrusted".
	CertChain []*x509.Certificate

	// Reason, Location, SignerName populate the /Reason,
	// /Location, /Name fields of the /Sig dict. Acrobat surfaces
	// them in the signature-panel detail view.
	Reason     string
	Location   string
	SignerName string

	// SigningTime overrides the /M entry of the signature dictionary,
	// the time most readers display. Defaults to time.Now when zero.
	// The PKCS#7 signing-time attribute always carries the real clock.
	SigningTime time.Time
}

// Apply attaches a PKCS#7 detached signature to pdfBytes and
// returns the signed PDF. The input must be a kardec-rendered PDF
// (or one already signed by Apply); its bytes are preserved and the
// signature is appended as an incremental update, so the result covers
// the entire document and earlier signatures remain valid.
//
// Encrypted input is rejected with ErrEncrypted. Other errors come from
// malformed input, a missing or mismatched key / certificate, or PKCS#7
// build failures; no partially signed output is ever returned.
func Apply(pdfBytes []byte, opts Options) ([]byte, error) {
	var signer crypto.Signer
	switch {
	case opts.Signer != nil:
		signer = opts.Signer
	case opts.PrivateKey != nil:
		signer = opts.PrivateKey
	default:
		return nil, errors.New("sign: PrivateKey or Signer is required")
	}
	if opts.Certificate == nil {
		return nil, errors.New("sign: Certificate is required")
	}
	if pub, ok := signer.Public().(interface{ Equal(crypto.PublicKey) bool }); !ok || !pub.Equal(opts.Certificate.PublicKey) {
		return nil, errors.New("sign: Certificate does not belong to the signing key")
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		return nil, errors.New("sign: input does not look like a PDF (missing %PDF- header)")
	}

	signingTime := opts.SigningTime
	if signingTime.IsZero() {
		signingTime = time.Now()
	}

	// Reserve room for the PKCS#7 blob: 8 KB for the signature and its
	// attributes plus the certificates that will be embedded.
	reserved := 8192 + len(opts.Certificate.Raw)
	for _, c := range opts.CertChain {
		reserved += len(c.Raw)
	}
	p, err := injectSignaturePlaceholder(
		pdfBytes, reserved*2, opts.Reason, opts.Location, opts.SignerName, signingTime,
	)
	if err != nil {
		if errors.Is(err, ErrEncrypted) {
			return nil, err
		}
		return nil, fmt.Errorf("sign: inject placeholder: %w", err)
	}

	// NewSignedData hashes its input itself, so it takes the covered
	// bytes and not a digest of them.
	sd, err := pkcs7.NewSignedData(p.signedBytes())
	if err != nil {
		return nil, fmt.Errorf("sign: PKCS#7 new: %w", err)
	}
	sd.SetDigestAlgorithm(pkcs7.OIDDigestAlgorithmSHA256)
	if err := sd.AddSigner(opts.Certificate, signer, pkcs7.SignerInfoConfig{}); err != nil {
		return nil, fmt.Errorf("sign: PKCS#7 add signer: %w", err)
	}
	for _, c := range opts.CertChain {
		sd.AddCertificate(c)
	}
	sd.Detach()
	blob, err := sd.Finish()
	if err != nil {
		return nil, fmt.Errorf("sign: PKCS#7 finish: %w", err)
	}
	if len(blob) > reserved {
		return nil, fmt.Errorf("sign: PKCS#7 blob (%d bytes) exceeds the %d bytes reserved", len(blob), reserved)
	}
	// The zeros left after the blob are valid padding.
	hex.Encode(p.pdf[p.contents:], blob)
	return p.pdf, nil
}
