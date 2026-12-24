package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestSecretsNotPrinted(t *testing.T) {
	const secret = "s3cr3tvalue"
	for _, v := range []any{
		User{PasswordHash: secret},
		RefreshToken{TokenHash: secret},
		Tokens{AccessToken: secret, RefreshToken: secret},
		RegisterInput{Password: secret},
		LoginInput{Password: secret},
	} {
		var buf bytes.Buffer
		slog.New(slog.NewJSONHandler(&buf, nil)).Info("x", "value", v)
		for _, out := range []string{buf.String(), fmt.Sprintf("%v %+v %#v %s", v, v, v, v)} {
			if strings.Contains(out, secret) {
				t.Errorf("%T shows a secret: %s", v, out)
			}
		}
	}
}

// A secret stays hidden behind a pointer, a slice or a wrapping struct, in both
// slog handlers and in JSON.
func TestHashesNotPrintedNested(t *testing.T) {
	const secret = "s3cr3tvalue"
	u := User{ID: "u", PasswordHash: secret}
	rt := RefreshToken{ID: "t", TokenHash: secret}
	for _, v := range []any{
		&u,
		&rt,
		[]User{u},
		[]RefreshToken{rt},
		struct {
			U User
			T RefreshToken
		}{u, rt},
	} {
		var jsonLog, textLog bytes.Buffer
		slog.New(slog.NewJSONHandler(&jsonLog, nil)).Info("x", "value", v)
		slog.New(slog.NewTextHandler(&textLog, nil)).Info("x", "value", v)
		encoded, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		for _, out := range []string{
			jsonLog.String(), textLog.String(), string(encoded), fmt.Sprintf("%v %+v %#v %s", v, v, v, v),
		} {
			if strings.Contains(out, secret) {
				t.Errorf("%T shows a hash: %s", v, out)
			}
		}
	}
}
