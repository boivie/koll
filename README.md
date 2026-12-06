# Koll

Koll is a self-hosted task tracker for humans and AI agents working together:
every task has a plan of steps, and Koll always knows whose turn it is. One
binary, `koll`, is both the server (`koll serve`) and the CLI agents use.

> **Status: early.** Koll is new and has not yet been run in production. Until
> 1.0 the database schema, the API and the CLI may change between releases
> without an upgrade path, so keep backups and expect to start over once.

## Install

Download the binary for your system from the
[releases](https://github.com/boivie/koll/releases): `koll-<os>-<arch>` for
linux, darwin or windows on amd64 or arm64 (`.exe` on windows), and check it
against `SHA256SUMS`:

```bash
curl -fLO https://github.com/boivie/koll/releases/download/v1.2.3/koll-linux-amd64
curl -fLO https://github.com/boivie/koll/releases/download/v1.2.3/SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS
install -m 755 koll-linux-amd64 /usr/local/bin/koll
```

Agents install the CLI the same way; `koll --help`, once it can reach a
server, says which version that server wants.

A container image is published too (see "Run in a container").

## Run

```bash
koll serve --data-dir /var/lib/koll --listen 127.0.0.1:8080 --public-url https://koll.example.com
```

- `--data-dir` holds everything: the database (`koll.db`), uploaded files
  (`blobs/`) and the copies taken before upgrades (`backups/`). One server
  runs on a data directory at a time.
- `--public-url` is the URL people and agents reach the server at; sign-in
  links are built from it.
- On an empty database the server creates the first admin (`--bootstrap-admin`,
  default `admin`) and logs a one-time sign-in link (`sign_in_link`). Open it
  at the public URL. If it is lost or used up, print a new one on the server
  host: `koll serve sign-in-link admin --data-dir /var/lib/koll`.
- `--metrics-listen 127.0.0.1:9090` serves Prometheus metrics at `/metrics`
  on an address of its own; keep it off the public one.

Signing in needs TLS, since browsers keep the session cookie only over https
(plain http works on `localhost`). Put Koll behind whatever provides TLS.

### Behind Caddy

```
koll.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

with `--public-url https://koll.example.com`. Caddy gets the certificate.

### Over Tailscale

On a machine in your tailnet, with HTTPS certificates enabled for it:

```bash
tailscale serve --bg 8080
koll serve --data-dir /var/lib/koll --listen 127.0.0.1:8080 --public-url https://koll.<tailnet>.ts.net
```

Only devices in the tailnet reach it. Push notifications still need an ntfy
server the phones can reach.

### Run in a container

The image runs `koll serve` on the volume `/var/lib/koll`, listening on
`:8080`; its arguments are the rest of the server's flags:

```bash
docker run -d --name koll -v koll:/var/lib/koll -p 127.0.0.1:8080:8080 \
  ghcr.io/boivie/koll --public-url https://koll.example.com
```

## Back up and restore

A backup is one zip archive: a consistent snapshot of the database, every
uploaded file and a manifest (`koll-backup.json`: the Koll version, schema
version and time). Take one while the server runs, on the server host:

```bash
koll serve backup --data-dir /var/lib/koll -o koll-backup.zip
# or, in a container
docker exec koll koll serve backup --data-dir /var/lib/koll -o - > koll-backup.zip
```

or, as an admin, from anywhere through the API:

```bash
curl -fH "Authorization: Bearer $KOLL_TOKEN" -o koll-backup.zip https://koll.example.com/api/v1/admin/backup
```

The archive is laid out like a data directory, so restoring is unpacking it
into an empty one and starting the server there:

```bash
mkdir -m 700 /var/lib/koll-restored
unzip koll-backup.zip -d /var/lib/koll-restored
koll serve --data-dir /var/lib/koll-restored --public-url https://koll.example.com
```

Use a koll at least as new as the one that wrote the backup (the manifest
names it); a newer one migrates the database on start. The archive is also
the export format: `koll.db` is a plain SQLite database and `blobs/sha256/`
holds the uploaded files under their SHA-256.

Besides backups, the server copies the database into `backups/` before every
schema upgrade and keeps the last three, so a failed upgrade can be undone:
stop the server, put the copy in place of `koll.db` and run the koll that
wrote it.

Litestream for the database plus rsync or restic for `blobs/` also works:
uploaded files never change, so incremental copies are cheap.

## Develop

See [CONTRIBUTING.md](CONTRIBUTING.md) before sending a change, and
[AGENTS.md](AGENTS.md) for building, testing and the layout.

## License

Apache License 2.0; see [LICENSE](LICENSE).
