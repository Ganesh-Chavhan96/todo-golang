// Package httpx holds the HTTP middleware, request and response helpers and
// server settings that both services use.
package httpx

import (
	"context"
	"log/slog"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
)

type (
	loggerKey   struct{}
	clientIPKey struct{}
	routeKey    struct{}
)

// route carries the matched pattern from inside the chain out to AccessLog.
type route struct{ pattern string }

func withLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, logger)
}

// logger returns the logger of the chain, or the default one, with the request
// ID of ctx.
func logger(ctx context.Context) *slog.Logger {
	base, ok := ctx.Value(loggerKey{}).(*slog.Logger)
	if !ok {
		base = slog.Default()
	}
	return log.FromContext(ctx, base)
}
