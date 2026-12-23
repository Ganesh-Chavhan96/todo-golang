package httpx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/otel"
)

func chain(t *testing.T, h http.Handler, cfg httpx.Config) http.Handler {
	t.Helper()
	wrapped, err := httpx.Chain(h, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return wrapped
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }

func TestRequestID(t *testing.T) {
	var seen string
	h := chain(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = log.RequestID(r.Context())
	}), httpx.Config{Logger: discard()})

	tests := []struct {
		name, in string
		kept     bool
	}{
		{"valid", "abc.DEF_1-2", true},
		{"longest", strings.Repeat("a", 64), true},
		{"missing", "", false},
		{"too long", strings.Repeat("a", 65), false},
		{"space", "a b", false},
		{"newline", "a\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.in != "" {
				r.Header.Set("X-Request-ID", tt.in)
			}
			got := serve(h, r).Header().Get("X-Request-ID")
			if got != seen {
				t.Errorf("header %q, context %q", got, seen)
			}
			if tt.kept && got != tt.in {
				t.Errorf("got %q, want %q", got, tt.in)
			}
			// A UUIDv7 has the version in its 15th character.
			if !tt.kept && (len(got) != 36 || got[14] != '7') {
				t.Errorf("got %q, want a UUIDv7", got)
			}
		})
	}
}

func TestRecover(t *testing.T) {
	var logs bytes.Buffer
	h := chain(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }),
		httpx.Config{Logger: log.New("info", "json", &logs, "todo")})
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Request-ID", "req-1")
	rec := serve(h, r)

	const want = `{"error":{"code":"internal","message":"internal server error","request_id":"req-1","details":[]}}` + "\n"
	if rec.Code != http.StatusInternalServerError || rec.Body.String() != want {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}
	for _, s := range []string{`"panic":"boom"`, `"stack":"goroutine`, `"code":500`, `"request_id":"req-1"`} {
		if !strings.Contains(logs.String(), s) {
			t.Errorf("logs do not contain %s: %s", s, logs.String())
		}
	}
}

func TestRecoverAfterWrite(t *testing.T) {
	h := chain(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "partial")
		panic("boom")
	}), httpx.Config{Logger: discard()})
	defer func() {
		if p := recover(); p != http.ErrAbortHandler { //nolint:errorlint // the panic value itself
			t.Errorf("recovered %v, want http.ErrAbortHandler", p)
		}
	}()
	serve(h, httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestDeadline(t *testing.T) {
	for _, tt := range []struct{ set, want time.Duration }{
		{0, httpx.DefaultTimeout},
		{time.Minute, time.Minute},
	} {
		h := chain(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			deadline, ok := r.Context().Deadline()
			if left := time.Until(deadline); !ok || left > tt.want || left < tt.want-5*time.Second {
				t.Errorf("deadline in %v, want %v", left, tt.want)
			}
		}), httpx.Config{Logger: discard(), Timeout: tt.set})
		serve(h, httptest.NewRequest(http.MethodGet, "/", nil))
	}
}

