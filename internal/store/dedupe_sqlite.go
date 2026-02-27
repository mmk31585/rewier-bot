package store

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

type DedupeStore struct {
	db *sql.DB
}

func NewDedupeStore(dataDir string) (*DedupeStore, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}

	dbPath := filepath.Join(dataDir, "dedupe.sqlite")
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetConnMaxLifetime(30 * time.Minute)

	s := &DedupeStore{db: db}
	if err := s.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *DedupeStore) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `PRAGMA busy_timeout = 5000;`); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `PRAGMA journal_mode = WAL;`); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS mr_dedupe (
  key TEXT PRIMARY KEY,
  last_sha TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);
`)
	return err
}

func (s *DedupeStore) Close() error {
	return s.db.Close()
}

// SeenAndUpdate returns true if the same SHA was already processed for key.
func (s *DedupeStore) SeenAndUpdate(ctx context.Context, key, sha string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var existing string
	err = tx.QueryRowContext(ctx, `SELECT last_sha FROM mr_dedupe WHERE key=?`, key).Scan(&existing)
	if err == nil && existing == sha {
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	}
	if err != nil && err != sql.ErrNoRows {
		return false, err
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO mr_dedupe(key, last_sha, updated_at)
VALUES(?, ?, ?)
ON CONFLICT(key) DO UPDATE SET last_sha=excluded.last_sha, updated_at=excluded.updated_at
`, key, sha, time.Now().Unix())
	if err != nil {
		return false, err
	}

	if err := tx.Commit(); err != nil {
		return false, err
	}
	return false, nil
}
