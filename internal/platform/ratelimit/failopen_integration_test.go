//go:build integration

package ratelimit_test

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/valkey-io/valkey-go"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/otel"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

// valkeyProxy forwards to a real Valkey. It can stall the commands of the
// clients, or go down.
type valkeyProxy struct {
	listener net.Listener
	mu       sync.Mutex
	conns    []net.Conn
	stall    atomic.Bool
	onStall  atomic.Value // func()
}

func newValkeyProxy(t *testing.T) *valkeyProxy {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &valkeyProxy{listener: listener}
	t.Cleanup(p.down)
	server := cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379")
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			upstream, err := net.Dial("tcp", server) //nolint:gosec // the test server's address
			if err != nil {
				_ = client.Close()
				continue
			}
			p.mu.Lock()
			p.conns = append(p.conns, client, upstream)
			p.mu.Unlock()
			go func() { _, _ = io.Copy(client, upstream) }()
			go func() {
				buf := make([]byte, 4096)
				for {
					n, err := client.Read(buf)
					if err != nil {
						return
					}
					if p.stall.Load() {
						if f, ok := p.onStall.Load().(func()); ok {
							f()
						}
						continue // the command never reaches Valkey
					}
					if _, err := upstream.Write(buf[:n]); err != nil {
						return
					}
				}
			}()
		}
	}()
	return p
}

func (p *valkeyProxy) down() {
	_ = p.listener.Close()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.conns {
		_ = c.Close()
	}
}

func TestPerUserFailOpenValkey(t *testing.T) {
	proxy := newValkeyProxy(t)
	// Pipelined calls, as under concurrent requests, watch for cancellation.
	c, err := valkey.NewClient(valkey.ClientOption{
		InitAddress: []string{proxy.listener.Addr().String()}, ForceSingleClient: true, DisableCache: true,
		AlwaysPipelining: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Close can wait for a server that is down, so don't block on it.
	t.Cleanup(func() { go c.Close() })

	tel, err := otel.Setup(context.Background(), otel.Options{Service: "todo"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tel.Shutdown(context.Background()) })
	var logs bytes.Buffer
	hook, err := ratelimit.FailOpenHook(tel.Meter(), log.New("info", "json", &logs, "todo"), "api")
	if err != nil {
		t.Fatal(err)
	}
	counted := func(n string) {
		t.Helper()
		metrics := serve(tel.MetricsHandler(), httptest.NewRequest(http.MethodGet, "/metrics", nil)).Body.String()
		if want := `ratelimit_fail_open_total{limiter="api"} ` + n + "\n"; !strings.Contains(metrics, want) {
			t.Errorf("metrics do not contain %q", want)
		}
	}

	l := ratelimit.New(c, ratelimit.OnFailOpen(hook), ratelimit.WithTimeout(2*time.Second))
	h, request := authenticated(t, ratelimit.PerUser(l, 1, 3, httpx.WriteError)(noContent))
	uid := "test-" + rand.Text()
	key := ratelimit.APIUserKey(uid)
	t.Cleanup(func() {
		direct, err := valkey.NewClient(valkey.ClientOption{
			InitAddress:       []string{cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379")},
			ForceSingleClient: true, DisableCache: true,
		})
		if err != nil {
			t.Error(err)
			return
		}
		defer direct.Close()
		if err := direct.Do(context.Background(), direct.B().Del().Key(key).Build()).Error(); err != nil {
			t.Error(err)
		}
	})

	if rec := serve(h, request(uid)); rec.Code != 204 || rec.Header().Get("RateLimit-Limit") != "3" {
		t.Fatalf("healthy: %d %v", rec.Code, rec.Header())
	}

	// The client goes away while its command is on the way to Valkey, and then
	// before the command is sent.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	proxy.onStall.Store(func() { cancel() })
	proxy.stall.Store(true)
	for _, name := range []string{"mid-call", "already canceled"} {
		rec := serve(h, request(uid).WithContext(ctx))
		if ctx.Err() == nil || rec.Header().Get("RateLimit-Limit") != "" {
			t.Errorf("%s: context %v, headers %v", name, ctx.Err(), rec.Header())
		}
	}
	counted("0")
	if logs.Len() != 0 {
		t.Errorf("canceled: logs %s", logs.String())
	}

	proxy.down()
	if rec := serve(h, request(uid)); rec.Code != 204 || rec.Header().Get("RateLimit-Limit") != "" {
		t.Errorf("valkey down: %d %v", rec.Code, rec.Header())
	}
	counted("1")
	for _, want := range []string{`"level":"WARN"`, `"bucket":"` + key + `"`, `"limiter":"api"`} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs do not contain %s: %s", want, logs.String())
		}
	}
	if strings.Contains(logs.String(), `"key"`) {
		t.Errorf("logs have a key attribute: %s", logs.String())
	}
}
