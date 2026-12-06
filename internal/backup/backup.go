// Package backup writes Koll's backup archive: a zip holding a manifest, a
// snapshot of the database and every uploaded file the snapshot registers,
// laid out as a data directory. Restoring is unpacking it into an empty data
// directory; the archive is also the export format, readable without Koll.
package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/boivie/koll/internal/blob"
	"github.com/boivie/koll/internal/store"
)

// Format names the archive layout in its manifest, and FormatVersion counts
// incompatible changes to it.
const (
	Format        = "koll-backup"
	FormatVersion = 1
)

// Names inside the archive. The database and the files sit where a data
// directory keeps them, so unpacking the archive makes one.
const (
	ManifestName = "koll-backup.json"
	DatabaseName = "koll.db"
)

// Manifest says what an archive holds and what wrote it.
type Manifest struct {
	Format        string    `json:"format"`
	FormatVersion int       `json:"format_version"`
	KollVersion   string    `json:"koll_version"`
	SchemaVersion int       `json:"schema_version"`
	CreatedAt     time.Time `json:"created_at"`
	Database      string    `json:"database"`
	Files         int       `json:"files"`
	FileBytes     int64     `json:"file_bytes"`
}

// Archive is a snapshot taken and waiting to be written. Close removes the
// snapshot.
type Archive struct {
	manifest Manifest
	dir      string // holds the snapshot
	blobs    *blob.Store
	files    []store.SnapshotBlob
}

// Take snapshots the database into a directory it makes under scratchDir and
// reads which files the snapshot registers. The snapshot comes first: a file
// is on disk before its row commits, so every file it names can be copied
// afterwards, while the server keeps running. Taking it before any byte of
// the archive is written lets a caller still answer an error properly.
func Take(ctx context.Context, st *store.Store, blobs *blob.Store, scratchDir, kollVersion string, now time.Time) (*Archive, error) {
	if err := os.MkdirAll(scratchDir, 0o700); err != nil {
		return nil, fmt.Errorf("backup: %w", err)
	}
	dir, err := os.MkdirTemp(scratchDir, ".archive-")
	if err != nil {
		return nil, fmt.Errorf("backup: %w", err)
	}
	a := &Archive{dir: dir, blobs: blobs}
	if err := st.Snapshot(ctx, a.snapshot()); err != nil {
		_ = a.Close()
		return nil, fmt.Errorf("backup: snapshot the database: %w", err)
	}
	info, err := store.InspectSnapshot(ctx, a.snapshot())
	if err != nil {
		_ = a.Close()
		return nil, fmt.Errorf("backup: %w", err)
	}
	a.files = info.Blobs
	a.manifest = Manifest{
		Format: Format, FormatVersion: FormatVersion, KollVersion: kollVersion,
		SchemaVersion: info.SchemaVersion, CreatedAt: now.UTC().Truncate(time.Second),
		Database: DatabaseName, Files: len(info.Blobs),
	}
	for _, f := range info.Blobs {
		a.manifest.FileBytes += f.Size
	}
	return a, nil
}

func (a *Archive) snapshot() string { return filepath.Join(a.dir, DatabaseName) }

// Manifest is what the archive's manifest will say.
func (a *Archive) Manifest() Manifest { return a.manifest }

// Close removes the snapshot.
func (a *Archive) Close() error { return os.RemoveAll(a.dir) }

// BlobPath is where an uploaded file sits in the archive, as in a data
// directory.
func BlobPath(sha256 string) string { return path.Join("blobs", "sha256", sha256[:2], sha256) }

// Write writes the archive to w: the manifest, the database, then the files.
// A file the snapshot registers but the blob store lacks fails the backup,
// since an archive missing it could not be restored whole.
func (a *Archive) Write(ctx context.Context, w io.Writer) error {
	zw := zip.NewWriter(w)
	m, err := json.MarshalIndent(a.manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := writeEntry(zw, ManifestName, zip.Deflate, a.manifest.CreatedAt, bytes.NewReader(append(m, '\n'))); err != nil {
		return err
	}
	db, err := os.Open(a.snapshot())
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	err = writeEntry(zw, DatabaseName, zip.Deflate, a.manifest.CreatedAt, db)
	_ = db.Close()
	if err != nil {
		return err
	}
	for _, f := range a.files {
		if err := ctx.Err(); err != nil {
			return err
		}
		r, err := a.blobs.Open(f.SHA256)
		if errors.Is(err, blob.ErrNotFound) {
			return fmt.Errorf("backup: the database registers the file %s, but it is not in the blob store", f.SHA256)
		} else if err != nil {
			return fmt.Errorf("backup: %w", err)
		}
		// Uploads are mostly photos and documents that are compressed
		// already, so they are stored as they are.
		err = writeEntry(zw, BlobPath(f.SHA256), zip.Store, a.manifest.CreatedAt, r)
		_ = r.Close()
		if err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	return nil
}

func writeEntry(zw *zip.Writer, name string, method uint16, at time.Time, r io.Reader) error {
	ew, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: at})
	if err != nil {
		return fmt.Errorf("backup: %s: %w", name, err)
	}
	if _, err := io.Copy(ew, r); err != nil {
		return fmt.Errorf("backup: %s: %w", name, err)
	}
	return nil
}
