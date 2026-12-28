package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
)

const userColumns = "id, email, username, password_hash, display_name, created_at, updated_at"

// CreateUser implements model.Store.
func (s *Store) CreateUser(ctx context.Context, u model.User) error {
	_, err := s.db.Write.ExecContext(ctx,
		"INSERT INTO users ("+userColumns+") VALUES (?, ?, ?, ?, ?, ?, ?)",
		u.ID, u.Email, u.Username, u.PasswordHash, u.DisplayName,
		sqlitex.FormatTime(u.CreatedAt), sqlitex.FormatTime(u.UpdatedAt))
	if err != nil {
		return fmt.Errorf("create user: %w", conflict(err))
	}
	return nil
}

// UserByID implements model.Store.
func (s *Store) UserByID(ctx context.Context, id string) (model.User, error) {
	return s.user(ctx, "user by id", "SELECT "+userColumns+" FROM users WHERE id = ?", id)
}

// UserByEmail implements model.Store. The column is NOCASE.
func (s *Store) UserByEmail(ctx context.Context, email string) (model.User, error) {
	return s.user(ctx, "user by email", "SELECT "+userColumns+" FROM users WHERE email = ?", email)
}

// UserByUsername implements model.Store. The column is NOCASE.
func (s *Store) UserByUsername(ctx context.Context, username string) (model.User, error) {
	return s.user(ctx, "user by username", "SELECT "+userColumns+" FROM users WHERE username = ?", username)
}

// user returns the one user that query selects, or model.ErrNotFound.
func (s *Store) user(ctx context.Context, op, query, arg string) (model.User, error) {
	u, err := scanUser(s.db.Read.QueryRowContext(ctx, query, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, model.ErrNotFound
	}
	if err != nil {
		return model.User{}, fmt.Errorf("%s: %w", op, err)
	}
	return u, nil
}

// UsersByIDs implements model.Store.
func (s *Store) UsersByIDs(ctx context.Context, ids []string) (users []model.User, err error) {
	users = []model.User{}
	if len(ids) == 0 {
		return users, nil
	}
	// The IDs are bound as one JSON array, so the query text is fixed. IN treats
	// them as a set, so a repeated ID returns one user.
	list, err := json.Marshal(ids)
	if err != nil {
		return nil, fmt.Errorf("users by ids: %w", err)
	}
	rows, err := s.db.Read.QueryContext(ctx,
		"SELECT "+userColumns+" FROM users WHERE id IN (SELECT value FROM json_each(?))", string(list))
	if err != nil {
		return nil, fmt.Errorf("users by ids: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("users by ids: %w", closeErr))
		}
	}()
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("users by ids: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("users by ids: %w", err)
	}
	return users, nil
}

// UpdateUser implements model.Store.
func (s *Store) UpdateUser(ctx context.Context, id string, p model.UserPatch, now time.Time) (model.User, error) {
	var u model.User
	// The transaction makes sure that a failed commit is reported: a statement
	// with RETURNING on its own could lose that error.
	err := sqlitex.WithTx(ctx, s.db.Write, func(tx *sql.Tx) error {
		var err error
		// A nil field of p binds NULL, which keeps the column.
		u, err = scanUser(tx.QueryRowContext(ctx,
			"UPDATE users SET email = COALESCE(?, email), username = COALESCE(?, username), "+
				"display_name = COALESCE(?, display_name), updated_at = ? WHERE id = ? RETURNING "+userColumns,
			p.Email, p.Username, p.DisplayName, sqlitex.FormatTime(now), id))
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, model.ErrNotFound
	}
	if err != nil {
		return model.User{}, fmt.Errorf("update user: %w", conflict(err))
	}
	return u, nil
}

// SetPasswordRevokeOthers implements model.Store.
func (s *Store) SetPasswordRevokeOthers(ctx context.Context, userID, hash, keepFamily string, now, issuedSince time.Time,
	revoke func(ctx context.Context, familyIDs []string) error,
) error {
	at := sqlitex.FormatTime(now)
	err := sqlitex.WithTx(ctx, s.db.Write, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			"UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?", hash, at, userID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return model.ErrNotFound
		}
		_, err = tx.ExecContext(ctx,
			"UPDATE refresh_tokens SET revoked_at = ? WHERE user_id = ? AND family_id <> ? AND revoked_at IS NULL",
			at, userID, keepFamily)
		if err != nil {
			return err
		}
		families, err := familiesSince(ctx, tx, userID, keepFamily, issuedSince)
		if err != nil || len(families) == 0 {
			return err
		}
		// The service only takes note of the families here, and revokes them in
		// Valkey after the commit, so that no write waits on the network. An
		// error from revoke rolls the change back.
		return revoke(ctx, families)
	})
	if err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	return nil
}

// familiesSince returns the families of the user, other than keepFamily, that
// got a token at or after since.
func familiesSince(ctx context.Context, tx *sql.Tx, userID, keepFamily string, since time.Time) (_ []string, err error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT DISTINCT family_id FROM refresh_tokens WHERE user_id = ? AND family_id <> ? AND created_at >= ?",
		userID, keepFamily, sqlitex.FormatTime(since))
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	var families []string
	for rows.Next() {
		var family string
		if err := rows.Scan(&family); err != nil {
			return nil, err
		}
		families = append(families, family)
	}
	return families, rows.Err()
}

func scanUser(row scanner) (model.User, error) {
	var (
		u                    model.User
		createdAt, updatedAt string
	)
	err := row.Scan(&u.ID, &u.Email, &u.Username, &u.PasswordHash, &u.DisplayName, &createdAt, &updatedAt)
	if err != nil {
		return model.User{}, err
	}
	if u.CreatedAt, err = parseTime("users.created_at", createdAt); err != nil {
		return model.User{}, err
	}
	if u.UpdatedAt, err = parseTime("users.updated_at", updatedAt); err != nil {
		return model.User{}, err
	}
	return u, nil
}
