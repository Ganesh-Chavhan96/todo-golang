package authn

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// LoadPrivateKey reads an Ed25519 private key in PKCS#8 PEM form. Its errors
// don't include the key.
func LoadPrivateKey(pemBytes []byte) (ed25519.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, errors.New("load private key: no PRIVATE KEY block in the PEM data")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("load private key: %w", err)
	}
	priv, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("load private key: %T is not an Ed25519 key", parsed)
	}
	return priv, nil
}

// SignerOptions configures NewSigner.
type SignerOptions struct {
	TTL time.Duration    // lifetime of a token, which must be positive
	Now func() time.Time // nil means time.Now
}

// SignedToken is an access token and what identifies it. It logs and prints
// without the token.
type SignedToken struct {
	Token     string `json:"-"`
	JTI       string
	ExpiresAt time.Time
}

// LogValue implements slog.LogValuer.
func (t SignedToken) LogValue() slog.Value {
	return slog.GroupValue(slog.String("jti", t.JTI), slog.Time("expires_at", t.ExpiresAt))
}

// String implements fmt.Stringer.
func (t SignedToken) String() string { return t.LogValue().String() }

// GoString implements fmt.GoStringer.
func (t SignedToken) GoString() string { return t.String() }

// Signer signs access tokens with one key.
type Signer struct {
	priv ed25519.PrivateKey
	kid  string
	ttl  time.Duration
	now  func() time.Time
}

// NewSigner returns a Signer of tokens that a Verifier of the public half of
// priv accepts.
func NewSigner(priv ed25519.PrivateKey, opts SignerOptions) (*Signer, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("new signer: private key is %d bytes, not %d", len(priv), ed25519.PrivateKeySize)
	}
	if opts.TTL <= 0 {
		return nil, fmt.Errorf("new signer: TTL %s is not positive", opts.TTL)
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("new signer: no public key")
	}
	return &Signer{priv: priv, kid: Thumbprint(pub), ttl: opts.TTL, now: opts.Now}, nil
}

// MaxAge is how long after Sign a Verifier may still accept a token: the TTL
// and the leeway.
func (s *Signer) MaxAge() time.Duration { return s.ttl + leeway }

// Sign returns a new access token for the session of a user, with a new UUIDv7
// as its ID.
func (s *Signer) Sign(userID, sessionID string) (SignedToken, error) {
	if userID == "" || sessionID == "" {
		return SignedToken{}, errors.New("sign token: empty user or session ID")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return SignedToken{}, fmt.Errorf("sign token: %w", err)
	}
	now := s.now()
	// The claims hold whole seconds, and ExpiresAt must match exp.
	expiresAt := time.Unix(now.Add(s.ttl).Unix(), 0)
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.MapClaims{
		"iss": issuer,
		"aud": audience,
		"sub": userID,
		"sid": sessionID,
		"jti": id.String(),
		"iat": now.Unix(),
		"exp": expiresAt.Unix(),
	})
	token.Header["kid"] = s.kid
	raw, err := token.SignedString(s.priv)
	if err != nil {
		return SignedToken{}, fmt.Errorf("sign token: %w", err)
	}
	return SignedToken{Token: raw, JTI: id.String(), ExpiresAt: expiresAt}, nil
}
