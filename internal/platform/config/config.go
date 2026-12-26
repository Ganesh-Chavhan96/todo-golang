// Package config loads the configuration of the services from environment
// variables. An empty variable is treated as unset.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The default REST listen addresses, which the health checks of the services
// also use.
const (
	DefaultAuthHTTPAddr = ":8081"
	DefaultTodoHTTPAddr = ":8082"
)

const (
	minGRPCTokenLen  = 43
	minCursorKeySize = 32
	minTokenTTL      = time.Second // token responses give lifetimes in whole seconds
)

// Common is the configuration that both services use.
type Common struct {
	Env             string // "dev" or "prod"
	HTTPAddr        string
	DBPath          string
	ValkeyAddr      string
	LogLevel        string
	LogFormat       string // "json" or "text"
	ShutdownTimeout time.Duration
	TrustedProxies  []netip.Prefix // proxies whose X-Forwarded-For is believed

	InternalGRPCToken         string `json:"-"`
	InternalGRPCTokenPrevious string `json:"-"` // empty when unset

	APIUserRPS   int
	APIUserBurst int
}

// Auth is the configuration of the auth service.
type Auth struct {
	Common

	GRPCAddr          string
	JWTPrivateKeyFile string
	AccessTokenTTL    time.Duration // less than RefreshTokenTTL
	RefreshTokenTTL   time.Duration
	LoginAcctPerMin   int
	LoginIPPerMin     int
	RegisterIPPerMin  int
	RefreshIPPerMin   int
}

// Todo is the configuration of the todo service.
type Todo struct {
	Common

	CursorKeys       []CursorKey // the current key is first
	JWTPublicKeyFile string
	AuthGRPCAddr     string
	SQSQueueURL      string
	SQSEndpointURL   string
	SQSDeadLetterURL string // of the dead-letter queue, whose depth is a metric

	OutboxPollInterval time.Duration // between two polls of the outbox

	TrashPurgeInterval time.Duration // between two purges of expired trash
}

// CursorKey is one version of the cursor HMAC key.
type CursorKey struct {
	Version string // "v1", "v2" and so on
	Key     []byte `json:"-"`
}

// LookupFunc returns the value of an environment variable, like os.LookupEnv.
type LookupFunc func(string) (string, bool)

// LoadAuth reads the auth service configuration. The error lists every problem.
func LoadAuth(lookup LookupFunc) (Auth, error) {
	l := &loader{lookup: lookup}
	cfg := Auth{
		Common:            l.common(DefaultAuthHTTPAddr, "/data/auth.db"),
		GRPCAddr:          l.str("GRPC_ADDR", ":9091"),
		JWTPrivateKeyFile: l.required("JWT_PRIVATE_KEY_FILE"),
		AccessTokenTTL:    l.tokenTTL("ACCESS_TOKEN_TTL", 15*time.Minute),
		RefreshTokenTTL:   l.tokenTTL("REFRESH_TOKEN_TTL", 7*24*time.Hour),
		LoginAcctPerMin:   l.positiveInt("RL_LOGIN_ACCT_PER_MIN", 5),
		LoginIPPerMin:     l.positiveInt("RL_LOGIN_IP_PER_MIN", 20),
		RegisterIPPerMin:  l.positiveInt("RL_REGISTER_IP_PER_MIN", 10),
		RefreshIPPerMin:   l.positiveInt("RL_REFRESH_IP_PER_MIN", 60),
	}
	if cfg.AccessTokenTTL >= cfg.RefreshTokenTTL {
		l.fail("ACCESS_TOKEN_TTL", "%s is not less than REFRESH_TOKEN_TTL (%s)", cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	}
	if err := errors.Join(l.errs...); err != nil {
		return Auth{}, err
	}
	return cfg, nil
}

// LoadTodo reads the todo service configuration. The error lists every problem.
func LoadTodo(lookup LookupFunc) (Todo, error) {
	l := &loader{lookup: lookup}
	cfg := Todo{
		Common:           l.common(DefaultTodoHTTPAddr, "/data/todo.db"),
		CursorKeys:       l.cursorKeys("CURSOR_HMAC_KEYS"),
		JWTPublicKeyFile: l.required("JWT_PUBLIC_KEY_FILE"),
		AuthGRPCAddr:     l.str("AUTH_GRPC_ADDR", "auth:9091"),
		SQSQueueURL:      l.required("SQS_QUEUE_URL"),
		SQSEndpointURL:   l.required("AWS_ENDPOINT_URL_SQS"),
		SQSDeadLetterURL: l.str("SQS_DLQ_URL", ""),

		OutboxPollInterval: l.positiveDuration("OUTBOX_POLL_INTERVAL", time.Second),

		TrashPurgeInterval: l.positiveDuration("TRASH_PURGE_INTERVAL", time.Hour),
	}
	if cfg.SQSDeadLetterURL == "" && cfg.SQSQueueURL != "" {
		// The naming of deploy/compose/elasticmq.conf.
		cfg.SQSDeadLetterURL = strings.TrimSuffix(cfg.SQSQueueURL, ".fifo") + "-dlq.fifo"
	}
	if err := errors.Join(l.errs...); err != nil {
		return Todo{}, err
	}
	return cfg, nil
}

// loader reads variables and collects the problems it finds. Its errors never
// include the value of a secret.
type loader struct {
	lookup LookupFunc
	errs   []error
}

func (l *loader) fail(name, format string, args ...any) {
	l.errs = append(l.errs, fmt.Errorf("%s: %s", name, fmt.Sprintf(format, args...)))
}

func (l *loader) str(name, def string) string {
	if v, ok := l.lookup(name); ok && v != "" {
		return v
	}
	return def
}

func (l *loader) required(name string) string {
	v := l.str(name, "")
	if v == "" {
		l.fail(name, "is required")
	}
	return v
}

func (l *loader) common(httpAddr, dbPath string) Common {
	return Common{
		Env:             l.oneOf("ENV", "prod", "dev", "prod"),
		HTTPAddr:        l.str("HTTP_ADDR", httpAddr),
		DBPath:          l.str("DB_PATH", dbPath),
		ValkeyAddr:      l.str("VALKEY_ADDR", "valkey:6379"),
		LogLevel:        l.logLevel("LOG_LEVEL", "info"),
		LogFormat:       l.oneOf("LOG_FORMAT", "json", "json", "text"),
		ShutdownTimeout: l.positiveDuration("SHUTDOWN_TIMEOUT", 15*time.Second),
		TrustedProxies:  l.cidrs("TRUSTED_PROXIES"),

		InternalGRPCToken:         l.token("INTERNAL_GRPC_TOKEN", true),
		InternalGRPCTokenPrevious: l.token("INTERNAL_GRPC_TOKEN_PREVIOUS", false),

		APIUserRPS:   l.positiveInt("RL_API_USER_RPS", 20),
		APIUserBurst: l.positiveInt("RL_API_USER_BURST", 40),
	}
}

func (l *loader) oneOf(name, def string, allowed ...string) string {
	v := l.str(name, def)
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	l.fail(name, "%q is not one of %s", v, strings.Join(allowed, ", "))
	return def
}

func (l *loader) logLevel(name, def string) string {
	v := l.str(name, def)
	var level slog.Level
	if err := level.UnmarshalText([]byte(v)); err != nil {
		l.fail(name, "%q is not a log level", v)
		return def
	}
	return v
}

func (l *loader) positiveDuration(name string, def time.Duration) time.Duration {
	v := l.str(name, "")
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		l.fail(name, "%q is not a positive duration", v)
		return def
	}
	return d
}

