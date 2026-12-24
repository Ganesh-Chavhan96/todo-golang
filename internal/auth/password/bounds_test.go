package password

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"
)

// With an ended context, a hash that gets as far as argon2 is ErrBusy, so
// ErrInvalidHash shows that its parameters never reach it.
func TestVerifyBoundsAreCheckedBeforeArgon2(t *testing.T) {
	h := newHasher(t, 1)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	b64 := base64.RawStdEncoding
	salt, key := b64.EncodeToString(make([]byte, saltLen)), b64.EncodeToString(make([]byte, keyLen))
	build := func(version, p, salt, key string) string {
		return fmt.Sprintf("$argon2id$%s$%s$%s$%s", version, p, salt, key)
	}
	for _, p := range []string{
		"m=262145,t=3,p=2", "m=4294967295,t=3,p=2", "m=4294967296,t=3,p=2",
		"m=65536,t=11,p=2", "m=65536,t=4294967295,p=2",
		"m=65536,t=3,p=17", "m=65536,t=3,p=258", // 258 would wrap to 2 in a uint8
		"m=0,t=3,p=2", "m=-1,t=3,p=2", "m=+65536,t=3,p=2", "m=,t=3,p=2", "m=65536,t=3,p=2,x=1",
	} {
		if _, err := h.Verify(ctx, "x", build("v=19", p, salt, key)); !errors.Is(err, ErrInvalidHash) {
			t.Errorf("%s: error = %v, want ErrInvalidHash", p, err)
		}
	}
	for name, encoded := range map[string]string{
		"no version":  build("m=65536", "m=65536,t=3,p=2", salt, key),
		"version 20":  build("v="+strconv.Itoa(20), "m=65536,t=3,p=2", salt, key),
		"long salt":   build("v=19", "m=65536,t=3,p=2", b64.EncodeToString(make([]byte, saltLen+1)), key),
		"long key":    build("v=19", "m=65536,t=3,p=2", salt, b64.EncodeToString(make([]byte, keyLen+1))),
		"empty salt":  build("v=19", "m=65536,t=3,p=2", "", key),
		"empty key":   build("v=19", "m=65536,t=3,p=2", salt, ""),
		"padded salt": build("v=19", "m=65536,t=3,p=2", salt+"==", key),
	} {
		if _, err := h.Verify(ctx, "x", encoded); !errors.Is(err, ErrInvalidHash) {
			t.Errorf("%s: error = %v, want ErrInvalidHash", name, err)
		}
	}
	// The bounds themselves are accepted.
	if _, err := h.Verify(ctx, "x", build("v=19", "m=262144,t=10,p=16", salt, key)); !errors.Is(err, ErrBusy) {
		t.Errorf("parameters at the bounds: error = %v, want ErrBusy", err)
	}
}

func TestSemaphoreAllowsUpToTheLimit(t *testing.T) {
	h := newHasher(t, 2)
	h.slots <- struct{}{} // one of the two slots is held
	if _, err := h.Hash(t.Context(), "x"); err != nil {
		t.Fatalf("Hash with a free slot: %v", err)
	}
	h.slots <- struct{}{}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	if _, err := h.Hash(ctx, "x"); !errors.Is(err, ErrBusy) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Hash at the limit: error = %v, want ErrBusy and DeadlineExceeded", err)
	}
}
