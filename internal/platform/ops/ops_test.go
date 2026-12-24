package ops_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/health"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ops"
)

func env(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}
}

func TestHandler(t *testing.T) {
	text := func(s string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, s)
		})
	}
	down := health.Check{Name: "valkey", Fn: func(context.Context) error { return errors.New("down") }}
	handler := ops.Handler(text("from api"), text("from metrics"), down)

	for _, tt := range []struct {
		method, path string
		status       int
		body         string
		allow        string
	}{
		{http.MethodGet, "/healthz", http.StatusOK, `"status":"ok"`, ""},
		{http.MethodGet, "/readyz", http.StatusServiceUnavailable, `"field":"valkey"`, ""},
		{http.MethodGet, "/metrics", http.StatusOK, "from metrics", ""},
		{http.MethodPost, "/healthz", http.StatusMethodNotAllowed, `"code":"method_not_allowed"`, "GET, HEAD"},
		{http.MethodPost, "/readyz", http.StatusMethodNotAllowed, `"code":"method_not_allowed"`, "GET, HEAD"},
		{http.MethodPost, "/metrics", http.StatusMethodNotAllowed, `"code":"method_not_allowed"`, "GET, HEAD"},
		// Only the exact paths are taken from api.
		{http.MethodGet, "/healthz/", http.StatusOK, "from api", ""},
		{http.MethodPost, "/api/v1/projects", http.StatusOK, "from api", ""},
		{http.MethodGet, "/", http.StatusOK, "from api", ""},
	} {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil))

			if w.Code != tt.status {
				t.Errorf("status = %d, want %d", w.Code, tt.status)
			}
			if !strings.Contains(w.Body.String(), tt.body) {
				t.Errorf("body = %s, want %s in it", w.Body, tt.body)
			}
			if got := w.Header().Get("Allow"); got != tt.allow {
				t.Errorf("Allow = %q, want %q", got, tt.allow)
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
			addr := ":" + u.Port()

			// The host of the address is not used, only its port.
			for name, call := range map[string]func() error{
				"HTTP_ADDR": func() error {
					return ops.Healthcheck(t.Context(), env(map[string]string{"HTTP_ADDR": addr}), ":1")
				},
				"default": func() error { return ops.Healthcheck(t.Context(), env(nil), addr) },
				"empty HTTP_ADDR": func() error {
					return ops.Healthcheck(t.Context(), env(map[string]string{"HTTP_ADDR": ""}), addr)
				},
			} {
				if err := call(); (err == nil) != tt.ok {
					t.Errorf("%s: healthcheck = %v, want success %t", name, err, tt.ok)
				}
			}
		})
	}
}

func TestHealthcheckRejectsBadAddress(t *testing.T) {
	err := ops.Healthcheck(t.Context(), env(map[string]string{"HTTP_ADDR": "8081"}), ":8081")
	if err == nil || !strings.Contains(err.Error(), "HTTP_ADDR") {
		t.Errorf("healthcheck = %v, want an error about HTTP_ADDR", err)
	}
}

func TestServerErrorLogHidesAddresses(t *testing.T) {
	var logs bytes.Buffer
	logger := ops.ServerErrorLog(log.New("info", "json", &logs, "test"))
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
