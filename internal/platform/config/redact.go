package config

import (
	"fmt"
	"log/slog"
)

// The configuration types log and print without their secrets. Auth and Todo
// need their own methods, or the ones of the embedded Common would be used.
//
// The log package redacts attributes with "token" or "key" in their names, so
// the names here avoid those words for values that aren't secret.

const redacted = "[REDACTED]"

func redact(secret string) string {
	if secret == "" {
		return ""
	}
	return redacted
}

func (c Common) attrs() []slog.Attr {
	return []slog.Attr{
		slog.String("env", c.Env),
		slog.String("http_addr", c.HTTPAddr),
		slog.String("db_path", c.DBPath),
		slog.String("valkey_addr", c.ValkeyAddr),
		slog.String("log_level", c.LogLevel),
		slog.String("log_format", c.LogFormat),
		slog.Duration("shutdown_timeout", c.ShutdownTimeout),
		slog.String("trusted_proxies", fmt.Sprint(c.TrustedProxies)),
		slog.String("internal_grpc_token", redact(c.InternalGRPCToken)),
		slog.String("internal_grpc_token_previous", redact(c.InternalGRPCTokenPrevious)),
		slog.Int("api_user_rps", c.APIUserRPS),
		slog.Int("api_user_burst", c.APIUserBurst),
	}
}

// LogValue implements slog.LogValuer.
func (c Common) LogValue() slog.Value { return slog.GroupValue(c.attrs()...) }

// String implements fmt.Stringer.
func (c Common) String() string { return c.LogValue().String() }

// GoString implements fmt.GoStringer.
func (c Common) GoString() string { return c.String() }

// LogValue implements slog.LogValuer.
func (a Auth) LogValue() slog.Value {
	return slog.GroupValue(append(a.attrs(),
		slog.String("grpc_addr", a.GRPCAddr),
		slog.String("jwt_private_pem_file", a.JWTPrivateKeyFile),
		slog.Duration("access_ttl", a.AccessTokenTTL),
		slog.Duration("refresh_ttl", a.RefreshTokenTTL),
		slog.Int("login_acct_per_min", a.LoginAcctPerMin),
		slog.Int("login_ip_per_min", a.LoginIPPerMin),
	)...)
}

// String implements fmt.Stringer.
func (a Auth) String() string { return a.LogValue().String() }

// GoString implements fmt.GoStringer.
func (a Auth) GoString() string { return a.String() }

// LogValue implements slog.LogValuer.
func (t Todo) LogValue() slog.Value {
	versions := make([]string, len(t.CursorKeys))
	for i, k := range t.CursorKeys {
		versions[i] = k.Version
	}
	return slog.GroupValue(append(t.attrs(),
		slog.String("cursor_versions", fmt.Sprint(versions)),
		slog.String("jwt_public_pem_file", t.JWTPublicKeyFile),
		slog.String("auth_grpc_addr", t.AuthGRPCAddr),
		slog.String("sqs_queue_url", t.SQSQueueURL),
		slog.String("sqs_endpoint_url", t.SQSEndpointURL),
	)...)
}

// String implements fmt.Stringer.
func (t Todo) String() string { return t.LogValue().String() }

// GoString implements fmt.GoStringer.
func (t Todo) GoString() string { return t.String() }

// LogValue implements slog.LogValuer.
func (k CursorKey) LogValue() slog.Value { return slog.StringValue(k.String()) }

// String implements fmt.Stringer.
func (k CursorKey) String() string { return k.Version + ":" + redacted }

// GoString implements fmt.GoStringer.
func (k CursorKey) GoString() string { return k.String() }
