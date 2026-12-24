package httpx_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

func TestAccessLogMasksClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, tt := range []struct {
		name, remote, xff, full, masked string
	}{
		{"direct ipv4", "203.0.113.9:5000", "", "203.0.113.9", "203.0.113.0"},
		{"direct ipv6", "[2001:db8:abcd:12::9]:5000", "", "2001:db8:abcd:12::9", "2001:db8:abcd::"},
		{"direct mapped", "[::ffff:203.0.113.9]:5000", "", "203.0.113.9", "203.0.113.0"},
		{"direct zone", "[fe80::9%eth0]:5000", "", "fe80::9%eth0", "fe80::"},
		{"trusted xff ipv4", "10.0.0.1:5000", "198.51.100.77", "198.51.100.77", "198.51.100.0"},
		{"trusted xff ipv6", "10.0.0.1:5000", "2001:db8:abcd:12::9", "2001:db8:abcd:12::9", "2001:db8:abcd::"},
		{"untrusted xff", "203.0.113.9:5000", "198.51.100.77", "203.0.113.9", "203.0.113.0"},
		{"unparsable peer", "pipe-host-9", "", "pipe-host-9", "invalid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			var seen string
			h := chain(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				seen = httpx.ClientIP(r)
			}), httpx.Config{Logger: log.New("info", "json", &logs, "todo"), TrustedProxies: trusted})

			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remote
			r.Header.Set("X-Request-ID", "req-1")
			if tt.xff != "" {
				r.Header.Set("X-Forwarded-For", tt.xff)
			}
			serve(h, r)

			if seen != tt.full {
				t.Errorf("ClientIP = %q, want %q", seen, tt.full)
			}
			if got := ratelimit.LoginIPKey(seen); got != "rl:login:ip:"+tt.full {
				t.Errorf("rate limit key = %q", got)
			}
			var got map[string]any
			if err := json.Unmarshal(logs.Bytes(), &got); err != nil {
				t.Fatalf("not one JSON record: %v: %s", err, logs.String())
			}
			if got["client_ip"] != tt.masked || got["request_id"] != "req-1" || got["route"] == nil || got["code"] != 200.0 {
				t.Errorf("record = %v, want client_ip %q", got, tt.masked)
			}
			if strings.Contains(logs.String(), tt.full) {
				t.Errorf("logs show the full address: %s", logs.String())
			}
		})
	}
}

// The records of a panic and of the request it ends don't show the address.
func TestPanicLogsMaskClientIP(t *testing.T) {
	var logs bytes.Buffer
	h := chain(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }),
		httpx.Config{Logger: log.New("info", "text", &logs, "todo")})
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "203.0.113.9:5000"
	serve(h, r)

	if out := logs.String(); !strings.Contains(out, "client_ip=203.0.113.0") || strings.Contains(out, "203.0.113.9") {
		t.Errorf("logs = %s", out)
	}
}
