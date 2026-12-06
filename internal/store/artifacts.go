package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Artifact is a row of artifacts.
type Artifact struct {
	ID         int64
	TaskID     int64
	StepID     int64 // 0 for an artifact on the task as a whole
	Kind       string
	Title      string
	URL        string
	Note       string
	BlobSHA256 string // "" unless a file
	FileName   string
	MediaType  string
	Size       int64
	Version    int
	CreatedBy  int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	DeletedAt  *time.Time
}

// NoteVersion is a row of note_versions.
type NoteVersion struct {
	ArtifactID int64
	Version    int
	Body       string
	CreatedBy  int64
	CreatedAt  time.Time
}

const artifactCols = `id, task_id, COALESCE(step_id, 0), kind, title, url, note, COALESCE(blob_sha256, ''), file_name,
	media_type, size, version, created_by, created_at, updated_at, deleted_at`

func scanArtifact(sc scanner) (Artifact, error) {
	var a Artifact
	var created, updated Time
	var deleted NullTime
	err := sc.Scan(&a.ID, &a.TaskID, &a.StepID, &a.Kind, &a.Title, &a.URL, &a.Note, &a.BlobSHA256, &a.FileName,
		&a.MediaType, &a.Size, &a.Version, &a.CreatedBy, &created, &updated, &deleted)
	a.CreatedAt, a.UpdatedAt, a.DeletedAt = created.Time, updated.Time, ptr(deleted)
	return a, err
}

// ArtifactByID reads one artifact, deleted or not.
func (r Reader) ArtifactByID(ctx context.Context, id int64) (Artifact, error) {
	a, err := scanArtifact(r.q.QueryRowContext(ctx, `SELECT `+artifactCols+` FROM artifacts WHERE id = ?`, id))
	return a, one("artifact", err)
}

// Artifacts lists a task's artifacts that are not deleted, oldest first.
func (r Reader) Artifacts(ctx context.Context, taskID int64) ([]Artifact, error) {
	return list(ctx, r.q, "artifacts", scanArtifact,
		`SELECT `+artifactCols+` FROM artifacts WHERE task_id = ? AND deleted_at IS NULL ORDER BY id`, taskID)
}

// InsertArtifact adds an artifact and answers its id. A file's blob must
// be registered first (RegisterBlob).
func (tx *Tx) InsertArtifact(ctx context.Context, a Artifact) (int64, error) {
	res, err := tx.tx.ExecContext(ctx, `
		INSERT INTO artifacts (task_id, step_id, kind, title, url, note, blob_sha256, file_name, media_type, size,
			version, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.TaskID, nullInt(a.StepID), a.Kind, a.Title, a.URL, a.Note, nullString(a.BlobSHA256), a.FileName, a.MediaType,
		a.Size, a.Version, a.CreatedBy, T(a.CreatedAt), T(a.UpdatedAt))
	if err != nil {
		return 0, fmt.Errorf("insert artifact: %w", err)
	}
	return res.LastInsertId()
}

// UpdateArtifact writes an artifact's title, version and updated_at.
func (tx *Tx) UpdateArtifact(ctx context.Context, a Artifact) error {
	return tx.exec(ctx, "update artifact", `UPDATE artifacts SET title = ?, version = ?, updated_at = ? WHERE id = ?`,
		a.Title, a.Version, T(a.UpdatedAt), a.ID)
}

// DeleteArtifact marks an artifact deleted. Its row, its note versions and
// its file stay.
func (tx *Tx) DeleteArtifact(ctx context.Context, id int64, at time.Time) error {
	return tx.exec(ctx, "delete artifact", `UPDATE artifacts SET deleted_at = ?, updated_at = ? WHERE id = ?`, T(at), T(at), id)
}

// InsertNoteVersion appends a version of a note.
func (tx *Tx) InsertNoteVersion(ctx context.Context, v NoteVersion) error {
	return tx.exec(ctx, "insert note version", `
		INSERT INTO note_versions (artifact_id, version, body, created_by, created_at) VALUES (?, ?, ?, ?, ?)`,
		v.ArtifactID, v.Version, v.Body, v.CreatedBy, T(v.CreatedAt))
}

// NoteVersion reads one version of a note.
func (r Reader) NoteVersion(ctx context.Context, artifactID int64, version int) (NoteVersion, error) {
	var v NoteVersion
	var at Time
	err := r.q.QueryRowContext(ctx, `
		SELECT artifact_id, version, body, created_by, created_at FROM note_versions WHERE artifact_id = ? AND version = ?`,
		artifactID, version).Scan(&v.ArtifactID, &v.Version, &v.Body, &v.CreatedBy, &at)
	v.CreatedAt = at.Time
	return v, one("note version", err)
}

// RegisterBlob records an object in the blob store, if it is not recorded
// already.
func (tx *Tx) RegisterBlob(ctx context.Context, sha256 string, size int64, at time.Time) error {
	return tx.exec(ctx, "register blob", `INSERT INTO blobs (sha256, size, created_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`,
		sha256, size, T(at))
}

// BlobRegistered reports whether an object is recorded in blobs.
func (r Reader) BlobRegistered(ctx context.Context, sha256 string) (bool, error) {
	var n int
	err := r.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM blobs WHERE sha256 = ?`, sha256).Scan(&n)
	if err != nil && err != sql.ErrNoRows {
		return false, fmt.Errorf("read blob: %w", err)
	}
	return n > 0, nil
}
