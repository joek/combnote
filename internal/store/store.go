// Package store opens the database and runs migrations and transactions.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"

	"beekeeper/internal/store/db"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store gives access to the database. Its query methods run outside a transaction.
type Store struct {
	db.Querier
	conn     *sql.DB
	migrator *goose.Provider
}

// Open opens the database in dir, creating it if needed, and applies migrations.
func Open(ctx context.Context, dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	// Transactions take the write lock at the start, so that a transaction that reads
	// first and writes later cannot fail because of another writer.
	options := url.Values{
		"_pragma": {"busy_timeout(10000)", "journal_mode(WAL)", "synchronous(NORMAL)", "foreign_keys(1)"},
		"_txlock": {"immediate"},
	}
	path := url.URL{Scheme: "file", Opaque: (&url.URL{Path: filepath.Join(dir, "beekeeper.db")}).EscapedPath()}
	conn, err := sql.Open("sqlite", path.String()+"?"+options.Encode())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		conn.Close()
		return nil, err
	}
	migrator, err := goose.NewProvider(goose.DialectSQLite3, conn, files)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("load migrations: %w", err)
	}
	if _, err := migrator.Up(ctx); err != nil {
		conn.Close()
		return nil, fmt.Errorf("apply migrations: %w", err)
	}
	return &Store{Querier: db.New(conn), conn: conn, migrator: migrator}, nil
}

func (s *Store) Close() error { return s.conn.Close() }

// Ready returns an error if the database is unreachable or not migrated.
func (s *Store) Ready(ctx context.Context) error {
	pending, err := s.migrator.HasPending(ctx)
	if err != nil {
		return err
	}
	if pending {
		return fmt.Errorf("migrations are pending")
	}
	return nil
}

// InTx runs fn in a transaction, which is rolled back if fn returns an error.
func (s *Store) InTx(ctx context.Context, fn func(db.Querier) error) error {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after a commit
	if err := fn(db.New(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// Millis and Time convert between Go times and stored times.
func Millis(t time.Time) int64 { return t.UnixMilli() }

func Time(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

func OptionalTime(ms *int64) *time.Time {
	if ms == nil {
		return nil
	}
	t := Time(*ms)
	return &t
}
