package model

import (
	"bytes"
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
