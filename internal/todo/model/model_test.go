package model

import (
	"testing"
	"time"
)

func TestEffectiveStatus(t *testing.T) {
	expires := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		status InvitationStatus
		now    time.Time
		want   InvitationStatus
	}{
		"before expiry":          {InvitationPending, expires.Add(-time.Microsecond), InvitationPending},
		"at expiry":              {InvitationPending, expires, InvitationExpired},
		"after expiry":           {InvitationPending, expires.Add(time.Hour), InvitationExpired},
		"accepted never expires": {InvitationAccepted, expires.Add(time.Hour), InvitationAccepted},
	} {
		t.Run(name, func(t *testing.T) {
			got := Invitation{Status: tc.status, ExpiresAt: expires}.EffectiveStatus(tc.now)
			if got != tc.want {
				t.Errorf("EffectiveStatus = %q, want %q", got, tc.want)
			}
		})
	}
}
