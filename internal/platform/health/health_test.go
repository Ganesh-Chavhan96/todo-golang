package health

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func get(h http.Handler) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec
}

const ok = `{"status":"ok"}` + "\n"

func TestHealthz(t *testing.T) {
	if rec := get(Healthz()); rec.Code != http.StatusOK || rec.Body.String() != ok {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}
}

func TestReadyz(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	passes := Check{Name: "valkey", Fn: func(context.Context) error { return nil }}
	if rec := get(Readyz(SQLite(db), passes)); rec.Code != http.StatusOK || rec.Body.String() != ok {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}

	closed, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "y.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	defer close(release)
	rec := get(Readyz(
		SQLite(closed),
		passes,
		Check{Name: "stuck", Fn: func(context.Context) error { <-release; return nil }},
		Check{Name: "panics", Fn: func(context.Context) error { panic("boom") }},
		Check{Name: "fails", Fn: func(context.Context) error { return errors.New("secret cause") }},
	))
	const want = `{"error":{"code":"unavailable","message":"try again later","request_id":"","details":[` +
		`{"field":"sqlite","issue":"unavailable"},{"field":"stuck","issue":"unavailable"},` +
		`{"field":"panics","issue":"unavailable"},{"field":"fails","issue":"unavailable"}]}}` + "\n"
	if rec.Code != http.StatusServiceUnavailable || rec.Body.String() != want {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}
}

func TestReadyzRunsConcurrently(t *testing.T) {
	slow := Check{Name: "slow", Fn: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}
	start := time.Now()
	get(Readyz(slow, slow, slow))
	if elapsed := time.Since(start); elapsed < checkTimeout || elapsed > 2*checkTimeout {
		t.Errorf("took %v, want about %v", elapsed, checkTimeout)
	}
}
