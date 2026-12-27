package service

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

const (
	pw         = "a long password"
	refreshTTL = 7 * 24 * time.Hour
)

var errDB = errors.New("disk is broken")

type fixture struct {
	svc     *Service
	store   *fakeStore
	revoker *fakeRevoker
	limiter *fakeLimiter
	pub     ed25519.PublicKey
	logs    *bytes.Buffer
	now     time.Time
}

func newDeps(t *testing.T, now func() time.Time) Deps {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := authn.NewSigner(priv, authn.SignerOptions{TTL: 15 * time.Minute, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	return Deps{
		Store: newFakeStore(), Signer: signer, PublicKey: pub,
		Revoker: &fakeRevoker{}, Limiter: &fakeLimiter{},
		LoginAcctPerMin: 5, LoginIPPerMin: 20, RefreshTTL: refreshTTL, Now: now,
	}
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	// A fixed clock, which the signer and the verifier share. The fraction
	// of a second checks that stored times are truncated.
	f := &fixture{now: time.Date(2026, 12, 24, 12, 0, 0, 123456789, time.UTC), logs: &bytes.Buffer{}}
	d := newDeps(t, func() time.Time { return f.now })
	d.Logger = slog.New(slog.NewTextHandler(f.logs, nil))
	svc, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	f.svc, f.pub = svc, d.PublicKey
	f.store = d.Store.(*fakeStore)
	f.revoker = d.Revoker.(*fakeRevoker)
	f.limiter = d.Limiter.(*fakeLimiter)
	return f
}

func (f *fixture) register(t *testing.T, email, username string) model.User {
	t.Helper()
	u, err := f.svc.Register(t.Context(), model.RegisterInput{Email: email, Username: username, Password: pw})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// login returns the tokens and the principal of the access token.
func (f *fixture) login(t *testing.T, identifier string) (model.Tokens, authn.Principal) {
	t.Helper()
	tokens, _, err := f.svc.Login(t.Context(), model.LoginInput{Identifier: identifier, Password: pw, ClientIP: "1.2.3.4"})
	if err != nil {
		t.Fatal(err)
	}
	return tokens, f.verify(t, tokens.AccessToken)
}

func (f *fixture) verify(t *testing.T, raw string) authn.Principal {
	t.Helper()
	v, err := authn.NewVerifier(f.pub, authn.VerifierOptions{Now: func() time.Time { return f.now }})
	if err != nil {
		t.Fatal(err)
	}
	p, err := v.Verify(t.Context(), raw)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *fixture) revoked(refreshToken string) bool {
	return f.store.tokens[hashToken(refreshToken)].RevokedAt != nil
}

func wantCode(t *testing.T, err error, code apperr.Code) apperr.Error {
	t.Helper()
	e, ok := errors.AsType[*apperr.Error](err)
	if !ok || e.Code != code {
		t.Fatalf("error = %v, want code %s", err, code)
	}
	return *e
}

func wantInternal(t *testing.T, err error) {
	t.Helper()
	e := wantCode(t, err, apperr.CodeInternal)
	if !errors.Is(err, errDB) {
		t.Errorf("error %v doesn't wrap the cause", err)
	}
	if strings.Contains(e.Message, errDB.Error()) {
		t.Errorf("message %q shows the cause", e.Message)
	}
}

func TestNewValidatesDeps(t *testing.T) {
	for name, breakIt := range map[string]func(*Deps){
		"store":            func(d *Deps) { d.Store = nil },
		"signer":           func(d *Deps) { d.Signer = nil },
		"public key":       func(d *Deps) { d.PublicKey = d.PublicKey[:5] },
		"revoker":          func(d *Deps) { d.Revoker = nil },
		"limiter":          func(d *Deps) { d.Limiter = nil },
		"account limit":    func(d *Deps) { d.LoginAcctPerMin = 0 },
		"ip limit":         func(d *Deps) { d.LoginIPPerMin = -1 },
		"refresh ttl":      func(d *Deps) { d.RefreshTTL = 0 },
		"hash concurrency": func(d *Deps) { d.HashConcurrency = -1 },
	} {
		d := newDeps(t, time.Now)
		breakIt(&d)
		if _, err := New(d); err == nil {
			t.Errorf("%s: New returned no error", name)
		}
	}
	d := newDeps(t, nil)
	if _, err := New(d); err != nil {
		t.Errorf("New with the defaults: %v", err)
	}
}

func TestRegister(t *testing.T) {
	f := newFixture(t)
	u := f.register(t, "ÅSA.Ö@Example.COM", "Asa")
	want := model.TruncateTime(f.now)
	if u.Email != "åsa.ö@example.com" || u.Username != "Asa" || u.DisplayName != "Asa" {
		t.Errorf("user = %q, %q, %q", u.Email, u.Username, u.DisplayName)
	}
	if u.CreatedAt != want || u.UpdatedAt != want {
		t.Errorf("times = %v, %v; want %v", u.CreatedAt, u.UpdatedAt, want)
	}
	if id, err := uuid.Parse(u.ID); err != nil || id.Version() != 7 {
		t.Errorf("ID %q is not a UUIDv7", u.ID)
	}
	if stored := f.store.users[u.ID]; !strings.HasPrefix(stored.PasswordHash, "$argon2id$") {
		t.Error("the stored password isn't an argon2id hash")
	}

	name := "Bo B"
	other, err := f.svc.Register(t.Context(), model.RegisterInput{Email: "bo@example.com", Username: "bo", Password: pw, DisplayName: &name})
	if err != nil || other.DisplayName != name {
		t.Errorf("display name = %q, %v", other.DisplayName, err)
	}

	for _, tc := range []struct{ email, username, field string }{
		{"Åsa.Ö@example.com", "new", "email"}, // #35: a non-ASCII case variant
		{"new@example.com", "ASA", "username"},
	} {
		_, err := f.svc.Register(t.Context(), model.RegisterInput{Email: tc.email, Username: tc.username, Password: pw})
		e := wantCode(t, err, apperr.CodeConflict)
		if want := []apperr.Detail{{Field: tc.field, Issue: "already taken"}}; !reflect.DeepEqual(e.Details, want) {
			t.Errorf("details = %v, want %v", e.Details, want)
		}
	}

	f.store.fail["CreateUser"] = errDB
	_, err = f.svc.Register(t.Context(), model.RegisterInput{Email: "c@example.com", Username: "cc", Password: pw})
	wantInternal(t, err)
}

func TestLogin(t *testing.T) {
	f := newFixture(t)
	u := f.register(t, "ann@example.com", "Ann")
	for _, identifier := range []string{"ANN@Example.com", "aNN"} {
		f.limiter.reset()
		tokens, p := f.login(t, identifier)
		if p.UserID != u.ID {
			t.Errorf("%s: sub = %q, want %q", identifier, p.UserID, u.ID)
		}
		rec, ok := f.store.tokens[hashToken(tokens.RefreshToken)]
		if !ok || rec.FamilyID != p.SessionID || rec.UserID != u.ID {
			t.Errorf("%s: refresh record = %+v, %v", identifier, rec, ok)
		}
		if rec.CreatedAt != model.TruncateTime(f.now) || rec.ExpiresAt != rec.CreatedAt.Add(refreshTTL) {
			t.Errorf("%s: refresh times = %v, %v", identifier, rec.CreatedAt, rec.ExpiresAt)
		}
		if len(tokens.RefreshToken) != 43 || tokens.TokenType != "Bearer" || tokens.ExpiresIn != 900 || tokens.RefreshExpiresIn != 604800 {
			t.Errorf("%s: token pair has length %d, type %q, %d, %d", identifier,
				len(tokens.RefreshToken), tokens.TokenType, tokens.ExpiresIn, tokens.RefreshExpiresIn)
		}
		wantKeys := []string{ratelimit.LoginIPKey("1.2.3.4"), ratelimit.LoginAccountKey(u.ID)}
		if !reflect.DeepEqual(f.limiter.keys, wantKeys) {
			t.Errorf("%s: keys = %v, want %v", identifier, f.limiter.keys, wantKeys)
		}
		wantRules := []ratelimit.Rule{{Rate: 20, Per: time.Minute}, {Rate: 5, Per: time.Minute}}
		if !reflect.DeepEqual(f.limiter.rules, wantRules) {
			t.Errorf("%s: rules = %v", identifier, f.limiter.rules)
		}
	}
}

func TestLoginFailures(t *testing.T) {
	f := newFixture(t)
	u := f.register(t, "ann@example.com", "ann")
	login := func(identifier, password string) (ratelimit.Result, error) {
		t.Helper()
		f.limiter.reset()
		tokens, limit, err := f.svc.Login(t.Context(), model.LoginInput{Identifier: identifier, Password: password, ClientIP: "ip"})
		if tokens != (model.Tokens{}) {
			t.Error("a failed login returned tokens")
		}
		return limit, err
	}

	limit, wrong := login("ann", "nope nope nope")
	wantCode(t, wrong, apperr.CodeUnauthenticated)
	if limit.Remaining != 4 || limit.Limit != 5 {
		t.Errorf("limit on 401 = %+v, want the account bucket", limit)
	}
	for _, identifier := range []string{"nobody", "No@Example.com"} {
		limit, unknown := login(identifier, pw)
		if !reflect.DeepEqual(unknown, wrong) {
			t.Errorf("unknown account error %#v differs from wrong password %#v", unknown, wrong)
		}
		if limit.Remaining != 4 {
			t.Errorf("limit on 401 = %+v", limit)
		}
		if want := ratelimit.LoginAccountHashKey(identifier); f.limiter.keys[1] != want {
			t.Errorf("account key = %q, want %q", f.limiter.keys[1], want)
		}
	}

	denied := ratelimit.Result{Evaluated: true, Limit: 5, RetryAfter: time.Second}
	for name, key := range map[string]string{"ip": ratelimit.LoginIPKey("ip"), "account": ratelimit.LoginAccountKey(u.ID)} {
		f.limiter.results = map[string]ratelimit.Result{key: denied}
		limit, err := login("ann", pw) // the right password is limited too
		wantCode(t, err, apperr.CodeRateLimited)
		if limit != denied {
			t.Errorf("%s: limit = %+v, want the denied bucket", name, limit)
		}
		if name == "ip" && len(f.limiter.keys) != 1 {
			t.Errorf("a denied address used the account bucket: %v", f.limiter.keys)
		}
	}

	// The IP bucket is reported when it has fewer tokens, also on success.
	low := ratelimit.Result{Evaluated: true, Allowed: true, Limit: 20, Remaining: 1}
	f.limiter.results = map[string]ratelimit.Result{ratelimit.LoginIPKey("ip"): low}
	for _, password := range []string{pw, "nope nope nope"} {
		_, limit, _ := f.svc.Login(t.Context(), model.LoginInput{Identifier: "ann", Password: password, ClientIP: "ip"})
		if limit != low {
			t.Errorf("limit = %+v, want %+v", limit, low)
		}
	}
	f.limiter.results = nil

	for _, method := range []string{"UserByUsername", "InsertRefreshToken"} {
		f.store.fail[method] = errDB
		_, err := login("ann", pw)
		wantInternal(t, err)
		delete(f.store.fail, method)
	}
}

func TestRefresh(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ann@example.com", "ann")
	first, p := f.login(t, "ann")

	f.now = f.now.Add(time.Minute)
	second, err := f.svc.Refresh(t.Context(), first.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if second.RefreshToken == first.RefreshToken || len(second.RefreshToken) != 43 {
		t.Error("the refresh token wasn't rotated")
	}
	if got := f.verify(t, second.AccessToken); got.SessionID != p.SessionID || got.UserID != p.UserID {
		t.Errorf("principal = %+v, want the session of %+v", got, p)
	}
	rec := f.store.tokens[hashToken(second.RefreshToken)]
	if rec.ExpiresAt != model.TruncateTime(f.now).Add(refreshTTL) {
		t.Errorf("expiry = %v", rec.ExpiresAt)
	}

	for _, token := range []string{first.RefreshToken, second.RefreshToken, "unknown"} {
		_, err := f.svc.Refresh(t.Context(), token)
		wantCode(t, err, apperr.CodeUnauthenticated)
	}
	if !f.revoked(second.RefreshToken) {
		t.Error("reuse didn't revoke the family")
	}

	f.store.fail["RotateRefreshToken"] = errDB
	_, err = f.svc.Refresh(t.Context(), "x")
	wantInternal(t, err)

	if logs := f.logs.String(); strings.Contains(logs, first.RefreshToken) || strings.Contains(logs, hashToken(first.RefreshToken)) {
		t.Error("the log holds a token or its hash")
	}
}

func TestLogout(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ann@example.com", "ann")
	f.register(t, "bob@example.com", "bob")
	mine, p := f.login(t, "ann")
	second, sp := f.login(t, "ann")
	third, _ := f.login(t, "ann")
	foreign, _ := f.login(t, "bob")

	if err := f.svc.Logout(t.Context(), p, second.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if !f.revoked(mine.RefreshToken) || !f.revoked(second.RefreshToken) || f.revoked(third.RefreshToken) {
		t.Error("want the families of the session and of the token revoked, and no other")
	}
	if !reflect.DeepEqual(f.revoker.jtis, []string{p.JTI}) {
		t.Errorf("revoked jtis = %v", f.revoker.jtis)
	}
	if !reflect.DeepEqual(f.revoker.sessions, []string{sp.SessionID, p.SessionID}) || f.revoker.ttl != f.svc.signer.MaxAge() {
		t.Errorf("revoked sessions = %v for %v", f.revoker.sessions, f.revoker.ttl)
	}

	for _, token := range []string{foreign.RefreshToken, "unknown", ""} {
		if err := f.svc.Logout(t.Context(), p, token); err != nil {
			t.Fatal(err)
		}
	}
	if f.revoked(foreign.RefreshToken) {
		t.Error("another user's family was revoked")
	}

	saved := f.now
	f.now = f.now.Add(refreshTTL)
	if err := f.svc.Logout(t.Context(), p, third.RefreshToken); err != nil {
		t.Fatal(err)
	}
	f.now = saved
	if f.revoked(third.RefreshToken) {
		t.Error("an expired token revoked its family")
	}

	f.revoker.err = errDB
	err := f.svc.Logout(t.Context(), p, third.RefreshToken)
	wantCode(t, err, apperr.CodeUnavailable)
	if !errors.Is(err, errDB) {
		t.Errorf("error %v doesn't wrap the cause", err)
	}
	f.revoker.err = nil

	for _, method := range []string{"RevokeFamily", "RefreshTokenByHash"} {
		f.revoker.jtis = nil
		f.store.fail[method] = errDB
		wantInternal(t, f.svc.Logout(t.Context(), p, foreign.RefreshToken))
		delete(f.store.fail, method)
		if len(f.revoker.jtis) != 0 {
			t.Errorf("%s: the access token was revoked, so a retry would be refused", method)
		}
	}
}

func TestLogoutRetryRevokesOtherSession(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ann@example.com", "ann")
	_, p := f.login(t, "ann")
	other, op := f.login(t, "ann")

	f.revoker.err = errDB
	wantCode(t, f.svc.Logout(t.Context(), p, other.RefreshToken), apperr.CodeUnavailable)
	if !f.revoked(other.RefreshToken) {
		t.Fatal("want the family of the token revoked in the store")
	}
	f.revoker.err = nil

	if err := f.svc.Logout(t.Context(), p, other.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.revoker.sessions, []string{op.SessionID, p.SessionID}) {
		t.Errorf("revoked sessions = %v", f.revoker.sessions)
	}
}

func TestRefreshReuseRevokesSession(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ann@example.com", "ann")
	old, p := f.login(t, "ann")
	if _, err := f.svc.Refresh(t.Context(), old.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if len(f.revoker.sessions) != 0 {
		t.Fatalf("a rotation revoked %v", f.revoker.sessions)
	}

	_, err := f.svc.Refresh(t.Context(), old.RefreshToken)
	wantCode(t, err, apperr.CodeUnauthenticated)
	if !reflect.DeepEqual(f.revoker.sessions, []string{p.SessionID}) || f.revoker.ttl != f.svc.signer.MaxAge() {
		t.Errorf("revoked sessions = %v for %v", f.revoker.sessions, f.revoker.ttl)
	}

	// A failure is logged, and the answer stays 401.
	for _, fail := range []func(){
		func() { f.revoker.err = errDB },
		func() { f.revoker.err, f.store.fail["RefreshTokenByHash"] = nil, errDB },
	} {
		fail()
		f.logs.Reset()
		_, err = f.svc.Refresh(t.Context(), old.RefreshToken)
		wantCode(t, err, apperr.CodeUnauthenticated)
		if !strings.Contains(f.logs.String(), "level=ERROR") {
			t.Errorf("logs = %s", f.logs)
		}
	}
}

func TestMeAndUpdateMe(t *testing.T) {
	f := newFixture(t)
	u := f.register(t, "ann@example.com", "ann")
	f.register(t, "bob@example.com", "bob")

	if got, err := f.svc.Me(t.Context(), u.ID); err != nil || got.ID != u.ID {
		t.Fatalf("Me = %v, %v", got, err)
	}
	f.now = f.now.Add(time.Minute)
	email := "ÅNN@Example.com"
	got, err := f.svc.UpdateMe(t.Context(), u.ID, model.UpdateProfileInput{Email: &email})
	if err != nil {
		t.Fatal(err)
	}
	if got.Email != "ånn@example.com" || got.Username != "ann" || got.DisplayName != "ann" || got.UpdatedAt != model.TruncateTime(f.now) {
		t.Errorf("user = %q %q %q %v", got.Email, got.Username, got.DisplayName, got.UpdatedAt)
	}
	if email != "ÅNN@Example.com" {
		t.Error("UpdateMe changed the input")
	}

	taken := "BOB"
	_, err = f.svc.UpdateMe(t.Context(), u.ID, model.UpdateProfileInput{Username: &taken})
	e := wantCode(t, err, apperr.CodeConflict)
	if want := []apperr.Detail{{Field: "username", Issue: "already taken"}}; !reflect.DeepEqual(e.Details, want) {
		t.Errorf("details = %v", e.Details)
	}

	_, err = f.svc.Me(t.Context(), "gone")
	wantCode(t, err, apperr.CodeUnauthenticated)
	_, err = f.svc.UpdateMe(t.Context(), "gone", model.UpdateProfileInput{})
	wantCode(t, err, apperr.CodeUnauthenticated)

	f.store.fail["UserByID"], f.store.fail["UpdateUser"] = errDB, errDB
	_, err = f.svc.Me(t.Context(), u.ID)
	wantInternal(t, err)
	_, err = f.svc.UpdateMe(t.Context(), u.ID, model.UpdateProfileInput{})
	wantInternal(t, err)
}

func TestChangePassword(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ann@example.com", "ann")
	mine, p := f.login(t, "ann")
	other, _ := f.login(t, "ann")
	const next = "another long password"

	err := f.svc.ChangePassword(t.Context(), p, "wrong password", next)
	e := wantCode(t, err, apperr.CodeValidationFailed)
	if len(e.Details) != 1 || e.Details[0].Field != "current_password" {
		t.Errorf("details = %v", e.Details)
	}
	if f.revoked(other.RefreshToken) {
		t.Error("a wrong password revoked a session")
	}

	if err := f.svc.ChangePassword(t.Context(), p, pw, next); err != nil {
		t.Fatal(err)
	}
	if f.revoked(mine.RefreshToken) || !f.revoked(other.RefreshToken) {
		t.Error("want the current session kept and the other revoked")
	}
	_, _, err = f.svc.Login(t.Context(), model.LoginInput{Identifier: "ann", Password: pw})
	wantCode(t, err, apperr.CodeUnauthenticated)
	if _, _, err := f.svc.Login(t.Context(), model.LoginInput{Identifier: "ann", Password: next}); err != nil {
		t.Fatal(err)
	}

	err = f.svc.ChangePassword(t.Context(), authn.Principal{UserID: "gone"}, pw, next)
	wantCode(t, err, apperr.CodeUnauthenticated)
	f.store.fail["SetPasswordRevokeOthers"] = model.ErrNotFound
	wantCode(t, f.svc.ChangePassword(t.Context(), p, next, pw), apperr.CodeUnauthenticated)
	f.store.fail["SetPasswordRevokeOthers"] = errDB
	wantInternal(t, f.svc.ChangePassword(t.Context(), p, next, pw))
	f.store.fail["UserByID"] = errDB
	wantInternal(t, f.svc.ChangePassword(t.Context(), p, next, pw))
}

func TestChangePasswordRevokesOtherSessions(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ann@example.com", "ann")
	_, stale := f.login(t, "ann")
	f.now = f.now.Add(time.Hour) // the access token of stale has long expired
	_, p := f.login(t, "ann")
	other, otherP := f.login(t, "ann")
	_, loggedOut := f.login(t, "ann")
	if err := f.svc.Logout(t.Context(), loggedOut, ""); err != nil {
		t.Fatal(err)
	}
	const next = "another long password"

	f.revoker.sessions, f.revoker.calls = nil, 0
	f.revoker.onCall = func() {
		if f.store.inTx {
			t.Error("the revocation is written inside the transaction")
		}
	}

	if err := f.svc.ChangePassword(t.Context(), p, pw, next); err != nil {
		t.Fatal(err)
	}
	got := f.revoker.sessions
	for _, sid := range []string{otherP.SessionID, loggedOut.SessionID} {
		if !slices.Contains(got, sid) {
			t.Errorf("session %s isn't revoked", sid)
		}
	}
	if slices.Contains(got, p.SessionID) || slices.Contains(got, stale.SessionID) {
		t.Errorf("revoked %q, which has the current or an expired session", got)
	}
	if !f.revoked(other.RefreshToken) {
		t.Error("the other refresh token family isn't revoked")
	}
	// The lifetime of the signer and the leeway of the verifier.
	if f.revoker.ttl <= 30*time.Second {
		t.Errorf("revocation TTL = %s", f.revoker.ttl)
	}
}

func TestChangePasswordRevocationFails(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ann@example.com", "ann")
	mine, p := f.login(t, "ann")
	other, _ := f.login(t, "ann")
	const next = "another long password"
	f.revoker.err = errDB

	err := f.svc.ChangePassword(t.Context(), p, pw, next)
	e := wantCode(t, err, apperr.CodeUnavailable)
	if !errors.Is(e.Err, errDB) {
		t.Errorf("cause = %v", e.Err)
	}
	if f.revoker.calls != revokeAttempts {
		t.Errorf("tries = %d, want %d", f.revoker.calls, revokeAttempts)
	}
	if f.revoked(mine.RefreshToken) || !f.revoked(other.RefreshToken) {
		t.Error("want the current session kept and the other revoked")
	}
	if _, _, err := f.svc.Login(t.Context(), model.LoginInput{Identifier: "ann", Password: next}); err != nil {
		t.Errorf("the new password doesn't work: %v", err)
	}
	if !strings.Contains(f.logs.String(), "level=ERROR") {
		t.Error("the failure isn't logged")
	}
}

func TestChangePasswordRevocationRetries(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ann@example.com", "ann")
	_, p := f.login(t, "ann")
	_, other := f.login(t, "ann")
	f.revoker.err = errDB
	f.revoker.onCall = func() {
		if f.revoker.calls == revokeAttempts {
			f.revoker.err = nil
		}
	}

	if err := f.svc.ChangePassword(t.Context(), p, pw, "another long password"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.revoker.sessions, []string{other.SessionID}) {
		t.Errorf("revoked %q", f.revoker.sessions)
	}
}

func TestChangePasswordCancelStopsRetries(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ann@example.com", "ann")
	_, p := f.login(t, "ann")
	f.login(t, "ann")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.revoker.err = errDB
	f.revoker.onCall = cancel

	wantCode(t, f.svc.ChangePassword(ctx, p, pw, "another long password"), apperr.CodeUnavailable)
	if f.revoker.calls != 1 {
		t.Errorf("tries = %d, want 1", f.revoker.calls)
	}
}

func TestNoHashingSlot(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ann@example.com", "ann")
	_, p := f.login(t, "ann")
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()

	_, err := f.svc.Register(ctx, model.RegisterInput{Email: "b@example.com", Username: "bb", Password: pw})
	wantCode(t, err, apperr.CodeUnavailable)
	_, limit, err := f.svc.Login(ctx, model.LoginInput{Identifier: "ann", Password: pw})
	wantCode(t, err, apperr.CodeUnavailable)
	if !limit.Evaluated {
		t.Error("the rate limit result is missing")
	}
	wantCode(t, f.svc.ChangePassword(ctx, p, pw, pw), apperr.CodeUnavailable)
}

func TestUserReads(t *testing.T) {
	f := newFixture(t)
	a := f.register(t, "åsa@example.com", "Asa")
	b := f.register(t, "bob@example.com", "bob")
	ctx := t.Context()

	for name, get := range map[string]func() (model.User, error){
		"by ID":       func() (model.User, error) { return f.svc.GetUser(ctx, a.ID) },
		"by email":    func() (model.User, error) { return f.svc.LookupUser(ctx, "ÅSA@Example.com", "") },
		"by username": func() (model.User, error) { return f.svc.LookupUser(ctx, "", "ASA") },
	} {
		if got, err := get(); err != nil || got.ID != a.ID {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
	users, err := f.svc.BatchGetUsers(ctx, []string{a.ID, b.ID, a.ID, "unknown"})
	if err != nil || len(users) != 2 {
		t.Errorf("BatchGetUsers = %v, %v", users, err)
	}

	_, err = f.svc.GetUser(ctx, "unknown")
	wantCode(t, err, apperr.CodeNotFound)
	_, err = f.svc.LookupUser(ctx, "", "unknown")
	wantCode(t, err, apperr.CodeNotFound)
	_, err = f.svc.LookupUser(ctx, "unknown@example.com", "")
	wantCode(t, err, apperr.CodeNotFound)

	f.store.fail["UserByID"], f.store.fail["UserByEmail"], f.store.fail["UsersByIDs"] = errDB, errDB, errDB
	_, err = f.svc.GetUser(ctx, a.ID)
	wantInternal(t, err)
	_, err = f.svc.LookupUser(ctx, "a@example.com", "")
	wantInternal(t, err)
	_, err = f.svc.BatchGetUsers(ctx, []string{a.ID})
	wantInternal(t, err)
}

func TestJWKS(t *testing.T) {
	f := newFixture(t)
	set := f.svc.JWKS()
	if !reflect.DeepEqual(set, authn.NewJWKSet(f.pub)) {
		t.Errorf("JWKS = %+v", set)
	}
	set.Keys[0].Kid = "changed"
	if f.svc.JWKS().Keys[0].Kid == "changed" {
		t.Error("a caller can change the served keys")
	}
}
