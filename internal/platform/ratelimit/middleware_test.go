package ratelimit_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/valkey-io/valkey-go"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/otel"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

type notRevoked struct{}

func (notRevoked) IsRevoked(context.Context, string) (bool, error) { return false, nil }

// authenticated returns h behind authn.Middleware, and a function that makes a
// request of the user.
func authenticated(t *testing.T, h http.Handler) (http.Handler, func(uid string) *http.Request) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	v, err := authn.NewVerifier(pub, authn.VerifierOptions{})
	if err != nil {
		t.Fatal(err)
	}
	request := func(uid string) *http.Request {
		now := time.Now()
		token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.MapClaims{
			"iss": "todo-golang-auth", "aud": "todo-golang", "sub": uid, "sid": "s", "jti": "j",
			"iat": now.Unix(), "exp": now.Add(time.Minute).Unix(),
		})
		token.Header["kid"] = authn.Thumbprint(pub)
		raw, err := token.SignedString(priv)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "Bearer "+raw)
		return r
	}
	return authn.Middleware(v, notRevoked{}, httpx.WriteError)(h), request
}

var noContent = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
})

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// buckets is an Allower with no refill.
type buckets struct {
	used map[string]int
	rule ratelimit.Rule
}

func (b *buckets) Allow(_ context.Context, key string, r ratelimit.Rule) ratelimit.Result {
	b.rule = r
	b.used[key]++
	res := ratelimit.Result{
		Evaluated: true, Allowed: b.used[key] <= r.Burst, Limit: r.Burst,
		Remaining: max(0, r.Burst-b.used[key]), Reset: time.Second,
	}
	if !res.Allowed {
		res.RetryAfter = time.Millisecond
	}
	return res
}

func TestPerUser(t *testing.T) {
	b := &buckets{used: map[string]int{}}
	limit := ratelimit.PerUser(b, 20, 3, httpx.WriteError)
	h, request := authenticated(t, limit(noContent))

	for i := range 3 {
		rec := serve(h, request("u1"))
		if rec.Code != 204 || rec.Header().Get("RateLimit-Remaining") != strconv.Itoa(2-i) {
			t.Fatalf("request %d: %d, headers %v", i+1, rec.Code, rec.Header())
		}
	}
	rec := serve(h, request("u1"))
	if rec.Code != 429 || !strings.Contains(rec.Body.String(), `"code":"rate_limited"`) {
		t.Errorf("over the burst: %d %s", rec.Code, rec.Body)
	}
	for header, want := range map[string]string{
		"Retry-After": "1", "RateLimit-Limit": "3", "RateLimit-Remaining": "0", "RateLimit-Reset": "1",
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if want := (ratelimit.Rule{Rate: 20, Per: time.Second, Burst: 3}); b.rule != want {
		t.Errorf("rule = %+v, want %+v", b.rule, want)
	}
	if rec := serve(h, request("u2")); rec.Code != 204 || b.used["rl:api:user:u2"] != 1 {
		t.Errorf("another user: %d, buckets %v", rec.Code, b.used)
	}

	// With no principal the request isn't limited.
	before := len(b.used)
	rec = serve(limit(noContent), httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != 204 || len(b.used) != before || rec.Header().Get("RateLimit-Limit") != "" {
		t.Errorf("no principal: %d, headers %v, buckets %v", rec.Code, rec.Header(), b.used)
	}
}

// brokenValkey returns a client of a server that answers every script with an
// error.
func brokenValkey(t *testing.T) valkey.Client {
	t.Helper()
	return fakeValkey(t, func() string { return "-ERR broken\r\n" })
}

// fakeValkey returns a client of a server that answers every script with what
// script returns, or not at all if that is "".
func fakeValkey(t *testing.T, script func() string, opts ...func(*valkey.ClientOption)) valkey.Client {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go answer(conn, script)
		}
	}()
	option := valkey.ClientOption{
		InitAddress: []string{listener.Addr().String()}, ForceSingleClient: true, DisableCache: true,
	}
	for _, opt := range opts {
		opt(&option)
	}
	c, err := valkey.NewClient(option)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

// answer reads RESP commands, which are arrays of bulk strings, and replies to
// each.
func answer(conn net.Conn, script func() string) {
	defer func() { _ = conn.Close() }()
	in := bufio.NewReader(conn)
	line := func() string {
		s, _ := in.ReadString('\n')
		return strings.TrimSpace(s)
	}
	for {
		n, err := strconv.Atoi(strings.TrimPrefix(line(), "*"))
		if err != nil {
			return
		}
		args := make([]string, n)
		for i := range args {
			size, err := strconv.Atoi(strings.TrimPrefix(line(), "$"))
			if err != nil {
				return
			}
			arg := make([]byte, size+2) // with the CRLF
			if _, err := io.ReadFull(in, arg); err != nil {
				return
			}
			args[i] = string(arg[:size])
		}
		reply := "+OK\r\n"
		switch strings.ToUpper(args[0]) {
		case "HELLO": // makes the client speak RESP2
			reply = "-ERR unknown command 'HELLO'\r\n"
		case "EVAL", "EVALSHA":
			reply = script()
		}
		if _, err := io.WriteString(conn, reply); err != nil {
			return
		}
	}
}

func TestFailOpen(t *testing.T) {
	ctx := context.Background()
	tel, err := otel.Setup(ctx, otel.Options{Service: "todo"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tel.Shutdown(ctx) }()
	scrape := func() string {
		return serve(tel.MetricsHandler(), httptest.NewRequest(http.MethodGet, "/metrics", nil)).Body.String()
	}

	var logs bytes.Buffer
	hook, err := ratelimit.FailOpenHook(tel.Meter(), log.New("info", "json", &logs, "todo"), "api")
	if err != nil {
		t.Fatal(err)
	}
	if want := `ratelimit_fail_open_total{limiter="api"} 0` + "\n"; !strings.Contains(scrape(), want) {
		t.Errorf("metrics do not contain %q before a failure", want)
	}

	limiter := ratelimit.New(brokenValkey(t), ratelimit.OnFailOpen(hook))
	h, request := authenticated(t, ratelimit.PerUser(limiter, 1, 1, httpx.WriteError)(noContent))
	for range 2 {
		if rec := serve(h, request("u1")); rec.Code != 204 || rec.Header().Get("RateLimit-Limit") != "" {
			t.Errorf("got %d, headers %v", rec.Code, rec.Header())
		}
	}
	if want := `ratelimit_fail_open_total{limiter="api"} 2` + "\n"; !strings.Contains(scrape(), want) {
		t.Errorf("metrics do not contain %q:\n%s", want, scrape())
	}
	for _, want := range []string{`"level":"WARN"`, `"bucket":"rl:api:user:u1"`, `"limiter":"api"`, `"error":`} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs do not contain %s: %s", want, logs.String())
		}
	}
}

