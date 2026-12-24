package password

import (
	"context"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
)

func newHasher(t *testing.T, n int) *Hasher {
	t.Helper()
	h, err := New(n)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestNewRejectsNonPositiveConcurrency(t *testing.T) {
	for _, n := range []int{0, -1} {
		if _, err := New(n); err == nil {
			t.Errorf("New(%d) returned no error", n)
		}
	}
}

func TestHashAndVerify(t *testing.T) {
	h := newHasher(t, 2)
	ctx := t.Context()
	encoded, err := h.Hash(ctx, "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	format := regexp.MustCompile(`^\$argon2id\$v=19\$m=65536,t=3,p=2\$[A-Za-z0-9+/]{22}\$[A-Za-z0-9+/]{43}$`)
	if !format.MatchString(encoded) {
		t.Fatalf("hash %q is not in the expected PHC format", encoded)
	}
	other, err := h.Hash(ctx, "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if other == encoded {
		t.Error("two hashes of one password are equal, so the salt isn't random")
	}

	tampered := []byte(encoded)
	i := strings.LastIndex(encoded, "$") + 1
	if tampered[i] == 'A' {
		tampered[i] = 'B'
	} else {
		tampered[i] = 'A'
	}
	for _, tc := range []struct {
		name, password, encoded string
		want                    bool
	}{
		{"right password", "correct horse", encoded, true},
		{"wrong password", "correct horsf", encoded, false},
		{"tampered hash", "correct horse", string(tampered), false},
		{"dummy hash", "correct horse", DummyHash(), false},
	} {
		got, err := h.Verify(ctx, tc.password, tc.encoded)
		if err != nil || got != tc.want {
			t.Errorf("%s: Verify = %v, %v; want %v, nil", tc.name, got, err, tc.want)
		}
	}
}

func TestVerifyRejectsBadHashes(t *testing.T) {
	h := newHasher(t, 1)
	salt := base64.RawStdEncoding.EncodeToString(make([]byte, saltLen))
	key := base64.RawStdEncoding.EncodeToString(make([]byte, keyLen))
	build := func(alg, version, p, salt, key string) string {
		return strings.Join([]string{"", alg, version, p, salt, key}, "$")
	}
	const good = "m=65536,t=3,p=2"
	for name, encoded := range map[string]string{
		"empty":            "",
		"other algorithm":  build("argon2i", "v=19", good, salt, key),
		"wrong version":    build("argon2id", "v=16", good, salt, key),
		"memory too large": build("argon2id", "v=19", "m=262145,t=3,p=2", salt, key),
		"too many passes":  build("argon2id", "v=19", "m=65536,t=11,p=2", salt, key),
		"too many threads": build("argon2id", "v=19", "m=65536,t=3,p=17", salt, key),
		"zero passes":      build("argon2id", "v=19", "m=65536,t=0,p=2", salt, key),
		"zero threads":     build("argon2id", "v=19", "m=65536,t=3,p=0", salt, key),
		"missing param":    build("argon2id", "v=19", "m=65536,t=3", salt, key),
		"wrong order":      build("argon2id", "v=19", "t=3,m=65536,p=2", salt, key),
		"trailing text":    build("argon2id", "v=19", good+"x", salt, key),
		"short salt":       build("argon2id", "v=19", good, salt[:11], key),
		"short key":        build("argon2id", "v=19", good, salt, key[:22]),
		"bad base64":       build("argon2id", "v=19", good, salt, "!"+key[1:]),
		"extra part":       build("argon2id", "v=19", good, salt, key) + "$x",
	} {
		if ok, err := h.Verify(t.Context(), "x", encoded); ok || !errors.Is(err, ErrInvalidHash) {
			t.Errorf("%s: Verify = %v, %v; want false, ErrInvalidHash", name, ok, err)
		}
	}
}

func TestSemaphore(t *testing.T) {
	h := newHasher(t, 1)
	h.slots <- struct{}{} // another computation holds the only slot

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := h.Hash(ctx, "x"); !errors.Is(err, ErrBusy) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Hash error = %v, want ErrBusy and DeadlineExceeded", err)
	}
	if _, err := h.Verify(ctx, "x", DummyHash()); !errors.Is(err, ErrBusy) {
		t.Errorf("Verify error = %v, want ErrBusy", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := h.Hash(t.Context(), "x")
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("Hash ran while the slot was held, error %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	h.release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(h.slots) != 0 {
		t.Errorf("%d slots are still held", len(h.slots))
	}
}
