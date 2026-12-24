// Package authn signs, verifies and revokes access tokens.
package authn

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
)

const (
	issuer   = "todo-golang-auth"
	audience = "todo-golang"
	leeway   = 30 * time.Second // also extends the life of a revocation
)

// Principal is the user and session of a verified access token.
type Principal struct {
	UserID    string
	SessionID string
	JTI       string
	ExpiresAt time.Time
}

// LoadPublicKey reads an Ed25519 public key in PKIX PEM form.
func LoadPublicKey(pemBytes []byte) (ed25519.PublicKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil || block.Type != "PUBLIC KEY" {
		return nil, errors.New("load public key: no PUBLIC KEY block in the PEM data")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("load public key: %w", err)
	}
	pub, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("load public key: %T is not an Ed25519 key", parsed)
	}
	return pub, nil
}

// Thumbprint returns the RFC 7638 JWK thumbprint of pub, which is the key ID of
// the tokens it verifies.
func Thumbprint(pub ed25519.PublicKey) string {
	// The members are in lexicographic order, with no spaces.
	jwk := `{"crv":"Ed25519","kty":"OKP","x":"` + base64.RawURLEncoding.EncodeToString(pub) + `"}`
	sum := sha256.Sum256([]byte(jwk))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// VerifierOptions configures NewVerifier.
type VerifierOptions struct {
	Now func() time.Time // nil means time.Now
}

// Verifier verifies the access tokens signed with one key.
type Verifier struct {
	pub    ed25519.PublicKey
	kid    string
	parser *jwt.Parser
}

// NewVerifier returns a Verifier for the tokens signed with the private half of
// pub.
func NewVerifier(pub ed25519.PublicKey, opts VerifierOptions) (*Verifier, error) {
	if len(pub) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("new verifier: public key is %d bytes, not %d", len(pub), ed25519.PublicKeySize)
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Verifier{
		pub: pub,
		kid: Thumbprint(pub),
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
			jwt.WithIssuer(issuer),
			jwt.WithAudience(audience),
			jwt.WithExpirationRequired(),
			jwt.WithIssuedAt(),
			jwt.WithLeeway(leeway),
			jwt.WithTimeFunc(opts.Now),
		),
	}, nil
}

type claims struct {
	jwt.RegisteredClaims

	SessionID string `json:"sid"`
}

// Verify checks the signature and claims of raw. It doesn't check revocation.
// The error is an unauthenticated *apperr.Error.
func (v *Verifier) Verify(_ context.Context, raw string) (Principal, error) {
	var c claims
	_, err := v.parser.ParseWithClaims(raw, &c, func(t *jwt.Token) (any, error) {
		if t.Header["kid"] != v.kid {
			return nil, errors.New("unknown key id")
		}
		return v.pub, nil
	})
	if err == nil && (c.IssuedAt == nil || c.Subject == "" || c.SessionID == "" || c.ID == "") {
		err = errors.New("a required claim is missing")
	}
	if err != nil {
		e := apperr.Unauthenticated("invalid or expired token")
		e.Err = err
		return Principal{}, e
	}
	return Principal{UserID: c.Subject, SessionID: c.SessionID, JTI: c.ID, ExpiresAt: c.ExpiresAt.Time}, nil
}
