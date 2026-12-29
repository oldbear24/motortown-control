package push

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math/big"
	"time"
)

const (
	recordSize = 4096
	maxPlain   = 3000 // push services accept at least 4096 bytes
)

var b64 = base64.RawURLEncoding

// encrypt seals a message for one browser as defined by RFC 8291 and RFC 8188. Only that
// browser can read it, not the push service. salt and sender are random for every message.
func encrypt(plain, clientKey, auth, salt []byte, sender *ecdh.PrivateKey) ([]byte, error) {
	if len(plain) > maxPlain {
		return nil, errors.New("the message is too long")
	}
	client, err := ecdh.P256().NewPublicKey(clientKey)
	if err != nil {
		return nil, errors.New("the key of the browser is not valid")
	}
	shared, err := sender.ECDH(client)
	if err != nil {
		return nil, err
	}
	own := sender.PublicKey().Bytes()
	ikm, err := hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(clientKey)+string(own), 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := append([]byte{}, salt...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(append(out, byte(len(own))), own...)
	return gcm.Seal(out, nonce, append(append([]byte{}, plain...), 2), nil), nil // 2 marks the last record
}

func seal(plain, clientKey, auth []byte) ([]byte, error) {
	sender, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	return encrypt(plain, clientKey, auth, salt, sender)
}

// identity is the key with which this server identifies itself to push services (RFC
// 8292). It is derived from the encryption key of the server, so nothing has to be stored.
type identity struct {
	key    *ecdsa.PrivateKey
	public string
}

func newIdentity(secret []byte) (*identity, error) {
	raw, err := hkdf.Key(sha256.New, secret, nil, "motortown-fleet web push identity 1", 48)
	if err != nil {
		return nil, err
	}
	curve := elliptic.P256()
	d := new(big.Int).SetBytes(raw)
	d.Mod(d, new(big.Int).Sub(curve.Params().N, big.NewInt(1))).Add(d, big.NewInt(1))
	key, err := ecdsa.ParseRawPrivateKey(curve, d.FillBytes(make([]byte, 32)))
	if err != nil {
		return nil, err
	}
	public, err := key.PublicKey.Bytes()
	if err != nil {
		return nil, err
	}
	return &identity{key, b64.EncodeToString(public)}, nil
}

// authorization is the header for one push service.
func (i *identity) authorization(audience, contact string, now time.Time) (string, error) {
	claims, err := json.Marshal(map[string]any{"aud": audience, "exp": now.Add(12 * time.Hour).Unix(), "sub": contact})
	if err != nil {
		return "", err
	}
	text := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(text))
	r, s, err := ecdsa.Sign(rand.Reader, i.key, sum[:])
	if err != nil {
		return "", err
	}
	signature := append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	return "vapid t=" + text + "." + b64.EncodeToString(signature) + ", k=" + i.public, nil
}
