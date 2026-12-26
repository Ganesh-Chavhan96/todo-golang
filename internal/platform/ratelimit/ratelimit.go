// Package ratelimit is a token-bucket rate limiter kept in Valkey. It fails
// open: when Valkey can't be used, requests are allowed.
package ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/valkey-io/valkey-go"
)

// script takes one token from the bucket at KEYS[1]. ARGV is the rate, the
// period in microseconds and the burst. It returns whether a token was taken,
// the whole tokens left, and the microseconds until the bucket is full and until
// it next has a token. The clock is the server's, so the clients don't have to
// agree on the time.
var script = valkey.NewLuaScript(`
local rate = tonumber(ARGV[1])
local per = tonumber(ARGV[2])
local burst = tonumber(ARGV[3])
local time = redis.call('TIME')
local now = tonumber(time[1]) * 1000000 + tonumber(time[2])

local bucket = redis.call('HMGET', KEYS[1], 'tokens', 'ts')
local tokens = tonumber(bucket[1]) or burst
local ts = tonumber(bucket[2]) or now
tokens = math.min(burst, tokens + math.max(0, now - ts) * rate / per)

local allowed = 0
local retry = 0
if tokens >= 1 then
  tokens = tokens - 1
  allowed = 1
else
  retry = math.ceil((1 - tokens) * per / rate)
end
local reset = math.ceil((burst - tokens) * per / rate)

redis.call('HSET', KEYS[1], 'tokens', tokens, 'ts', now)
redis.call('PEXPIRE', KEYS[1], math.ceil(reset / 1000) + 1000)
return {allowed, math.floor(tokens), reset, retry}
`)

// DefaultTimeout is how long one bucket evaluation may take unless WithTimeout
// sets another limit.
const DefaultTimeout = 500 * time.Millisecond

// Rule is a limit of Rate requests Per period, with bursts of up to Burst
// requests. A Burst of 0 means Rate.
type Rule struct {
	Rate  int
	Per   time.Duration
	Burst int
}

func (r Rule) burst() int {
	if r.Burst == 0 {
		return r.Rate
	}
	return r.Burst
}

func (r Rule) validate() error {
	if r.Rate <= 0 || r.Per < time.Microsecond || r.Burst < 0 {
		return fmt.Errorf("invalid rate limit rule: %d per %s, burst %d", r.Rate, r.Per, r.Burst)
	}
	return nil
}

// Result is the state of a bucket after a request. When Evaluated is false the
// request couldn't be evaluated: Allowed is true and the other fields are zero.
type Result struct {
	Evaluated  bool
	Allowed    bool
	Limit      int           // the burst
	Remaining  int           // whole tokens left
	Reset      time.Duration // until the bucket is full
	RetryAfter time.Duration // until a token is available; 0 when allowed
}

// Option configures a Limiter.
type Option func(*Limiter)

// OnFailOpen sets the function called when a request is allowed because it
// couldn't be evaluated, for the warning log and the metric. It runs on the
// caller's goroutine. An expired context counts, a canceled one doesn't.
func OnFailOpen(hook func(ctx context.Context, key string, err error)) Option {
	return func(l *Limiter) { l.onFailOpen = hook }
}

// WithTimeout sets how long one bucket evaluation may take before the limiter
// fails open. A d of 0 or less means DefaultTimeout.
func WithTimeout(d time.Duration) Option {
	return func(l *Limiter) {
		if d <= 0 {
			d = DefaultTimeout
		}
		l.timeout = d
	}
}

// Limiter limits requests. It is safe for concurrent use.
type Limiter struct {
	client     valkey.Client
	timeout    time.Duration
	onFailOpen func(ctx context.Context, key string, err error)
}

// New returns a Limiter that keeps its buckets in client. Each call to Allow is
// limited to DefaultTimeout; see WithTimeout.
func New(client valkey.Client, opts ...Option) *Limiter {
	l := &Limiter{client: client, timeout: DefaultTimeout, onFailOpen: func(context.Context, string, error) {}}
	for _, opt := range opts {
		opt(l)
	}
	return l
}

