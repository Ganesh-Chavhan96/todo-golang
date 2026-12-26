package store_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/store"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/store/migrations"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
)

// base has a zone and nanoseconds, which the store has to drop.
var base = time.Date(2026, 3, 1, 12, 0, 0, 123456789, time.FixedZone("IST", 19800))

func newStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := sqlitex.Open(t.Context(), filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := sqlitex.Migrate(t.Context(), db.Write, migrations.FS); err != nil {
		t.Fatal(err)
	}
	return store.New(db)
}

func testUser(name string) model.User {
	return model.User{
		ID:           "id-" + name,
		Email:        name + "@example.com",
		Username:     name,
		PasswordHash: "hash-" + name,
		DisplayName:  "Display " + name,
		CreatedAt:    base,
		UpdatedAt:    base.Add(time.Second),
	}
}

// stored is u as it reads back.
func stored(u model.User) model.User {
	u.CreatedAt, u.UpdatedAt = model.TruncateTime(u.CreatedAt), model.TruncateTime(u.UpdatedAt)
	return u
}

func createUser(t *testing.T, s *store.Store, name string) model.User {
	t.Helper()
	u := testUser(name)
	if err := s.CreateUser(t.Context(), u); err != nil {
		t.Fatal(err)
	}
	return stored(u)
}

func testToken(name, userID, family string) model.RefreshToken {
	return model.RefreshToken{
		ID:        "id-" + name,
		UserID:    userID,
		FamilyID:  family,
		TokenHash: "hash-" + name,
		ExpiresAt: base.Add(time.Hour),
		CreatedAt: base,
	}
}

func insertToken(t *testing.T, s *store.Store, name, userID, family string) model.RefreshToken {
	t.Helper()
	tok := testToken(name, userID, family)
	if err := s.InsertRefreshToken(t.Context(), tok); err != nil {
		t.Fatal(err)
	}
	return tok
}

func token(t *testing.T, s *store.Store, hash string) model.RefreshToken {
	t.Helper()
	tok, err := s.RefreshTokenByHash(t.Context(), hash)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func wantRevokedAt(t *testing.T, s *store.Store, hash string, want time.Time) {
	t.Helper()
	got := token(t, s, hash).RevokedAt
	if got == nil || !reflect.DeepEqual(*got, model.TruncateTime(want)) {
		t.Errorf("%s: RevokedAt = %v, want %v", hash, got, model.TruncateTime(want))
	}
}

func wantNotRevoked(t *testing.T, s *store.Store, hash string) {
	t.Helper()
	if got := token(t, s, hash).RevokedAt; got != nil {
		t.Errorf("%s: RevokedAt = %v, want nil", hash, got)
	}
}

func wantConflict(t *testing.T, err error, field string) {
	t.Helper()
	conflict, ok := errors.AsType[model.ConflictError](err)
	if !ok || conflict.Field != field {
		t.Errorf("error = %v, want a conflict on %s", err, field)
	}
}

func TestUsers(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	want := createUser(t, s, "alice")

	lookups := []struct {
		name string
		get  func() (model.User, error)
	}{
		{"by id", func() (model.User, error) { return s.UserByID(ctx, want.ID) }},
		{"by email", func() (model.User, error) { return s.UserByEmail(ctx, "ALICE@Example.COM") }},
		{"by username", func() (model.User, error) { return s.UserByUsername(ctx, "AlIcE") }},
	}
	for _, l := range lookups {
		got, err := l.get()
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, %v", l.name, got.ID, err)
		}
	}

	missing := []func() (model.User, error){
		func() (model.User, error) { return s.UserByID(ctx, "nope") },
		func() (model.User, error) { return s.UserByEmail(ctx, "nope@example.com") },
		func() (model.User, error) { return s.UserByUsername(ctx, "nope") },
		func() (model.User, error) { return s.UpdateUser(ctx, "nope", model.UserPatch{}, base) },
	}
	for i, get := range missing {
		if _, err := get(); !errors.Is(err, model.ErrNotFound) {
			t.Errorf("missing %d: error = %v, want ErrNotFound", i, err)
		}
	}
}

