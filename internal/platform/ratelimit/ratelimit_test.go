package ratelimit

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestSetHeaders(t *testing.T) {
	for name, tc := range map[string]struct {
		in                             Result
		limit, remaining, reset, retry string
	}{
		"not evaluated": {in: Result{Allowed: true}},
		"allowed": {
			in:    Result{Evaluated: true, Allowed: true, Limit: 40, Remaining: 39, Reset: 50 * time.Millisecond},
			limit: "40", remaining: "39", reset: "1",
		},
		"full": {
			in:    Result{Evaluated: true, Allowed: true, Limit: 5, Remaining: 5},
			limit: "5", remaining: "5", reset: "0",
		},
		"denied, rounded up": {
			in:    Result{Evaluated: true, Limit: 5, Reset: 60 * time.Second, RetryAfter: 11*time.Second + time.Microsecond},
			limit: "5", remaining: "0", reset: "60", retry: "12",
		},
		"denied, at least 1": {
			in:    Result{Evaluated: true},
			limit: "1", remaining: "0", reset: "0", retry: "1",
		},
	} {
		h := http.Header{}
		SetHeaders(h, tc.in)
		for header, want := range map[string]string{
			"RateLimit-Limit":     tc.limit,
			"RateLimit-Remaining": tc.remaining,
			"RateLimit-Reset":     tc.reset,
			"Retry-After":         tc.retry,
		} {
			if got := h.Get(header); got != want {
				t.Errorf("%s: %s = %q, want %q", name, header, got, want)
			}
		}
	}
}

func TestFewest(t *testing.T) {
	open := Result{Allowed: true}
	many := Result{Evaluated: true, Allowed: true, Limit: 20, Remaining: 10}
	few := Result{Evaluated: true, Allowed: true, Limit: 5, Remaining: 0}
	short := Result{Evaluated: true, Limit: 5, RetryAfter: time.Second}
	long := Result{Evaluated: true, Limit: 20, RetryAfter: time.Minute}

	for name, tc := range map[string]struct {
		in   []Result
		want Result
	}{
		"none":              {nil, open},
		"all failed open":   {[]Result{open, open}, open},
		"one failed open":   {[]Result{open, many}, many},
		"fewest":            {[]Result{many, few}, few},
		"fewest, reordered": {[]Result{few, many}, few},
		"denied wins":       {[]Result{few, long}, long},
		"denied first":      {[]Result{short, few}, short},
		"longest retry":     {[]Result{short, long}, long},
		"longest, first":    {[]Result{long, short, open}, long},
	} {
		if got := Fewest(tc.in...); got != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

func TestRule(t *testing.T) {
	if got := (Rule{Rate: 5, Per: time.Minute}).burst(); got != 5 {
		t.Errorf("default burst = %d, want the rate", got)
	}
	if got := (Rule{Rate: 20, Per: time.Second, Burst: 40}).burst(); got != 40 {
		t.Errorf("burst = %d, want 40", got)
	}

	// An invalid rule fails open without reaching Valkey.
	for _, r := range []Rule{{}, {Rate: 1}, {Per: time.Second}, {Rate: 1, Per: time.Second, Burst: -1}} {
		var hooked string
		l := New(nil, OnFailOpen(func(_ context.Context, key string, err error) {
			if err != nil {
				hooked = key
			}
		}))
		if got := l.Allow(t.Context(), "k", r); got != (Result{Allowed: true}) || hooked != "k" {
			t.Errorf("Allow(%+v) = %+v, hook key %q", r, got, hooked)
		}
	}
}

func TestWithTimeout(t *testing.T) {
	if got := New(nil).timeout; got != DefaultTimeout {
		t.Errorf("timeout = %v, want the default", got)
	}
	for in, want := range map[time.Duration]time.Duration{
		-time.Second: DefaultTimeout,
		0:            DefaultTimeout,
		time.Second:  time.Second,
	} {
		if got := New(nil, WithTimeout(in)).timeout; got != want {
			t.Errorf("WithTimeout(%v): timeout = %v, want %v", in, got, want)
		}
	}
}

func TestKeys(t *testing.T) {
	const hash = "rl:login:acct:b4c9a289323b21a01c3e940f150eb9b8c542587f1abfd8f0e1cc1ffc5e475514"
	for _, tc := range []struct{ got, want string }{
		{LoginAccountKey("u1"), "rl:login:acct:u1"},
		{LoginAccountHashKey("user@example.com"), hash},
		{LoginAccountHashKey("User@Example.COM"), hash},
		{LoginIPKey("192.0.2.1"), "rl:login:ip:192.0.2.1"},
		{APIUserKey("u1"), "rl:api:user:u1"},
	} {
		if tc.got != tc.want {
			t.Errorf("key = %q, want %q", tc.got, tc.want)
		}
	}
}

func TestSetHeadersClampsNegatives(t *testing.T) {
	h := http.Header{}
	SetHeaders(h, Result{Evaluated: true, Limit: -1, Remaining: -1, Reset: -time.Second, RetryAfter: -time.Second})
	for header, want := range map[string]string{
		"RateLimit-Limit":     "1",
		"RateLimit-Remaining": "0",
		"RateLimit-Reset":     "0",
		"Retry-After":         "1",
	} {
		if got := h.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}
