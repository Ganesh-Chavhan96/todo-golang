//go:build integration

package ratelimit_test

import (
	"cmp"
	"context"
	"crypto/rand"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/valkeyx"
)

func TestPerUserValkey(t *testing.T) {
	c, err := valkeyx.New(t.Context(), cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379"))
	if err != nil {
		t.Fatal(err)
	}
	uid := "test-" + rand.Text()
	closed := false
	t.Cleanup(func() {
		if !closed {
			c.Close()
		}
	})

	var failed int
	l := ratelimit.New(c, ratelimit.OnFailOpen(func(context.Context, string, error) { failed++ }))
	h, request := authenticated(t, ratelimit.PerUser(l, 1, 3, httpx.WriteError)(noContent))
	codes := map[int]int{}
	var last *httptest.ResponseRecorder
	for range 5 {
		last = serve(h, request(uid))
		codes[last.Code]++
	}
	// One token may be refilled on a slow machine.
	if codes[204] < 3 || codes[204] > 4 || codes[429] != 5-codes[204] || failed != 0 {
		t.Fatalf("codes = %v, failed open %d times", codes, failed)
	}
	if last.Code == 429 && last.Header().Get("Retry-After") != "1" {
		t.Errorf("Retry-After = %q", last.Header().Get("Retry-After"))
	}

	if err := c.Do(t.Context(), c.B().Del().Key(ratelimit.APIUserKey(uid)).Build()).Error(); err != nil {
		t.Error(err)
	}
	c.Close()
	closed = true
	if rec := serve(h, request(uid)); rec.Code != 204 || failed != 1 {
		t.Errorf("closed client: %d, failed open %d times", rec.Code, failed)
	}
}
