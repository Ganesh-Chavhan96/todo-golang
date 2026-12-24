// Package log builds the structured loggers of the services.
//
// Logs must hold no secrets or personal data. The loggers redact by the name of
// an attribute or of a map key, so they can't find such data in a message, an
// error, a panic value or a struct: don't put it there, and give a struct that
// holds it a LogValue method. Log a client IP address only through MaskIP.
package log

import (
	"context"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
)

type requestIDKey struct{}

const redacted = "[REDACTED]"

// sensitive are the words that mark an attribute as secret or personal. "key"
// is broad on purpose: don't use it in the name of an attribute that should be
// readable.
var sensitive = []string{
	"password", "token", "secret", "authorization", "cookie", "key",
	"email", "username", "display_name",
}

func isSensitive(name string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc(sensitive, func(word string) bool { return strings.Contains(name, word) })
}

// redact hides the value of an attribute if its name, or the name of a group it
// is in, is sensitive, and the sensitive entries of a map such as an
// http.Header. It can't see inside structs.
func redact(groups []string, a slog.Attr) slog.Attr {
	if isSensitive(a.Key) || slices.ContainsFunc(groups, isSensitive) {
		a.Value = slog.StringValue(redacted)
	} else if a.Value.Kind() == slog.KindAny {
		a.Value = slog.AnyValue(redactMap(a.Value.Any()))
	}
	return a
}

// redactMap returns v with the values of its sensitive entries hidden, in a
// copy if v is a map with string keys, and v itself if not.
func redactMap(v any) any {
	switch m := v.(type) {
	case http.Header:
		return redactEntries(m, []string{redacted})
	case url.Values:
		return redactEntries(m, []string{redacted})
	case map[string][]string:
		return redactEntries(m, []string{redacted})
	case map[string]string:
		return redactEntries(m, redacted)
	case map[string]any:
		out := redactEntries(m, any(redacted))
		for name, value := range out {
			out[name] = redactMap(value)
		}
		return out
	}
	return v
}

func redactEntries[M ~map[string]V, V any](m M, hidden V) M {
	out := maps.Clone(m)
	for name := range out {
		if isSensitive(name) {
			out[name] = hidden
		}
	}
	return out
}

// MaskIP returns the network address of the /24 of an IPv4 address or of the
// /48 of an IPv6 address, for logs. An IPv4-mapped IPv6 address counts as IPv4,
// and a zone is dropped. It returns "invalid" if s isn't an IP address.
func MaskIP(s string) string {
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return "invalid"
	}
	addr = addr.Unmap()
	bits := 48
	if addr.Is4() {
		bits = 24
	}
	// Prefix can't fail: bits fits both kinds of address. It drops the zone.
	prefix, _ := addr.Prefix(bits)
	return prefix.Addr().String()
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
