// Command conformance renders the documents that CI hands to independent
// validators: veraPDF for PDF/A and PDF/UA, pyHanko for signatures, and
// MuPDF and QPDF for general readability. The Go tests check what the
// library writes; these files check what other software makes of it.
//
//	go run ./cmd/conformance out/
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/arthurhrc/kardec"
	"github.com/arthurhrc/kardec/chart"
	_ "github.com/arthurhrc/kardec/render"
	"github.com/arthurhrc/kardec/sign"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: conformance <output directory>")
	}
	dir := os.Args[1]
	check(os.MkdirAll(dir, 0o755))
	save := func(name string, data []byte) {
		check(os.WriteFile(filepath.Join(dir, name), data, 0o644))
		fmt.Println(name, len(data), "bytes")
	}

	// File names say what CI must verify: *.pdfa.*, *.ua.*, signed*.
	full := everything().EnablePDFA().SetTagged("pt-BR")
	save("full.pdfa.ua.pdf", render(full))
	save("full-whole-fonts.pdfa.ua.pdf", render(everything().DisableFontSubsetting().EnablePDFA().SetTagged("pt-BR")))
	save("full.pdfa.pdf", render(everything().EnablePDFA()))
	save("full.ua.pdf", render(everything().SetTagged("pt-BR")))
	save("plain.pdf", render(everything()))
	save("minimal.pdfa.ua.pdf", render(kardec.New(kardec.PageA4, kardec.MarginsNormal).
		SetTitle("Mínimo").SetTagged("pt-BR").EnablePDFA().
		Heading(1, kardec.Text("Olá"))))

	for name, algorithm := range map[string]kardec.EncryptionAlgorithm{
		"encrypted-128.pdf": kardec.EncryptAES128,
		"encrypted-256.pdf": kardec.EncryptAES256,
	} {
		save(name, render(everything().SetTagged("pt-BR").SetEncryption(kardec.EncryptionOptions{
			UserPassword: "user", OwnerPassword: "owner",
			Permissions: kardec.ReadOnlyPermissions(), Algorithm: algorithm,
		})))
	}

	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	check(err)
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	check(err)
	rsaCert, ecCert := selfSigned("RSA", &rsaKey.PublicKey, rsaKey), selfSigned("ECDSA", &ecKey.PublicKey, ecKey)
	save("rsa.cer", rsaCert.Raw)
	save("ecdsa.cer", ecCert.Raw)

	once, err := sign.Apply(render(full), sign.Options{
		PrivateKey: rsaKey, Certificate: rsaCert, Reason: "Aprovação", Location: "São Paulo", SignerName: "Zé",
	})
	check(err)
	save("signed-1.pdf", once)
	twice, err := sign.Apply(once, sign.Options{Signer: ecKey, Certificate: ecCert})
	check(err)
	save("signed-2.pdf", twice)
}

// everything uses each feature that writes a different kind of object.
func everything() *kardec.Document {
	doc := kardec.New(kardec.PageA4, kardec.MarginsNormal).
		SetTitle("Relatório de conformidade").
		SetAuthor("Zé & Cia <teste>").
		SetSubject("Ação").
		SetKeywords("pdf/a, pdf/ua").
		SetCreationDate(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)).
		SetWatermark("RASCUNHO").
		SetBackgroundImage(pixels(8, 8, color.RGBA{250, 250, 245, 255})).
		Header(kardec.Text("Kardec {{date}}")).
		Footer(kardec.Text("Página {{page}} de {{totalPages}}"))

	doc.Heading(1, kardec.Text("Sumário"))
	doc.TableOfContents(2)
	doc.Heading(1, kardec.Text("Texto e "), kardec.Link("links", "https://example.com/ação"))
	doc.Paragraph(
		kardec.Text("Texto com "), kardec.Bold("negrito"), kardec.Text(", "), kardec.Underline("sublinhado"),
		kardec.Text(", nota"), doc.Footnote("Texto da nota "+strings.Repeat("comprida ", 30)), kardec.Text(", "),
		kardec.Link("um link comprido o bastante para ocupar mais de uma linha da página, por mais larga que ela seja", "https://example.com"),
		kardec.Text(" e a fórmula "), kardec.InlineMath(`\frac{a}{b}`), kardec.Text("."),
	)
	doc.Paragraph(kardec.Text("Outro parágrafo, "), kardec.Link("com link interno", "#fim"), kardec.Text(". Ελληνικά, Русский."))
	doc.OrderedList().
		Item(kardec.Text("Primeiro")).
		Nested([]kardec.Run{kardec.Text("Segundo")}, kardec.SubList(kardec.ListUnordered, kardec.ListItem{Runs: []kardec.Run{kardec.Text("Interno")}})).
		Build()
	doc.HorizontalRule()
	doc.Leader([]kardec.Run{kardec.Text("Total")}, []kardec.Run{kardec.Text("42")})

	doc.Heading(2, kardec.Text("Fórmula"))
	doc.Math(`x = \frac{-b + \sqrt{b^2 - 4ac}}{2a}`)

	doc.Heading(2, kardec.Text("Imagens"))
	doc.Image(pixels(60, 30, color.RGBA{40, 90, 160, 255})).Width(kardec.Cm(4)).Alt("Retângulo azul").Label("azul").Caption("Um retângulo").Build()
	doc.Image(chart.Bar(chart.BarChart{Series: []chart.BarSeries{{Label: "A", Value: 1}, {Label: "B", Value: 2}}}).Render(300, 160)).Alt("Gráfico: A 1, B 2").Build()
	doc.QRCode("https://example.com", kardec.QRMedium, kardec.Cm(2)).Alt("QR code de example.com").Build()

	doc.Heading(2, kardec.Text("Tabela"))
	table := doc.Table().
		Columns(kardec.Col("Item"), kardec.Col("Valor", kardec.WithAlignment(kardec.AlignDecimal)), kardec.Col("Obs.")).
		RepeatHeader().Borders(kardec.TableBordersAll).HeaderShading(kardec.RGB(220, 220, 220)).
		Row("Item", "Valor", "Obs.")
	for i := 0; i < 60; i++ {
		table.Row(fmt.Sprintf("Linha %d", i), fmt.Sprintf("%d.50", i), "")
	}
	table.RowCells(kardec.SpanCell(2, kardec.Text("Total")), kardec.NewCell(kardec.Link("fonte", "https://example.com")))
	table.Row("Linha incompleta")
	table.Row("Linha alta", strings.Repeat("item42 ", 600), "x")
	table.Build()
	doc.Anchor("fim")
	doc.Paragraph(kardec.Text("Fim."))
	return doc
}

func render(doc *kardec.Document) []byte {
	out, err := doc.Bytes()
	check(err)
	if w := doc.Warnings(); len(w) > 0 {
		log.Fatalf("unexpected warnings: %q", w)
	}
	return out
}

func pixels(w, h int, c color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		img.Set(i%w, i/w, c)
	}
	var buf bytes.Buffer
	check(png.Encode(&buf, img))
	return buf.Bytes()
}

func selfSigned(name string, pub, key any) *x509.Certificate {
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "Kardec conformance " + name},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, pub, key)
	check(err)
	cert, err := x509.ParseCertificate(der)
	check(err)
	return cert
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
