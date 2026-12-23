package log

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestRedaction(t *testing.T) {
	const secret = "hunter2"
	for _, format := range []string{"json", "text"} {
		var buf bytes.Buffer
		logger := New("info", format, &buf, "auth").With("Session_Token", secret)
		logger.Info("hello",
			"password", secret,
			"NewPassword", secret,
			"client_secret", secret,
			"Authorization", secret,
			"set_cookie", secret,
			"api_key", secret,
			slog.Group("req", "access_token", secret),
			slog.Group("cookie", "value", secret),
			"request_id", "req-1",
			"route", "GET /x",
			"client_ip", "10.0.0.1",
		)
		logger.WithGroup("secrets").Info("grouped", "value", secret)

		out := buf.String()
		if strings.Contains(out, secret) {
			t.Errorf("%s output shows the secret: %s", format, out)
		}
		for _, want := range []string{redacted, "req-1", "GET /x", "10.0.0.1", "hello", "auth"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s output does not contain %q: %s", format, want, out)
			}
		}
	}
}
