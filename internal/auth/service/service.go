// Package service implements model.Service, the business logic of the auth
// service.
package service

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/password"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

const (
	refreshTokenBytes = 32

	// One message for an unknown account and a wrong password.
	loginFailed  = "invalid credentials"
	badRefresh   = "invalid or expired refresh token"
	userGone     = "user no longer exists"
	userNotFound = "user not found"

	// signingSlack covers the time between the creation of a refresh token
	// record and the signing of the access token that goes with it.
	signingSlack = time.Minute

	// The tries of the revocation write after a password change, and the wait
	// before the second one, which doubles for each later one.
	revokeAttempts = 3
	revokeBackoff  = 50 * time.Millisecond
)

// Deps is what a Service needs.
type Deps struct {
	Store     model.Store
	Signer    *authn.Signer
	PublicKey ed25519.PublicKey // the public half of the key of Signer, for JWKS
	Revoker   authn.Revoker
	Limiter   ratelimit.Allower

	LoginAcctPerMin int
	LoginIPPerMin   int
	RefreshTTL      time.Duration // at least 1 s

	Now             func() time.Time // nil means time.Now
	HashConcurrency int              // 0 means runtime.GOMAXPROCS(0)
	Logger          *slog.Logger     // nil means slog.Default()
}

// Service implements model.Service. It is safe for concurrent use.
type Service struct {
	store      model.Store
	signer     *authn.Signer
	jwks       authn.JWKSet
	revoker    authn.Revoker
	limiter    ratelimit.Allower
	acctRule   ratelimit.Rule
	ipRule     ratelimit.Rule
	refreshTTL time.Duration
	now        func() time.Time
	hasher     *password.Hasher
	dummyHash  string
	logger     *slog.Logger
}

var _ model.Service = (*Service)(nil)

