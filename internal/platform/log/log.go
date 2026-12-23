// Package log builds the structured loggers of the services.
package log

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
)

type requestIDKey struct{}

const redacted = "[REDACTED]"

// sensitive are the words that mark an attribute as secret. "key" is broad on
// purpose: don't use it in the name of an attribute that should be readable.
var sensitive = []string{"password", "token", "secret", "authorization", "cookie", "key"}

func isSensitive(name string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc(sensitive, func(word string) bool { return strings.Contains(name, word) })
}

// redact hides the value of an attribute if its name, or the name of a group it
// is in, is sensitive. It can't see inside values such as maps and structs.
func redact(groups []string, a slog.Attr) slog.Attr {
	if isSensitive(a.Key) || slices.ContainsFunc(groups, isSensitive) {
		a.Value = slog.StringValue(redacted)
	}
	return a
}

// New returns a logger that writes to w and tags every record with service.
// format is "text" or else JSON. An unknown level means info. The values of
// sensitive attributes, such as passwords and tokens, are redacted.
func New(level, format string, w io.Writer, service string) *slog.Logger {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lvl, ReplaceAttr: redact}

	var h slog.Handler
	if format == "text" {
		h = slog.NewTextHandler(w, opts)
	} else {
		h = slog.NewJSONHandler(w, opts)
	}
	return slog.New(h).With("service", service)
}

// WithRequestID returns a copy of ctx that carries the request ID.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestID returns the request ID in ctx, or "" if there is none.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// FromContext returns base with the request_id of ctx added, or base unchanged
// if ctx has none.
func FromContext(ctx context.Context, base *slog.Logger) *slog.Logger {
	if id := RequestID(ctx); id != "" {
		return base.With("request_id", id)
	}
	return base
}
