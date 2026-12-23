//go:build integration

package authn

import (
	"cmp"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/health"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/valkeyx"
)

func TestValkeyRevocations(t *testing.T) {
	ctx := t.Context()
	client, err := valkeyx.New(ctx, cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	revocations := NewValkeyRevocations(client)
	const jti = "test-authn-jti"
	key := "revoked:jti:" + jti
	if err := client.Do(ctx, client.B().Del().Key(key).Build()).Error(); err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		got, err := revocations.IsRevoked(ctx, jti)
		if err != nil || got != want {
			t.Errorf("IsRevoked = %v, %v; want %v", got, err, want)
		}
	}
	check(false)
	if err := client.Do(ctx, client.B().Set().Key(key).Value("1").ExSeconds(60).Build()).Error(); err != nil {
		t.Fatal(err)
	}
	check(true)
	if err := client.Do(ctx, client.B().Del().Key(key).Build()).Error(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	health.Readyz(health.Valkey(client)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("readyz = %d %s, want 200", rec.Code, rec.Body)
	}
}

// proxy forwards to addr until stop, which makes the server look down.
func proxy(t *testing.T, addr string) (string, func()) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	stopped := false
	stop := func() {
		mu.Lock()
		defer mu.Unlock()
		stopped = true
		_ = l.Close()
		for _, c := range conns {
			_ = c.Close()
		}
	}
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", addr) //nolint:gosec // the test server
			if err != nil {
				_ = in.Close()
				continue
			}
			mu.Lock()
			if stopped {
				_, _ = in.Close(), out.Close()
			}
			conns = append(conns, in, out)
			mu.Unlock()
			go func() { _, _ = io.Copy(out, in) }()
			go func() { _, _ = io.Copy(in, out) }()
		}
	}()
	t.Cleanup(stop)
	return l.Addr().String(), stop
}

func TestValkeyDown(t *testing.T) {
	ctx := t.Context()
	addr, stop := proxy(t, cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379"))
	client, err := valkeyx.New(ctx, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	stop()

	rec := httptest.NewRecorder()
	health.Readyz(health.Valkey(client)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("readyz = %d %s, want 503", rec.Code, rec.Body)
	}

	pub, priv := newKey(t)
	header := "Bearer " + sign(t, jwt.SigningMethodEdDSA, priv, Thumbprint(pub), validClaims())
	start := time.Now()
	rec, _ = call(newVerifier(t, pub), NewValkeyRevocations(client), header)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("revocation check: got %d %s, want 503", rec.Code, rec.Body)
	}
	if elapsed := time.Since(start); elapsed > 3*revocationTimeout {
		t.Errorf("revocation check took %v", elapsed)
	}
}
