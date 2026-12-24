package authn

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newSigner(t *testing.T, priv ed25519.PrivateKey) *Signer {
	t.Helper()
	s, err := NewSigner(priv, SignerOptions{TTL: 15 * time.Minute, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func decodeSegment(t *testing.T, segment string) map[string]any {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(segment)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestSignAndVerify(t *testing.T) {
	pub, priv := newKey(t)
	signer := newSigner(t, priv)
	got, err := signer.Sign("user-1", "session-1")
	if err != nil {
		t.Fatal(err)
	}
	if id, err := uuid.Parse(got.JTI); err != nil || id.Version() != 7 {
		t.Errorf("jti %q is not a UUIDv7: %v", got.JTI, err)
	}
	if !got.ExpiresAt.Equal(now.Add(15 * time.Minute)) {
		t.Errorf("expires at %v", got.ExpiresAt)
	}

	p, err := newVerifier(t, pub).Verify(context.Background(), got.Token)
	if err != nil {
		t.Fatal(err)
	}
	if p.UserID != "user-1" || p.SessionID != "session-1" || p.JTI != got.JTI || !p.ExpiresAt.Equal(got.ExpiresAt) {
		t.Errorf("principal = %+v", p)
	}

	parts := strings.Split(got.Token, ".")
	header := decodeSegment(t, parts[0])
	if header["alg"] != "EdDSA" || header["kid"] != Thumbprint(pub) {
		t.Errorf("header = %v", header)
	}
	claims := decodeSegment(t, parts[1])
	if len(claims) != 7 || claims["iss"] != "todo-golang-auth" || claims["aud"] != "todo-golang" ||
		claims["iat"] != float64(now.Unix()) {
		t.Errorf("claims = %v", claims)
	}

	again, err := signer.Sign("user-1", "session-1")
	if err != nil || again.JTI == got.JTI {
		t.Errorf("second jti = %q, %v", again.JTI, err)
	}
}

func TestVerifyRejectsForgedTokens(t *testing.T) {
	pub, priv := newKey(t)
	otherPub, otherPriv := newKey(t)
	v := newVerifier(t, pub)
	sign := func(priv ed25519.PrivateKey, user string) []string {
		got, err := newSigner(t, priv).Sign(user, "session-1")
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(got.Token, ".")
	}
	mine, mallory := sign(priv, "user-1"), sign(priv, "user-2")
	for name, token := range map[string]string{
		"other key":     strings.Join(sign(otherPriv, "user-1"), "."),
		"other payload": mine[0] + "." + mallory[1] + "." + mine[2],
	} {
		if _, err := v.Verify(context.Background(), token); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, err := newVerifier(t, otherPub).Verify(context.Background(), strings.Join(mine, ".")); err == nil {
		t.Error("another verifier accepted the token")
	}
}

func TestSignerInvalid(t *testing.T) {
	_, priv := newKey(t)
	if _, err := NewSigner(priv[:32], SignerOptions{TTL: time.Minute}); err == nil {
		t.Error("want an error for a short key")
	}
	if _, err := NewSigner(priv, SignerOptions{}); err == nil {
		t.Error("want an error for no TTL")
	}
	s := newSigner(t, priv)
	for _, ids := range [][2]string{{"", "s"}, {"u", ""}} {
		if _, err := s.Sign(ids[0], ids[1]); err == nil {
			t.Errorf("Sign(%q, %q): want an error", ids[0], ids[1])
		}
	}
}

func TestLoadPrivateKey(t *testing.T) {
	_, priv := newKey(t)
	encode := func(blockType string, key any) []byte {
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		return pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der})
	}

	got, err := LoadPrivateKey(encode("PRIVATE KEY", priv))
	if err != nil || !got.Equal(priv) {
		t.Errorf("round trip failed: %v", err)
	}

	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"not PEM":    []byte("nonsense"),
		"wrong type": encode("PUBLIC KEY", priv),
		"ECDSA key":  encode("PRIVATE KEY", ec),
		"bad DER":    pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte{1}}),
	} {
		if _, err := LoadPrivateKey(data); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestJWKSet(t *testing.T) {
	pub, _ := newKey(t)
	raw, err := json.Marshal(NewJWKSet(pub))
	if err != nil {
		t.Fatal(err)
	}
	var set struct{ Keys []map[string]string }
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	if len(set.Keys) != 1 || len(set.Keys[0]) != 6 {
		t.Fatalf("set = %s", raw)
	}
	key := set.Keys[0]
	for name, want := range map[string]string{
		"kty": "OKP", "crv": "Ed25519", "alg": "EdDSA", "use": "sig", "kid": Thumbprint(pub),
	} {
		if key[name] != want {
			t.Errorf("%s = %q, want %q", name, key[name], want)
		}
	}
	x, err := base64.RawURLEncoding.DecodeString(key["x"])
	if err != nil || !pub.Equal(ed25519.PublicKey(x)) {
		t.Errorf("x = %q does not decode to the public key: %v", key["x"], err)
	}
}

func TestRevocationTTL(t *testing.T) {
	for _, tt := range []struct{ remaining, want time.Duration }{
		{15 * time.Minute, 15*time.Minute + 30*time.Second},
		{0, 30 * time.Second},
		{-20 * time.Second, 10 * time.Second},
		{-29500 * time.Millisecond, time.Second},
		{-time.Hour, time.Second},
	} {
		if got := revocationTTL(now.Add(tt.remaining), now); got != tt.want {
			t.Errorf("remaining %v: TTL = %v, want %v", tt.remaining, got, tt.want)
		}
	}
}

func TestSignedTokenExpiry(t *testing.T) {
	pub, priv := newKey(t)
	// A clock between two seconds, since the claims hold whole seconds.
	signer, err := NewSigner(priv, SignerOptions{
		TTL: time.Minute, Now: func() time.Time { return now.Add(700 * time.Millisecond) },
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := signer.Sign("user-1", "session-1")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		after time.Duration // since the token expired
		ok    bool
	}{
		{29 * time.Second, true},
		{31 * time.Second, false},
	} {
		v, err := NewVerifier(pub, VerifierOptions{Now: func() time.Time { return got.ExpiresAt.Add(tt.after) }})
		if err != nil {
			t.Fatal(err)
		}
		p, err := v.Verify(context.Background(), got.Token)
		switch {
		case tt.ok && err != nil:
			t.Errorf("%v after expiry: %v", tt.after, err)
		case tt.ok && !p.ExpiresAt.Equal(got.ExpiresAt):
			t.Errorf("principal expires at %v, the signer said %v", p.ExpiresAt, got.ExpiresAt)
		case !tt.ok && err == nil:
			t.Errorf("%v after expiry: want an error", tt.after)
		}
	}
}
