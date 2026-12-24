//go:build integration

package ratelimit

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/valkeyx"
)

func valkeyAddr() string {
	return cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379")
}

func newClient(t *testing.T) *valkeyx.Client {
	t.Helper()
	c, err := valkeyx.New(t.Context(), valkeyAddr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

// setup returns a limiter that must not fail open, and an unused key.
func setup(t *testing.T) (*Limiter, *valkeyx.Client, string) {
	t.Helper()
	c := newClient(t)
	key := "test:ratelimit:" + rand.Text()
	t.Cleanup(func() {
		// t.Context is already canceled here.
		if err := c.Do(context.Background(), c.B().Del().Key(key).Build()).Error(); err != nil {
			t.Error(err)
		}
	})
	l := New(c, OnFailOpen(func(_ context.Context, _ string, err error) { t.Errorf("failed open: %v", err) }))
	return l, c, key
}

func TestBurstThenDeny(t *testing.T) {
	l, _, key := setup(t)
	// Slow enough that nothing is refilled during the test.
	rule := Rule{Rate: 5, Per: time.Hour}
	const token = time.Hour / 5

	for i := range 5 {
		got := l.Allow(t.Context(), key, rule)
		if !got.Evaluated || !got.Allowed || got.Limit != 5 || got.Remaining != 4-i || got.RetryAfter != 0 {
			t.Fatalf("request %d = %+v", i+1, got)
		}
		full := time.Duration(i+1) * token
		if got.Reset > full || got.Reset < full-time.Minute {
			t.Errorf("request %d: reset = %v, want about %v", i+1, got.Reset, full)
		}
	}
	got := l.Allow(t.Context(), key, rule)
	if !got.Evaluated || got.Allowed || got.Remaining != 0 {
		t.Fatalf("over the burst = %+v", got)
	}
	if got.RetryAfter > token || got.RetryAfter < token-time.Minute {
		t.Errorf("retry after = %v, want about %v", got.RetryAfter, token)
	}
	if got.Reset > time.Hour || got.Reset < time.Hour-time.Minute {
		t.Errorf("reset = %v, want about 1h", got.Reset)
	}
}

func TestRefill(t *testing.T) {
	l, _, key := setup(t)
	// Long enough that a slow round trip to Valkey doesn't refill a token
	// between the first requests.
	rule := Rule{Rate: 1, Per: 2 * time.Second, Burst: 2}

	l.Allow(t.Context(), key, rule)
	l.Allow(t.Context(), key, rule)
	got := l.Allow(t.Context(), key, rule)
	if got.Allowed || got.RetryAfter <= 0 || got.RetryAfter > rule.Per {
		t.Fatalf("over the burst = %+v", got)
	}
	time.Sleep(got.RetryAfter + 20*time.Millisecond)
	got = l.Allow(t.Context(), key, rule)
	if !got.Allowed {
		t.Fatalf("after the retry time = %+v", got)
	}
	// The bucket never holds more than the burst.
	time.Sleep(got.Reset + rule.Per)
	if got := l.Allow(t.Context(), key, rule); !got.Allowed || got.Remaining != 1 {
		t.Errorf("after a long wait = %+v", got)
	}
}

func TestConcurrent(t *testing.T) {
	l, _, key := setup(t)
	rule := Rule{Rate: 1, Per: time.Hour, Burst: 10}

	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if l.Allow(t.Context(), key, rule).Allowed {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if got := allowed.Load(); got != 10 {
		t.Errorf("allowed %d of 50, want the burst of 10", got)
	}
}

func TestTTL(t *testing.T) {
	l, c, key := setup(t)
	got := l.Allow(t.Context(), key, Rule{Rate: 5, Per: time.Minute})
	ms, err := c.Do(t.Context(), c.B().Pttl().Key(key).Build()).AsInt64()
	if err != nil {
		t.Fatal(err)
	}
	// Until the bucket is full, plus 1 s.
	want := got.Reset + time.Second
	if ttl := time.Duration(ms) * time.Millisecond; ttl > want+time.Millisecond || ttl < want-5*time.Second {
		t.Errorf("ttl = %v, want about %v", ttl, want)
	}
}

func TestFailOpen(t *testing.T) {
	c := newClient(t)
	c.Close()

	var calls int
	l := New(c, OnFailOpen(func(_ context.Context, key string, err error) {
		calls++
		if key != "test:ratelimit:closed" || err == nil {
			t.Errorf("hook(%q, %v)", key, err)
		}
	}))
	got := l.Allow(t.Context(), "test:ratelimit:closed", Rule{Rate: 1, Per: time.Second})
	if got != (Result{Allowed: true}) || calls != 1 {
		t.Errorf("Allow = %+v with %d hook calls", got, calls)
	}
}

// stallingProxy forwards TCP connections to upstream. After stall is called it
// drops what the clients send, so the server never answers, while the
// connections stay open and new ones are still accepted.
func stallingProxy(t *testing.T, upstream string) (addr string, stall, stop func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var (
		stalled atomic.Bool
		mu      sync.Mutex
		conns   []net.Conn
		wg      sync.WaitGroup
	)
	wg.Go(func() {
		for {
			down, err := ln.Accept()
			if err != nil {
				return
			}
			up, err := net.Dial("tcp", upstream)
			if err != nil {
				t.Error(err)
				_ = down.Close()
				return
			}
			mu.Lock()
			conns = append(conns, down, up)
			mu.Unlock()
			wg.Go(func() { _, _ = io.Copy(down, up) })
			wg.Go(func() {
				buf := make([]byte, 4096)
				for {
					n, err := down.Read(buf)
					if err != nil {
						return
					}
					if !stalled.Load() {
						if _, err := up.Write(buf[:n]); err != nil {
							return
						}
					}
				}
			})
		}
	})
	stop = sync.OnceFunc(func() {
		_ = ln.Close()
		mu.Lock()
		for _, c := range conns {
			_ = c.Close()
		}
		mu.Unlock()
		wg.Wait()
	})
	t.Cleanup(stop)
	return ln.Addr().String(), func() { stalled.Store(true) }, stop
}

func TestFailOpenOnStall(t *testing.T) {
	addr, stall, stop := stallingProxy(t, valkeyAddr())
	// The handshake and ping go through before the stall.
	c, err := valkeyx.New(t.Context(), addr)
	if err != nil {
		t.Fatal(err)
	}
	// Cleanups run last first: drop the connections, then close the client.
	t.Cleanup(c.Close)
	t.Cleanup(stop)
	stall()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var calls int
	l := New(c, OnFailOpen(func(hookCtx context.Context, _ string, err error) {
		calls++
		if hookCtx != ctx || !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("hook: caller's context = %t, err = %v", hookCtx == ctx, err)
		}
	}))
	// The second call finds the connection the first one gave up on.
	for i := range 2 {
		start := time.Now()
		got := l.Allow(ctx, "test:ratelimit:stall", Rule{Rate: 1, Per: time.Second})
		if took := time.Since(start); took >= time.Second {
			t.Errorf("call %d took %v, want about %v", i+1, took, DefaultTimeout)
		}
		if got != (Result{Allowed: true}) || calls != i+1 {
			t.Errorf("call %d: Allow = %+v with %d hook calls", i+1, got, calls)
		}
		if err := ctx.Err(); err != nil {
			t.Fatalf("call %d: caller's context: %v", i+1, err)
		}
	}
}
