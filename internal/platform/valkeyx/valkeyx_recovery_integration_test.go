//go:build integration

package valkeyx

import (
	"cmp"
	"context"
	"io"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// TestStartWhileDown puts a proxy in front of the server that hangs up until it
// is switched on.
func TestStartWhileDown(t *testing.T) {
	server := cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	up := &atomic.Bool{}
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			if !up.Load() {
				_ = in.Close()
				continue
			}
			out, err := net.Dial("tcp", server) //nolint:gosec // the test server
			if err != nil {
				_ = in.Close()
				continue
			}
			go func() { _, _ = io.Copy(out, in); _ = out.Close() }()
			go func() { _, _ = io.Copy(in, out); _ = in.Close() }()
		}
	}()

	c, err := New(t.Context(), l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	ping := func() error {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		return c.Ping(ctx)
	}
	if err := ping(); err == nil {
		t.Fatal("ping succeeded while the server was down")
	}

	up.Store(true)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if err = ping(); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("ping still fails after the server came up: %v", err)
		}
	}
}
