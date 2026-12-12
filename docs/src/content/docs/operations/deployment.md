---
title: Deployment
description:
  Run koll serve for real - its flags, TLS in front of it, the container
  image, systemd, and what is in the data directory.
---

Koll is one process, `koll serve`, with everything it keeps in one data
directory. Run it on a machine you control, put something that provides TLS in
front of it, and back up the data directory.

```bash
koll serve --data-dir /var/lib/koll --listen 127.0.0.1:8080 --public-url https://koll.example.com
```

## Flags

| Flag                | Default          | What it is                                                                                                      |
| ------------------- | ---------------- | --------------------------------------------------------------------------------------------------------------- |
| `--data-dir`        | (required)       | The directory holding the database, uploaded files and backups. Created when missing.                           |
| `--public-url`      | (required)       | The URL people and agents reach the server at. See [The public URL](#the-public-url).                           |
| `--listen`          | `127.0.0.1:8080` | The address to serve HTTP on. Use `:8080` to listen on every interface.                                         |
| `--bootstrap-admin` | `admin`          | The handle of the first admin, created on an empty database. Ignored once the instance has members.             |
| `--max-upload`      | `100MiB`         | The largest file an upload may be, such as `25MiB` or `1GiB`.                                                   |
| `--metrics-listen`  | (off)            | An address to serve Prometheus metrics on, such as `127.0.0.1:9090`. See [Monitoring](/operations/monitoring/). |

`koll serve` reads no configuration file and no environment variables: the
flags are the whole configuration.

The server stops cleanly on `SIGINT` or `SIGTERM`, giving requests in flight
10 seconds to finish. It keeps nothing in memory that is not on disk, so it can
be restarted at any time: on start it ends the waits that came due while it was
down and sends the deliveries still pending. Downtime delays events; it never
loses them.

## The public URL

`--public-url` is the address people and agents use, such as
`https://koll.example.com`. Koll builds sign-in links, the links in webhook
payloads and push notifications, and the server address in `koll --help` from
it, and the web app's requests must come from its origin (see
[Security Model](/operations/security/)).

It is checked when the server starts: it must be an absolute `http` or `https`
URL without a query or fragment. A wrong one would otherwise only show when
someone opens a link that does not work.

```text
error: --public-url "koll.example.com": want an absolute http or https URL, such as https://koll.example.com
```

Koll records it in the database at every start, so `koll serve sign-in-link`
builds links with the URL the server last started with.

## TLS

Browsers keep the session cookie only over https, except on `localhost`. A
server other people or machines reach needs TLS in front of it: Koll does not
terminate TLS itself. With a plain `http` public URL on any host but
`localhost` or a loopback address, the server logs a warning at start, since
signing in will not work.

Keep `--listen` on `127.0.0.1` and let the proxy reach it there.

### Behind Caddy

```text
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

Only devices in the tailnet reach it.

### Other proxies

Any reverse proxy works. Two things to check in its settings:

- **Upload size.** The proxy must accept request bodies as large as
  `--max-upload`. nginx, for one, refuses anything over 1 MiB by default
  (`client_max_body_size`).
- **The live stream.** The web app, `koll next --wait` and watchers keep one
  long request open (`GET /api/v1/live`, server-sent events) and are told of
  changes through it.
  Koll sends `X-Accel-Buffering: no` and a keep-alive line every 25 seconds,
  so most proxies stream it as they should; one that buffers responses or cuts
  idle connections sooner breaks live updates and delays waiting agents.

## Run in a container

The image `ghcr.io/boivie/koll` is published for `linux/amd64` and
`linux/arm64`, tagged with each release's version (`v0.1.0`) and `latest` for
the newest release. It holds the binary and CA certificates and nothing else.

```bash
docker run -d --name koll --restart unless-stopped \
  -v koll:/var/lib/koll -p 127.0.0.1:8080:8080 \
  ghcr.io/boivie/koll --public-url https://koll.example.com
