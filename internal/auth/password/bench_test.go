package password

import (
	"context"
	"testing"
)

// BenchmarkVerify is the argon2id cost of one login.
//
//	go test -run '^$' -bench Verify ./internal/auth/password/
func BenchmarkVerify(b *testing.B) {
	h, err := New(1)
	if err != nil {
		b.Fatal(err)
	}
	encoded, err := h.Hash(context.Background(), "correct horse battery")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := h.Verify(context.Background(), "correct horse battery", encoded); err != nil {
			b.Fatal(err)
		}
	}
}
