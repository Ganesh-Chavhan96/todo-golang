package authn

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type recordingRevocations struct{ asked []string }

func (r *recordingRevocations) IsRevoked(_ context.Context, jti string) (bool, error) {
	r.asked = append(r.asked, jti)
	return false, nil
}

func TestMiddlewareChecksTheTokenID(t *testing.T) {
	pub, priv := newKey(t)
	revocations := &recordingRevocations{}
	header := "Bearer " + sign(t, jwt.SigningMethodEdDSA, priv, Thumbprint(pub), validClaims())
	call(newVerifier(t, pub), revocations, header)
	if len(revocations.asked) != 1 || revocations.asked[0] != "jti-1" {
		t.Errorf("revocation checked for %q, want jti-1", revocations.asked)
	}
}

func TestRevocationKeyAndTimeout(t *testing.T) {
	if revokedPrefix != "revoked:jti:" || revocationTimeout != time.Second {
		t.Errorf("prefix %q, timeout %v", revokedPrefix, revocationTimeout)
	}
}
