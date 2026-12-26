// Package limits loads the rate limits that only the auth service has.
package limits

import (
	"fmt"
	"strconv"
)

// IP is the per-address limits, in requests per minute.
type IP struct {
	RegisterPerMin int
	RefreshPerMin  int
}

// Load reads RL_REGISTER_IP_PER_MIN (default 10) and RL_REFRESH_IP_PER_MIN
// (default 60). A value that is set must be a positive integer.
func Load(getenv func(string) (string, bool)) (IP, error) {
	l := IP{RegisterPerMin: 10, RefreshPerMin: 60}
	for _, v := range []struct {
		name string
		dst  *int
	}{
		{"RL_REGISTER_IP_PER_MIN", &l.RegisterPerMin},
		{"RL_REFRESH_IP_PER_MIN", &l.RefreshPerMin},
	} {
		raw, ok := getenv(v.name)
		if !ok || raw == "" {
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return IP{}, fmt.Errorf("%s must be a positive integer", v.name)
		}
		*v.dst = n
	}
	return l, nil
}
