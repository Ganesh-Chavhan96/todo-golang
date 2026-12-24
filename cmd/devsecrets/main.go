// Command devsecrets creates the secrets that local development needs: the env
// file for Docker Compose and the Ed25519 key pair that signs access tokens.
// It refuses to overwrite existing files unless -force is set.
//
// Only the owner can read the env file. The key files are readable by everyone,
// because app containers run as another user (UID 65532) and read them through a
// bind mount. The secrets directory keeps other host users out.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const secretBytes = 32

func main() {
	dir := flag.String("dir", filepath.Join("deploy", "compose"), "directory to write to")
	force := flag.Bool("force", false, "overwrite existing files")
	flag.Parse()

	if err := run(*dir, *force); err != nil {
		fmt.Fprintln(os.Stderr, "devsecrets:", err)
		os.Exit(1)
	}
}

type file struct {
	path string
	data []byte
	mode fs.FileMode
}

// run writes all the files, or none of them if one already exists and force is
// false.
func run(dir string, force bool) error {
	env, err := envFile()
	if err != nil {
		return err
	}
	private, public, err := keyPair()
	if err != nil {
		return err
	}
	secrets := filepath.Join(dir, "secrets")
	files := []file{
		{filepath.Join(dir, ".env"), env, 0o600},
		{filepath.Join(secrets, "jwt_private.pem"), private, 0o644},
		{filepath.Join(secrets, "jwt_public.pem"), public, 0o644},
	}

	if !force {
		for _, f := range files {
			switch _, err := os.Stat(f.path); {
			case err == nil:
				return fmt.Errorf("%s already exists; use -force to overwrite", f.path)
			case !errors.Is(err, fs.ErrNotExist):
				return err
			}
		}
	}

	if err := os.MkdirAll(secrets, 0o700); err != nil {
		return err
	}
	// MkdirAll leaves an existing directory as it is, and this one protects the
	// readable private key.
	if err := os.Chmod(secrets, 0o700); err != nil { // #nosec G302 -- a directory needs the execute bit
		return err
	}
	for _, f := range files {
		if err := write(f); err != nil {
			return err
		}
		fmt.Println("wrote", f.path)
	}
	return nil
}

// write creates or replaces a file with exactly the mode of f. Windows ignores
// the permission bits.
func write(f file) error {
	// Removing first means an existing file doesn't keep wider permissions.
	if err := os.Remove(f.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.WriteFile(f.path, f.data, 0o600); err != nil {
		return err
	}
	// Chmod, unlike WriteFile, isn't narrowed by the umask.
	return os.Chmod(f.path, f.mode)
}

func envFile() ([]byte, error) {
	token, err := randomBytes(secretBytes)
	if err != nil {
		return nil, err
	}
	cursorKey, err := randomBytes(secretBytes)
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, "INTERNAL_GRPC_TOKEN=%s\nCURSOR_HMAC_KEYS=v1:%s\n",
		base64.RawURLEncoding.EncodeToString(token),
		base64.StdEncoding.EncodeToString(cursorKey)), nil
}

func randomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("read random bytes: %w", err)
	}
	return b, nil
}

// keyPair returns a new Ed25519 key pair: the private key as PKCS#8 PEM and the
// public key as PKIX PEM.
func keyPair() (private, public []byte, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate key: %w", err)
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, nil, fmt.Errorf("encode private key: %w", err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, nil, fmt.Errorf("encode public key: %w", err)
	}
	private = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})
	public = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	return private, public, nil
}
