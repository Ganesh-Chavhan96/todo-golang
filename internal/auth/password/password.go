// Package password hashes and verifies passwords with argon2id, and bounds how
// many of these computations run at once.
package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// The parameters of new hashes.
const (
	memoryKiB = 64 * 1024
	passes    = 3
	threads   = 2
	saltLen   = 16
	keyLen    = 32
)

// The most that Verify accepts, so that a bad stored hash can't exhaust the
// process.
const (
	maxMemoryKiB = 256 * 1024
	maxPasses    = 10
	maxThreads   = 16
)

var (
	// ErrBusy reports that ctx was done before a computation could start.
	ErrBusy = errors.New("no password hashing slot")
	// ErrInvalidHash reports a stored hash that can't be used.
	ErrInvalidHash = errors.New("invalid password hash")
)

var b64 = base64.RawStdEncoding.Strict()

type params struct {
	memory, passes uint32
	threads        uint8
}

// Hasher hashes and verifies passwords. It is safe for concurrent use.
type Hasher struct {
	slots chan struct{}
}

// New returns a Hasher that runs up to concurrency computations at once.
func New(concurrency int) (*Hasher, error) {
	if concurrency <= 0 {
		return nil, fmt.Errorf("new hasher: concurrency %d is not positive", concurrency)
	}
	return &Hasher{slots: make(chan struct{}, concurrency)}, nil
}

// Hash returns the argon2id hash of password in PHC string format, with a new
// random salt. It waits for a slot and returns ErrBusy if ctx is done first.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, saltLen)
	_, _ = rand.Read(salt) // never fails
	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	defer h.release()
	key := argon2.IDKey([]byte(password), salt, passes, memoryKiB, threads, keyLen)
	return encode(salt, key), nil
}

// Verify reports whether password matches the PHC string encoded. It returns
// ErrInvalidHash if encoded is malformed or its parameters are out of bounds,
// and ErrBusy if ctx is done before it gets a slot.
func (h *Hasher) Verify(ctx context.Context, password, encoded string) (bool, error) {
	p, salt, want, err := decode(encoded)
	if err != nil {
		return false, err
	}
	if err := h.acquire(ctx); err != nil {
		return false, err
	}
	defer h.release()
	got := argon2.IDKey([]byte(password), salt, p.passes, p.memory, p.threads, keyLen)
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// DummyHash returns a hash that no password matches and that takes as long to
// verify as a real one. It is what to verify against when there is no account.
func DummyHash() string {
	salt, key := make([]byte, saltLen), make([]byte, keyLen)
	_, _ = rand.Read(salt) // never fails
	_, _ = rand.Read(key)
	return encode(salt, key)
}

func (h *Hasher) acquire(ctx context.Context) error {
	// select picks at random, so check first that ctx isn't already done.
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: %w", ErrBusy, err)
	}
	select {
	case h.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", ErrBusy, ctx.Err())
	}
}

func (h *Hasher) release() { <-h.slots }

func encode(salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memoryKiB, passes, threads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

func decode(encoded string) (params, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v="+strconv.Itoa(argon2.Version) {
		return params{}, nil, nil, ErrInvalidHash
	}
	p, ok := decodeParams(parts[3])
	if !ok {
		return params{}, nil, nil, ErrInvalidHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) != saltLen {
		return params{}, nil, nil, ErrInvalidHash
	}
	key, err := b64.DecodeString(parts[5])
	if err != nil || len(key) != keyLen {
		return params{}, nil, nil, ErrInvalidHash
	}
	return p, salt, key, nil
}

// decodeParams reads "m=<memory>,t=<passes>,p=<threads>".
func decodeParams(s string) (params, bool) {
	fields := strings.Split(s, ",")
	if len(fields) != 3 {
		return params{}, false
	}
	var values [3]uint64
	for i, f := range []struct {
		prefix string
		max    uint64
	}{{"m=", maxMemoryKiB}, {"t=", maxPasses}, {"p=", maxThreads}} {
		digits, found := strings.CutPrefix(fields[i], f.prefix)
		n, err := strconv.ParseUint(digits, 10, 32)
		// argon2 panics on 0 passes or threads.
		if !found || err != nil || n == 0 || n > f.max {
			return params{}, false
		}
		values[i] = n
	}
	return params{memory: uint32(values[0]), passes: uint32(values[1]), threads: uint8(values[2])}, true //nolint:gosec // G115: each value is bounded above
}
