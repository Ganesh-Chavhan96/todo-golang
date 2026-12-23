package health

import (
	"testing"
	"time"
)

func TestCheckTimeout(t *testing.T) {
	if checkTimeout != time.Second {
		t.Errorf("checkTimeout = %v, want 1s", checkTimeout)
	}
}
