// Package store opens the database and runs migrations and transactions.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"

	"github.com/joek/combnote/internal/store/db"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store gives access to the database. Its query methods run outside a transaction.
type Store struct {
	db.Querier
	conn     *sql.DB
	reader   *sql.DB // connections that cannot write
	migrator *goose.Provider
}

// Open opens the database in dir, creating it if needed, and applies migrations.
func Open(ctx context.Context, dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	path := filepath.Join(dir, "combnote.db")
	// Writing transactions take the lock at the start, so that a transaction that reads
	// first and writes later cannot fail because of another writer.
	conn, err := connect(path, url.Values{"_txlock": {"immediate"}})
	if err != nil {
		return nil, err
	}
	reader, err := connect(path, url.Values{"_pragma": {"query_only(1)"}})
	if err != nil {
		conn.Close()
		return nil, err
	}
	s := &Store{Querier: db.New(conn), conn: conn, reader: reader}
	if err := s.migrate(ctx); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func connect(path string, options url.Values) (*sql.DB, error) {
	options["_pragma"] = append([]string{"busy_timeout(10000)", "journal_mode(WAL)", "synchronous(NORMAL)", "foreign_keys(1)"}, options["_pragma"]...)
	address := url.URL{Scheme: "file", Opaque: (&url.URL{Path: path}).EscapedPath()}
	conn, err := sql.Open("sqlite", address.String()+"?"+options.Encode())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	return conn, nil
}

func (s *Store) migrate(ctx context.Context) error {
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	s.migrator, err = goose.NewProvider(goose.DialectSQLite3, s.conn, files)
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	if _, err := s.migrator.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

func (s *Store) Close() error { return errors.Join(s.reader.Close(), s.conn.Close()) }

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
	return inTx(ctx, s.conn, fn)
}

// InReadTx runs fn on a consistent snapshot. It never waits for writers, and fn cannot write.
func (s *Store) InReadTx(ctx context.Context, fn func(db.Querier) error) error {
	return inTx(ctx, s.reader, fn)
}

func inTx(ctx context.Context, conn *sql.DB, fn func(db.Querier) error) error {
	tx, err := conn.BeginTx(ctx, nil)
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

func OptionalMillis(t *time.Time) *int64 {
	if t == nil {
		return nil
	}
	ms := Millis(*t)
	return &ms
}

func OptionalTime(ms *int64) *time.Time {
	if ms == nil {
		return nil
	}
	t := Time(*ms)
	return &t
}
