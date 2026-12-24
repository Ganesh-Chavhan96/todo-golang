package apperr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
)

func TestConstructors(t *testing.T) {
	tests := []struct {
		err    *Error
		code   Code
		status int
	}{
		{ValidationFailed("m"), "validation_failed", 400},
		{Unauthenticated("m"), "unauthenticated", 401},
		{Forbidden("m"), "forbidden", 403},
		{NotFound("m"), "not_found", 404},
		{MethodNotAllowed("m"), "method_not_allowed", 405},
		{Conflict("m"), "conflict", 409},
		{PayloadTooLarge("m"), "payload_too_large", 413},
		{InvalidCursor("m"), "invalid_cursor", 400},
		{RateLimited("m"), "rate_limited", 429},
		{Unavailable("m"), "unavailable", 503},
		{Internal(nil), "internal", 500},
	}
	for _, tt := range tests {
		if tt.err.Code != tt.code || tt.err.Status != tt.status {
			t.Errorf("got %s %d, want %s %d", tt.err.Code, tt.err.Status, tt.code, tt.status)
		}
	}
}

func TestBodyJSON(t *testing.T) {
	tests := []struct {
		name string
		err  *Error
		want string
	}{
		{
			"no details",
			NotFound("no such todo"),
			`{"error":{"code":"not_found","message":"no such todo","request_id":"req-1","details":[]}}`,
		},
		{
			"details",
			ValidationFailed("bad input", Detail{Field: "title", Issue: "required"}),
			`{"error":{"code":"validation_failed","message":"bad input","request_id":"req-1","details":[{"field":"title","issue":"required"}]}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.err.Body("req-1"))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestFromUnknown(t *testing.T) {
	cause := fmt.Errorf("open /data/secret.db: %w", fs.ErrPermission)
	got := From(cause)
	if got.Code != CodeInternal || got.Status != 500 {
		t.Fatalf("got %s %d, want internal 500", got.Code, got.Status)
	}
	if !errors.Is(got, fs.ErrPermission) {
		t.Error("cause is not unwrappable")
	}
	body, err := json.Marshal(got.Body(""))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "secret") {
		t.Errorf("body leaks the cause: %s", body)
	}
}

func TestFromWrapped(t *testing.T) {
	want := Conflict("stale version")
	wrapped := fmt.Errorf("update todo: %w", want)
	if got := From(wrapped); got != want {
		t.Errorf("From = %v, want %v", got, want)
	}
	var target *Error
	if !errors.As(wrapped, &target) || target != want {
		t.Errorf("errors.As = %v, want %v", target, want)
	}
}

func TestFromNil(t *testing.T) {
	if got := From(nil); got != nil {
		t.Errorf("From(nil) = %v, want nil", got)
	}
}

func TestFromDeadline(t *testing.T) {
	wrapped := fmt.Errorf("query: %w", context.DeadlineExceeded)
	for name, err := range map[string]error{
		"bare":     context.DeadlineExceeded,
		"wrapped":  wrapped,
		"internal": fmt.Errorf("list: %w", Internal(wrapped)),
	} {
		got := From(err)
		if got.Code != CodeUnavailable || got.Status != 503 || !errors.Is(got, context.DeadlineExceeded) {
			t.Errorf("%s: got %v", name, got)
		}
	}

	// An error that names its own code keeps it.
	conflict := Conflict("stale version")
	conflict.Err = wrapped
	if got := From(conflict); got != conflict {
		t.Errorf("got %v, want %v", got, conflict)
	}
}
