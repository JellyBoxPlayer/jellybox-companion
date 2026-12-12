package store

import (
	"context"
	"time"
)

func (s *Store) Cached(ctx context.Context, key string, maxAge time.Duration) ([]byte, bool) {
	var body []byte
	var at int64
	err := s.db.QueryRowContext(ctx, `SELECT body, fetched_at FROM http_cache WHERE key = ?`, key).Scan(&body, &at)
	if err != nil || time.Since(time.Unix(at, 0)) > maxAge {
		return nil, false
	}
	return body, true
}

func (s *Store) Cache(ctx context.Context, key string, body []byte) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO http_cache (key, body, fetched_at) VALUES (?, ?, ?) ON CONFLICT(key) DO UPDATE SET body = excluded.body, fetched_at = excluded.fetched_at`,
		key, body, time.Now().Unix())
	return err
}
