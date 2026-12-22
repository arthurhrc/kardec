package pdf

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func writeDoc(t *testing.T, doc Document) string {
	t.Helper()
	var buf bytes.Buffer
	if err := (Writer{}).Write(&buf, doc); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func textDoc() Document {
	return Document{
		Title:    "Relatório",
		Lang:     "pt-BR",
		Outlines: []OutlineEntry{{Title: "Capítulo secreto"}},
		Pages: []Page{{Width: 100, Height: 100, Links: []LinkAnnot{
			{W: 1, H: 1, URI: "https://example.com/ação"},
		}}},
	}
}

func TestTextStringsAreUTF16AndURIsASCII(t *testing.T) {
	out := writeDoc(t, textDoc())
	for _, want := range []string{
		"/Title <FEFF00520065006C0061007400F300720069006F>",
		"/Lang (pt-BR)",
		"/URI (https://example.com/a%C3%A7%C3%A3o)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s", want)
		}
	}
}

// Readers decrypt every string of an encrypted file, so one left in
// clear text both leaks and shows up garbled.
func TestEveryStringIsEncrypted(t *testing.T) {
	doc := textDoc()
	doc.Encryption = &Encryption{UserPwd: "u"}
	out := writeDoc(t, doc)

	id := regexp.MustCompile(`/ID \[<([0-9A-F]+)>`).FindStringSubmatch(out)[1]
	key := computeEncryptionKey("u", computeOwnerHash("u", ""), 0, decodeHexID(id))
	decrypt := func(entry string) string {
		m := regexp.MustCompile(`(\d+) 0 obj\n[^\n]*` + entry + ` <([0-9A-F]+)>`).FindStringSubmatch(out)
		if m == nil {
			t.Fatalf("%s is not an encrypted string", entry)
		}
		obj, _ := strconv.Atoi(m[1])
		raw, _ := hex.DecodeString(m[2])
		block, err := aes.NewCipher(objectKey(key, obj, 0, true))
		if err != nil {
			t.Fatal(err)
		}
		plain := make([]byte, len(raw)-16)
		cipher.NewCBCDecrypter(block, raw[:16]).CryptBlocks(plain, raw[16:])
		return string(plain[:len(plain)-int(plain[len(plain)-1])])
	}
	if got := decrypt("/Lang"); got != "pt-BR" {
		t.Errorf("/Lang decrypts to %q", got)
	}
	if got := decrypt("<< /Title"); !strings.HasPrefix(got, "\xFE\xFF\x00C\x00a\x00p") && !strings.HasPrefix(got, "\xFE\xFF\x00R\x00e\x00l") {
		t.Errorf("/Title decrypts to %q", got)
	}
	if got := decrypt("/URI"); got != "https://example.com/a%C3%A7%C3%A3o" {
		t.Errorf("/URI decrypts to %q", got)
	}
	// Nothing but the binary-marker header may look like a literal string
	// in a dictionary.
	if m := regexp.MustCompile(`/(Title|Lang|URI|Producer) \([^)]*\)`).FindString(out); m != "" {
		t.Errorf("plain string in an encrypted file: %s", m)
	}
}
