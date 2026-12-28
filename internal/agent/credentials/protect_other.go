//go:build !windows

package credentials

import (
	"errors"
	"os"
)

// Other systems are supported for development and CI only and have no equivalent of
// DPAPI here. The caller has to accept unencrypted storage explicitly.
func allowed() error {
	if os.Getenv("MTFLEET_INSECURE_CREDENTIALS") != "1" {
		return errors.New("secure credential storage is only available on Windows; set MTFLEET_INSECURE_CREDENTIALS=1 for development")
	}
	return nil
}

func protect(plain []byte) ([]byte, error)    { return plain, allowed() }
func unprotect(sealed []byte) ([]byte, error) { return sealed, allowed() }
