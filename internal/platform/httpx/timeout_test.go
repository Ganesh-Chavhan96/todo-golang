package httpx_test

import (
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
)

func TestDefaultTimeout(t *testing.T) {
	if httpx.DefaultTimeout != 10*time.Second {
		t.Errorf("DefaultTimeout = %v, want 10s", httpx.DefaultTimeout)
	}
}
