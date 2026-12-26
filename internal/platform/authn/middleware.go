package authn

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
)

type principalKey struct{}

// FromContext returns the Principal that Middleware put in ctx.
func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// Middleware requires a valid, unrevoked bearer token and puts its Principal in
// the context. Errors go to writeErr, such as httpx.WriteError. A failed
// revocation check is 503, and counts in authn_revocation_errors_total on the
// global meter provider. If the request is canceled during the check, writeErr
// gets context.Canceled and nothing is counted.
func Middleware(v *Verifier, revocations Revocations, writeErr func(http.ResponseWriter, *http.Request, error)) func(http.Handler) http.Handler {
	// The counter is a no-op if it can't be made, and the error is reported to
	// the OpenTelemetry error handler.
	failures, err := otel.Meter("github.com/Ganesh-Chavhan96/todo-golang/authn").Int64Counter(
		"authn_revocation_errors_total")
	if err != nil {
		otel.Handle(err)
	}
	failures.Add(context.Background(), 0) // so that the series exists from the start

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			unauthorized := func(err error) {
				w.Header().Set("WWW-Authenticate", "Bearer")
				writeErr(w, r, err)
			}

			scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
			token = strings.TrimSpace(token)
			if !strings.EqualFold(scheme, "Bearer") || token == "" {
				unauthorized(apperr.Unauthenticated("a bearer token is required"))
				return
			}
			p, err := v.Verify(r.Context(), token)
			if err != nil {
				unauthorized(err)
				return
			}
			revoked, err := isRevoked(r.Context(), revocations, p)
			if err != nil {
				// The client went away, so the check didn't fail.
				if ctxErr := r.Context().Err(); errors.Is(ctxErr, context.Canceled) {
					writeErr(w, r, ctxErr)
					return
				}
				failures.Add(r.Context(), 1)
				e := apperr.Unavailable("try again later")
				e.Err = err
				writeErr(w, r, e)
				return
			}
			if revoked {
				unauthorized(apperr.Unauthenticated("the token has been revoked"))
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
		})
	}
}

// isRevoked checks the token of p, and its session if revocations can.
func isRevoked(ctx context.Context, revocations Revocations, p Principal) (bool, error) {
	if sessions, ok := revocations.(SessionRevocations); ok {
		return sessions.IsTokenRevoked(ctx, p.JTI, p.SessionID)
	}
	return revocations.IsRevoked(ctx, p.JTI)
}
