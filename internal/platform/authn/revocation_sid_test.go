package authn

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type fakeSessionRevocations struct{ session string }

func (fakeSessionRevocations) IsRevoked(context.Context, string) (bool, error) { return false, nil }

func (f fakeSessionRevocations) IsTokenRevoked(_ context.Context, _, sessionID string) (bool, error) {
	return sessionID == f.session, nil
}

func TestMiddlewareRejectsRevokedSession(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := NewSigner(priv, SignerOptions{TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if got := signer.MaxAge(); got != time.Minute+leeway {
		t.Errorf("MaxAge = %s", got)
	}
	verifier, err := NewVerifier(pub, VerifierOptions{})
	if err != nil {
		t.Fatal(err)
	}
	handler := Middleware(verifier, fakeSessionRevocations{session: "gone"},
		func(w http.ResponseWriter, _ *http.Request, _ error) { w.WriteHeader(http.StatusUnauthorized) },
	)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	for session, want := range map[string]int{"gone": http.StatusUnauthorized, "kept": http.StatusOK} {
		signed, err := signer.Sign("user-1", session)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "Bearer "+signed.Token)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("session %q = %d, want %d", session, w.Code, want)
		}
	}
}
