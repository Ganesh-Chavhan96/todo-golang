package authn

import (
	"context"
	"fmt"
	"time"

	"github.com/valkey-io/valkey-go"
)

const (
	revokedPrefix     = "revoked:jti:"
	revocationTimeout = time.Second
)

// Revocations reports whether a token has been revoked.
type Revocations interface {
	IsRevoked(ctx context.Context, jti string) (bool, error)
}

// ValkeyRevocations reads the revocation list in Valkey.
type ValkeyRevocations struct {
	client valkey.Client
}

// NewValkeyRevocations returns the revocation list of client, such as a
// *valkeyx.Client.
func NewValkeyRevocations(client valkey.Client) *ValkeyRevocations {
	return &ValkeyRevocations{client: client}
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
