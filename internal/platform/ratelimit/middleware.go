package ratelimit

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
)

// Allower takes a token from a bucket. *Limiter is the Allower of the services.
type Allower interface {
	Allow(ctx context.Context, key string, r Rule) Result
}

// PerUser limits each user to rps requests per second, with bursts of up to
// burst requests. It sets the RateLimit-* headers on every response the limiter
// evaluated, and answers a request over the limit with 429 rate_limited through
// writeErr, such as httpx.WriteError.
//
// It goes inside authn.Middleware, which provides the user. A request with no
// authn.Principal is passed on without a limit.
func PerUser(l Allower, rps, burst int, writeErr func(http.ResponseWriter, *http.Request, error)) func(http.Handler) http.Handler {
	rule := Rule{Rate: rps, Per: time.Second, Burst: burst}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if p, ok := authn.FromContext(r.Context()); ok {
				res := l.Allow(r.Context(), APIUserKey(p.UserID), rule)
				SetHeaders(w.Header(), res)
				if !res.Allowed {
					writeErr(w, r, apperr.RateLimited("too many requests"))
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// FailOpenHook returns a function for OnFailOpen that logs a warning and counts
// ratelimit_fail_open_total with the label limiter, such as "api" or "login".
// Give each such name its own Limiter. A nil meter counts nothing, and a nil
// logger means slog.Default(). The address in a per-IP key is masked in the log.
func FailOpenHook(meter metric.Meter, logger *slog.Logger, limiter string) (func(ctx context.Context, key string, err error), error) {
	if meter == nil {
		meter = metricnoop.NewMeterProvider().Meter("")
	}
	if logger == nil {
		logger = slog.Default()
	}
	failures, err := meter.Int64Counter("ratelimit_fail_open_total",
		metric.WithDescription("Requests allowed because the rate limiter could not evaluate them."))
	if err != nil {
		return nil, fmt.Errorf("create fail-open counter: %w", err)
	}
	labels := metric.WithAttributes(attribute.String("limiter", limiter))
	failures.Add(context.Background(), 0, labels) // so that the series exists from the start

	return func(ctx context.Context, key string, err error) {
		failures.Add(ctx, 1, labels)
		bucket := maskBucket(key)
		// The logger redacts attributes with "key" in their name.
		log.FromContext(ctx, logger).Warn("rate limiter failed open",
			"limiter", limiter, "bucket", bucket, "error", err.Error())
	}, nil
}

// maskBucket returns key with the address of a per-IP key masked.
func maskBucket(key string) string {
	for _, ipKey := range []func(string) string{LoginIPKey, RegisterIPKey, RefreshIPKey} {
		if ip, ok := strings.CutPrefix(key, ipKey("")); ok {
			return ipKey(log.MaskIP(ip))
		}
	}
	return key
}
