//go:build integration

package valkeyx

import (
	"cmp"
	"os"
	"testing"

	"github.com/valkey-io/valkey-go"
)

func TestClient(t *testing.T) {
	ctx := t.Context()
	c, err := New(ctx, cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if err := c.Ping(ctx); err != nil {
		t.Fatal(err)
	}

	const key = "test:valkeyx"
	if err := c.Do(ctx, c.B().Set().Key(key).Value("v").ExSeconds(60).Build()).Error(); err != nil {
		t.Fatal(err)
	}
	got, err := c.Do(ctx, c.B().Get().Key(key).Build()).ToString()
	if err != nil || got != "v" {
		t.Fatalf("get = %q, %v; want v", got, err)
	}
	if err := c.Do(ctx, c.B().Del().Key(key).Build()).Error(); err != nil {
		t.Fatal(err)
	}
	if err := c.Do(ctx, c.B().Get().Key(key).Build()).Error(); !valkey.IsValkeyNil(err) {
		t.Errorf("get after del: %v, want nil reply", err)
	}
}
