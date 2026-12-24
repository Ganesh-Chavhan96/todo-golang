package valkeyx

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestNewUnreachable(t *testing.T) {
	// A port that was just free has nothing listening on it.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	c, err := New(t.Context(), addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if err := c.Ping(ctx); err == nil {
		t.Error("ping of an unreachable server succeeded")
	}
}

func TestNewBadAddress(t *testing.T) {
	for _, a := range []string{"", "localhost"} {
		if c, err := New(t.Context(), a); err == nil {
			c.Close()
			t.Errorf("New(%q) succeeded", a)
		}
	}
}