func TestAccessLogAndMetrics(t *testing.T) {
	ctx := context.Background()
	tel, err := otel.Setup(ctx, otel.Options{Service: "todo"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tel.Shutdown(ctx) }()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusCreated, map[string]string{"ip": httpx.ClientIP(r)})
	})
	mux.HandleFunc("GET /panic", func(http.ResponseWriter, *http.Request) { panic("boom") })
	var logs bytes.Buffer
	h := chain(t, mux, httpx.Config{
		Logger:         log.New("info", "json", &logs, "todo"),
		Meter:          tel.Meter(),
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")},
	})

	r := httptest.NewRequest(http.MethodGet, "/projects/42", nil) // from 192.0.2.1
	r.Header.Set("X-Forwarded-For", "203.0.113.9")
	r.Header.Set("X-Request-ID", "req-1")
	rec := serve(h, r)
	if rec.Body.String() != `{"ip":"203.0.113.9"}`+"\n" {
		t.Errorf("body = %s", rec.Body)
	}

	var got map[string]any
	if err := json.Unmarshal(logs.Bytes(), &got); err != nil {
		t.Fatalf("not one JSON record: %v: %s", err, logs.String())
	}
	for name, want := range map[string]any{
		"method": "GET", "route": "GET /projects/{id}", "code": 201.0, "client_ip": "203.0.113.9",
		"request_id": "req-1", "bytes": float64(rec.Body.Len()),
	} {
		if got[name] != want {
			t.Errorf("%s = %v, want %v", name, got[name], want)
		}
	}
	if _, ok := got["duration_ms"].(float64); !ok {
		t.Errorf("duration_ms = %v", got["duration_ms"])
	}

	serve(h, httptest.NewRequest(http.MethodGet, "/nowhere", nil))
	serve(h, httptest.NewRequest("BREW", "/nowhere", nil))
	serve(h, httptest.NewRequest(http.MethodGet, "/panic", nil))

	metrics := serve(tel.MetricsHandler(), httptest.NewRequest(http.MethodGet, "/metrics", nil)).Body.String()
	for _, want := range []string{
		"# TYPE http_requests_total counter\n",
		`http_requests_total{code="201",method="GET",route="GET /projects/{id}"} 1` + "\n",
		`http_requests_total{code="404",method="GET",route="unmatched"} 1` + "\n",
		`http_requests_total{code="404",method="OTHER",route="unmatched"} 1` + "\n",
		`http_requests_total{code="500",method="GET",route="GET /panic"} 1` + "\n",
		"# TYPE http_request_duration_seconds histogram\n",
		`http_request_duration_seconds_bucket{method="GET",route="GET /projects/{id}",le="0.005"}`,
		`http_request_duration_seconds_count{method="GET",route="GET /projects/{id}"} 1` + "\n",
	} {
		if !strings.Contains(metrics, want) {
			t.Errorf("metrics do not contain %q:\n%s", want, metrics)
		}
	}
	if strings.Contains(metrics, "http_server_") {
		t.Error("otelhttp recorded metrics")
	}
}

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("::1/128")}
	tests := []struct {
		name, remote string
		xff          []string
		trusted      []netip.Prefix
		want         string
	}{
		{"no proxies configured", "10.0.0.1:1", []string{"1.1.1.1"}, nil, "10.0.0.1"},
		{"untrusted peer", "203.0.113.5:1", []string{"1.1.1.1"}, trusted, "203.0.113.5"},
		{"one hop", "10.0.0.1:1", []string{"1.1.1.1"}, trusted, "1.1.1.1"},
		{"rightmost untrusted", "10.0.0.1:1", []string{"9.9.9.9, 1.1.1.1, 10.0.0.2"}, trusted, "1.1.1.1"},
		{"two header lines", "10.0.0.1:1", []string{"9.9.9.9", "1.1.1.1"}, trusted, "1.1.1.1"},
		{"no header", "10.0.0.1:1", nil, trusted, "10.0.0.1"},
		{"all trusted", "10.0.0.1:1", []string{"10.0.0.3, 10.0.0.2"}, trusted, "10.0.0.1"},
		{"garbage", "10.0.0.1:1", []string{"1.1.1.1, nonsense"}, trusted, "10.0.0.1"},
		{"ipv6", "[::1]:1", []string{"2001:db8::1"}, trusted, "2001:db8::1"},
		{"mapped ipv4 peer", "[::ffff:10.0.0.1]:1", []string{"1.1.1.1"}, trusted, "1.1.1.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remote
			for _, v := range tt.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			if got := httpx.ResolveClientIP(r, tt.trusted); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Forwarded-For", "1.1.1.1")
	if got := httpx.ClientIP(r); got != "192.0.2.1" {
		t.Errorf("ClientIP without the chain = %q", got)
	}
}

type input struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// padded returns a valid body of exactly size bytes.
func padded(size int) string {
	const empty = `{"name":""}`
	return `{"name":"` + strings.Repeat("a", size-len(empty)) + `"}`
}

func TestDecodeJSON(t *testing.T) {
	invalid := func(field, issue string) string {
		return `{"error":{"code":"validation_failed","message":"the request is invalid","request_id":"req-1",` +
			`"details":[{"field":"` + field + `","issue":"` + issue + `"}]}}` + "\n"
	}
	const tooLarge = `{"error":{"code":"payload_too_large","message":"the request body is too large",` +
		`"request_id":"req-1","details":[]}}` + "\n"
	const notJSON = "must be valid JSON"

	h := chain(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in input
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}), httpx.Config{Logger: discard()})

	tests := []struct {
		name, contentType, body string
		status                  int
		want                    string
	}{
		{"ok", "application/json", `{"name":"a","count":1}`, 204, ""},
		{"ok with parameters", "Application/JSON; charset=utf-8", " {} \n", 204, ""},
		{"at the limit", "application/json", padded(65536), 204, ""},
		{"over the limit", "application/json", padded(65537), 413, tooLarge},
		{"invalid and over the limit", "application/json", strings.Repeat("x", 65537), 413, tooLarge},
		{"second value over the limit", "application/json", "{}" + strings.Repeat(" ", 65535), 413, tooLarge},
		{"no content type", "", `{}`, 400, invalid("Content-Type", "must be application/json")},
		{"wrong content type", "text/plain", `{}`, 400, invalid("Content-Type", "must be application/json")},
		{"empty", "application/json", "", 400, invalid("body", "is required")},
		{"null", "application/json", "null", 400, invalid("body", "is required")},
		{"syntax", "application/json", `{"name":}`, 400, invalid("body", notJSON)},
		{"truncated", "application/json", `{"name":"a"`, 400, invalid("body", notJSON)},
		{"unknown field", "application/json", `{"nope":1}`, 400, invalid("nope", "is not a known field")},
		{"wrong type", "application/json", `{"count":"x"}`, 400, invalid("count", "has the wrong type")},
		{"not an object", "application/json", `[1]`, 400, invalid("body", "has the wrong type")},
		{"two values", "application/json", `{}{}`, 400, invalid("body", "must be a single JSON value")},
		{"trailing garbage", "application/json", `{} x`, 400, invalid("body", "must be a single JSON value")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
			r.Header.Set("X-Request-ID", "req-1")
			if tt.contentType != "" {
				r.Header.Set("Content-Type", tt.contentType)
			}
			rec := serve(h, r)
			if rec.Code != tt.status || rec.Body.String() != tt.want {
				t.Errorf("got %d %s, want %d %s", rec.Code, rec.Body, tt.status, tt.want)
			}
			if tt.want != "" && rec.Header().Get("Content-Type") != "application/json" {
				t.Errorf("Content-Type = %q", rec.Header().Get("Content-Type"))
			}
		})
	}
}

