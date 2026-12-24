package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
)

//nolint:gosec // G101 matches the name; these are column names.
const tokenColumns = "id, user_id, family_id, token_hash, expires_at, revoked_at, replaced_by, created_at"

// execer is a *sql.DB or *sql.Tx.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// InsertRefreshToken implements model.Store.
func (s *Store) InsertRefreshToken(ctx context.Context, t model.RefreshToken) error {
	if err := insertToken(ctx, s.db.Write, t); err != nil {
		return fmt.Errorf("insert refresh token: %w", err)
	}
	return nil
}

// insertToken inserts t as a token that is neither revoked nor replaced.
func insertToken(ctx context.Context, db execer, t model.RefreshToken) error {
	_, err := db.ExecContext(ctx,
		"INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, expires_at, created_at) "+
			"VALUES (?, ?, ?, ?, ?, ?)",
		t.ID, t.UserID, t.FamilyID, t.TokenHash,
		sqlitex.FormatTime(t.ExpiresAt), sqlitex.FormatTime(t.CreatedAt))
	return err
}

// RotateRefreshToken implements model.Store.
func (s *Store) RotateRefreshToken(ctx context.Context, oldHash string, next model.RefreshToken, now time.Time) (model.RefreshToken, error) {
	reused := false
	// The writer begins immediately, so no other rotation can run between the
	// read of the old token and the writes.
	err := sqlitex.WithTx(ctx, s.db.Write, func(tx *sql.Tx) error {
		old, err := scanToken(tx.QueryRowContext(ctx,
			"SELECT "+tokenColumns+" FROM refresh_tokens WHERE token_hash = ?", oldHash))
		if errors.Is(err, sql.ErrNoRows) {
			return model.ErrTokenInvalid
		}
		if err != nil {
			return err
		}
		if old.RevokedAt != nil || old.ReplacedBy != nil {
			// Returning nil commits the revocation. The caller still gets
			// ErrTokenReuse.
			reused = true
			return revokeFamily(ctx, tx, old.FamilyID, now)
		}
		if !now.Before(old.ExpiresAt) {
			return model.ErrTokenInvalid
		}
		next.UserID, next.FamilyID = old.UserID, old.FamilyID
		// next goes first, because replaced_by references it.
		if err := insertToken(ctx, tx, next); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE refresh_tokens SET replaced_by = ? WHERE id = ?", next.ID, old.ID)
		return err
	})
	if err != nil {
		return model.RefreshToken{}, fmt.Errorf("rotate refresh token: %w", err)
	}
	if reused {
		return model.RefreshToken{}, model.ErrTokenReuse
	}
	next.ExpiresAt, next.CreatedAt = model.TruncateTime(next.ExpiresAt), model.TruncateTime(next.CreatedAt)
	next.RevokedAt, next.ReplacedBy = nil, nil
	return next, nil
}

// RefreshTokenByHash implements model.Store.
func (s *Store) RefreshTokenByHash(ctx context.Context, hash string) (model.RefreshToken, error) {
	t, err := scanToken(s.db.Read.QueryRowContext(ctx,
		"SELECT "+tokenColumns+" FROM refresh_tokens WHERE token_hash = ?", hash))
	if errors.Is(err, sql.ErrNoRows) {
		return model.RefreshToken{}, model.ErrNotFound
	}
	if err != nil {
		return model.RefreshToken{}, fmt.Errorf("refresh token by hash: %w", err)
	}
	return t, nil
}

// RevokeFamily implements model.Store.
func (s *Store) RevokeFamily(ctx context.Context, familyID string, now time.Time) error {
	if err := revokeFamily(ctx, s.db.Write, familyID, now); err != nil {
		return fmt.Errorf("revoke family: %w", err)
	}
	return nil
}

func revokeFamily(ctx context.Context, db execer, familyID string, now time.Time) error {
	_, err := db.ExecContext(ctx,
		"UPDATE refresh_tokens SET revoked_at = ? WHERE family_id = ? AND revoked_at IS NULL",
		sqlitex.FormatTime(now), familyID)
	return err
}

func scanToken(row scanner) (model.RefreshToken, error) {
	var (
		t                    model.RefreshToken
		expiresAt, createdAt string
		revokedAt            sql.NullString
	)
	err := row.Scan(&t.ID, &t.UserID, &t.FamilyID, &t.TokenHash, &expiresAt, &revokedAt, &t.ReplacedBy, &createdAt)
	if err != nil {
		return model.RefreshToken{}, err
	}
	if t.ExpiresAt, err = parseTime("refresh_tokens.expires_at", expiresAt); err != nil {
		return model.RefreshToken{}, err
	}
	if t.RevokedAt, err = parseNullTime("refresh_tokens.revoked_at", revokedAt); err != nil {
		return model.RefreshToken{}, err
	}
	if t.CreatedAt, err = parseTime("refresh_tokens.created_at", createdAt); err != nil {
		return model.RefreshToken{}, err
	}
	return t, nil
}
