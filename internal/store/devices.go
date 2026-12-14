package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type DeviceRow struct {
	ID        string
	UserID    string
	Name      string
	TokenHash string
	CreatedAt time.Time
	LastSeen  time.Time
}

const deviceColumns = `SELECT id, user_id, name, token_hash, created_at, last_seen FROM devices`

func (s *Store) AddDevice(ctx context.Context, d DeviceRow) error {
	now := time.Now().UnixMilli()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO devices (id, user_id, name, token_hash, created_at, last_seen) VALUES (?, ?, ?, ?, ?, ?)`,
		d.ID, d.UserID, d.Name, d.TokenHash, now, now)
	return err
}

func (s *Store) DeviceByToken(ctx context.Context, hash string) (DeviceRow, error) {
	d, err := scanDevice(s.db.QueryRowContext(ctx, deviceColumns+` WHERE token_hash = ?`, hash))
	if errors.Is(err, sql.ErrNoRows) {
		return DeviceRow{}, ErrNotFound
	}
	return d, err
}

func (s *Store) Devices(ctx context.Context, userID string) ([]DeviceRow, error) {
	rows, err := s.db.QueryContext(ctx, deviceColumns+` WHERE user_id = ? ORDER BY created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeviceRow
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) TouchDevice(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE devices SET last_seen = ? WHERE id = ?`, time.Now().UnixMilli(), id)
	return err
}

func (s *Store) DeleteDevice(ctx context.Context, userID, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM devices WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func scanDevice(r scanner) (DeviceRow, error) {
	var d DeviceRow
	var created, seen int64
	err := r.Scan(&d.ID, &d.UserID, &d.Name, &d.TokenHash, &created, &seen)
	d.CreatedAt = time.UnixMilli(created)
	d.LastSeen = time.UnixMilli(seen)
	return d, err
}
