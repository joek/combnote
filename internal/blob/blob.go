// Package blob stores files, such as photos, outside the database.
package blob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Store keeps files under keys such as "tenant/photo".
type Store interface {
	// Put stores a file completely or not at all, replacing an earlier one.
	Put(ctx context.Context, key string, data []byte) error
	// Open returns an error matching fs.ErrNotExist if there is no such file.
	Open(ctx context.Context, key string) (io.ReadSeekCloser, error)
	// Delete succeeds if there is no such file.
	Delete(ctx context.Context, key string) error
}

const temporary = ".tmp"

// Files is a Store in a directory. Only one server may use the directory.
type Files struct{ root *os.Root }

// Open opens the store in dir, creating it if needed, and removes unfinished files
// that an earlier run left behind.
func Open(dir string) (*Files, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create photo directory: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open photo directory: %w", err)
	}
	if err := errors.Join(root.RemoveAll(temporary), root.Mkdir(temporary, 0o700)); err != nil {
		root.Close()
		return nil, fmt.Errorf("prepare photo directory: %w", err)
	}
	return &Files{root}, nil
}

func (f *Files) Close() error { return f.root.Close() }

func (f *Files) Put(_ context.Context, key string, data []byte) error {
	path := filepath.FromSlash(key)
	unfinished := filepath.Join(temporary, filepath.Base(path))
	if err := f.write(unfinished, data); err != nil {
		return errors.Join(err, f.root.Remove(unfinished))
	}
	dir := filepath.Dir(path)
	if err := f.root.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := f.root.Rename(unfinished, path); err != nil {
		return err
	}
	// Without this, the new name could be lost in a power failure.
	return errors.Join(f.sync(dir), f.sync("."))
}

func (f *Files) write(path string, data []byte) error {
	file, err := f.root.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}

func (f *Files) sync(dir string) error {
	d, err := f.root.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

func (f *Files) Open(_ context.Context, key string) (io.ReadSeekCloser, error) {
	file, err := f.root.Open(filepath.FromSlash(key))
	if err != nil {
		return nil, err // not file, which would be a non-nil interface
	}
	return file, nil
}

func (f *Files) Delete(_ context.Context, key string) error {
	if err := f.root.Remove(filepath.FromSlash(key)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
