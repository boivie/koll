package domain

import (
	"context"
	"errors"

	"go.uber.org/zap"

	"github.com/boivie/koll/internal/backup"
	"github.com/boivie/koll/internal/version"
)

// UseBackups sets the directory backups stage their database snapshot in.
func (s *Service) UseBackups(scratchDir string) { s.backupDir = scratchDir }

// TakeBackup snapshots the instance for a backup archive, for an admin or
// the operator. The caller writes the archive and closes it.
func (s *Service) TakeBackup(ctx context.Context, actor Actor) (*backup.Archive, error) {
	if err := s.readAdmin(ctx, actor); err != nil {
		return nil, err
	}
	if s.backupDir == "" || s.blobs == nil {
		return nil, errors.New("backup: no backup directory or blob store")
	}
	a, err := backup.Take(ctx, s.store, s.blobs, s.backupDir, version.Version, s.clock.Now())
	if err != nil {
		return nil, err
	}
	m := a.Manifest()
	s.audit(actor, "backup.taken", zap.Int("schema_version", m.SchemaVersion), zap.Int("files", m.Files),
		zap.Int64("file_bytes", m.FileBytes))
	return a, nil
}
