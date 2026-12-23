//go:build integration

package authn

import (
	"cmp"
	"io"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/valkeyx"
)

// gate drops what the client sends once stalled, so the server never answers
// while the connection stays open.
type gate struct {
	out     io.Writer
	stalled *atomic.Bool
}

func (g gate) Write(b []byte) (int, error) {
	if g.stalled.Load() {
		return len(b), nil
	}
	return g.out.Write(b)
}

func TestValkeyStalled(t *testing.T) {
	ctx := t.Context()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	server := cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379")
	stalled := &atomic.Bool{}
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", server) //nolint:gosec // the test server
			if err != nil {
				_ = in.Close()
				continue
			}
			go func() { _, _ = io.Copy(gate{out, stalled}, in); _ = out.Close() }()
			go func() { _, _ = io.Copy(in, out); _ = in.Close() }()
		}
	}()
	client, err := valkeyx.New(ctx, l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	stalled.Store(true)

	start := time.Now()
	_, err = NewValkeyRevocations(client).IsRevoked(ctx, "stalled-jti")
	elapsed := time.Since(start)
	if err == nil {
		t.Error("want an error from a stalled server")
	}
	if elapsed > 1500*time.Millisecond {
		t.Errorf("revocation check took %v, want about 1s", elapsed)
	}
	t.Logf("stalled revocation check took %v: %v", elapsed, err)
}
