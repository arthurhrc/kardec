package pdf

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"fmt"
)

// setUpEncryption derives the file key and the body of the /Encrypt
// dictionary. idA is the first component of the document /ID.
func setUpEncryption(e Encryption, idA []byte) (fileKey []byte, dict string) {
	if e.AES256 {
		return setUpAES256(e)
	}
	oHash := computeOwnerHash(e.UserPwd, e.OwnerPwd)
	fileKey = computeEncryptionKey(e.UserPwd, oHash, e.Permissions, idA)
	return fileKey, buildEncryptDict(oHash, computeUserHash(fileKey, idA), e.Permissions)
}

// setUpAES256 implements revision 6 of the Standard Security Handler (ISO
// 32000-2 §7.6.4.4). The file key is random; /UE and /OE hold it wrapped
// with a key derived from each password.
func setUpAES256(e Encryption) (fileKey []byte, dict string) {
	fileKey = randomBytes(32)
	user, owner := utf8Password(e.UserPwd), utf8Password(e.OwnerPwd)
	if len(owner) == 0 {
		owner = user
	}
	// Each entry is hash(password, validation salt) + both salts.
	entry := func(password, u []byte) (verifier, wrapped []byte) {
		salts := randomBytes(16)
		verifier = append(hashR6(password, salts[:8], u), salts...)
		return verifier, aesCBCNoPadding(hashR6(password, salts[8:], u), make([]byte, 16), fileKey)
	}
	u, ue := entry(user, nil)
	o, oe := entry(owner, u)

	perms := binary.LittleEndian.AppendUint32(nil, uint32(e.Permissions))
	perms = append(perms, 0xFF, 0xFF, 0xFF, 0xFF, 'T', 'a', 'd', 'b')
	perms = append(perms, randomBytes(4)...)
	block, err := aes.NewCipher(fileKey)
	if err != nil {
		panic("pdf: AES init: " + err.Error()) // impossible: 32-byte key
	}
	block.Encrypt(perms, perms)

	return fileKey, fmt.Sprintf(
		"<< /Filter /Standard /V 5 /R 6 /Length 256 /P %d "+
			"/U <%X> /UE <%X> /O <%X> /OE <%X> /Perms <%X> "+
			"/CF << /StdCF << /CFM /AESV3 /Length 32 /AuthEvent /DocOpen >> >> "+
			"/StmF /StdCF /StrF /StdCF >>",
		e.Permissions, u, ue, o, oe, perms)
}

// hashR6 is algorithm 2.B: at least 64 rounds of AES and a SHA-2 variant
// chosen by the data, to make password guessing slow.
func hashR6(password, salt, u []byte) []byte {
	join := func(parts ...[]byte) []byte {
		var out []byte
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	first := sha256.Sum256(join(password, salt, u))
	k := first[:]
	for round := 0; ; round++ {
		unit := join(password, k, u)
		data := make([]byte, 0, 64*len(unit))
		for i := 0; i < 64; i++ {
			data = append(data, unit...)
		}
		data = aesCBCNoPadding(k[:16], k[16:32], data)
		sum := 0
		for _, b := range data[:16] {
			sum += int(b)
		}
		switch sum % 3 {
		case 0:
			h := sha256.Sum256(data)
			k = h[:]
		case 1:
			h := sha512.Sum384(data)
			k = h[:]
		default:
			h := sha512.Sum512(data)
			k = h[:]
		}
		if round >= 63 && int(data[len(data)-1]) <= round-31 {
			return append([]byte(nil), k[:32]...)
		}
	}
}

func aesCBCNoPadding(key, iv, data []byte) []byte {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic("pdf: AES init: " + err.Error()) // impossible: sizes are fixed
	}
	out := make([]byte, len(data))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, data)
	return out
}

// utf8Password applies the 127-byte limit of the format.
func utf8Password(s string) []byte {
	return []byte(s[:min(len(s), 127)])
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("pdf: rand.Read: " + err.Error())
	}
	return b
}
