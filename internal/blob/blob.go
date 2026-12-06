// Package blob is the content-addressed store for uploaded files: immutable
// objects under blobs/sha256/<first two hex digits>/<hash> in the data
// directory, staged in tmp/ while they are written.
//
// It knows nothing of the database. Which objects are referenced is the
// caller's to say: Sweep deletes only what the caller says is unregistered,
// and Put never deletes an object, so a referenced object always survives.
// It imports nothing from Koll, so a later object-storage backend can stand
// in for it behind the same two calls.
package blob

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// Store is a blob store rooted in a data directory.
type Store struct {
	objects string // <data-dir>/blobs/sha256
	tmp     string // <data-dir>/tmp
}

// Object is a stored object.
type Object struct {
	SHA256 string // lowercase hex
	Size   int64
}

// New opens the blob store of a data directory, creating its directories
// if missing, readable by the server's user only.
func New(dataDir string) (*Store, error) {
	s := &Store{objects: filepath.Join(dataDir, "blobs", "sha256"), tmp: filepath.Join(dataDir, "tmp")}
	for _, d := range []string{s.objects, s.tmp} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, fmt.Errorf("blob store: %w", err)
		}
	}
	return s, nil
}

var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ValidHash reports whether h is a hash Open accepts.
func ValidHash(h string) bool { return hashPattern.MatchString(h) }

func (s *Store) path(hash string) string {
	return filepath.Join(s.objects, hash[:2], hash)
}

// Put stores what r yields and answers its hash and size. The bytes are
// hashed while they are written to tmp/, then the file is moved into place;
// if the object already exists the staged copy is discarded instead, so
// identical uploads share one object. An error from r (such as a size
// limit) is returned as it is, wrapped, and leaves nothing behind.
//
// The object is on disk before Put returns, and registering it is the
// caller's next step: a crash in between leaves a file no row references,
// which the next Sweep removes, never a row without its file.
func (s *Store) Put(r io.Reader) (Object, error) {
	f, err := os.CreateTemp(s.tmp, "upload-*")
	if err != nil {
		return Object{}, fmt.Errorf("stage upload: %w", err)
	}
	staged := f.Name()
	keep := false
	defer func() {
		if !keep {
			_ = f.Close()
			_ = os.Remove(staged)
		}
	}()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), r)
	if err != nil {
		return Object{}, fmt.Errorf("stage upload: %w", err)
	}
	// Synced before the rename, so a crash never leaves a short file
	// under a name that claims its full content.
	if err := f.Sync(); err != nil {
		return Object{}, fmt.Errorf("stage upload: %w", err)
	}
	if err := f.Close(); err != nil {
		return Object{}, fmt.Errorf("stage upload: %w", err)
	}
	obj := Object{SHA256: hex.EncodeToString(h.Sum(nil)), Size: n}
	dst := s.path(obj.SHA256)
	if _, err := os.Stat(dst); err == nil {
		return obj, nil // the deferred cleanup discards the staged copy
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return Object{}, fmt.Errorf("store object: %w", err)
	}
	if err := os.Rename(staged, dst); err != nil {
		return Object{}, fmt.Errorf("store object: %w", err)
	}
	keep = true
	syncDir(filepath.Dir(dst))
	return obj, nil
}

// syncDir makes a rename into dir durable. Not every platform can sync a
// directory, and the object is already whole either way, so a failure is
// ignored.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}

// ErrNotFound is what Open answers for an object that is not stored.
var ErrNotFound = errors.New("blob: no such object")

// Open opens a stored object for reading.
func (s *Store) Open(hash string) (*os.File, error) {
	if !ValidHash(hash) {
		return nil, fmt.Errorf("blob: malformed hash %q", hash)
	}
	f, err := os.Open(s.path(hash))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return f, err
}

// Exists reports whether an object is stored.
func (s *Store) Exists(hash string) bool {
	if !ValidHash(hash) {
		return false
	}
	_, err := os.Stat(s.path(hash))
	return err == nil
}

// SweepResult says what Sweep removed.
type SweepResult struct {
	Staged  int // files left in tmp/
	Objects int // objects nothing registers
}

// Sweep empties tmp/ and deletes every file under the object directory that
// registered says is not registered: uploads a crash or a refused command
// left behind. It must run while nothing uploads, since an upload's object
// is unregistered until its command commits; the server runs it before it
// accepts requests.
func (s *Store) Sweep(registered func(hash string) (bool, error)) (SweepResult, error) {
	var res SweepResult
	staged, err := os.ReadDir(s.tmp)
	if err != nil {
		return res, fmt.Errorf("sweep tmp: %w", err)
	}
	for _, e := range staged {
		if err := os.RemoveAll(filepath.Join(s.tmp, e.Name())); err != nil {
			return res, fmt.Errorf("sweep tmp: %w", err)
		}
		res.Staged++
	}
	err = filepath.WalkDir(s.objects, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		ok, err := registered(d.Name())
		if err != nil || ok {
			return err
		}
		if err := os.Remove(p); err != nil {
			return err
		}
		res.Objects++
		return nil
	})
	if err != nil {
		return res, fmt.Errorf("sweep objects: %w", err)
	}
	return res, nil
}
