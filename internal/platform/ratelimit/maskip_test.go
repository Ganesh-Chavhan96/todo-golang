package ratelimit_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

func TestFailOpenBucketByKeyType(t *testing.T) {
	var logs bytes.Buffer
	hook, err := ratelimit.FailOpenHook(nil, log.New("info", "json", &logs, "auth"), "login")
	if err != nil {
		t.Fatal(err)
	}
	hashKey := ratelimit.LoginAccountHashKey("ann@example.com")
	for _, tt := range []struct{ name, key, want string }{
		{"ipv4", ratelimit.LoginIPKey("198.51.100.255"), "rl:login:ip:198.51.100.0"},
		{"ipv6 full", ratelimit.LoginIPKey("2001:db8:abcd:12:34:56:78:9a"), "rl:login:ip:2001:db8:abcd::"},
		{"mapped", ratelimit.LoginIPKey("::ffff:203.0.113.9"), "rl:login:ip:203.0.113.0"},
		{"zone", ratelimit.LoginIPKey("fe80::9%eth0"), "rl:login:ip:fe80::"},
		{"not an address", ratelimit.LoginIPKey("203.0.113.9:80"), "rl:login:ip:invalid"},
		{"account", ratelimit.LoginAccountKey("u1"), "rl:login:acct:u1"},
		{"account hash", hashKey, hashKey},
		{"api user", ratelimit.APIUserKey("u1"), "rl:api:user:u1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			logs.Reset()
			hook(context.Background(), tt.key, errors.New("down"))
			if out := logs.String(); !strings.Contains(out, `"bucket":"`+tt.want+`"`) {
				t.Errorf("want bucket %s in %s", tt.want, out)
			}
		})
	}
}

// The limiter gives the hook the full key, and the hook masks it.
func TestLimiterFailOpenLogsMaskedIP(t *testing.T) {
	var logs bytes.Buffer
	hook, err := ratelimit.FailOpenHook(nil, log.New("info", "text", &logs, "auth"), "login")
	if err != nil {
		t.Fatal(err)
	}
	var got string
	l := ratelimit.New(nil, ratelimit.OnFailOpen(func(ctx context.Context, key string, err error) {
		got = key
		hook(ctx, key, err)
	}))
	// An invalid rule fails open before Valkey is used.
	l.Allow(log.WithRequestID(context.Background(), "req-1"), ratelimit.LoginIPKey("203.0.113.9"), ratelimit.Rule{})

	if got != "rl:login:ip:203.0.113.9" {
		t.Errorf("key = %q", got)
	}
	out := logs.String()
	if !strings.Contains(out, "bucket=rl:login:ip:203.0.113.0") || !strings.Contains(out, "request_id=req-1") ||
		strings.Contains(out, "203.0.113.9") {
		t.Errorf("logs = %s", out)
	}
}
