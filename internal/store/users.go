package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrUsersExist = errors.New("an account already exists")

const userColumns = `SELECT id, username, password_hash, admin, session_epoch, created_at FROM users`

type UserRow struct {
	ID           string
	Username     string
	PasswordHash string
	Admin        bool
	SessionEpoch int
	CreatedAt    time.Time
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) CreateFirstUser(ctx context.Context, u UserRow) error {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users (id, username, password_hash, admin, created_at)
		 SELECT ?, ?, ?, 1, ? WHERE NOT EXISTS (SELECT 1 FROM users)`,
		u.ID, u.Username, u.PasswordHash, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrUsersExist
	}
	return nil
}

func (s *Store) UserByName(ctx context.Context, username string) (UserRow, error) {
	return s.user(ctx, userColumns+` WHERE username = ?`, username)
}

func (s *Store) UserByID(ctx context.Context, id string) (UserRow, error) {
	return s.user(ctx, userColumns+` WHERE id = ?`, id)
}

func (s *Store) user(ctx context.Context, q string, arg any) (UserRow, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, q, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return UserRow{}, ErrNotFound
	}
	return u, err
}

func (s *Store) Users(ctx context.Context) ([]UserRow, error) {
	rows, err := s.db.QueryContext(ctx, userColumns+` ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserRow
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func scanUser(r scanner) (UserRow, error) {
	var u UserRow
	var created int64
	err := r.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Admin, &u.SessionEpoch, &created)
	u.CreatedAt = time.UnixMilli(created)
	return u, err
}

func (s *Store) SetPassword(ctx context.Context, id, hash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, session_epoch = session_epoch + 1 WHERE id = ?`, hash, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM devices WHERE user_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}