func (l *loader) tokenTTL(name string, def time.Duration) time.Duration {
	d := l.positiveDuration(name, def)
	if d < minTokenTTL {
		l.fail(name, "%s is less than %s", d, minTokenTTL)
		return def
	}
	return d
}

func (l *loader) positiveInt(name string, def int) int {
	v := l.str(name, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		l.fail(name, "%q is not a positive integer", v)
		return def
	}
	return n
}

// cidrs parses a comma-separated list such as "10.0.0.0/8,fd00::/8".
func (l *loader) cidrs(name string) []netip.Prefix {
	v := l.str(name, "")
	if v == "" {
		return nil
	}
	var prefixes []netip.Prefix
	for _, entry := range strings.Split(v, ",") {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(entry))
		if err != nil {
			l.fail(name, "%q is not a CIDR", entry)
			continue
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return prefixes
}

func (l *loader) token(name string, required bool) string {
	v := l.str(name, "")
	switch {
	case v == "":
		if required {
			l.fail(name, "is required")
		}
	case len(v) < minGRPCTokenLen:
		l.fail(name, "must be at least %d characters", minGRPCTokenLen)
	}
	return v
}

var cursorVersion = regexp.MustCompile(`^v[0-9]+$`)

// cursorKeys parses "v1:<base64>,v0:<base64>". Errors name a key by position,
// because a malformed entry may hold key material anywhere in it.
func (l *loader) cursorKeys(name string) []CursorKey {
	v := l.str(name, "")
	if v == "" {
		l.fail(name, "is required")
		return nil
	}
	var keys []CursorKey
	seen := map[string]bool{}
	for i, entry := range strings.Split(v, ",") {
		version, encoded, ok := strings.Cut(strings.TrimSpace(entry), ":")
		if !ok || !cursorVersion.MatchString(version) {
			l.fail(name, "key %d is not in the form vN:<base64>", i+1)
			continue
		}
		if seen[version] {
			l.fail(name, "key %d repeats version %s", i+1, version)
			continue
		}
		seen[version] = true
		key, err := decodeBase64(encoded)
		switch {
		case err != nil || len(key) == 0:
			l.fail(name, "key %d (%s) is not valid base64", i+1, version)
		case len(key) < minCursorKeySize:
			l.fail(name, "key %d (%s) is shorter than %d bytes", i+1, version, minCursorKeySize)
		default:
			keys = append(keys, CursorKey{Version: version, Key: key})
		}
	}
	return keys
}

// decodeBase64 accepts the standard and URL alphabets, with or without padding.
func decodeBase64(s string) ([]byte, error) {
	s = strings.TrimRight(s, "=")
	if strings.ContainsAny(s, "-_") {
		return base64.RawURLEncoding.DecodeString(s)
	}
	return base64.RawStdEncoding.DecodeString(s)
}
