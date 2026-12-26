package httpx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
)

// RequestIDHeader carries the request ID in requests and responses.
const RequestIDHeader = "X-Request-ID"

// DefaultTimeout is the time a request has when Config.Timeout is zero.
const DefaultTimeout = 10 * time.Second

const unmatchedRoute = "unmatched"

// Middleware wraps a handler.
type Middleware func(http.Handler) http.Handler

// Config configures Chain.
type Config struct {
	Logger         *slog.Logger   // nil means slog.Default()
	Meter          metric.Meter   // nil means no metrics
	TrustedProxies []netip.Prefix // proxies whose X-Forwarded-For is believed
	Timeout        time.Duration  // zero means DefaultTimeout
}

// Chain wraps h, which should be the *http.ServeMux, in the middleware of a
// service: RequestID, Recover, AccessLog, Trace, Deadline and Route, in that
// order. Middleware that only some routes need goes inside the mux, or the
// matched pattern is lost.
func Chain(h http.Handler, cfg Config) (http.Handler, error) {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = DefaultTimeout
	}
	metrics, err := NewMetrics(cfg.Meter)
	if err != nil {
		return nil, err
	}
	chain := []Middleware{
		RequestID(),
		Recover(cfg.Logger),
		AccessLog(cfg.Logger, metrics, cfg.TrustedProxies),
		Trace(cfg.TrustedProxies),
		Deadline(cfg.Timeout),
		Route(),
	}
	for i := len(chain) - 1; i >= 0; i-- {
		h = chain[i](h)
	}
	return h, nil
}

var validRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// RequestID keeps the X-Request-ID of the request if it is well formed, and
// otherwise makes a UUIDv7. It sets it on the response and in the context.
func RequestID() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := r.Header.Get(RequestIDHeader)
			if !validRequestID.MatchString(id) {
				id = uuid.Must(uuid.NewV7()).String()
			}
			w.Header().Set(RequestIDHeader, id)
			next.ServeHTTP(w, r.WithContext(log.WithRequestID(r.Context(), id)))
		})
	}
}

// Recover turns a panic into a 500 internal error and logs it with its stack.
// It also makes base the logger of WriteError. If the response has already
// started, the connection is aborted instead.
func Recover(base *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r = r.WithContext(withLogger(r.Context(), base))
			rec := &recorder{ResponseWriter: w}
			defer func(req *http.Request) {
				p := recover()
				if p == nil {
					return
				}
				if err, ok := p.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(p)
				}
				logger(req.Context()).Error("panic recovered",
					"panic", fmt.Sprint(p), "stack", string(debug.Stack()))
				if rec.status != 0 {
					panic(http.ErrAbortHandler)
				}
				writeAppError(req.Context(), rec, apperr.Internal(nil))
			}(r)
			next.ServeHTTP(rec, r)
		})
	}
}

// Metrics are the HTTP server metrics.
type Metrics struct {
	requests metric.Int64Counter
	duration metric.Float64Histogram
}

// NewMetrics creates the metrics on meter. A nil meter records nothing.
func NewMetrics(meter metric.Meter) (*Metrics, error) {
	if meter == nil {
		meter = metricnoop.NewMeterProvider().Meter("")
	}
	requests, err := meter.Int64Counter("http_requests_total",
		metric.WithDescription("Total HTTP requests."))
	if err != nil {
		return nil, fmt.Errorf("create request counter: %w", err)
	}
	duration, err := meter.Float64Histogram("http_request_duration_seconds",
		metric.WithDescription("Duration of HTTP requests in seconds."),
		metric.WithExplicitBucketBoundaries(.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10))
	if err != nil {
		return nil, fmt.Errorf("create duration histogram: %w", err)
	}
	return &Metrics{requests: requests, duration: duration}, nil
}

