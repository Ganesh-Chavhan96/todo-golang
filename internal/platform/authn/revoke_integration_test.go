//go:build integration

package authn

import (
	"cmp"
	"os"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/valkeyx"
)

func TestRevoke(t *testing.T) {
	ctx := t.Context()
	client, err := valkeyx.New(ctx, cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	revocations := NewValkeyRevocations(client)
	const jti = "test-revoke-jti"
	key := "revoked:jti:" + jti
	t.Cleanup(func() { _ = client.Do(t.Context(), client.B().Del().Key(key).Build()).Error() })

	if err := revocations.Revoke(ctx, jti, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if revoked, err := revocations.IsRevoked(ctx, jti); err != nil || !revoked {
		t.Errorf("IsRevoked = %v, %v; want true", revoked, err)
	}
	ms, err := client.Do(ctx, client.B().Pttl().Key(key).Build()).AsInt64()
	if err != nil {
		t.Fatal(err)
	}
	if ttl := time.Duration(ms) * time.Millisecond; ttl <= 80*time.Second || ttl > 90*time.Second {
		t.Errorf("TTL = %v, want about 90s", ttl)
	}
	if err := revocations.Revoke(ctx, "", time.Now()); err == nil {
		t.Error("want an error for an empty token ID")
	}
}
