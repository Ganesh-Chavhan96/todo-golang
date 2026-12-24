package httpx_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/otel"
)

func TestJSONErrors(t *testing.T) {
	mux := http.NewServeMux()
	ok := func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"id": r.PathValue("id")})
	}
	mux.HandleFunc("GET /todos/{id}", ok)
	mux.HandleFunc("DELETE /todos/{id}", ok)
	mux.HandleFunc("GET /docs/", ok)
	mux.HandleFunc("GET /gone", http.NotFound) // a 404 of a route is left alone
	var logs bytes.Buffer
	h := chain(t, httpx.JSONErrors(mux), httpx.Config{Logger: log.New("info", "json", &logs, "todo")})

	body := func(code, message string) string {
		return `{"error":{"code":"` + code + `","message":"` + message + `","request_id":"req-1","details":[]}}` + "\n"
	}
	notFound := body("not_found", "the resource was not found")
	notAllowed := body("method_not_allowed", "the method is not allowed")

	tests := []struct {
		method, target string
		status         int
		route, allow   string
		want           string // empty means any body
	}{
		{"GET", "/todos/7", 200, "GET /todos/{id}", "", `{"id":"7"}` + "\n"},
		{"HEAD", "/todos/7", 200, "GET /todos/{id}", "", ""},
		{"GET", "/nowhere", 404, "unmatched", "", notFound},
		{"POST", "/nowhere", 404, "unmatched", "", notFound},
		{"POST", "/todos/7", 405, "unmatched", "DELETE, GET, HEAD", notAllowed},
		{"GET", "/gone", 404, "GET /gone", "", "404 page not found\n"},
		// The redirects of the mux are left alone, with and without a route.
		{"GET", "/docs", 307, "GET /docs/", "", ""},
		{"GET", "//nowhere", 307, "unmatched", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.target, func(t *testing.T) {
			logs.Reset()
			r := httptest.NewRequest(tt.method, "http://example.com"+tt.target, nil)
			r.Header.Set("X-Request-ID", "req-1")
			rec := serve(h, r)
			if rec.Code != tt.status || tt.want != "" && rec.Body.String() != tt.want {
				t.Errorf("got %d %s, want %d %s", rec.Code, rec.Body, tt.status, tt.want)
			}
			if got := rec.Header().Get("Allow"); got != tt.allow {
				t.Errorf("Allow = %q, want %q", got, tt.allow)
			}
			if rec.Header().Get("X-Request-ID") != "req-1" {
				t.Error("no request ID on the response")
			}
			if want := `"route":"` + tt.route + `"`; !strings.Contains(logs.String(), want) {
				t.Errorf("log does not contain %s: %s", want, logs.String())
			}
		})
	}

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RequestURI = "*"
	if rec := serve(h, r); rec.Code != http.StatusBadRequest {
		t.Errorf(`"*": got %d, want 400`, rec.Code)
	}
}

func TestContextErrors(t *testing.T) {
	ctx := context.Background()
	tel, err := otel.Setup(ctx, otel.Options{Service: "todo"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tel.Shutdown(ctx) }()

	clientCtx, disconnect := context.WithCancel(ctx)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /slow", func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		httpx.WriteError(w, r, fmt.Errorf("query: %w", r.Context().Err()))
	})
	mux.HandleFunc("GET /left", func(w http.ResponseWriter, r *http.Request) {
		disconnect()
		<-r.Context().Done()
		httpx.WriteError(w, r, fmt.Errorf("query: %w", r.Context().Err()))
	})
	mux.HandleFunc("GET /canceled", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, context.Canceled) // the client is still there
	})
	var logs bytes.Buffer
	h := chain(t, mux, httpx.Config{
		Logger:  log.New("info", "json", &logs, "todo"),
		Meter:   tel.Meter(),
		Timeout: 10 * time.Millisecond,
	})

	rec := serve(h, httptest.NewRequest(http.MethodGet, "/slow", nil))
	if rec.Code != 503 || !strings.Contains(rec.Body.String(), `"code":"unavailable"`) {
		t.Errorf("deadline: got %d %s", rec.Code, rec.Body)
	}

	logs.Reset()
	rec = serve(h, httptest.NewRequest(http.MethodGet, "/left", nil).WithContext(clientCtx))
	body, _ := io.ReadAll(rec.Body)
	if rec.Code != httpx.StatusClientClosedRequest || len(body) != 0 {
		t.Errorf("client gone: got %d %q", rec.Code, body)
	}
	if got := logs.String(); !strings.Contains(got, `"code":499`) || strings.Contains(got, `"level":"ERROR"`) {
		t.Errorf("client gone: logs %s", got)
	}

	if rec = serve(h, httptest.NewRequest(http.MethodGet, "/canceled", nil)); rec.Code != 500 {
		t.Errorf("canceled by the server: got %d, want 500", rec.Code)
	}

	metrics := serve(tel.MetricsHandler(), httptest.NewRequest(http.MethodGet, "/metrics", nil)).Body.String()
	for _, want := range []string{
		`http_requests_total{code="503",method="GET",route="GET /slow"} 1` + "\n",
		`http_requests_total{code="499",method="GET",route="GET /left"} 1` + "\n",
	} {
		if !strings.Contains(metrics, want) {
			t.Errorf("metrics do not contain %q:\n%s", want, metrics)
		}
	}
}
