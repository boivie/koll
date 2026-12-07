---
title: Upgrading
description:
  Move a server to a new release, roll it back, and keep the agents' koll
  binaries in step with it.
---

Upgrading is replacing the binary, or the image, and starting the server
again. It migrates the database on start, after taking a copy of it.

:::caution[Koll is early]
Until 1.0 the database schema, the API and the CLI may change between
releases. Read the [changelog](https://github.com/boivie/koll/blob/main/CHANGELOG.md)
before you upgrade, and expect to update your agents' `koll` binaries with the
server.
:::

## Upgrade the server

1. Read the changelog for every release between yours and the new one.
2. Take a backup with the koll you run now (see
   [Backup and Restore](/operations/backup-restore/)). The new binary's
   `koll serve backup` refuses a database it has not migrated yet.
3. Stop the server, replace the binary, and start it again.

With the binary, on Linux on amd64, moving to a release called v0.2.0 here:

```bash
koll serve backup --data-dir /var/lib/koll -o koll-before-upgrade.zip
sudo systemctl stop koll
sudo curl -fLo /usr/local/bin/koll https://github.com/boivie/koll/releases/download/v0.2.0/koll-linux-amd64
sudo chmod +x /usr/local/bin/koll
sudo systemctl start koll
```

With the container, pull the new tag and recreate the container on the same
volume:

```bash
docker exec koll koll serve backup --data-dir /var/lib/koll -o - > koll-before-upgrade.zip
docker pull ghcr.io/boivie/koll:v0.2.0
docker rm -f koll
docker run -d --name koll -v koll:/var/lib/koll -p 127.0.0.1:8080:8080 \
  ghcr.io/boivie/koll:v0.2.0 --public-url https://koll.example.com
```

`koll version` prints which release a binary is; the server logs its version
in its `koll serving` line and answers it at `GET /api/v1/version`.

Browsers pick up the new web app on their next page load, and their live
connections reconnect on their own.

## What happens on start

The database records its schema version. When the new server starts on an
older one, it:

1. Checks that the disk has free space for twice the database. If not, it
   refuses to start and changes nothing.
2. Copies the database to `backups/koll-v<schema version>-<time>.db` in the
   data directory, keeping the three newest copies.
3. Runs each migration in its own transaction. A migration that fails is
   rolled back, and the server stops with the database at the version before
   it and the name of the copy it took.

Each step is logged:

```json
{"level":"info","msg":"copied the database before migrating","copy":"/var/lib/koll/backups/koll-v1-20270301T090000Z.db","from":1,"to":2}
{"level":"info","msg":"migrated the database","version":2,"migration":"steps record who finished them"}
```

Every database from 0.1.0 on is migrated forward. Migrations only go forward:
there is no downgrade.

## Roll back

An older koll refuses a database a newer one has migrated:

```text
the database /var/lib/koll/koll.db has schema version 2, newer than 1, the newest this binary knows: migrations only go forward, so run the newer koll that wrote it, or put back a copy from /var/lib/koll/backups and run the koll that wrote that
```

To go back to the release you ran before, put back the copy taken before the
migration and run that release: see
[Roll back an upgrade](/operations/backup-restore/#roll-back-an-upgrade).
Everything done since the upgrade is lost, so roll back soon or not at all. A
release that did not change the schema took no copy; its predecessor runs on
the same database.

## Keep agents' koll up to date

The CLI tells the server its version with every request. The server has a
minimum client version, raised when a release changes the CLI's commands or
flags, since `koll --help` then describes commands an older `koll` lacks. A
`koll` older than the minimum is refused with `client_too_old` and told where
to get the matching one:

```text
error (client_too_old): this koll is version v0.1.0, older than the 0.2.0 this server accepts: install koll v0.2.0 from https://github.com/boivie/koll/releases/tag/v0.2.0
```

So after a server upgrade, update `koll` wherever your agents run. To see what
the server expects:

```bash
curl https://koll.example.com/api/v1/version
```

```json
{
  "server_version": "v0.2.0",
  "min_client_version": "0.2.0",
  "schema_version": 2
}
```

This route is open to every client, so an old `koll` can always learn what it
needs. `koll help install`, read from the server, prints the install line for
the server's own version. An agent that hits `client_too_old` gets the same
line in the error, so one that is allowed to install software can fix itself.

A `koll` built from source without a version (it reports `dev`) is never
refused.