```

| Part       | Value                                                                    |
| ---------- | ------------------------------------------------------------------------ |
| Entrypoint | `koll serve --data-dir /var/lib/koll --listen :8080`                     |
| Arguments  | The rest of the server's flags: `--public-url`, and any others you need. |
| Volume     | `/var/lib/koll`, the data directory.                                     |
| Port       | `8080`                                                                   |
| User       | uid and gid `10001`                                                      |

A named volume starts out writable. To mount a host directory instead, give it
to uid 10001 first:

```bash
sudo mkdir -p /srv/koll && sudo chown 10001:10001 /srv/koll && sudo chmod 700 /srv/koll
docker run -d --name koll -v /srv/koll:/var/lib/koll -p 127.0.0.1:8080:8080 \
  ghcr.io/boivie/koll --public-url https://koll.example.com
```

The operator commands run in the container with `docker exec`:

```bash
docker logs koll                                                   # the first sign-in link is logged here
docker exec koll koll serve sign-in-link admin --data-dir /var/lib/koll
```

## Run with systemd

Install the binary as `/usr/local/bin/koll`, create a user for it, and add
`/etc/systemd/system/koll.service`:

```bash
sudo useradd --system --home-dir /var/lib/koll --shell /usr/sbin/nologin koll
```

```ini
[Unit]
Description=Koll
After=network-online.target
Wants=network-online.target

[Service]
User=koll
Group=koll
StateDirectory=koll
StateDirectoryMode=0700
ExecStart=/usr/local/bin/koll serve --data-dir /var/lib/koll --listen 127.0.0.1:8080 --public-url https://koll.example.com
Restart=on-failure
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now koll
journalctl -u koll                                                 # the first sign-in link is logged here
```

`StateDirectory` creates `/var/lib/koll` for the `koll` user. Run the operator
commands as that user too, so every file in the data directory stays theirs:

```bash
sudo -u koll koll serve sign-in-link admin --data-dir /var/lib/koll
```

## The data directory

Everything Koll keeps is in the data directory. The server creates its layout
on start, readable by its own user only.

```text
/var/lib/koll/
  koll.db              the SQLite database (with koll.db-wal and koll.db-shm beside it)
  koll.lock            held by the running server
  blobs/sha256/ab/ab…  uploaded files, named by their SHA-256; never changed once written
  backups/             copies of the database taken before upgrades
  tmp/                 uploads being received; emptied when the server starts
```

The database runs in SQLite's WAL mode, so `koll.db` alone is not a consistent
copy while the server runs. Take backups with `koll serve backup` (see
[Backup and Restore](/operations/backup-restore/)) rather than copying files.

Keep the data directory on a local disk: SQLite's locking is not reliable on
network file systems.

### One server per data directory

The running server holds a lock on `koll.lock`. A second `koll serve` on the
same directory refuses to start:

```text
error: another koll server is already running on the data directory /var/lib/koll; stop it first (only one server may use a data directory)
```

So two replicas started from the same image cannot both send every webhook
twice. Koll is one process by design; run one per instance.

`koll serve sign-in-link` and `koll serve backup` take no lock and run beside
a running server.

## First start

On an empty database the server creates the first admin, a human with the
handle from `--bootstrap-admin` (`admin` by default), and logs a one-time
sign-in link:

```json
{
  "level": "info",
  "msg": "created the first admin; open this link to sign in (it works once)",
  "member": "admin",
  "sign_in_link": "https://koll.example.com/auth/link/…",
  "expires_at": "…"
}
```

Open it in a browser at the public URL (not at `127.0.0.1`: the sign-in must
come from the public URL's origin) and press **Sign in**. The link lasts 7
days. If it is lost, used or expired, print a new one on the server host:

```bash
koll serve sign-in-link admin --data-dir /var/lib/koll
```

The same command lets any human back in, such as an admin who is locked out.
From there, add people, agents and boards: see
[Members and Access](/operations/access/).

## What it needs from the network

Nothing outside your network. Koll embeds the web app, these docs (at `/docs`
on every server, matching its version), the agents' guide and the time zone
database. A server on a home network or a tailnet works without the internet.

Only what you point it at leaves the machine: webhooks go to the URLs an admin
sets, and push notifications go to an ntfy server, which the phones must be
able to reach too (see [Push Notifications](/integrations/push-notifications/)).
