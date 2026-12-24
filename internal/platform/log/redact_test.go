package log

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc/metadata"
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

func TestRedactionOfPersonalData(t *testing.T) {
	const secret = "ann@example.com"
	header := http.Header{"Authorization": {secret}, "Accept": {"text/plain"}}
	for _, format := range []string{"json", "text"} {
		var buf bytes.Buffer
		New("info", format, &buf, "auth").Info("hello",
			"user_email", secret,
			"Username", secret,
			"display_name", secret,
			"headers", header,
			"form", url.Values{"email": {secret}},
			"fields", map[string]any{"nested": map[string]string{"email": secret}, "id": "u1"},
		)
		out := buf.String()
		if strings.Contains(out, secret) {
			t.Errorf("%s output shows personal data: %s", format, out)
		}
		for _, want := range []string{"text/plain", "u1"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s output does not contain %q: %s", format, want, out)
			}
		}
	}
	if header.Get("Authorization") != secret {
		t.Error("the logged header was changed")
	}
}

func TestMaskIP(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.9":               "203.0.113.0",
		"2001:db8:abcd:12:34::1":    "2001:db8:abcd::",
		"::1":                       "::",
		"::ffff:203.0.113.9":        "203.0.113.0",
		"fe80::1%eth0":              "fe80::",
		"":                          "invalid",
		"not-an-ip":                 "invalid",
		"203.0.113.9:80":            "invalid",
		"203.0.113.9, 198.51.100.1": "invalid",
	} {
		if got := MaskIP(in); got != want {
			t.Errorf("MaskIP(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRedactionOfNamedMaps(t *testing.T) {
	const secret = "s3cr3t-value"
	type fields map[string]any
	md := metadata.MD{"authorization": {secret}, "user-agent": {"ua-1"}}
	claims := jwt.MapClaims{"email": secret, "sub": "sub-1"}
	inner := fields{"password": secret, "code": "code-1"}
	outer := map[string]any{"inner": inner}
	for _, format := range []string{"json", "text"} {
		var buf bytes.Buffer
		New("info", format, &buf, "auth").Info("hello",
			"md", md, "claims", claims, "outer", outer, "nil", metadata.MD(nil))
		out := buf.String()
		if strings.Contains(out, secret) {
			t.Errorf("%s output shows a sensitive value: %s", format, out)
		}
		for _, want := range []string{"ua-1", "sub-1", "code-1"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s output does not contain %q: %s", format, want, out)
			}
		}
	}
	// The logged maps belong to the caller.
	if md["authorization"][0] != secret || claims["email"] != secret || inner["password"] != secret {
		t.Error("a logged map was changed")
	}
}