func (m *Metrics) record(ctx context.Context, method, pattern string, status int, d time.Duration) {
	labels := []attribute.KeyValue{
		attribute.String("method", methodLabel(method)),
		attribute.String("route", pattern),
	}
	m.duration.Record(ctx, d.Seconds(), metric.WithAttributes(labels...))
	m.requests.Add(ctx, 1, metric.WithAttributes(append(labels, attribute.Int("code", status))...))
}

// methodLabel keeps clients from creating a series per made-up method.
func methodLabel(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		return method
	}
	return "OTHER"
}

// AccessLog logs and measures every request, and resolves the address that
// ClientIP returns.
func AccessLog(base *slog.Logger, metrics *Metrics, trusted []netip.Prefix) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ip := ResolveClientIP(r, trusted)
			matched := &route{}
			ctx := context.WithValue(r.Context(), clientIPKey{}, ip)
			r = r.WithContext(context.WithValue(ctx, routeKey{}, matched))
			rec := &recorder{ResponseWriter: w}

			returned := false
			defer func(ctx context.Context) {
				status := rec.status
				switch {
				case status != 0:
				case returned:
					status = http.StatusOK
				default: // panicking, so Recover will answer
					status = http.StatusInternalServerError
				}
				pattern := matched.pattern
				if pattern == "" {
					pattern = r.Pattern
				}
				if pattern == "" {
					pattern = unmatchedRoute
				}
				elapsed := time.Since(start)
				metrics.record(ctx, r.Method, pattern, status, elapsed)
				log.FromContext(ctx, base).Info("request",
					"method", r.Method,
					"route", pattern,
					"code", status,
					"duration_ms", float64(elapsed.Microseconds())/1000,
					"bytes", rec.bytes,
					"client_ip", log.MaskIP(ip))
			}(r.Context())
			next.ServeHTTP(rec, r)
			returned = true
		})
	}
}

// Trace starts a server span for every request. It records no metrics; those
// come from AccessLog.
//
// The service is a public endpoint, so it doesn't trust what a client sends
// about its trace: the span starts a new trace with a link to an inbound
// traceparent, and inbound baggage is dropped. The client and peer addresses on
// the span are masked as in the logs, and X-Forwarded-For counts only from a
// proxy in trusted.
func Trace(trusted []netip.Prefix) Middleware {
	traced := otelhttp.NewMiddleware("http.server",
		otelhttp.WithMeterProvider(metricnoop.NewMeterProvider()),
		otelhttp.WithPublicEndpointFn(func(*http.Request) bool { return true }),
		otelhttp.WithPropagators(propagation.TraceContext{}))
	return func(next http.Handler) http.Handler {
		return traced(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// These replace the unmasked values that otelhttp set.
			trace.SpanFromContext(r.Context()).SetAttributes(
				attribute.String("client.address", log.MaskIP(ResolveClientIP(r, trusted))),
				attribute.String("network.peer.address", log.MaskIP(ResolveClientIP(r, nil))))
			next.ServeHTTP(w, r)
		}))
	}
}

// Deadline cancels the context of a request after d. It doesn't interrupt a
// handler that ignores its context.
func Deadline(d time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// Route passes the pattern that the mux matched to AccessLog and to the span.
// It must wrap the mux directly, since the mux sets the pattern on the request
// it is given.
func Route() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func(ctx context.Context) {
				if r.Pattern == "" {
					return
				}
				if matched, ok := ctx.Value(routeKey{}).(*route); ok {
					matched.pattern = r.Pattern
				}
				path := r.Pattern
				if _, after, ok := strings.Cut(path, " "); ok {
					path = after
				}
				span := trace.SpanFromContext(ctx)
				span.SetName(r.Method + " " + path)
				span.SetAttributes(attribute.String("http.route", path))
			}(r.Context())
			next.ServeHTTP(w, r)
		})
	}
}

// recorder remembers the status and size of a response.
type recorder struct {
	http.ResponseWriter
	status int // zero until the response starts
	bytes  int64
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 && status >= http.StatusOK {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

// Flush sends buffered data to the client, if the underlying writer can.
func (r *recorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		if r.status == 0 {
			r.status = http.StatusOK
		}
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
