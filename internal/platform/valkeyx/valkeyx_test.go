package valkeyx

import (
	"net"
	"testing"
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

	for _, a := range []string{addr, ""} {
		if c, err := New(t.Context(), a); err == nil {
			c.Close()
			t.Errorf("New(%q) succeeded", a)
		}
	}
}
