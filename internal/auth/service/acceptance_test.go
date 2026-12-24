package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

func TestRegisterAndLoginNonASCIIEmail(t *testing.T) {
	f := newFixture(t)
	u := f.register(t, "ÄBC@Example.com", "abc")
	if u.Email != "äbc@example.com" || f.store.users[u.ID].Email != u.Email {
		t.Errorf("email = %q, want it lowercased", u.Email)
	}
	if _, p := f.login(t, "Äbc@EXAMPLE.com"); p.UserID != u.ID {
		t.Errorf("sub = %q, want %q", p.UserID, u.ID)
	}
}

func TestLoginUnknownAccountRunsAVerify(t *testing.T) {
	f := newFixture(t)
	login := func(ctx context.Context, identifier string) error {
		_, _, err := f.svc.Login(ctx, model.LoginInput{Identifier: identifier, Password: pw, ClientIP: "ip"})
		return err
	}
	if !strings.HasPrefix(f.svc.dummyHash, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatal("the dummy hash doesn't cost what a real one does")
	}

	// A verify needs a slot, which an ended context doesn't get.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, identifier := range []string{"nobody", "no@example.com"} {
		wantCode(t, login(ctx, identifier), apperr.CodeUnavailable)
	}
	// And it is the dummy hash that is verified.
	f.svc.dummyHash = "not a hash"
	wantCode(t, login(t.Context(), "nobody"), apperr.CodeInternal)
}

func TestLoginRateLimitKeysAndResult(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ann@example.com", "ann")
	login := func(identifier string) (ratelimit.Result, error) {
		t.Helper()
		f.limiter.reset()
		_, limit, err := f.svc.Login(t.Context(), model.LoginInput{Identifier: identifier, Password: pw, ClientIP: "ip"})
		return limit, err
	}
	for _, identifier := range []string{"NoBody", "NO@Example.com"} {
		_, _ = login(identifier)
		sum := sha256.Sum256([]byte(strings.ToLower(identifier)))
		if want := "rl:login:acct:" + hex.EncodeToString(sum[:]); f.limiter.keys[1] != want {
			t.Errorf("%s: account key = %q, want %q", identifier, f.limiter.keys[1], want)
		}
	}

	// The account bucket has the fewest on success.
	limit, err := login("ann")
	if err != nil || limit.Limit != 5 || limit.Remaining != 4 {
		t.Errorf("limit on 200 = %+v, %v", limit, err)
	}

	// A denied address is the one reported.
	denied := ratelimit.Result{Evaluated: true, Limit: 20, RetryAfter: 3 * time.Second}
	f.limiter.results = map[string]ratelimit.Result{ratelimit.LoginIPKey("ip"): denied}
	limit, err = login("nobody")
	wantCode(t, err, apperr.CodeRateLimited)
	if limit != denied {
		t.Errorf("limit on 429 = %+v, want %+v", limit, denied)
	}
}

func TestRefreshTokenEncodingAndExpiry(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ann@example.com", "ann")
	tokens, p := f.login(t, "ann")

	if b, err := base64.RawURLEncoding.DecodeString(tokens.RefreshToken); err != nil || len(b) != 32 {
		t.Errorf("refresh token is %d bytes of base64url, %v", len(b), err)
	}
	sum := sha256.Sum256([]byte(tokens.RefreshToken))
	rec, ok := f.store.tokens[hex.EncodeToString(sum[:])]
	if !ok || rec.FamilyID != p.SessionID || rec.ExpiresAt != model.TruncateTime(f.now).Add(refreshTTL) {
		t.Errorf("record = %+v, %v", rec, ok)
	}
	if want := p.ExpiresAt.Sub(f.now.Truncate(time.Second)); tokens.ExpiresIn != int(want/time.Second) {
		t.Errorf("expires_in = %d, want %v", tokens.ExpiresIn, want)
	}

	// Sentinels are matched when wrapped too.
	for _, sentinel := range []error{model.ErrTokenInvalid, model.ErrTokenReuse} {
		f.store.fail["RotateRefreshToken"] = fmt.Errorf("rotate: %w", sentinel)
		_, err := f.svc.Refresh(t.Context(), tokens.RefreshToken)
		wantCode(t, err, apperr.CodeUnauthenticated)
	}
	delete(f.store.fail, "RotateRefreshToken")

	f.now = f.now.Add(refreshTTL)
	_, err := f.svc.Refresh(t.Context(), tokens.RefreshToken)
	wantCode(t, err, apperr.CodeUnauthenticated)
}