// New returns a Service.
func New(d Deps) (*Service, error) {
	switch {
	case d.Store == nil:
		return nil, errors.New("new auth service: no Store")
	case d.Signer == nil:
		return nil, errors.New("new auth service: no Signer")
	case len(d.PublicKey) != ed25519.PublicKeySize:
		return nil, fmt.Errorf("new auth service: public key is %d bytes, not %d", len(d.PublicKey), ed25519.PublicKeySize)
	case d.Revoker == nil:
		return nil, errors.New("new auth service: no Revoker")
	case d.Limiter == nil:
		return nil, errors.New("new auth service: no Limiter")
	case d.LoginAcctPerMin <= 0 || d.LoginIPPerMin <= 0:
		return nil, fmt.Errorf("new auth service: login limits %d per account and %d per IP must be positive", d.LoginAcctPerMin, d.LoginIPPerMin)
	case d.RefreshTTL < time.Second:
		return nil, fmt.Errorf("new auth service: refresh TTL %s is under 1s", d.RefreshTTL)
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.HashConcurrency == 0 {
		d.HashConcurrency = runtime.GOMAXPROCS(0)
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	hasher, err := password.New(d.HashConcurrency)
	if err != nil {
		return nil, fmt.Errorf("new auth service: %w", err)
	}
	return &Service{
		store:      d.Store,
		signer:     d.Signer,
		jwks:       authn.NewJWKSet(d.PublicKey),
		revoker:    d.Revoker,
		limiter:    d.Limiter,
		acctRule:   ratelimit.Rule{Rate: d.LoginAcctPerMin, Per: time.Minute},
		ipRule:     ratelimit.Rule{Rate: d.LoginIPPerMin, Per: time.Minute},
		refreshTTL: d.RefreshTTL,
		now:        d.Now,
		hasher:     hasher,
		dummyHash:  password.DummyHash(),
		logger:     d.Logger,
	}, nil
}

// Register implements model.Service.
func (s *Service) Register(ctx context.Context, in model.RegisterInput) (model.User, error) {
	hash, err := s.hasher.Hash(ctx, in.Password)
	if err != nil {
		return model.User{}, passwordError(err)
	}
	id, err := newID()
	if err != nil {
		return model.User{}, apperr.Internal(err)
	}
	displayName := in.Username
	if in.DisplayName != nil {
		displayName = *in.DisplayName
	}
	now := s.time()
	u := model.User{
		ID:           id,
		Email:        strings.ToLower(in.Email),
		Username:     in.Username,
		PasswordHash: hash,
		DisplayName:  displayName,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.store.CreateUser(ctx, u); err != nil {
		if conflict, ok := errors.AsType[model.ConflictError](err); ok {
			return model.User{}, conflictError(conflict)
		}
		return model.User{}, internal("create user", err)
	}
	return u, nil
}

// Login implements model.Service.
func (s *Service) Login(ctx context.Context, in model.LoginInput) (model.Tokens, ratelimit.Result, error) {
	unevaluated := ratelimit.Fewest()
	identifier := in.Identifier
	lookup := s.store.UserByUsername
	if strings.Contains(identifier, "@") {
		identifier = strings.ToLower(identifier)
		lookup = s.store.UserByEmail
	}
	// The user is looked up first, because an account has one bucket whether the
	// email or the username is used.
	u, err := lookup(ctx, identifier)
	found := err == nil
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return model.Tokens{}, unevaluated, internal("look up user", err)
	}

	limit, allowed := s.allowLogin(ctx, in.ClientIP, identifier, u.ID)
	if !allowed {
		return model.Tokens{}, limit, apperr.RateLimited("too many login attempts")
	}

	hash := s.dummyHash
	if found {
		hash = u.PasswordHash
	}
	match, err := s.hasher.Verify(ctx, in.Password, hash)
	if err != nil {
		return model.Tokens{}, limit, passwordError(err)
	}
	if !found || !match {
		return model.Tokens{}, limit, apperr.Unauthenticated(loginFailed)
	}

	tokens, err := s.startSession(ctx, u.ID)
	if err != nil {
		return model.Tokens{}, limit, err
	}
	return tokens, limit, nil
}

// allowLogin takes a token from the IP bucket and then from the account bucket.
// userID is empty if the identifier matches no user. An address over its limit
// takes nothing from the account bucket, so that it can't lock the account out.
func (s *Service) allowLogin(ctx context.Context, ip, identifier, userID string) (ratelimit.Result, bool) {
	byIP := s.limiter.Allow(ctx, ratelimit.LoginIPKey(ip), s.ipRule)
	if !byIP.Allowed {
		return ratelimit.Fewest(byIP), false
	}
	key := ratelimit.LoginAccountHashKey(identifier)
	if userID != "" {
		key = ratelimit.LoginAccountKey(userID)
	}
	byAccount := s.limiter.Allow(ctx, key, s.acctRule)
	return ratelimit.Fewest(byIP, byAccount), byAccount.Allowed
}

func (s *Service) startSession(ctx context.Context, userID string) (model.Tokens, error) {
	familyID, err := newID()
	if err != nil {
		return model.Tokens{}, apperr.Internal(err)
	}
	now := s.time()
	raw, rec, err := s.newRefreshToken(now)
	if err != nil {
		return model.Tokens{}, apperr.Internal(err)
	}
	rec.UserID, rec.FamilyID = userID, familyID
	tokens, err := s.tokens(userID, familyID, raw)
	if err != nil {
		return model.Tokens{}, err
	}
	if err := s.store.InsertRefreshToken(ctx, rec); err != nil {
		return model.Tokens{}, internal("insert refresh token", err)
	}
	return tokens, nil
}

// Refresh implements model.Service.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (model.Tokens, error) {
	now := s.time()
	raw, next, err := s.newRefreshToken(now)
	if err != nil {
		return model.Tokens{}, apperr.Internal(err)
	}
	stored, err := s.store.RotateRefreshToken(ctx, hashToken(refreshToken), next, now)
	switch {
	case errors.Is(err, model.ErrTokenReuse):
		log.FromContext(ctx, s.logger).Warn("refresh token reused, its session is revoked")
		s.revokeReusedSession(ctx, refreshToken)
		return model.Tokens{}, apperr.Unauthenticated(badRefresh)
	case errors.Is(err, model.ErrTokenInvalid):
		return model.Tokens{}, apperr.Unauthenticated(badRefresh)
	case err != nil:
		return model.Tokens{}, internal("rotate refresh token", err)
	}
	return s.tokens(stored.UserID, stored.FamilyID, raw)
}

// revokeReusedSession rejects the access tokens of the family of a reused
// refresh token. It fails open: the request is refused either way and the
// family is already revoked in the store, so a failure is only logged, and the
// access tokens of the session then live until they expire.
func (s *Service) revokeReusedSession(ctx context.Context, refreshToken string) {
	// A client that hangs up must not stop the revocation.
	ctx = context.WithoutCancel(ctx)
	rec, err := s.store.RefreshTokenByHash(ctx, hashToken(refreshToken))
	if err == nil {
		err = s.revoker.RevokeSessions(ctx, []string{rec.FamilyID}, s.signer.MaxAge())
	}
	if err != nil {
		log.FromContext(ctx, s.logger).Error("revoke access tokens of a reused session", "error", err.Error())
	}
}

// Logout implements model.Service.
func (s *Service) Logout(ctx context.Context, p authn.Principal, refreshToken string) error {
	now := s.time()
	if err := s.store.RevokeFamily(ctx, p.SessionID, now); err != nil {
		return internal("revoke session", err)
	}
	var other string
	if refreshToken != "" {
		var err error
		if other, err = s.revokeOwnFamily(ctx, p, refreshToken, now); err != nil {
			return err
		}
	}
	// Last, so that the access token still works for a retry until all is done.
	// The other session goes first, then the current one, each in its own call:
	// a failure never leaves the current one revoked with the other one not.
	var err error
	if other != "" {
		err = s.revoker.RevokeSessions(ctx, []string{other}, s.signer.MaxAge())
	}
	if err == nil {
		err = s.revoker.RevokeSessions(ctx, []string{p.SessionID}, s.signer.MaxAge())
	}
	if err == nil {
		err = s.revoker.Revoke(ctx, p.JTI, p.ExpiresAt)
	}
	if err != nil {
		e := apperr.Unavailable("try again later")
		e.Err = err
		return e
	}
	return nil
}

// revokeOwnFamily revokes the family of refreshToken if it is an unexpired token
// of the user of p, of another session than p's, and returns its ID. The ID is
// returned for an already revoked family too, so that a retry of a logout still
// revokes its access tokens. Any other token is ignored and returns "".
func (s *Service) revokeOwnFamily(ctx context.Context, p authn.Principal, refreshToken string, now time.Time) (string, error) {
	rec, err := s.store.RefreshTokenByHash(ctx, hashToken(refreshToken))
	if errors.Is(err, model.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", internal("look up refresh token", err)
	}
	if rec.UserID != p.UserID || rec.FamilyID == p.SessionID || !now.Before(rec.ExpiresAt) {
		return "", nil
	}
	if err := s.store.RevokeFamily(ctx, rec.FamilyID, now); err != nil {
		return "", internal("revoke session of refresh token", err)
	}
	return rec.FamilyID, nil
}

// Me implements model.Service.
func (s *Service) Me(ctx context.Context, userID string) (model.User, error) {
	u, err := s.store.UserByID(ctx, userID)
	if err != nil {
		return model.User{}, ownUserError("get user", err)
	}
	return u, nil
}

// UpdateMe implements model.Service.
func (s *Service) UpdateMe(ctx context.Context, userID string, in model.UpdateProfileInput) (model.User, error) {
	patch := model.UserPatch(in)
	if in.Email != nil {
		email := strings.ToLower(*in.Email)
		patch.Email = &email
	}
	u, err := s.store.UpdateUser(ctx, userID, patch, s.time())
	if err != nil {
		if conflict, ok := errors.AsType[model.ConflictError](err); ok {
			return model.User{}, conflictError(conflict)
		}
		return model.User{}, ownUserError("update user", err)
	}
	return u, nil
}

// ChangePassword implements model.Service.
func (s *Service) ChangePassword(ctx context.Context, p authn.Principal, current, next string) error {
	u, err := s.store.UserByID(ctx, p.UserID)
	if err != nil {
		return ownUserError("get user", err)
	}
	match, err := s.hasher.Verify(ctx, current, u.PasswordHash)
	if err != nil {
		return passwordError(err)
	}
	if !match {
		return apperr.ValidationFailed("current password is wrong",
			apperr.Detail{Field: "current_password", Issue: "is wrong"})
	}
	hash, err := s.hasher.Hash(ctx, next)
	if err != nil {
		return passwordError(err)
	}
	now := s.time()
	// An older family has no access token that is still accepted.
	since := now.Add(-s.signer.MaxAge() - signingSlack)
	// The callback runs inside the write transaction, which every other write
	// waits for, so it only takes note of the sessions.
	var sessions []string
	err = s.store.SetPasswordRevokeOthers(ctx, p.UserID, hash, p.SessionID, now, since,
		func(_ context.Context, familyIDs []string) error {
			sessions = familyIDs
			return nil
		})
	if err != nil {
		return ownUserError("set password", err)
	}
	if len(sessions) == 0 {
		return nil
	}
	// The password and the revoked families stay committed if this fails. The
	// access tokens of those sessions then live until they expire.
	if err := s.revokeChangedSessions(ctx, sessions); err != nil {
		log.FromContext(ctx, s.logger).Error("revoke access tokens after a password change", "error", err.Error())
		e := apperr.Unavailable("try again later")
		e.Err = err
		return e
	}
	return nil
}

// revokeChangedSessions writes the revocation of the sessions, trying up to
// revokeAttempts times. The password is already committed, so a client that
// hangs up doesn't stop the first try. It does stop the retries.
func (s *Service) revokeChangedSessions(ctx context.Context, sessionIDs []string) error {
	err := s.revoker.RevokeSessions(context.WithoutCancel(ctx), sessionIDs, s.signer.MaxAge())
	wait := revokeBackoff
	for attempt := 1; err != nil && attempt < revokeAttempts; attempt++ {
		select {
		case <-ctx.Done():
			return errors.Join(err, ctx.Err())
		case <-time.After(wait):
		}
		wait *= 2
		err = s.revoker.RevokeSessions(ctx, sessionIDs, s.signer.MaxAge())
	}
	return err
}

// JWKS implements model.Service.
func (s *Service) JWKS() authn.JWKSet {
	return authn.JWKSet{Keys: append([]authn.JWK(nil), s.jwks.Keys...)}
}

// GetUser implements model.Service.
func (s *Service) GetUser(ctx context.Context, id string) (model.User, error) {
	u, err := s.store.UserByID(ctx, id)
	if err != nil {
		return model.User{}, otherUserError("get user", err)
	}
	return u, nil
}

// LookupUser implements model.Service.
func (s *Service) LookupUser(ctx context.Context, email, username string) (model.User, error) {
	lookup, value := s.store.UserByUsername, username
	if email != "" {
		lookup, value = s.store.UserByEmail, strings.ToLower(email)
	}
	u, err := lookup(ctx, value)
	if err != nil {
		return model.User{}, otherUserError("look up user", err)
	}
	return u, nil
}

// BatchGetUsers implements model.Service.
func (s *Service) BatchGetUsers(ctx context.Context, ids []string) ([]model.User, error) {
	seen := make(map[string]bool, len(ids))
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	users, err := s.store.UsersByIDs(ctx, unique)
	if err != nil {
		return nil, internal("get users", err)
	}
	return users, nil
}

// time is now as the Store keeps it.
func (s *Service) time() time.Time { return model.TruncateTime(s.now()) }

// newRefreshToken returns a token and its record, without a user or family.
func (s *Service) newRefreshToken(now time.Time) (string, model.RefreshToken, error) {
	b := make([]byte, refreshTokenBytes)
	_, _ = rand.Read(b) // never fails
	raw := base64.RawURLEncoding.EncodeToString(b)
	id, err := newID()
	if err != nil {
		return "", model.RefreshToken{}, err
	}
	return raw, model.RefreshToken{
		ID:        id,
		TokenHash: hashToken(raw),
		ExpiresAt: model.TruncateTime(now.Add(s.refreshTTL)),
		CreatedAt: now,
	}, nil
}

// tokens signs an access token for the session and pairs it with refreshToken.
func (s *Service) tokens(userID, familyID, refreshToken string) (model.Tokens, error) {
	signed, err := s.signer.Sign(userID, familyID)
	if err != nil {
		return model.Tokens{}, apperr.Internal(err)
	}
	// The expiry is in whole seconds, so count from the start of this one.
	expiresIn := signed.ExpiresAt.Sub(s.now().Truncate(time.Second))
	return model.Tokens{
		AccessToken:      signed.Token,
		TokenType:        "Bearer",
		ExpiresIn:        int(expiresIn / time.Second),
		RefreshToken:     refreshToken,
		RefreshExpiresIn: int(s.refreshTTL / time.Second),
	}, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newID() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("new ID: %w", err)
	}
	return id.String(), nil
}

// internal wraps the cause for the logs. Clients see a generic message.
func internal(op string, err error) *apperr.Error {
	return apperr.Internal(fmt.Errorf("%s: %w", op, err))
}

func passwordError(err error) *apperr.Error {
	if errors.Is(err, password.ErrBusy) {
		e := apperr.Unavailable("try again later")
		e.Err = err
		return e
	}
	return internal("password", err)
}

func conflictError(c model.ConflictError) *apperr.Error {
	e := apperr.Conflict(c.Error())
	e.Details = []apperr.Detail{{Field: c.Field, Issue: "already taken"}}
	return e
}

// ownUserError maps a failure on the signed-in user.
func ownUserError(op string, err error) *apperr.Error {
	if errors.Is(err, model.ErrNotFound) {
		return apperr.Unauthenticated(userGone)
	}
	return internal(op, err)
}

// otherUserError maps a failure to find a requested user.
func otherUserError(op string, err error) *apperr.Error {
	if errors.Is(err, model.ErrNotFound) {
		return apperr.NotFound(userNotFound)
	}
	return internal(op, err)
}
