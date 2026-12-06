package store

import (
	"context"
	"fmt"
)

// Snapshot writes a consistent copy of the whole database to dest, which
// must not exist yet, with VACUUM INTO. It runs on a connection of its own:
// the read pool is query-only, which SQLite holds to refuse VACUUM even into
// another file, and the write connection would hold up every command for as
// long as the copy takes. VACUUM INTO only reads this database, inside one
// read transaction, so writers carry on while it runs.
func (s *Store) Snapshot(ctx context.Context, dest string) error {
	db, err := openSQL(dsn(s.path), 1)
	if err != nil {
		return err
	}
	defer db.Close() //nolint:errcheck
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", dest); err != nil {
		return fmt.Errorf("VACUUM INTO %s: %w", dest, err)
	}
	return nil
}

// SnapshotBlob is an uploaded file a snapshot registers.
type SnapshotBlob struct {
	SHA256 string
	Size   int64
}

// SnapshotInfo is what a backup needs to know about a snapshot.
type SnapshotInfo struct {
	SchemaVersion int
	Blobs         []SnapshotBlob // by hash
}

// InspectSnapshot opens a snapshot Snapshot wrote, read-only, and answers its
// schema version and the files it registers.
func InspectSnapshot(ctx context.Context, path string) (SnapshotInfo, error) {
	db, err := openSQL("file:"+escapePath(path)+"?mode=ro", 1)
	if err != nil {
		return SnapshotInfo{}, err
	}
	defer db.Close() //nolint:errcheck
	var info SnapshotInfo
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&info.SchemaVersion); err != nil {
		return SnapshotInfo{}, fmt.Errorf("read the snapshot's schema version: %w", err)
	}
	info.Blobs, err = list(ctx, db, "snapshot blobs", func(sc scanner) (SnapshotBlob, error) {
		var b SnapshotBlob
		return b, sc.Scan(&b.SHA256, &b.Size)
	}, `SELECT sha256, size FROM blobs ORDER BY sha256`)
	if err != nil {
		return SnapshotInfo{}, err
	}
	return info, nil
}
