package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/jonboulle/clockwork"
	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/boivie/koll/internal/backup"
	"github.com/boivie/koll/internal/blob"
	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/store"
)

func newBackupCmd() *cobra.Command {
	var dataDir, out string
	cmd := &cobra.Command{
		Use:   "backup",
		Short: "Write a backup archive of a data directory, from the server host",
		Long: `Write a backup archive: a snapshot of the database and every uploaded file,
as a zip laid out like a data directory, with a manifest (koll-backup.json).
It runs on the server host against the data directory, and works while the
server runs. To restore, unpack the archive into an empty data directory and
start koll serve on it.`,
		Example: `  koll serve backup --data-dir /var/lib/koll -o koll-backup.zip
  koll serve backup --data-dir /var/lib/koll -o - | ssh backup-host 'cat > koll.zip'`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			m, err := writeBackup(cmd.Context(), dataDir, out, cmd.OutOrStdout(), clockwork.NewRealClock())
			if err != nil {
				return err
			}
			report, name := cmd.OutOrStdout(), out
			if out == "-" {
				report, name = cmd.ErrOrStderr(), "the backup to standard output"
			}
			_, err = fmt.Fprintf(report, "Wrote %s: schema version %d, %d files (%d bytes).\n",
				name, m.SchemaVersion, m.Files, m.FileBytes)
			return err
		},
	}
	cmd.Flags().StringVar(&dataDir, "data-dir", "", "the server's data directory (required)")
	cmd.Flags().StringVarP(&out, "output", "o", "", "the archive to write, or - for standard output (required)")
	_ = cmd.MarkFlagRequired("data-dir")
	_ = cmd.MarkFlagRequired("output")
	return cmd
}

// writeBackup writes a backup archive of dataDir to out, or to stdout when
// out is "-". Like signInLink it takes no lock and never migrates, so it
// runs beside a live server. A file is written under a temporary name and
// renamed once whole, so an interrupted backup never leaves an archive that
// looks complete.
func writeBackup(ctx context.Context, dataDir, out string, stdout io.Writer, clock clockwork.Clock) (backup.Manifest, error) {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return backup.Manifest{}, err
	}
	db := filepath.Join(abs, "koll.db")
	if _, err := os.Stat(db); err != nil {
		return backup.Manifest{}, fmt.Errorf("no Koll database in %s: is that the server's --data-dir?", abs)
	}
	backups := filepath.Join(abs, "backups")
	st, err := store.Open(ctx, db, store.Options{BackupsDir: backups, Clock: clock, NoMigrate: true})
	if err != nil {
		return backup.Manifest{}, err
	}
	defer st.Close() //nolint:errcheck
	blobs, err := blob.New(abs)
	if err != nil {
		return backup.Manifest{}, err
	}
	svc := domain.New(st, clock, zap.NewNop())
	svc.UseBlobs(blobs, domain.DefaultMaxUpload)
	svc.UseBackups(backups)
	archive, err := svc.TakeBackup(ctx, domain.OperatorActor())
	if err != nil {
		return backup.Manifest{}, err
	}
	defer archive.Close() //nolint:errcheck

	if out == "-" {
		return archive.Manifest(), archive.Write(ctx, stdout)
	}
	tmp := out + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return backup.Manifest{}, err
	}
	err = archive.Write(ctx, f)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, out)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return backup.Manifest{}, fmt.Errorf("write %s: %w", out, err)
	}
	return archive.Manifest(), nil
}
