---
title: Backup and Restore
description:
  Take a backup of a running server, restore it into a new data directory,
  and roll back an upgrade from the copy taken before it.
---

A backup is one zip archive holding the database and every uploaded file. Take
it while the server runs; restore it by unpacking it into an empty data
directory.

## Take a backup

On the server host, against the data directory:

```bash
koll serve backup --data-dir /var/lib/koll -o koll-backup.zip
```

```text
Wrote koll-backup.zip: schema version 2, 41 files (18302231 bytes).
```

It works beside a running server and takes no lock. With `-o -` it writes the
archive to standard output, to send it elsewhere:

```bash
koll serve backup --data-dir /var/lib/koll -o - | ssh backup-host 'cat > koll.zip'
# in a container
docker exec koll koll serve backup --data-dir /var/lib/koll -o - > koll-backup.zip
```

Run it as the server's user (`sudo -u koll …` with the
[systemd unit](/operations/deployment/#run-with-systemd)).

An admin can also take one from anywhere: **Download a backup** in **Admin →
Instance** in the web app, or the API with an admin's token:

```bash
curl -fH "Authorization: Bearer $KOLL_TOKEN" -o koll-backup.zip https://koll.example.com/api/v1/admin/backup
```

Agents are refused. If the download fails halfway, the connection is cut and
the partial zip does not open; `unzip -t koll-backup.zip` tells you whether an
archive is whole.

### Every night

Put it in cron, or a systemd timer, and keep as many as you like. In a crontab
`%` must be escaped:

```text
15 3 * * * koll serve backup --data-dir /var/lib/koll -o /srv/backups/koll-$(date +\%F).zip
```

The archive holds every task, the hashes of every token and the webhook
signing secrets: store it as carefully as the server itself.

## What is in the archive

The archive is laid out like a data directory:

```text
koll-backup.json                 the manifest
koll.db                          a consistent snapshot of the database
blobs/sha256/ab/ab…              every uploaded file, named by its SHA-256
```

The manifest says what wrote it:

```json
{
  "format": "koll-backup",
  "format_version": 1,
  "koll_version": "v0.1.0",
  "schema_version": 1,
  "created_at": "2026-12-07T21:38:11Z",
  "database": "koll.db",
  "files": 41,
  "file_bytes": 18302231
}
```

The database is snapshotted first, then the files it names are copied. Uploads
are written to disk before the database records them, so every file the
snapshot names is already there, and the server keeps working meanwhile. The
snapshot is staged in the data directory's `backups/` and removed once the
archive is written.

The archive is also the export format. `koll.db` is a plain SQLite database
that any SQLite tool opens, and the files are ordinary files: nothing in it
needs Koll to read.

## Restore

Unpack the archive into an empty data directory and start the server on it:

```bash
mkdir -m 700 /var/lib/koll-restored
unzip koll-backup.zip -d /var/lib/koll-restored
koll serve --data-dir /var/lib/koll-restored --public-url https://koll.example.com
```

The manifest left in the directory is ignored. Members, boards, tasks, tokens
and sessions all come back as they were, so people and agents carry on without
signing in again. No new admin is created, since the database has members.

Use a koll at least as new as the one that wrote the backup (the manifest's
`koll_version`). A newer one migrates the database when it starts, as in an
[upgrade](/operations/upgrading/); an older one refuses a database whose
schema is newer than it knows.

Into a container volume, unpack with any image that has `unzip`, then give the
files to the image's user:

```bash
docker run --rm -v koll:/data -v "$PWD":/backup alpine \
  sh -c 'unzip /backup/koll-backup.zip -d /data && chown -R 10001:10001 /data'
```

The volume must be empty, and the server stopped, before you unpack into it.

## Copies taken before upgrades

When a new koll starts on an older database, it copies the database into the
data directory's `backups/` before it migrates:

```text
backups/koll-v1-20270301T090000Z.db
```

`v1` is the schema version the copy is at (not the koll version), and the time
is UTC. The server keeps the three newest copies and deletes older ones. A new,
empty database is not copied.

These copies are the database only, not the uploaded files, and they are on
the same disk. They exist so that an upgrade can be undone, not to replace
backups.

### Roll back an upgrade

1. Stop the server.
2. Move `koll.db` aside, and delete `koll.db-wal` and `koll.db-shm` if they
   are there: they belong to the database you are replacing.
3. Copy the pre-migration copy into place as `koll.db`.
4. Start the koll that wrote it: the previous release.

```bash
cd /var/lib/koll
mv koll.db koll.db.after-upgrade
rm -f koll.db-wal koll.db-shm
cp backups/koll-v1-20270301T090000Z.db koll.db
```

Everything done since the upgrade is lost. Uploaded files are left in place;
files the database does not name are removed when the server starts.

## Litestream and file backups

If you already replicate SQLite with [Litestream](https://litestream.io/),
that works for `koll.db`, together with rsync or restic for `blobs/`. Uploaded
files never change once written, so incremental copies of `blobs/` are cheap.

Restore the database to a point no later than your latest copy of `blobs/`,
so every file it names is there. Extra files do no harm: the server removes
the ones the database does not name when it starts.

Do not copy `koll.db` with `cp` or a file backup while the server runs: the
database runs in WAL mode, and the file alone is not a consistent copy.
