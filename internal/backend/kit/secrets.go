package kit

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// Crockford base32 without I, L, O and U: codes can be typed without confusion.
const codeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// RandomCode returns n characters with 5 bits of entropy each.
func RandomCode(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails on supported platforms (Go 1.24+)
	for i := range b {
		b[i] = codeAlphabet[b[i]&31]
	}
	return string(b)
}

// NormalizeCode undoes formatting and common misreadings of a typed code.
func NormalizeCode(s string) string {
	return strings.NewReplacer("-", "", " ", "", "O", "0", "I", "1", "L", "1").Replace(strings.ToUpper(strings.TrimSpace(s)))
}

// RandomToken returns 256 random bits as URL-safe text.
func RandomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Digest is the stored form of a secret. All secrets hashed here are random with at
// least 75 bits of entropy, so a fast hash is sufficient.
func Digest(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// DigestMatches compares in constant time.
func DigestMatches(secret, digest string) bool {
	return digest != "" && subtle.ConstantTimeCompare([]byte(Digest(secret)), []byte(digest)) == 1
}

// ErrNoKey means that APP_ENCRYPTION_KEY is missing. Secrets are then never stored.
var ErrNoKey = errors.New("no encryption key configured")

// Seal encrypts an integration secret. context binds it to its owner record.
func Seal(key []byte, plain, context string) (string, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	_, _ = rand.Read(nonce)
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plain), []byte(context))), nil
}

// Open decrypts a value created by Seal with the same context.
func Open(key []byte, sealed, context string) (string, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || len(raw) < gcm.NonceSize() {
		return "", errors.New("stored secret is damaged")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], []byte(context))
	if err != nil {
		return "", errors.New("stored secret cannot be decrypted with the configured key")
	}
	return string(plain), nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, ErrNoKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
