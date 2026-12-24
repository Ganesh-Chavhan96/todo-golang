package httpx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/otel"
)

// The paths and methods of 404s and 405s come from the client, so they must not
// become label values.
func TestJSONErrorsMetricLabels(t *testing.T) {
	ctx := context.Background()
	tel, err := otel.Setup(ctx, otel.Options{Service: "todo"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tel.Shutdown(ctx) }()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /todos/{id}", func(http.ResponseWriter, *http.Request) {})
	h := chain(t, httpx.JSONErrors(mux), httpx.Config{Logger: discard(), Meter: tel.Meter()})

	for i := range 5 {
		n := strconv.Itoa(i)
		for _, r := range []*http.Request{
			httptest.NewRequest(http.MethodGet, "/scan-"+n, nil),
			httptest.NewRequest(http.MethodPost, "/todos/secret-"+n, nil),
			httptest.NewRequest("MADEUP"+n, "/todos/secret-"+n, nil),
		} {
			rec := serve(h, r)
			// With no X-Request-ID, the body carries the generated one.
			var got apperr.Response
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("%s %s: %v: %q", r.Method, r.URL.Path, err, rec.Body)
			}
			if id := rec.Header().Get("X-Request-ID"); id == "" || got.Error.RequestID != id {
				t.Errorf("request ID: header %q, body %q", id, got.Error.RequestID)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q", ct)
			}
		}
	}

	metrics := serve(tel.MetricsHandler(), httptest.NewRequest(http.MethodGet, "/metrics", nil)).Body.String()
	for _, want := range []string{
		`http_requests_total{code="404",method="GET",route="unmatched"} 5`,
		`http_requests_total{code="405",method="POST",route="unmatched"} 5`,
		`http_requests_total{code="405",method="OTHER",route="unmatched"} 5`,
	} {
		if !strings.Contains(metrics, want+"\n") {
			t.Errorf("metrics do not contain %q:\n%s", want, metrics)
		}
	}
	for _, leak := range []string{"scan-", "secret-", "MADEUP"} {
		if strings.Contains(metrics, leak) {
			t.Errorf("metrics contain the client's %q", leak)
		}
	}
}

// A client that really drops its connection is recorded as 499.
func TestClientDisconnect(t *testing.T) {
	ctx := context.Background()
	tel, err := otel.Setup(ctx, otel.Options{Service: "todo"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tel.Shutdown(ctx) }()

	clientCtx, disconnect := context.WithCancel(ctx)
	defer disconnect()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /left", func(w http.ResponseWriter, r *http.Request) {
		disconnect()
		<-r.Context().Done()
		httpx.WriteError(w, r, apperr.Internal(r.Context().Err()))
	})
	var logs bytes.Buffer
	h := chain(t, httpx.JSONErrors(mux), httpx.Config{Logger: log.New("info", "json", &logs, "todo"), Meter: tel.Meter()})
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		h.ServeHTTP(w, r)
	}))
	defer srv.Close()

	req, err := http.NewRequestWithContext(clientCtx, http.MethodGet, srv.URL+"/left", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err == nil {
		_ = res.Body.Close()
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("client got %v, want a canceled request", err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the server didn't see the disconnect")
	}
	if got := logs.String(); !strings.Contains(got, `"code":499`) || !strings.Contains(got, `"bytes":0`) ||
		strings.Contains(got, `"level":"ERROR"`) {
		t.Errorf("logs: %s", got)
	}
	metrics := serve(tel.MetricsHandler(), httptest.NewRequest(http.MethodGet, "/metrics", nil)).Body.String()
	if want := `http_requests_total{code="499",method="GET",route="GET /left"} 1` + "\n"; !strings.Contains(metrics, want) {
		t.Errorf("metrics do not contain %q:\n%s", want, metrics)
	}
}
