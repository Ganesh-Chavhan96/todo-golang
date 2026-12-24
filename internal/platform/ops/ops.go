// Package ops holds what every service binary needs to be operated: the health
// and metrics endpoints, the health check of a running service, and the error
// log of its HTTP server.
package ops

import (
	"context"
	"fmt"
	stdlog "log"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/config"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/health"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
)

const healthcheckTimeout = 2 * time.Second

// Handler serves GET /healthz, GET /readyz and GET /metrics, and passes every
// other path to api. They have their own mux, because a "/" pattern that leads
// to api would turn its 405 answers into 404.
func Handler(api, metrics http.Handler, checks ...health.Check) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /healthz", health.Healthz())
	mux.Handle("GET /readyz", health.Readyz(checks...))
	mux.Handle("GET /metrics", metrics)
	operations := httpx.JSONErrors(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz", "/readyz", "/metrics":
			operations.ServeHTTP(w, r)
		default:
			api.ServeHTTP(w, r)
		}
	})
}

// Healthcheck asks the service on this host whether it's alive. It takes the
// port from HTTP_ADDR, or from defaultAddr if that is unset or empty. The
// container image has no shell or HTTP client, so the binary does it itself.
func Healthcheck(ctx context.Context, getenv config.LookupFunc, defaultAddr string) error {
	addr, ok := getenv("HTTP_ADDR")
	if !ok || addr == "" {
		addr = defaultAddr
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("HTTP_ADDR: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, healthcheckTimeout)
	defer cancel()
	url := "http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("health check: %w", err)
	}
	// A transport of its own ignores the proxy variables.
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Do(req) // #nosec G704 -- the host is fixed; only the port is configured
	if err != nil {
		return fmt.Errorf("health check: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health check: status %d", resp.StatusCode)
	}
	return nil
}

// addresses matches an IPv4 address or a bracketed IPv6 address, with its port
// if it has one.
var addresses = regexp.MustCompile(`(\[[0-9A-Fa-f:.]+(%[^\]]*)?\]|\b\d{1,3}(\.\d{1,3}){3}\b)(:\d+)?`)

// ServerErrorLog is the ErrorLog of an HTTP server. net/http puts the address
// of the client in the message, where the logger can't redact it, so it is
// removed here.
func ServerErrorLog(logger *slog.Logger) *stdlog.Logger {
	return slog.NewLogLogger(withoutAddresses{logger.Handler()}, slog.LevelWarn)
}

type withoutAddresses struct{ slog.Handler }

// Handle implements slog.Handler.
func (h withoutAddresses) Handle(ctx context.Context, r slog.Record) error {
	r.Message = addresses.ReplaceAllString(r.Message, "[address]")
	return h.Handler.Handle(ctx, r)
}
