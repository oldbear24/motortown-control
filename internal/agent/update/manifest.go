// Package update replaces the running app with a newer version. A new version is accepted
// only with a signature of the project, so neither a server nor somebody in the network
// can make the app run a foreign program.
package update

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// publicKey belongs to the signing key of the release workflow. Tests build the app with
// their own key; it cannot be changed at runtime.
var publicKey = "OYAR7ck4f2gA/vlsuWWC1wOr0Nojdpcpc4Vi8v8U4YE="

// Names of the files next to each other on a server or in a release.
const (
	ManifestName = "update.json"
	ProgramName  = "MotorTownFleet.exe"
)

const maxProgram = 200 << 20

// Manifest describes the newest version.
type Manifest struct {
	Version   string `json:"version"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Signature string `json:"signature"`
}

func (m *Manifest) message() []byte {
	return fmt.Appendf(nil, "motortown-fleet update 1\n%s\n%s\n%d\n%s\n", ProgramName, m.Version, m.Size, m.SHA256)
}

// Describe measures a program and signs the result.
func Describe(file, version string, key ed25519.PrivateKey) (*Manifest, error) {
	if _, ok := parse(version); !ok {
		return nil, fmt.Errorf("%q is not a released version", version)
	}
	sum, size, err := digest(file)
	if err != nil {
		return nil, err
	}
	m := &Manifest{Version: version, Size: size, SHA256: sum}
	m.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, m.message()))
	return m, nil
}

// Verify checks the signature.
func (m *Manifest) Verify(key ed25519.PublicKey) error {
	signature, err := base64.StdEncoding.DecodeString(m.Signature)
	if err != nil || len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, m.message(), signature) {
		return errors.New("the update is not signed by the project")
	}
	if _, ok := parse(m.Version); !ok || m.Size < 1 || m.Size > maxProgram {
		return errors.New("the description of the update is not valid")
	}
	return nil
}

func digest(file string) (sum string, size int64, err error) {
	f, err := os.Open(file)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	if size, err = io.Copy(h, f); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), size, nil
}

var released = regexp.MustCompile(`^(\d{1,6})\.(\d{1,6})\.(\d{1,6})$`)

func parse(version string) (v [3]int, ok bool) {
	m := released.FindStringSubmatch(strings.TrimSpace(version))
	if m == nil {
		return v, false
	}
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

// newer reports whether a is a later release than b. Development builds are neither
// updated nor offered.
func newer(a, b string) bool {
	x, ok1 := parse(a)
	y, ok2 := parse(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// Key returns the public key of this build, or nil without one.
func Key() ed25519.PublicKey {
	raw, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil
	}
	return raw
}
