// Package httptransport serves the auth REST API of api/openapi/auth.yaml and
// its Swagger UI.
package httptransport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	kitendpoint "github.com/go-kit/kit/endpoint"
	kittransport "github.com/go-kit/kit/transport"
	kithttp "github.com/go-kit/kit/transport/http"

	"github.com/Ganesh-Chavhan96/todo-golang/api/openapi"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/swaggerui"
)

// Options configures NewHandler.
type Options struct {
	Verifier    *authn.Verifier
	Revocations authn.Revocations
	APILimiter  ratelimit.Allower // of the per-user API limit
	RPS         int               // requests per second per user
	Burst       int               // burst per user

	// The per-address limits of the two public writes, in requests per minute.
	RegisterLimiter  ratelimit.Allower
	RefreshLimiter   ratelimit.Allower
	RegisterIPPerMin int
	RefreshIPPerMin  int

	Logger *slog.Logger // nil means slog.Default()
}

// NewHandler returns the handler of the auth REST API and of Swagger UI at
// /docs/auth/. It has no health or metrics endpoints and no httpx.Chain, which
// the caller adds.
func NewHandler(eps endpoint.AuthEndpoints, opts Options) (http.Handler, error) {
	switch {
	case opts.Verifier == nil:
		return nil, errors.New("new auth handler: no verifier")
	case opts.Revocations == nil:
		return nil, errors.New("new auth handler: no revocations")
	case opts.APILimiter == nil:
		return nil, errors.New("new auth handler: no API limiter")
	case opts.RPS <= 0 || opts.Burst <= 0:
		return nil, fmt.Errorf("new auth handler: RPS %d and burst %d must be positive", opts.RPS, opts.Burst)
	case opts.RegisterLimiter == nil || opts.RefreshLimiter == nil:
		return nil, errors.New("new auth handler: no register or refresh limiter")
	case opts.RegisterIPPerMin <= 0 || opts.RefreshIPPerMin <= 0:
		return nil, fmt.Errorf("new auth handler: %d registrations and %d refreshes per IP must be positive",
			opts.RegisterIPPerMin, opts.RefreshIPPerMin)
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}

	serverOptions := []kithttp.ServerOption{
		kithttp.ServerErrorEncoder(encodeError),
		// The error encoder logs every 5xx, so this is only for debugging.
		kithttp.ServerErrorHandler(kittransport.ErrorHandlerFunc(func(ctx context.Context, err error) {
			log.FromContext(ctx, opts.Logger).Debug("auth request error", "error", err.Error())
		})),
	}
	serve := func(e kitendpoint.Endpoint, dec kithttp.DecodeRequestFunc, enc kithttp.EncodeResponseFunc) http.Handler {
		return withExchange(kithttp.NewServer(e, dec, enc, serverOptions...))
	}

	authenticate := authn.Middleware(opts.Verifier, opts.Revocations, httpx.WriteError)
	limit := ratelimit.PerUser(opts.APILimiter, opts.RPS, opts.Burst, httpx.WriteError)
	protect := func(h http.Handler) http.Handler { return authenticate(limit(h)) }

	register := perIP(opts.RegisterLimiter, ratelimit.RegisterIPKey, opts.RegisterIPPerMin)
	refresh := perIP(opts.RefreshLimiter, ratelimit.RefreshIPKey, opts.RefreshIPPerMin)

	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/auth/register", register(serve(eps.Register, decodeRegister, encodeRegister)))
	mux.Handle("POST /api/v1/auth/login", serve(eps.Login, decodeLogin, encodeLogin))
	mux.Handle("POST /api/v1/auth/refresh", refresh(serve(eps.Refresh, decodeRefresh, encodeRefresh)))
	mux.Handle("GET /api/v1/auth/.well-known/jwks.json", serve(eps.JWKS, decodeJWKS, encodeJWKS))
	mux.Handle("POST /api/v1/auth/logout", protect(serve(eps.Logout, decodeLogout, encodeNoContent)))
	mux.Handle("GET /api/v1/auth/me", protect(serve(eps.Me, decodeMe, encodeMe)))
	mux.Handle("PATCH /api/v1/auth/me", protect(serve(eps.UpdateMe, decodeUpdateMe, encodeUpdateMe)))
	mux.Handle("POST /api/v1/auth/me/password",
		protect(serve(eps.ChangePassword, decodeChangePassword, encodeNoContent)))

	docs := swaggerui.Handler("/docs/auth/", openapi.AuthYAML, "auth.yaml")
	mux.Handle("GET /docs/auth/", docs)
	// Without this, mux redirects with an absolute path, which loses a path
	// prefix that a proxy removed.
	mux.Handle("GET /docs/auth", docs)

	return httpx.JSONErrors(mux), nil
}

// exchange is what the go-kit decoders and error encoder need and their
// signatures don't have.
type exchange struct {
	w http.ResponseWriter
	r *http.Request
}

type exchangeKey struct{}

func withExchange(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), exchangeKey{}, exchange{w: w, r: r})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func exchangeFrom(ctx context.Context) exchange {
	// withExchange wraps every go-kit server.
	x, _ := ctx.Value(exchangeKey{}).(exchange)
	return x
}

func encodeError(ctx context.Context, err error, w http.ResponseWriter) {
	httpx.WriteError(w, exchangeFrom(ctx).r, err)
}
