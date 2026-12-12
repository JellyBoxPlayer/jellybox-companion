-- +goose Up
CREATE TABLE http_cache (
    key TEXT PRIMARY KEY,
    body BLOB NOT NULL,
    fetched_at INTEGER NOT NULL
);

-- +goose Down
DROP TABLE http_cache;
