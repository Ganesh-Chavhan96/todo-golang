package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEnvFile(t *testing.T) {
	env, err := envFile()
	if err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(env)), "\n") {
		name, value, _ := strings.Cut(line, "=")
		vars[name] = value
	}

	token := vars["INTERNAL_GRPC_TOKEN"]
	if b, err := base64.RawURLEncoding.DecodeString(token); err != nil || len(b) != 32 || len(token) != 43 {
		t.Errorf("INTERNAL_GRPC_TOKEN is not 32 bytes in 43 base64url characters")
	}
	encoded, ok := strings.CutPrefix(vars["CURSOR_HMAC_KEYS"], "v1:")
	if b, err := base64.StdEncoding.DecodeString(encoded); !ok || err != nil || len(b) != 32 {
		t.Errorf("CURSOR_HMAC_KEYS is not v1:<base64 of 32 bytes>")
	}
}

func TestKeyPair(t *testing.T) {
	private, public, err := keyPair()
	if err != nil {
		t.Fatal(err)
	}
	privBlock, _ := pem.Decode(private)
	pubBlock, _ := pem.Decode(public)
	if privBlock == nil || pubBlock == nil {
		t.Fatal("not PEM")
	}
	priv, err := x509.ParsePKCS8PrivateKey(privBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.ParsePKIXPublicKey(pubBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	privKey, ok := priv.(ed25519.PrivateKey)
	if !ok || !privKey.Public().(ed25519.PublicKey).Equal(pub) {
		t.Error("the keys are not an Ed25519 pair")
	}
}

func TestRunOverwrite(t *testing.T) {
	dir := t.TempDir()
	if err := run(dir, false); err != nil {
		t.Fatal(err)
	}
	env := filepath.Join(dir, ".env")
	first, err := os.ReadFile(env) // #nosec G304 -- a path in the test directory
	if err != nil {
		t.Fatal(err)
	}

	if err := run(dir, false); err == nil {
		t.Error("run overwrote existing files without force")
	}
	kept, err := os.ReadFile(env) // #nosec G304 -- a path in the test directory
	if err != nil || !bytes.Equal(kept, first) {
		t.Errorf("the env file changed: %v", err)
	}

	if err := run(dir, true); err != nil {
		t.Fatal(err)
	}
	replaced, err := os.ReadFile(env) // #nosec G304 -- a path in the test directory
	if err != nil || bytes.Equal(replaced, first) {
		t.Errorf("force did not replace the env file: %v", err)
	}
}

func TestRunModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ignores the permission bits")
	}
	dir := t.TempDir()
	secrets := filepath.Join(dir, "secrets")
	// An existing directory with wider permissions must be narrowed.
	if err := os.Mkdir(secrets, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := run(dir, false); err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]os.FileMode{
		secrets:                    0o700,
		filepath.Join(dir, ".env"): 0o600,
		filepath.Join(secrets, "jwt_private.pem"): 0o644,
		filepath.Join(secrets, "jwt_public.pem"):  0o644,
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s has mode %o, want %o", path, got, want)
		}
	}
}
