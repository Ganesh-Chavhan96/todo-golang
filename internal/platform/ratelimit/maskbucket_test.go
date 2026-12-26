package ratelimit

import (
	"strings"
	"testing"
)

func TestMaskBucket(t *testing.T) {
	for in, want := range map[string]string{
		LoginIPKey("192.0.2.77"):    LoginIPKey("192.0.2.0"),
		RegisterIPKey("192.0.2.77"): RegisterIPKey("192.0.2.0"),
		RefreshIPKey("192.0.2.77"):  RefreshIPKey("192.0.2.0"),
		APIUserKey("u1"):            APIUserKey("u1"),
	} {
		if got := maskBucket(in); !strings.HasPrefix(got, want) || strings.Contains(got, ".77") {
			t.Errorf("maskBucket(%q) = %q", in, got)
		}
	}
}