func TestFailOpenMasksLoginIP(t *testing.T) {
	var logs bytes.Buffer
	hook, err := ratelimit.FailOpenHook(nil, log.New("info", "json", &logs, "auth"), "login")
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		ratelimit.LoginIPKey("203.0.113.9"):     "rl:login:ip:203.0.113.0",
		ratelimit.LoginIPKey("2001:db8:1:2::9"): "rl:login:ip:2001:db8:1::",
		ratelimit.LoginAccountKey("u1"):         "rl:login:acct:u1",
	} {
		logs.Reset()
		hook(context.Background(), key, errors.New("down"))
		if !strings.Contains(logs.String(), `"bucket":"`+want+`"`) {
			t.Errorf("bucket of %s: want %s in %s", key, want, logs.String())
		}
	}
}

func TestCanceledRequestIsNotAFailure(t *testing.T) {
	var hooked []error
	var onScript func()
	c := fakeValkey(t, func() string {
		onScript()
		return "" // stalls
	}, func(o *valkey.ClientOption) {
		// A call on its own doesn't watch for cancellation while it waits for
		// the reply. A pipelined one, as under concurrent requests, does.
		o.AlwaysPipelining = true
	})
	hook := ratelimit.OnFailOpen(func(_ context.Context, _ string, err error) { hooked = append(hooked, err) })
	rule := ratelimit.Rule{Rate: 1, Per: time.Second}
	open := ratelimit.Result{Allowed: true}
	// No time limit of the limiter's own can end the canceled calls.
	l := ratelimit.New(c, hook, ratelimit.WithTimeout(time.Minute))

	// Canceled while Valkey has the script.
	ctx, cancel := context.WithCancel(t.Context())
	onScript = cancel
	if got := l.Allow(ctx, "k", rule); got != open || len(hooked) != 0 {
		t.Errorf("canceled mid-call: %+v, hook got %v", got, hooked)
	}
	// Canceled before the call, as the second bucket of a login would be.
	if got := l.Allow(ctx, "k2", rule); got != open || len(hooked) != 0 {
		t.Errorf("already canceled: %+v, hook got %v", got, hooked)
	}

	// The request still reaches the handler, which sees the cancellation.
	var seen error
	h, request := authenticated(t, ratelimit.PerUser(l, 1, 1, httpx.WriteError)(
		http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r.Context().Err() })))
	rec := serve(h, request("u1").WithContext(ctx))
	if !errors.Is(seen, context.Canceled) || rec.Header().Get("RateLimit-Limit") != "" || len(hooked) != 0 {
		t.Errorf("middleware: handler saw %v, headers %v, hook got %v", seen, rec.Header(), hooked)
	}

	// A deadline is a failure, of the caller or of the limiter.
	onScript = func() {}
	expired, stop := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer stop()
	short := ratelimit.New(c, hook, ratelimit.WithTimeout(10*time.Millisecond))
	for name, call := range map[string]func() ratelimit.Result{
		"caller's deadline":  func() ratelimit.Result { return l.Allow(expired, "k", rule) },
		"limiter's deadline": func() ratelimit.Result { return short.Allow(t.Context(), "k", rule) },
	} {
		hooked = nil
		if got := call(); got != open || len(hooked) != 1 || !errors.Is(hooked[0], context.DeadlineExceeded) {
			t.Errorf("%s: %+v, hook got %v", name, got, hooked)
		}
	}
}
