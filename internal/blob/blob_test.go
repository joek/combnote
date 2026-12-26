package blob

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestFiles(t *testing.T) {
	dir, ctx := filepath.Join(t.TempDir(), "blobs"), t.Context()
	f, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"first", "second"} {
		if err := f.Put(ctx, "a/b", []byte(content)); err != nil {
			t.Fatal(err)
		}
		r, err := f.Open(ctx, "a/b")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := io.ReadAll(r); string(got) != content {
			t.Errorf("got %q, want %q", got, content)
		}
		r.Close()
	}
	if err := f.Put(ctx, "../outside", nil); err == nil {
		t.Error("wrote outside of the directory")
	}
	for range 2 {
		if err := f.Delete(ctx, "a/b"); err != nil {
			t.Error(err)
		}
	}
	if r, err := f.Open(ctx, "a/b"); !errors.Is(err, fs.ErrNotExist) || r != nil {
		t.Errorf("got %v, %v", r, err)
	}

	// Unfinished files disappear at the next start, others stay.
	if err := errors.Join(f.Put(ctx, "a/c", nil), os.WriteFile(filepath.Join(dir, temporary, "x"), nil, 0o600), f.Close()); err != nil {
		t.Fatal(err)
	}
	if f, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := os.Stat(filepath.Join(dir, temporary, "x")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("unfinished file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a", "c")); err != nil {
		t.Error(err)
	}
}
