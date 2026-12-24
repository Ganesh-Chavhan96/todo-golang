package authn

import (
	"crypto/ed25519"
	"encoding/base64"
)

// JWK is a public Ed25519 key in JSON Web Key form (RFC 8037).
type JWK struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
}

// JWKSet is the body of the JWKS endpoint.
type JWKSet struct {
	Keys []JWK `json:"keys"`
}

// NewJWKSet returns the set that holds pub, which must be a valid public key.
func NewJWKSet(pub ed25519.PublicKey) JWKSet {
	return JWKSet{Keys: []JWK{{
		Kty: "OKP",
		Crv: "Ed25519",
		X:   base64.RawURLEncoding.EncodeToString(pub),
		Kid: Thumbprint(pub),
		Use: "sig",
		Alg: "EdDSA",
	}}}
}