func TestConflicts(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	createUser(t, s, "alice")
	bob := createUser(t, s, "bob")

	email := testUser("carol")
	email.Email = "Alice@EXAMPLE.com"
	wantConflict(t, s.CreateUser(ctx, email), "email")

	username := testUser("carol")
	username.Username = "ALICE"
	wantConflict(t, s.CreateUser(ctx, username), "username")

	takenEmail, takenName := "ALICE@example.com", "Alice"
	_, err := s.UpdateUser(ctx, bob.ID, model.UserPatch{Email: &takenEmail}, base)
	wantConflict(t, err, "email")
	_, err = s.UpdateUser(ctx, bob.ID, model.UserPatch{Username: &takenName}, base)
	wantConflict(t, err, "username")

	// A taken ID is not a conflict of the contract, and no error has the hash.
	dup := testUser("dave")
	dup.ID = bob.ID
	err = s.CreateUser(ctx, dup)
	if _, ok := errors.AsType[model.ConflictError](err); ok || err == nil {
		t.Errorf("duplicate id: error = %v, want an internal error", err)
	} else if strings.Contains(err.Error(), dup.PasswordHash) {
		t.Errorf("error has the hash: %v", err)
	}
}

func TestUpdateUser(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	want := createUser(t, s, "alice")
	email, username, display := "new@example.com", "newname", "New Name"

	steps := []struct {
		patch model.UserPatch
		apply func()
	}{
		{model.UserPatch{}, func() {}},
		{model.UserPatch{Email: &email}, func() { want.Email = email }},
		{model.UserPatch{Username: &username}, func() { want.Username = username }},
		{model.UserPatch{DisplayName: &display}, func() { want.DisplayName = display }},
	}
	for i, step := range steps {
		now := base.Add(time.Duration(i+1) * time.Minute)
		step.apply()
		want.UpdatedAt = model.TruncateTime(now)
		got, err := s.UpdateUser(ctx, want.ID, step.patch, now)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("step %d: returned %+v, %v", i, got.ID, err)
		}
		read, err := s.UserByID(ctx, want.ID)
		if err != nil || !reflect.DeepEqual(read, want) {
			t.Fatalf("step %d: read %+v, %v", i, read.ID, err)
		}
	}
}