// Allow takes one token from the bucket at key. It returns no error: if the
// request can't be evaluated, because of Valkey or an invalid rule, it is
// allowed and the OnFailOpen function gets the cause.
//
// A call cut short because ctx was canceled, as when the client goes away, is
// not a failure: the result is the same, but OnFailOpen isn't called.
//
// Each call has its own time limit, DefaultTimeout unless WithTimeout changed
// it, so that a stalled Valkey doesn't use up the deadline of ctx. A shorter
// deadline of ctx still applies. The limit is per bucket: a request checked
// against two, as a login is, can wait twice as long.
func (l *Limiter) Allow(ctx context.Context, key string, r Rule) Result {
	res, err := l.take(ctx, key, r)
	if err != nil {
		if !errors.Is(err, context.Canceled) || ctx.Err() == nil {
			l.onFailOpen(ctx, key, err)
		}
		return Result{Allowed: true}
	}
	return res
}

func (l *Limiter) take(ctx context.Context, key string, r Rule) (Result, error) {
	if err := r.validate(); err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, l.timeout)
	defer cancel()
	reply, err := script.Exec(ctx, l.client, []string{key}, []string{
		strconv.Itoa(r.Rate),
		strconv.FormatInt(r.Per.Microseconds(), 10),
		strconv.Itoa(r.burst()),
	}).AsIntSlice()
	if err != nil {
		return Result{}, fmt.Errorf("run rate limit script: %w", err)
	}
	if len(reply) != 4 {
		return Result{}, errors.New("run rate limit script: unexpected reply")
	}
	return Result{
		Evaluated:  true,
		Allowed:    reply[0] == 1,
		Limit:      r.burst(),
		Remaining:  int(reply[1]),
		Reset:      time.Duration(reply[2]) * time.Microsecond,
		RetryAfter: time.Duration(reply[3]) * time.Microsecond,
	}, nil
}

// Fewest picks the result to report when a request is checked against several
// buckets. A denied result wins, the one with the longest RetryAfter if there
// are several. Otherwise it is the evaluated result with the fewest remaining
// tokens. With no evaluated result, the request is allowed and not evaluated.
func Fewest(results ...Result) Result {
	best := Result{Allowed: true}
	for _, r := range results {
		switch {
		case !r.Evaluated:
		case !best.Evaluated,
			best.Allowed && !r.Allowed,
			best.Allowed && r.Allowed && r.Remaining < best.Remaining,
			!best.Allowed && !r.Allowed && r.RetryAfter > best.RetryAfter:
			best = r
		}
	}
	return best
}

// SetHeaders sets the RateLimit-* headers for r, and Retry-After if the request
// was denied. It sets nothing if r was not evaluated. Times are in seconds,
// rounded up.
func SetHeaders(h http.Header, r Result) {
	if !r.Evaluated {
		return
	}
	h.Set("RateLimit-Limit", strconv.Itoa(max(1, r.Limit)))
	h.Set("RateLimit-Remaining", strconv.Itoa(max(0, r.Remaining)))
	h.Set("RateLimit-Reset", strconv.FormatInt(max(0, ceilSeconds(r.Reset)), 10))
	if !r.Allowed {
		h.Set("Retry-After", strconv.FormatInt(max(1, ceilSeconds(r.RetryAfter)), 10))
	}
}

func ceilSeconds(d time.Duration) int64 {
	s := int64(d / time.Second)
	if d%time.Second > 0 {
		s++
	}
	return s
}

// LoginAccountKey is the per-account login bucket of a known user.
func LoginAccountKey(userID string) string {
	return "rl:login:acct:" + userID
}

// LoginAccountHashKey is the per-account login bucket of an identifier that
// matches no user. The key holds no email or username.
func LoginAccountHashKey(identifier string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(identifier)))
	return "rl:login:acct:" + hex.EncodeToString(sum[:])
}

// LoginIPKey is the per-address login bucket.
func LoginIPKey(ip string) string {
	return "rl:login:ip:" + ip
}

// RegisterIPKey is the per-address registration bucket.
func RegisterIPKey(ip string) string {
	return "rl:register:ip:" + ip
}

// RefreshIPKey is the per-address token refresh bucket.
func RefreshIPKey(ip string) string {
	return "rl:refresh:ip:" + ip
}

// APIUserKey is the API bucket of a user.
func APIUserKey(uid string) string {
	return "rl:api:user:" + uid
}
