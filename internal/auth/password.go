package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/argon2"
)

var (
	Mem      uint32 = 64 * 1024 // 64MB
	Time     uint32 = 3
	Parallel uint8  = 2
	SaltLen  uint32 = 16
	KeyLen   uint32 = 32
)

// Hash returns PHC string: $argon2id$v=19$m=65536,t=3,p=2$salt$hash
func Hash(password string) (string, error) {
	return hashWith(rand.Reader, password)
}

func hashWith(r io.Reader, password string) (string, error) {
	salt := make([]byte, SaltLen)
	if _, err := io.ReadFull(r, salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, Time, Mem, Parallel, KeyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		Mem, Time, Parallel,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash)), nil
}

func Verify(phc, password string) bool {
	var mem uint32
	var time uint32
	var para uint8
	var saltB64, hashB64 string
	_, err := fmt.Sscanf(phc, "$argon2id$v=19$m=%d,t=%d,p=%d$", &mem, &time, &para)
	if err != nil {
		return false
	}
	parts := strings.Split(phc, "$")
	if len(parts) != 6 {
		return false
	}
	saltB64, hashB64 = parts[4], parts[5]
	salt, err1 := base64.RawStdEncoding.DecodeString(saltB64)
	want, err2 := base64.RawStdEncoding.DecodeString(hashB64)
	if err1 != nil || err2 != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, time, mem, para, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

func NewToken(n int) (raw string, hash string, err error) {
	return newTokenWith(rand.Reader, n)
}

func newTokenWith(r io.Reader, n int) (raw string, hash string, err error) {
	b := make([]byte, n)
	if _, err = io.ReadFull(r, b); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	hash = base64.RawStdEncoding.EncodeToString(sum[:])
	return raw, hash, nil
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return base64.RawStdEncoding.EncodeToString(sum[:])
}
