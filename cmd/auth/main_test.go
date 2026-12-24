package main

import (
	"io"
	"strings"
	"testing"
)

func env(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}
}

func TestRunRejectsBadStartup(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"no configuration", nil, "JWT_PRIVATE_KEY_FILE"},
		{"unknown argument", []string{"serve"}, "unknown arguments"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := run(t.Context(), tt.args, env(nil), io.Discard)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("run = %v, want an error with %q", err, tt.want)
			}
		})
	}
}
