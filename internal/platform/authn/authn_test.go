package authn

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/otel"
)

var now = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func newVerifier(t *testing.T, pub ed25519.PublicKey) *Verifier {
	t.Helper()
	v, err := NewVerifier(pub, VerifierOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func validClaims() jwt.MapClaims {
	return jwt.MapClaims{
		"iss": "todo-golang-auth", "aud": "todo-golang", "sub": "user-1", "sid": "session-1", "jti": "jti-1",
		"iat": now.Unix(), "exp": now.Add(15 * time.Minute).Unix(),
	}
}

// sign is the test helper that signs tokens. Production code never signs.
func sign(t *testing.T, method jwt.SigningMethod, key any, kid string, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(method, claims)
	if kid != "" {
		token.Header["kid"] = kid
	}
	raw, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestThumbprint(t *testing.T) {
	// RFC 8037, appendix A.3.
	x, err := base64.RawURLEncoding.DecodeString("11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo")
	if err != nil {
		t.Fatal(err)
	}
	if got := Thumbprint(x); got != "kPrK_qmxVWaYVA9wwBF6Iuo3vVzz7TxHCTwXBygrS4k" {
		t.Errorf("got %s", got)
	}
}

func TestLoadPublicKey(t *testing.T) {
	pub, _ := newKey(t)
	encode := func(blockType string, key any) []byte {
		der, err := x509.MarshalPKIXPublicKey(key)
		if err != nil {
			t.Fatal(err)
		}
		return pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der})
	}

	got, err := LoadPublicKey(encode("PUBLIC KEY", pub))
	if err != nil || !got.Equal(pub) {
		t.Errorf("got %v, %v", got, err)
	}

	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"not PEM":    []byte("nonsense"),
		"wrong type": encode("PRIVATE KEY", pub),
		"ECDSA key":  encode("PUBLIC KEY", &ec.PublicKey),
		"bad DER":    pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: []byte{1}}),
	} {
		if _, err := LoadPublicKey(data); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, err := NewVerifier(pub[:31], VerifierOptions{}); err == nil {
		t.Error("want an error for a short key")
	}
}

type fakeRevocations struct {
	revoked bool
	err     error
}

func (f fakeRevocations) IsRevoked(context.Context, string) (bool, error) { return f.revoked, f.err }

// blockedRevocations answers only when the context of the check is done.
type blockedRevocations struct{ started func() }

func (b blockedRevocations) IsRevoked(ctx context.Context, _ string) (bool, error) {
	b.started()
	<-ctx.Done()
	return false, fmt.Errorf("check revocation: %w", ctx.Err())
}