func TestWriteErrorHidesCause(t *testing.T) {
	var logs bytes.Buffer
	h := chain(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, errors.New("disk on fire"))
	}), httpx.Config{Logger: log.New("info", "json", &logs, "todo")})
	rec := serve(h, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "fire") {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(logs.String(), `"level":"ERROR"`) || !strings.Contains(logs.String(), "disk on fire") {
		t.Errorf("cause not logged: %s", logs.String())
	}

	logs.Reset()
	h = chain(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, apperr.NotFound("no such todo"))
	}), httpx.Config{Logger: log.New("info", "json", &logs, "todo")})
	rec = serve(h, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != 404 || strings.Contains(logs.String(), `"level":"ERROR"`) {
		t.Errorf("got %d, logs %s", rec.Code, logs.String())
	}
}

func TestNewServer(t *testing.T) {
	s := httpx.NewServer(":1", http.NotFoundHandler())
	if s.Addr != ":1" || s.ReadHeaderTimeout != 5*time.Second || s.ReadTimeout != 10*time.Second ||
		s.WriteTimeout != 30*time.Second || s.IdleTimeout != time.Minute || s.MaxHeaderBytes != 1<<20 {
		t.Errorf("got %+v", s)
	}
}

func TestRun(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()

	// The address is taken, so Run can't listen.
	if err := httpx.Run(t.Context(), httpx.NewServer(addr, nil), time.Second); err == nil {
		t.Error("want an error for a busy address")
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	started, release := make(chan struct{}), make(chan struct{})
	srv := httpx.NewServer(addr, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(started)
		<-release
	}))
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- httpx.Run(ctx, srv, 5*time.Second) }()

	status := make(chan int, 1)
	go func() {
		for {
			res, err := http.Get("http://" + addr)
			if err != nil {
				time.Sleep(10 * time.Millisecond)
				continue
			}
			_ = res.Body.Close()
			status <- res.StatusCode
			return
		}
	}()

	<-started
	cancel()
	select {
	case err := <-done:
		t.Fatalf("Run returned with a request in flight: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-done; err != nil {
		t.Errorf("Run = %v", err)
	}
	if got := <-status; got != http.StatusOK {
		t.Errorf("status = %d", got)
	}
}