func TestUsersByIDs(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	var ids []string
	for i := range 100 {
		ids = append(ids, createUser(t, s, fmt.Sprintf("user%03d", i)).ID)
	}

	tests := []struct {
		name string
		ids  []string
		want []string
	}{
		{"nil", nil, []string{}},
		{"empty", []string{}, []string{}},
		{"unknown", []string{"nope"}, []string{}},
		{"repeated and unknown", []string{ids[1], "nope", ids[0], ids[1]}, []string{ids[0], ids[1]}},
		{"100", ids, ids},
	}
	for _, tt := range tests {
		users, err := s.UsersByIDs(ctx, tt.ids)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if users == nil {
			t.Errorf("%s: nil slice", tt.name)
		}
		got := []string{}
		for _, u := range users {
			got = append(got, u.ID)
		}
		slices.Sort(got)
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestInsertRefreshToken(t *testing.T) {
	s := newStore(t)
	u := createUser(t, s, "alice")
	want := insertToken(t, s, "t1", u.ID, "f1")
	want.ExpiresAt, want.CreatedAt = model.TruncateTime(want.ExpiresAt), model.TruncateTime(want.CreatedAt)

	if got := token(t, s, want.TokenHash); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if _, err := s.RefreshTokenByHash(t.Context(), "nope"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func TestRotateRefreshToken(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	u := createUser(t, s, "alice")
	first := insertToken(t, s, "t1", u.ID, "f1")
	insertToken(t, s, "other", u.ID, "f2")

	// The user and family of next are ignored.
	got, err := s.RotateRefreshToken(ctx, first.TokenHash, testToken("t2", "ignored", "ignored"), base.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	want := testToken("t2", u.ID, "f1")
	want.ExpiresAt, want.CreatedAt = model.TruncateTime(want.ExpiresAt), model.TruncateTime(want.CreatedAt)
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(token(t, s, want.TokenHash), want) {
		t.Errorf("returned %+v, want %+v", got, want)
	}
	old := token(t, s, first.TokenHash)
	if old.ReplacedBy == nil || *old.ReplacedBy != want.ID || old.RevokedAt != nil {
		t.Errorf("old: ReplacedBy = %v, RevokedAt = %v", old.ReplacedBy, old.RevokedAt)
	}

	now := base.Add(2 * time.Minute)
	_, err = s.RotateRefreshToken(ctx, first.TokenHash, testToken("t3", "", ""), now)
	if !errors.Is(err, model.ErrTokenReuse) {
		t.Fatalf("reuse: error = %v, want ErrTokenReuse", err)
	}
	wantRevokedAt(t, s, first.TokenHash, now)
	wantRevokedAt(t, s, want.TokenHash, now)
	wantNotRevoked(t, s, "hash-other")
	if _, err := s.RefreshTokenByHash(ctx, "hash-t3"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("t3: error = %v, want ErrNotFound", err)
	}

	// The revoked, not replaced, token is reuse too, and keeps its RevokedAt.
	_, err = s.RotateRefreshToken(ctx, want.TokenHash, testToken("t4", "", ""), now.Add(time.Minute))
	if !errors.Is(err, model.ErrTokenReuse) {
		t.Errorf("revoked: error = %v, want ErrTokenReuse", err)
	}
	wantRevokedAt(t, s, want.TokenHash, now)
}

func TestRotateRefreshTokenReuseOfExpired(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	u := createUser(t, s, "alice")
	first := insertToken(t, s, "t1", u.ID, "f1")
	next := testToken("t2", "", "")
	next.ExpiresAt = base.Add(48 * time.Hour)
	if _, err := s.RotateRefreshToken(ctx, first.TokenHash, next, base); err != nil {
		t.Fatal(err)
	}

	now := base.Add(24 * time.Hour)
	_, err := s.RotateRefreshToken(ctx, first.TokenHash, testToken("t3", "", ""), now)
	if !errors.Is(err, model.ErrTokenReuse) {
		t.Fatalf("error = %v, want ErrTokenReuse", err)
	}
	wantRevokedAt(t, s, next.TokenHash, now)
}

func TestRotateRefreshTokenInvalid(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	u := createUser(t, s, "alice")
	first := insertToken(t, s, "t1", u.ID, "f1")
	expiry := model.TruncateTime(first.ExpiresAt)

	tests := []struct {
		name string
		hash string
		now  time.Time
	}{
		{"unknown", "nope", base},
		{"at expiry", first.TokenHash, expiry},
		{"after expiry", first.TokenHash, expiry.Add(time.Hour)},
	}
	for _, tt := range tests {
		_, err := s.RotateRefreshToken(ctx, tt.hash, testToken("t2", "", ""), tt.now)
		if !errors.Is(err, model.ErrTokenInvalid) {
			t.Errorf("%s: error = %v, want ErrTokenInvalid", tt.name, err)
		}
	}
	if got := token(t, s, first.TokenHash); got.RevokedAt != nil || got.ReplacedBy != nil {
		t.Errorf("token changed: RevokedAt = %v, ReplacedBy = %v", got.RevokedAt, got.ReplacedBy)
	}
	if _, err := s.RefreshTokenByHash(ctx, "hash-t2"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("t2: error = %v, want ErrNotFound", err)
	}
}

func TestRotateRefreshTokenConcurrent(t *testing.T) {
	const rotations = 16
	s := newStore(t)
	u := createUser(t, s, "alice")

	for i := range 20 {
		first := insertToken(t, s, fmt.Sprintf("first%d", i), u.ID, fmt.Sprintf("f%d", i))
		nexts := make([]model.RefreshToken, rotations)
		for j := range nexts {
			nexts[j] = testToken(fmt.Sprintf("next%d-%d", i, j), "", "")
		}
		errs := make([]error, len(nexts))
		start := make(chan struct{})
		var wg sync.WaitGroup
		for j, next := range nexts {
			wg.Go(func() {
				<-start
				_, errs[j] = s.RotateRefreshToken(context.Background(), first.TokenHash, next, base)
			})
		}
		close(start)
		wg.Wait()

		var winners, losers []string // token hashes of nexts
		for j, next := range nexts {
			switch err := errs[j]; {
			case err == nil:
				winners = append(winners, next.TokenHash)
			case errors.Is(err, model.ErrTokenReuse):
				losers = append(losers, next.TokenHash)
			default:
				// SQLITE_BUSY or any other error.
				t.Fatalf("rotation %d: error = %v, want nil or ErrTokenReuse", j, err)
			}
		}
		if len(winners) != 1 {
			t.Fatalf("errors = %v, want exactly one success", errs)
		}
		// The family is fully revoked, and only the winner stored its token.
		wantRevokedAt(t, s, first.TokenHash, base)
		wantRevokedAt(t, s, winners[0], base)
		for _, hash := range losers {
			if _, err := s.RefreshTokenByHash(t.Context(), hash); !errors.Is(err, model.ErrNotFound) {
				t.Errorf("%s: error = %v, want ErrNotFound", hash, err)
			}
		}
	}
}

func TestRotateRefreshTokenReuseOfRevokedExpired(t *testing.T) {
	s := newStore(t)
	u := createUser(t, s, "alice")
	first := insertToken(t, s, "t1", u.ID, "f1")
	sibling := insertToken(t, s, "t2", u.ID, "f1")
	// Revoked but not replaced. A token added to the family afterwards shows
	// that the rotation revokes the family again.
	if err := s.RevokeFamily(t.Context(), "f1", base); err != nil {
		t.Fatal(err)
	}
	late := insertToken(t, s, "t3", u.ID, "f1")

	now := model.TruncateTime(first.ExpiresAt).Add(time.Hour)
	_, err := s.RotateRefreshToken(t.Context(), first.TokenHash, testToken("t4", "", ""), now)
	if !errors.Is(err, model.ErrTokenReuse) {
		t.Fatalf("error = %v, want ErrTokenReuse", err)
	}
	// The revocation is committed, and earlier revocations are kept.
	wantRevokedAt(t, s, late.TokenHash, now)
	wantRevokedAt(t, s, first.TokenHash, base)
	wantRevokedAt(t, s, sibling.TokenHash, base)
}

func TestRotateRefreshTokenJustBeforeExpiry(t *testing.T) {
	s := newStore(t)
	u := createUser(t, s, "alice")
	first := insertToken(t, s, "t1", u.ID, "f1")

	now := model.TruncateTime(first.ExpiresAt).Add(-model.TimePrecision)
	if _, err := s.RotateRefreshToken(t.Context(), first.TokenHash, testToken("t2", "", ""), now); err != nil {
		t.Fatalf("error = %v, want nil", err)
	}
}

func TestTokenErrorsHaveNoHash(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	u := createUser(t, s, "alice")
	first := insertToken(t, s, "t1", u.ID, "f1")
	taken := insertToken(t, s, "t2", u.ID, "f2")

	dup := testToken("t3", u.ID, "f3")
	dup.TokenHash = taken.TokenHash
	insertErr := s.InsertRefreshToken(ctx, dup)
	_, rotateErr := s.RotateRefreshToken(ctx, first.TokenHash, dup, base)

	for _, err := range []error{insertErr, rotateErr} {
		if err == nil || strings.Contains(err.Error(), taken.TokenHash) || strings.Contains(err.Error(), first.TokenHash) {
			t.Errorf("error = %v, want an error without a hash", err)
		}
	}
	// The failed rotation is rolled back.
	if got := token(t, s, first.TokenHash); got.ReplacedBy != nil || got.RevokedAt != nil {
		t.Errorf("token changed: RevokedAt = %v, ReplacedBy = %v", got.RevokedAt, got.ReplacedBy)
	}
}

func TestSetPasswordRevokeOthers(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	alice, bob := createUser(t, s, "alice"), createUser(t, s, "bob")
	insertToken(t, s, "keep", alice.ID, "f-keep")
	insertToken(t, s, "drop1", alice.ID, "f1")
	insertToken(t, s, "drop2", alice.ID, "f2")
	insertToken(t, s, "bob", bob.ID, "f-bob")
	earlier := base.Add(time.Minute)
	if err := s.RevokeFamily(ctx, "f2", earlier); err != nil {
		t.Fatal(err)
	}

	now := base.Add(time.Hour)
	if err := s.SetPasswordRevokeOthers(ctx, alice.ID, "new-hash", "f-keep", now, earlier, revokeNothing); err != nil {
		t.Fatal(err)
	}
	alice.PasswordHash, alice.UpdatedAt = "new-hash", model.TruncateTime(now)
	if got, err := s.UserByID(ctx, alice.ID); err != nil || !reflect.DeepEqual(got, alice) {
		t.Errorf("alice: %+v, %v", got.UpdatedAt, err)
	}
	wantNotRevoked(t, s, "hash-keep")
	wantNotRevoked(t, s, "hash-bob")
	wantRevokedAt(t, s, "hash-drop1", now)
	wantRevokedAt(t, s, "hash-drop2", earlier)

	err := s.SetPasswordRevokeOthers(ctx, "nope", "secret-hash", "f-keep", now, earlier, revokeNothing)
	if !errors.Is(err, model.ErrNotFound) || strings.Contains(err.Error(), "secret-hash") {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func revokeNothing(context.Context, []string) error { return nil }

func TestRevokeFamily(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	u := createUser(t, s, "alice")
	insertToken(t, s, "t1", u.ID, "f1")
	insertToken(t, s, "t2", u.ID, "f2")

	for i := range 2 {
		if err := s.RevokeFamily(ctx, "f1", base.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	wantRevokedAt(t, s, "hash-t1", base)
	wantNotRevoked(t, s, "hash-t2")
	if err := s.RevokeFamily(ctx, "nope", base); err != nil {
		t.Errorf("unknown family: %v", err)
	}
}

func TestSetPasswordRevokeOthersCallback(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	alice := createUser(t, s, "alice")
	for i, family := range []string{"f-old", "f-new", "f-keep"} {
		err := s.InsertRefreshToken(ctx, model.RefreshToken{
			ID: family, UserID: alice.ID, FamilyID: family, TokenHash: family,
			CreatedAt: base.Add(time.Duration(i) * time.Hour), ExpiresAt: base.Add(24 * time.Hour),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	since, now := base.Add(time.Hour), base.Add(3*time.Hour)

	errRevoke := errors.New("revoke failed")
	err := s.SetPasswordRevokeOthers(ctx, alice.ID, "new-hash", "f-keep", now, since,
		func(context.Context, []string) error { return errRevoke })
	if !errors.Is(err, errRevoke) {
		t.Fatalf("error = %v", err)
	}
	u, err := s.UserByID(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := s.RefreshTokenByHash(ctx, "f-new")
	if err != nil {
		t.Fatal(err)
	}
	if u.PasswordHash != alice.PasswordHash || tok.RevokedAt != nil {
		t.Error("a failed revocation changed the database")
	}

	var got []string
	err = s.SetPasswordRevokeOthers(ctx, alice.ID, "new-hash", "f-keep", now, since,
		func(_ context.Context, families []string) error { got = families; return nil })
	if err != nil || len(got) != 1 || got[0] != "f-new" {
		t.Errorf("families = %q, %v; want f-new", got, err)
	}
}
