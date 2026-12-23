package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/netip"
	"reflect"
	"strings"
	"testing"
)

func TestTrustedProxies(t *testing.T) {
	cfg, err := LoadTodo(lookupIn(validEnv(map[string]string{
		"TRUSTED_PROXIES": "10.1.2.3/8, 192.168.1.1/32,fd00::/8",
	})))
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("192.168.1.1/32"),
		netip.MustParsePrefix("fd00::/8"),
	}
	if !reflect.DeepEqual(cfg.TrustedProxies, want) {
		t.Errorf("got %v, want %v", cfg.TrustedProxies, want)
	}

	for _, invalid := range []string{"10.0.0.1", "10.0.0.0/33", "proxy", "10.0.0.0/8,", ",", "10.0.0.0/8;::/0"} {
		_, err := LoadAuth(lookupIn(validEnv(map[string]string{"TRUSTED_PROXIES": invalid})))
		if err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES: ") {
			t.Errorf("%q: error = %v, want one about TRUSTED_PROXIES", invalid, err)
		}
	}
}

func TestSecretsRedacted(t *testing.T) {
	token := strings.Repeat("S", 43)
	previous := strings.Repeat("P", 43)
	env := validEnv(map[string]string{
		"INTERNAL_GRPC_TOKEN":          token,
		"INTERNAL_GRPC_TOKEN_PREVIOUS": previous,
	})
	auth, err := LoadAuth(lookupIn(env))
	if err != nil {
		t.Fatal(err)
	}
	todo, err := LoadTodo(lookupIn(env))
	if err != nil {
		t.Fatal(err)
	}
	// The key bytes are all 7, however they are printed.
	secrets := []string{token, previous, testKeyB, "7 7 7", "0x7, 0x7", "070707", `\a\a`, `\u0007`}

	values := []any{
		auth, &auth, todo, &todo, auth.Common, todo.CursorKeys, todo.CursorKeys[0],
		struct{ C Todo }{todo},
	}
	for _, v := range values {
		var out bytes.Buffer
		fmt.Fprintf(&out, "%v %+v %#v %s\n", v, v, v, v)
		slog.New(slog.NewJSONHandler(&out, nil)).Info("x", "config", v)
		slog.New(slog.NewTextHandler(&out, nil)).Info("x", "config", v)
		encoded, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(encoded)
		for _, secret := range secrets {
			if strings.Contains(out.String(), secret) {
				t.Errorf("%T shows %q: %s", v, secret, out.String())
			}
		}
	}

	if s := todo.String(); !strings.Contains(s, redacted) || !strings.Contains(s, "v1") || !strings.Contains(s, "auth:9091") {
		t.Errorf("String() = %s", s)
	}
	if s := auth.String(); !strings.Contains(s, "grpc_addr=:9091") {
		t.Errorf("String() = %s", s)
	}
}