// call sends header through Middleware and returns the response and the
// Principal the handler saw.
func call(v *Verifier, revocations Revocations, header string) (*httptest.ResponseRecorder, Principal) {
	var seen Principal
	h := Middleware(v, revocations, httpx.WriteError)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen, _ = FromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if header != "" {
		r.Header.Set("Authorization", header)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec, seen
}

func TestMiddleware(t *testing.T) {
	pub, priv := newKey(t)
	_, otherPriv := newKey(t)
	kid := Thumbprint(pub)
	v := newVerifier(t, pub)

	with := func(name string, value any) string {
		claims := maps.Clone(validClaims())
		if value == nil {
			delete(claims, name)
		} else {
			claims[name] = value
		}
		return "Bearer " + sign(t, jwt.SigningMethodEdDSA, priv, kid, claims)
	}
	valid := sign(t, jwt.SigningMethodEdDSA, priv, kid, validClaims())
	header, payload, _ := strings.Cut(valid, ".")

	tests := []struct {
		name, header string
		ok           bool
	}{
		{"valid", "Bearer " + valid, true},
		{"lower-case scheme", "bearer " + valid, true},
		{"audience list", with("aud", []string{"x", "todo-golang"}), true},
		{"expired within leeway", with("exp", now.Add(-29*time.Second).Unix()), true},
		{"issued within leeway", with("iat", now.Add(29*time.Second).Unix()), true},
		{"expired beyond leeway", with("exp", now.Add(-31*time.Second).Unix()), false},
		{"issued in the future", with("iat", now.Add(31*time.Second).Unix()), false},
		{"wrong issuer", with("iss", "someone"), false},
		{"wrong audience", with("aud", "someone"), false},
		{"no issuer", with("iss", nil), false},
		{"no audience", with("aud", nil), false},
		{"no expiry", with("exp", nil), false},
		{"no issued at", with("iat", nil), false},
		{"no subject", with("sub", nil), false},
		{"no session", with("sid", nil), false},
		{"no jti", with("jti", nil), false},
		{"empty subject", with("sub", ""), false},
		{"empty session", with("sid", ""), false},
		{"empty jti", with("jti", ""), false},
		{"alg none", "Bearer " + sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, kid, validClaims()), false},
		{"alg HS256", "Bearer " + sign(t, jwt.SigningMethodHS256, []byte(pub), kid, validClaims()), false},
		{"wrong kid", "Bearer " + sign(t, jwt.SigningMethodEdDSA, priv, "other", validClaims()), false},
		{"no kid", "Bearer " + sign(t, jwt.SigningMethodEdDSA, priv, "", validClaims()), false},
		{"wrong key", "Bearer " + sign(t, jwt.SigningMethodEdDSA, otherPriv, kid, validClaims()), false},
		{"malformed header", "Bearer !!!." + payload, false},
		{"truncated token", "Bearer " + header, false},
		{"no authorization", "", false},
		{"no Bearer", valid, false},
		{"other scheme", "Basic " + valid, false},
		{"empty token", "Bearer ", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, p := call(v, fakeRevocations{}, tt.header)
			challenge := rec.Header().Get("WWW-Authenticate")
			if !tt.ok {
				if rec.Code != http.StatusUnauthorized || challenge != "Bearer" ||
					!strings.Contains(rec.Body.String(), `"code":"unauthenticated"`) {
					t.Errorf("got %d %q %s", rec.Code, challenge, rec.Body)
				}
				return
			}
			if rec.Code != http.StatusNoContent || challenge != "" {
				t.Fatalf("got %d %q %s", rec.Code, challenge, rec.Body)
			}
			if p.UserID != "user-1" || p.SessionID != "session-1" || p.JTI != "jti-1" || p.ExpiresAt.IsZero() {
				t.Errorf("principal = %+v", p)
			}
		})
	}
}

func TestMiddlewareRevocation(t *testing.T) {
	ctx := context.Background()
	tel, err := otel.Setup(ctx, otel.Options{Service: "todo"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tel.Shutdown(ctx) }()

	pub, priv := newKey(t)
	v := newVerifier(t, pub)
	header := "Bearer " + sign(t, jwt.SigningMethodEdDSA, priv, Thumbprint(pub), validClaims())
	metric := func(want string) {
		t.Helper()
		rec := httptest.NewRecorder()
		tel.MetricsHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		if !strings.Contains(rec.Body.String(), "\nauthn_revocation_errors_total "+want+"\n") {
			t.Errorf("authn_revocation_errors_total is not %s:\n%s", want, rec.Body)
		}
	}

	rec, _ := call(v, fakeRevocations{revoked: true}, header)
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Errorf("revoked: got %d %s", rec.Code, rec.Body)
	}
	metric("0")

	rec, _ = call(v, fakeRevocations{err: errors.New("valkey is down")}, header)
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("WWW-Authenticate") != "" ||
		strings.Contains(rec.Body.String(), "valkey") {
		t.Errorf("error: got %d %s", rec.Code, rec.Body)
	}
	metric("1")

	// blocked sends a request with ctx through a revocation check that lasts
	// until ctx is done, and returns the error that Middleware passed on.
	var passed error
	started := func() {}
	h := Middleware(v, blockedRevocations{func() { started() }},
		func(_ http.ResponseWriter, _ *http.Request, err error) { passed = err },
	)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the handler ran") }))
	blocked := func(ctx context.Context) error {
		passed = nil
		r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
		r.Header.Set("Authorization", header)
		h.ServeHTTP(httptest.NewRecorder(), r)
		return passed
	}
	var appErr *apperr.Error

	// The client goes away during the check.
	canceled, cancel := context.WithCancel(ctx)
	defer cancel()
	started = cancel
	if err := blocked(canceled); !errors.Is(err, context.Canceled) || errors.As(err, &appErr) {
		t.Errorf("canceled: got %v", err)
	}
	started = func() {}
	metric("1")

	// A deadline still fails closed.
	expired, cancelExpired := context.WithTimeout(ctx, time.Millisecond)
	defer cancelExpired()
	err = blocked(expired)
	if !errors.As(err, &appErr) || appErr.Code != apperr.CodeUnavailable || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("deadline: got %v", err)
	}
	metric("2")
}
