package authn

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/valkey-io/valkey-go"
)

const (
	revokedPrefix     = "revoked:jti:"
	revocationTimeout = time.Second
	minRevocationTTL  = time.Second
)

// Revocations reports whether a token has been revoked.
type Revocations interface {
	IsRevoked(ctx context.Context, jti string) (bool, error)
}

// Revoker revokes access tokens.
type Revoker interface {
	// Revoke revokes the token with ID jti that expires at expiresAt.
	Revoke(ctx context.Context, jti string, expiresAt time.Time) error
}

// ValkeyRevocations reads and writes the revocation list in Valkey.
type ValkeyRevocations struct {
	client valkey.Client
	now    func() time.Time
}

// NewValkeyRevocations returns the revocation list of client, such as a
// *valkeyx.Client.
func NewValkeyRevocations(client valkey.Client) *ValkeyRevocations {
	return &ValkeyRevocations{client: client, now: time.Now}
}

// IsRevoked reports whether the key revoked:jti:{jti} exists. It gives up after
// 1 s, since valkey-go keeps retrying while the server is down.
func (v *ValkeyRevocations) IsRevoked(ctx context.Context, jti string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, revocationTimeout)
	defer cancel()
	n, err := v.client.Do(ctx, v.client.B().Exists().Key(revokedPrefix+jti).Build()).AsInt64()
	if err != nil {
		return false, fmt.Errorf("check revocation: %w", err)
	}
	return n > 0, nil
}

// Revoke sets the key revoked:jti:{jti} until the Verifier stops accepting the
// token, which is its leeway after expiresAt. It gives up after 1 s.
func (v *ValkeyRevocations) Revoke(ctx context.Context, jti string, expiresAt time.Time) error {
	if jti == "" {
		return errors.New("revoke token: empty token ID")
	}
	ctx, cancel := context.WithTimeout(ctx, revocationTimeout)
	defer cancel()
	ttl := revocationTTL(expiresAt, v.now())
	cmd := v.client.B().Set().Key(revokedPrefix + jti).Value("1").Px(ttl).Build()
	if err := v.client.Do(ctx, cmd).Error(); err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	return nil
}

func revocationTTL(expiresAt, now time.Time) time.Duration {
	return max(expiresAt.Sub(now)+leeway, minRevocationTTL)
}
