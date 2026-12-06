package blob

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func files(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPutStoresByHashAndShares(t *testing.T) {
	s, dir := newStore(t)
	sum := sha256.Sum256([]byte("a quote"))
	want := hex.EncodeToString(sum[:])
	for range 2 {
		obj, err := s.Put(strings.NewReader("a quote"))
		if err != nil {
			t.Fatal(err)
		}
		if obj.SHA256 != want || obj.Size != 7 {
			t.Fatalf("got %+v, want %s and 7 bytes", obj, want)
		}
	}
	got := files(t, dir)
	if len(got) != 1 || got[0] != "blobs/sha256/"+want[:2]+"/"+want {
		t.Fatalf("files %v: want one object and nothing staged", got)
	}
	f, err := s.Open(want)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck
	b, _ := io.ReadAll(f)
	if string(b) != "a quote" {
		t.Fatalf("read %q", b)
	}
	if _, err := s.Open(strings.Repeat("0", 64)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing object: %v", err)
	}
	if _, err := s.Open("../../koll.db"); err == nil {
		t.Fatal("a malformed hash opened something")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("too large") }

func TestPutFailureLeavesNothing(t *testing.T) {
	s, dir := newStore(t)
	if _, err := s.Put(io.MultiReader(strings.NewReader("partial"), failingReader{})); err == nil {
		t.Fatal("want the reader's error")
	}
	if got := files(t, dir); len(got) != 0 {
		t.Fatalf("left %v", got)
	}
}

func TestSweep(t *testing.T) {
	s, dir := newStore(t)
	kept, err := s.Put(strings.NewReader("registered"))
	if err != nil {
		t.Fatal(err)
	}
	// An upload whose command never committed: the object is in place but
	// nothing registers it.
	lost, err := s.Put(strings.NewReader("crashed before commit"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tmp", "upload-123"), []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := s.Sweep(func(h string) (bool, error) { return h == kept.SHA256, nil })
	if err != nil {
		t.Fatal(err)
	}
	if res.Staged != 1 || res.Objects != 1 {
		t.Fatalf("swept %+v, want 1 staged and 1 object", res)
	}
	if !s.Exists(kept.SHA256) || s.Exists(lost.SHA256) {
		t.Fatalf("after the sweep: kept %v, lost %v", s.Exists(kept.SHA256), s.Exists(lost.SHA256))
	}
	if _, err := s.Sweep(func(string) (bool, error) { return false, errors.New("db down") }); err == nil {
		t.Fatal("a failed lookup must stop the sweep, not delete")
	}
	if !s.Exists(kept.SHA256) {
		t.Fatal("a failed lookup deleted an object")
	}
}
