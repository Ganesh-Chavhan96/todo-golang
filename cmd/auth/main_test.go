package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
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

func TestHealthcheck(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		ok     bool
	}{
		{"healthy", http.StatusOK, true},
		{"unhealthy", http.StatusServiceUnavailable, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/healthz" {
					t.Errorf("path = %q", r.URL.Path)
				}
				w.WriteHeader(tt.status)
			}))
			defer server.Close()
			u, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}

			// The host of HTTP_ADDR is not used, only its port.
			err = run(t.Context(), []string{"healthcheck"}, env(map[string]string{"HTTP_ADDR": ":" + u.Port()}), io.Discard)
			if (err == nil) != tt.ok {
				t.Errorf("healthcheck = %v, want success %t", err, tt.ok)
			}
		})
	}
}

func TestServerErrorLogHidesAddresses(t *testing.T) {
	var logs bytes.Buffer
	logger := serverErrorLog(log.New("info", "json", &logs, "auth"))
	logger.Print("http: TLS handshake error from 203.0.113.9:5000: EOF")
	logger.Printf("http2: stream error from %s", "[2001:db8::9%eth0]:443")

	out := logs.String()
	for _, address := range []string{"203.0.113.9", "2001:db8::9", "eth0", "5000"} {
		if strings.Contains(out, address) {
			t.Errorf("logs show %q: %s", address, out)
		}
	}
	for _, want := range []string{`"level":"WARN"`, "handshake error from [address]: EOF"} {
		if !strings.Contains(out, want) {
			t.Errorf("logs lack %q: %s", want, out)
		}
	}
}
