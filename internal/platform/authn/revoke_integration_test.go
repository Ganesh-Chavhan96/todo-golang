//go:build integration

package authn

import (
	"cmp"
	"context"
	"net/http"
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

func TestRevokeExpiredToken(t *testing.T) {
	ctx := t.Context()
	client, err := valkeyx.New(ctx, cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	const jti = "test-revoke-expired-jti"
	key := "revoked:jti:" + jti
	t.Cleanup(func() { _ = client.Do(context.Background(), client.B().Del().Key(key).Build()).Error() })

	// Long past the leeway, so only the minimum is left.
	if err := NewValkeyRevocations(client).Revoke(ctx, jti, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	ms, err := client.Do(ctx, client.B().Pttl().Key(key).Build()).AsInt64()
	if err != nil {
		t.Fatal(err)
	}
	if ttl := time.Duration(ms) * time.Millisecond; ttl <= 0 || ttl > time.Second {
		t.Errorf("TTL = %v, want at most 1s", ttl)
	}
}

func TestRevokedTokenRejected(t *testing.T) {
	ctx := t.Context()
	client, err := valkeyx.New(ctx, cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	pub, priv := newKey(t)
	signer, err := NewSigner(priv, SignerOptions{TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	v, err := NewVerifier(pub, VerifierOptions{})
	if err != nil {
		t.Fatal(err)
	}
	token, err := signer.Sign("user-1", "session-1")
	if err != nil {
		t.Fatal(err)
	}
	key := "revoked:jti:" + token.JTI
	t.Cleanup(func() { _ = client.Do(context.Background(), client.B().Del().Key(key).Build()).Error() })

	revocations := NewValkeyRevocations(client)
	header := "Bearer " + token.Token
	if rec, p := call(v, revocations, header); rec.Code != http.StatusNoContent || p.JTI != token.JTI {
		t.Fatalf("before revoking: got %d %s", rec.Code, rec.Body)
	}
	if err := revocations.Revoke(ctx, token.JTI, token.ExpiresAt); err != nil {
		t.Fatal(err)
	}
	rec, _ := call(v, revocations, header)
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Errorf("after revoking: got %d %s", rec.Code, rec.Body)
	}
}
