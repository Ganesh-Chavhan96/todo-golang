package log

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

// MaskIP takes a bare address. An address with a port, in brackets or with a
// prefix length is "invalid", so that a caller that forgets to split it can't
// leak it.
func TestMaskIPTable(t *testing.T) {
	for _, tt := range []struct{ name, in, want string }{
		{"last octet 255", "198.51.100.255", "198.51.100.0"},
		{"unspecified", "0.0.0.0", "0.0.0.0"},
		{"broadcast", "255.255.255.255", "255.255.255.0"},
		{"loopback", "127.0.0.1", "127.0.0.0"},
		{"ipv6 full", "2001:0db8:abcd:ffff:ffff:ffff:ffff:ffff", "2001:db8:abcd::"},
		{"ipv6 upper case", "2001:DB8:ABCD:12::1", "2001:db8:abcd::"},
		{"ipv6 compressed", "2001:db8::9", "2001:db8::"},
		{"ipv6 unspecified", "::", "::"},
		{"mapped in hex", "::ffff:cb00:7109", "203.0.113.0"},
		{"mapped with zone", "::ffff:203.0.113.9%eth0", "203.0.113.0"},
		{"zone", "fe80::1234:5678%12", "fe80::"},
		{"empty", "", "invalid"},
		{"garbage", "secret-host.example", "invalid"},
		{"ipv4 with port", "203.0.113.9:443", "invalid"},
		{"ipv6 with port", "[2001:db8::9]:443", "invalid"},
		{"brackets", "[2001:db8::9]", "invalid"},
		{"prefix", "203.0.113.9/32", "invalid"},
		{"spaces", " 203.0.113.9 ", "invalid"},
		{"leading zero", "203.0.113.009", "invalid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := MaskIP(tt.in)
			if got != tt.want {
				t.Errorf("MaskIP(%q) = %q, want %q", tt.in, got, tt.want)
			}
			if got == "invalid" {
				return
			}
			if _, err := netip.ParseAddr(got); err != nil {
				t.Errorf("result %q is not an address: %v", got, err)
			}
		})
	}
}

func TestRedactionInGroupsAndContainers(t *testing.T) {
	const secret = "s3cr3t-value"
	header := http.Header{
		"Authorization": {"Bearer " + secret},
		"Cookie":        {"refresh=" + secret},
		"Set-Cookie":    {"refresh=" + secret, "other=" + secret},
		"User-Agent":    {"ua-1"},
	}
	form := url.Values{"username": {secret}, "password": {secret}, "page": {"page-2"}}
	strs := map[string]string{"email": secret, "display_name": secret, "route": "route-1"}
	anys := map[string]any{
		"Email": secret, "username": secret, "code": "code-1",
		"headers": header, "form": form, "lists": map[string][]string{"email": {secret}},
	}
	for _, format := range []string{"json", "text"} {
		t.Run(format, func(t *testing.T) {
			var buf bytes.Buffer
			logger := New("info", format, &buf, "auth").
				With("headers", header, slog.Group("who", "email", secret))
			logger.WithGroup("req").Info("hello",
				slog.Group("user", "email", secret, "username", secret, "display_name", secret,
					slog.Group("more", "h", header, "f", form, "m", strs, "a", anys)),
				slog.Any("direct", anys),
			)
			logger.LogAttrs(context.Background(), slog.LevelInfo, "attrs", slog.Any("m", strs))

			out := buf.String()
			if strings.Contains(out, secret) {
				t.Errorf("output shows a sensitive value: %s", out)
			}
			for _, want := range []string{"ua-1", "page-2", "route-1", "code-1"} {
				if !strings.Contains(out, want) {
					t.Errorf("output does not contain %q: %s", want, out)
				}
			}
		})
	}
	// The logged maps belong to the caller.
	if header.Get("Authorization") != "Bearer "+secret || form.Get("password") != secret ||
		strs["email"] != secret || anys["Email"] != secret {
		t.Error("a logged map was changed")
	}
}

func TestNoOverRedaction(t *testing.T) {
	for _, format := range []string{"json", "text"} {
		var buf bytes.Buffer
		New("info", format, &buf, "svc-1").Info("request",
			"request_id", "val-1", "method", "val-2", "route", "val-3", "code", 418,
			"duration_ms", 12.5, "bytes", 4321, "client_ip", "val-4", "path", "val-5",
			"limiter", "val-6", "bucket", "val-7", "user_id", "val-8", "error", "val-9",
		)
		out := buf.String()
		if strings.Contains(out, redacted) {
			t.Errorf("%s output redacts a normal attribute: %s", format, out)
		}
		for _, want := range []string{"svc-1", "418", "12.5", "4321", "val-1", "val-2", "val-3", "val-4", "val-5", "val-6", "val-7", "val-8", "val-9"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s output does not contain %q: %s", format, want, out)
			}
		}
	}
}
