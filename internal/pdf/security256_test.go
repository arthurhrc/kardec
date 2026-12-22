package pdf

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"regexp"
	"strings"
	"testing"
)

// The user password must recover the file key the way a reader does it.
func TestAES256KeyIsRecoverable(t *testing.T) {
	want, dict := setUpAES256(Encryption{UserPwd: "sénha", OwnerPwd: "owner", Permissions: -3904})
	field := func(name string) []byte {
		m := regexp.MustCompile(`/` + name + ` <([0-9A-F]+)>`).FindStringSubmatch(dict)
		if m == nil {
			t.Fatalf("no /%s in %s", name, dict)
		}
		b, _ := hex.DecodeString(m[1])
		return b
	}
	unwrap := func(password string, verifier, wrapped, u []byte) []byte {
		if !bytes.Equal(hashR6([]byte(password), verifier[32:40], u), verifier[:32]) {
			return nil
		}
		block, err := aes.NewCipher(hashR6([]byte(password), verifier[40:48], u))
		if err != nil {
			t.Fatal(err)
		}
		key := make([]byte, 32)
		cipher.NewCBCDecrypter(block, make([]byte, 16)).CryptBlocks(key, wrapped)
		return key
	}
	u := field("U")
	if got := unwrap("sénha", u, field("UE"), nil); !bytes.Equal(got, want) {
		t.Error("the user password does not recover the file key")
	}
	if got := unwrap("owner", field("O"), field("OE"), u); !bytes.Equal(got, want) {
		t.Error("the owner password does not recover the file key")
	}
	if unwrap("wrong", u, field("UE"), nil) != nil {
		t.Error("a wrong password was accepted")
	}
}

func TestAES256Document(t *testing.T) {
	doc := textDoc()
	doc.Encryption = &Encryption{UserPwd: "u", AES256: true}
	out := writeDoc(t, doc)
	for _, want := range []string{"/V 5 /R 6", "/AESV3", "/ExtensionLevel 8"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s", want)
		}
	}
}
