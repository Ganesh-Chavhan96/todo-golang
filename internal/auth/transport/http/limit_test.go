package httptransport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/valkeyx"
)

// limitedOperations are the public writes with a per-address limit, each with
// its bucket for the address of httptest.NewRequest.
var limitedOperations = []struct {
	op  operation
	key string
}{
	{operations[0], "rl:register:ip:192.0.2.1"},
	{operations[2], "rl:refresh:ip:192.0.2.1"},
}

func serveOperation(h http.Handler, op operation) *httptest.ResponseRecorder {
	r := httptest.NewRequest(op.method, op.path, strings.NewReader(op.body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestIPRateLimit(t *testing.T) {
	for _, tt := range limitedOperations {
		t.Run(tt.op.name, func(t *testing.T) {
			f := newFixture(t)
			f.ipLimiter.result = ratelimit.Result{
				Evaluated: true, Allowed: true, Limit: 10, Remaining: 9, Reset: time.Second,
			}

			w := serveOperation(f.handler, tt.op)
			if w.Code != tt.op.status || w.Header().Get("RateLimit-Remaining") != "9" {
				t.Errorf("allowed = %d, headers %v", w.Code, w.Header())
			}
			if len(f.ipLimiter.keys) != 1 || f.ipLimiter.keys[0] != tt.key {
				t.Errorf("buckets = %q, want %q", f.ipLimiter.keys, tt.key)
			}

			f.ipLimiter.result = ratelimit.Result{Evaluated: true, Limit: 10, RetryAfter: 1500 * time.Millisecond}
			// An invalid body counts too, since the limit comes first.
			op := tt.op
			op.body = "not json"
			w = serveOperation(f.handler, op)
			if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "2" ||
				!strings.Contains(w.Body.String(), `"rate_limited"`) {
				t.Errorf("denied = %d %s, headers %v", w.Code, w.Body, w.Header())
			}
		})
	}
}

func TestIPRateLimitFailsOpen(t *testing.T) {
	// Nothing listens on port 1.
	vk, err := valkeyx.New(t.Context(), "127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(vk.Close)
	failures := 0
	limiter := ratelimit.New(vk, ratelimit.OnFailOpen(func(context.Context, string, error) { failures++ }))

	handler := perIP(limiter, ratelimit.RegisterIPKey, 1)(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) }))
	for range 3 {
		w := serveOperation(handler, operations[0])
		if w.Code != http.StatusCreated || w.Header().Get("RateLimit-Limit") != "" {
			t.Errorf("with Valkey down = %d, headers %v", w.Code, w.Header())
		}
	}
	if failures != 3 {
		t.Errorf("fail-open hook ran %d times, want 3", failures)
	}
}
