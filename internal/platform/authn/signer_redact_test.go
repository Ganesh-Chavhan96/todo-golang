package authn

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestSignedTokenNotPrinted(t *testing.T) {
	const secret = "s3cr3tvalue"
	token := SignedToken{Token: secret, JTI: "jti-1", ExpiresAt: now}
	for _, v := range []any{token, &token, []SignedToken{token}, struct{ T SignedToken }{token}} {
		var jsonLog, textLog bytes.Buffer
		slog.New(slog.NewJSONHandler(&jsonLog, nil)).Info("x", "value", v)
		slog.New(slog.NewTextHandler(&textLog, nil)).Info("x", "value", v)
		for _, out := range []string{
			jsonLog.String(), textLog.String(),
			fmt.Sprintf("%v", v), fmt.Sprintf("%+v", v), fmt.Sprintf("%#v", v), fmt.Sprintf("%s", v),
		} {
			if strings.Contains(out, secret) {
				t.Errorf("%T shows the token: %s", v, out)
			}
		}
	}
}
