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
	revokedSIDPrefix  = "revoked:sid:"
	revocationTimeout = time.Second
	minRevocationTTL  = time.Second
)

// Revocations reports whether a token has been revoked.
type Revocations interface {
	IsRevoked(ctx context.Context, jti string) (bool, error)
}

// SessionRevocations is a Revocations that also knows revoked sessions.
// Middleware checks the session of a token if its Revocations is one.
type SessionRevocations interface {
	Revocations
	// IsTokenRevoked reports whether the token with ID jti, or its session, has
	// been revoked.
	IsTokenRevoked(ctx context.Context, jti, sessionID string) (bool, error)
}

// Revoker revokes access tokens.
type Revoker interface {
	// Revoke revokes the token with ID jti that expires at expiresAt.
	Revoke(ctx context.Context, jti string, expiresAt time.Time) error
	// RevokeSessions revokes every access token of the sessions for ttl, which
	// is at least Signer.MaxAge so that it outlasts them.
	RevokeSessions(ctx context.Context, sessionIDs []string, ttl time.Duration) error
}

var _ SessionRevocations = (*ValkeyRevocations)(nil)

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
	return v.exists(ctx, revokedPrefix+jti)
}

// IsTokenRevoked reports whether revoked:jti:{jti} or revoked:sid:{sessionID}
// exists, with one command and the time limit of IsRevoked.
func (v *ValkeyRevocations) IsTokenRevoked(ctx context.Context, jti, sessionID string) (bool, error) {
	return v.exists(ctx, revokedPrefix+jti, revokedSIDPrefix+sessionID)
}

// exists reports whether any of the keys exists.
func (v *ValkeyRevocations) exists(ctx context.Context, keys ...string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, revocationTimeout)
	defer cancel()
	n, err := v.client.Do(ctx, v.client.B().Exists().Key(keys...).Build()).AsInt64()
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

// RevokeSessions sets the key revoked:sid:{sid} of each session for ttl, in one
// round trip. It gives up after 1 s.
func (v *ValkeyRevocations) RevokeSessions(ctx context.Context, sessionIDs []string, ttl time.Duration) error {
	if len(sessionIDs) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, revocationTimeout)
	defer cancel()
	cmds := make(valkey.Commands, 0, len(sessionIDs))
	for _, sid := range sessionIDs {
		if sid == "" {
			return errors.New("revoke sessions: empty session ID")
		}
		cmds = append(cmds, v.client.B().Set().Key(revokedSIDPrefix+sid).Value("1").
			Px(max(ttl, minRevocationTTL)).Build())
	}
	for _, res := range v.client.DoMulti(ctx, cmds...) {
		if err := res.Error(); err != nil {
			return fmt.Errorf("revoke sessions: %w", err)
		}
	}
	return nil
}

func revocationTTL(expiresAt, now time.Time) time.Duration {
	return max(expiresAt.Sub(now)+leeway, minRevocationTTL)
}