func TestLogoutRetryAndRotatedToken(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ann@example.com", "ann")
	_, p := f.login(t, "ann")
	old, _ := f.login(t, "ann")
	rotated, err := f.svc.Refresh(t.Context(), old.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}

	f.revoker.err = errDB
	wantCode(t, f.svc.Logout(t.Context(), p, old.RefreshToken), apperr.CodeUnavailable)
	f.revoker.err = nil
	for range 2 {
		if err := f.svc.Logout(t.Context(), p, old.RefreshToken); err != nil {
			t.Fatal(err)
		}
	}
	if !f.revoked(rotated.RefreshToken) {
		t.Error("a replaced token didn't revoke its family")
	}
	if want := []string{p.JTI, p.JTI}; !reflect.DeepEqual(f.revoker.jtis, want) {
		t.Errorf("revoked jtis = %v, want %v", f.revoker.jtis, want)
	}

	// An ignored token still revokes the access token.
	f.revoker.jtis = nil
	if err := f.svc.Logout(t.Context(), p, "unknown"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.revoker.jtis, []string{p.JTI}) {
		t.Errorf("revoked jtis = %v", f.revoker.jtis)
	}
}

// Nothing secret is logged, or is in the text of a returned error, which the
// transports log.
func TestNoSecretsInLogsOrErrors(t *testing.T) {
	f := newFixture(t)
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	ctx := t.Context()
	const wrong, next = "wrong password zzz", "next password qqq"
	secrets := []string{pw, wrong, next, f.svc.dummyHash}
	var errs []string
	note := func(err error) {
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	keep := func(tokens model.Tokens) {
		if tokens.RefreshToken != "" {
			secrets = append(secrets, tokens.AccessToken, tokens.RefreshToken, hashToken(tokens.RefreshToken))
		}
	}
	keepHashes := func() {
		for _, u := range f.store.users {
			secrets = append(secrets, u.PasswordHash)
		}
	}
	login := func(identifier, password string) model.Tokens {
		tokens, _, err := f.svc.Login(ctx, model.LoginInput{Identifier: identifier, Password: password, ClientIP: "ip"})
		note(err)
		keep(tokens)
		return tokens
	}
	register := func() {
		_, err := f.svc.Register(ctx, model.RegisterInput{Email: "ann@example.com", Username: "ann", Password: pw})
		note(err)
	}

	register()
	register() // conflict
	keepHashes()
	mine := login("ann", pw)
	other := login("ann", pw)
	login("ann", wrong)
	login("nobody", wrong)
	p := f.verify(t, mine.AccessToken)
	rotated, err := f.svc.Refresh(ctx, other.RefreshToken)
	note(err)
	keep(rotated)
	_, err = f.svc.Refresh(ctx, other.RefreshToken) // reuse
	note(err)
	_, err = f.svc.Refresh(ctx, "unknown-token-zzz")
	note(err)
	secrets = append(secrets, "unknown-token-zzz")
	note(f.svc.ChangePassword(ctx, p, wrong, next))
	note(f.svc.ChangePassword(ctx, p, pw, next))
	keepHashes()
	f.revoker.err = errDB
	note(f.svc.Logout(ctx, p, mine.RefreshToken))
	f.revoker.err = nil
	note(f.svc.Logout(ctx, p, mine.RefreshToken))
	for _, method := range []string{"CreateUser", "UserByUsername", "InsertRefreshToken", "RotateRefreshToken", "RevokeFamily", "UserByID"} {
		f.store.fail[method] = errDB
		register()
		login("ann", next)
		_, err = f.svc.Refresh(ctx, mine.RefreshToken)
		note(err)
		note(f.svc.Logout(ctx, p, mine.RefreshToken))
		note(f.svc.ChangePassword(ctx, p, next, pw))
		delete(f.store.fail, method)
		keepHashes()
	}

	logs := f.logs.String()
	if !strings.Contains(logs, "refresh token reused") {
		t.Fatalf("the logger wasn't captured: %q", logs)
	}
	text := logs + strings.Join(errs, "\n")
	for i, secret := range secrets {
		if secret != "" && strings.Contains(text, secret) {
			t.Errorf("secret %d is in the logs or an error", i)
		}
	}
}
