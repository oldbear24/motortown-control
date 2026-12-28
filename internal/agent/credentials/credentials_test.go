package credentials

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestRoundTripIsEncryptedAndNotPrintable(t *testing.T) {
	t.Setenv("MTFLEET_INSECURE_CREDENTIALS", "1") // needed by CI on Linux, ignored on Windows
	dir := t.TempDir()
	if _, err := Load(dir); !errors.Is(err, ErrNotPaired) {
		t.Fatal(err)
	}
	want := Credential{Token: "mtfa_example_secret", ExpiresAt: time.Now().UTC().Truncate(time.Second)}
	if err := Save(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || got != want {
		t.Fatalf("%v", err)
	}
	raw, _ := os.ReadFile(path(dir))
	if os.Getenv("OS") == "Windows_NT" && bytes.Contains(raw, []byte("secret")) {
		t.Fatal("the credential is stored in plain text")
	}
	for _, text := range []string{fmt.Sprint(want), fmt.Sprintf("%+v", want), fmt.Sprintf("%#v", want), fmt.Sprintf("%v", &want)} {
		if bytes.Contains([]byte(text), []byte("secret")) {
			t.Fatalf("the credential can be logged: %s", text)
		}
	}
	if err := Delete(dir); err != nil {
		t.Fatal(err)
	}
	if err := Delete(dir); err != nil {
		t.Fatal("deleting twice must work")
	}
}
