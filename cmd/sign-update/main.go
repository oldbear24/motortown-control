// Command sign-update writes the signed description of a release, with which the app
// updates itself. The release workflow provides the key.
//
//	sign-update --generate KEYFILE                       creates a key and prints the public one
//	sign-update --version 1.2.3 --out update.json FILE   signs with UPDATE_SIGNING_KEY or --key
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/oldbear24/motortown-control/internal/agent/update"
)

func main() {
	generate := flag.String("generate", "", "write a new private key to this file")
	version := flag.String("version", "", "version of the program")
	out := flag.String("out", update.ManifestName, "file to write")
	keyFile := flag.String("key", "", "file with the private key instead of UPDATE_SIGNING_KEY")
	flag.Parse()
	if err := run(*generate, *version, *out, *keyFile, flag.Arg(0)); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run(generate, version, out, keyFile, program string) error {
	if generate != "" {
		public, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		f, err := os.OpenFile(generate, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // never replaces a key
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(f, base64.StdEncoding.EncodeToString(private.Seed()))
		fmt.Println(base64.StdEncoding.EncodeToString(public))
		return errors.Join(err, f.Close())
	}
	secret := os.Getenv("UPDATE_SIGNING_KEY")
	if keyFile != "" {
		raw, err := os.ReadFile(keyFile)
		if err != nil {
			return err
		}
		secret = string(raw)
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(secret))
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("the signing key is missing or damaged")
	}
	key := ed25519.NewKeyFromSeed(seed)
	m, err := update.Describe(program, version, key)
	if err != nil {
		return err
	}
	// A release with the wrong key would never be installed by anybody.
	if public := update.Key(); keyFile == "" && !public.Equal(key.Public()) {
		return errors.New("this key does not belong to the public key in the source code")
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(out, append(raw, '\n'), 0o644)
}
