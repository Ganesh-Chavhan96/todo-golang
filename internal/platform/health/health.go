// Package health serves the liveness and readiness endpoints.
package health

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
)

const checkTimeout = time.Second

// Check is one dependency that readiness needs.
type Check struct {
	Name string
	Fn   func(context.Context) error
}

// SQLite checks the writer connection of a database.
func SQLite(writer *sql.DB) Check {
	return Check{Name: "sqlite", Fn: writer.PingContext}
}

// Valkey checks a Valkey client, such as *valkeyx.Client.
func Valkey(client interface{ Ping(context.Context) error }) Check {
	return Check{Name: "valkey", Fn: client.Ping}
}

type status struct {
	Status string `json:"status"`
}

// Healthz reports that the process is running.
func Healthz() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, status{Status: "ok"})
	}
}

// Readyz runs the checks concurrently, with 1 s each. It answers 503 and names
// the checks that failed if any did.
func Readyz(checks ...Check) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		results := make([]chan error, len(checks))
		for i, c := range checks {
			results[i] = make(chan error, 1)
			go run(ctx, c, results[i])
		}

		var details []apperr.Detail
		var causes []error
		for i, c := range checks {
			if err := <-results[i]; err != nil {
				details = append(details, apperr.Detail{Field: c.Name, Issue: "unavailable"})
				causes = append(causes, fmt.Errorf("%s: %w", c.Name, err))
			}
		}
		if details != nil {
			e := apperr.Unavailable("try again later")
			e.Details = details
			e.Err = errors.Join(causes...)
			httpx.WriteError(w, r, e)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, status{Status: "ok"})
	}
}

// run sends the result of the check to result when the check returns or when its
// time is up, so that a check that ignores its context can't hold up the
// response.
func run(ctx context.Context, c Check, result chan<- error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- fmt.Errorf("check panicked: %v", p)
			}
		}()
		done <- c.Fn(ctx)
	}()
	select {
	case err := <-done:
		result <- err
	case <-ctx.Done():
		result <- ctx.Err()
	}
}
