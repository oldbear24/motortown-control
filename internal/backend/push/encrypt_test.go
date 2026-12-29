package push

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/json"
	"math/big"
	"strings"
	"testing"
	"time"
)

// The example of RFC 8291, section 5.
func TestEncryptMatchesTheStandard(t *testing.T) {
	raw := func(s string) []byte {
		b, err := b64.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	sender, err := ecdh.P256().NewPrivateKey(raw("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := encrypt([]byte("When I grow up, I want to be a watermelon"), raw("BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		raw("BTBZMqHH6r4Tts7J_aSIgg"), raw("DGv6ra1nlYgDCS1FRnbzlw"), sender)
	const want = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if err != nil || b64.EncodeToString(got) != want {
		t.Fatalf("%v\n%s", err, b64.EncodeToString(got))
	}
	if _, err := encrypt(nil, []byte("no key"), nil, nil, sender); err == nil {
		t.Fatal("an invalid key was accepted")
	}
}

func TestIdentity(t *testing.T) {
	secret := []byte(strings.Repeat("k", 32))
	a, err := newIdentity(secret)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := newIdentity(secret); b.public != a.public {
		t.Fatal("the identity changes with every start")
	}
	if b, _ := newIdentity([]byte(strings.Repeat("x", 32))); b.public == a.public {
		t.Fatal("two servers have the same identity")
	}
	header, err := a.authorization("https://push.example", "https://fleet.example", time.Unix(1_800_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	token, key, _ := strings.Cut(strings.TrimPrefix(header, "vapid t="), ", k=")
	parts := strings.Split(token, ".")
	if len(parts) != 3 || key != a.public {
		t.Fatal(header)
	}
	public, _ := b64.DecodeString(key)
	k, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), public)
	if err != nil {
		t.Fatal(err)
	}
	signature, _ := b64.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(signature) != 64 || !ecdsa.Verify(k, sum[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
		t.Fatal("the signature is not valid")
	}
	var claims struct {
		Aud, Sub string
		Exp      int64
	}
	raw, _ := b64.DecodeString(parts[1])
	if err := json.Unmarshal(raw, &claims); err != nil || claims.Aud != "https://push.example" || claims.Sub != "https://fleet.example" || claims.Exp != 1_800_043_200 {
		t.Fatalf("%+v", claims)
	}
}

func TestOnlyKnownServices(t *testing.T) {
	s := &Service{Known: known}
	for raw, ok := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/abc": true, "https://updates.push.services.mozilla.com/wpush/v2/x": true, "https://web.push.apple.com/Qx": true,
		"https://db5p.notify.windows.com/w/?token=x": true, "http://fcm.googleapis.com/x": false, "https://127.0.0.1/x": false, "https://localhost/x": false,
		"https://fcm.googleapis.com.evil.example/x": false, "https://evilpush.apple.com/x": false, "https://user@fcm.googleapis.com/x": false, "https://fcm.googleapis.com:8443/x": false, "": false,
	} {
		if _, err := s.endpoint(raw); (err == nil) != ok {
			t.Errorf("%s: %v", raw, err)
		}
	}
}
