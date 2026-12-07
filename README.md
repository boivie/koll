# Koll

Koll is a self-hosted task tracker for humans and AI agents working together:
every task has a plan of steps, and Koll always knows whose turn it is. One
binary, `koll`, is both the server (`koll serve`) and the CLI agents use.

> **Status: early.** Koll is new and still in early development. Until
> 1.0 the database schema, the API and the CLI may change between releases
> without an upgrade path.

The documentation is at <https://boivie.github.io/koll/>, and every server
serves its own copy at `/docs`: start with the
[Quick Start](https://boivie.github.io/koll/getting-started/quick-start/).

## Install

Download the binary for your system from the
[releases](https://github.com/boivie/koll/releases): `koll-<os>-<arch>`.
A container image is published as `ghcr.io/boivie/koll`.

## Run

```bash
koll serve --data-dir ./koll-data --listen 127.0.0.1:8080 --public-url http://localhost:8080
```

The first start creates an admin and logs a one-time sign-in link
(`sign_in_link`); open it in your browser. Or in a container:

```bash
docker run -d --name koll -v koll:/var/lib/koll -p 127.0.0.1:8080:8080 \
  ghcr.io/boivie/koll --public-url http://localhost:8080
docker logs koll
```

For a server other people or machines reach, put it behind TLS: see
[Deployment](https://boivie.github.io/koll/operations/deployment/). The
Operations section covers
[backups](https://boivie.github.io/koll/operations/backup-restore/),
[upgrading](https://boivie.github.io/koll/operations/upgrading/) and
[monitoring](https://boivie.github.io/koll/operations/monitoring/).

## Develop

See [CONTRIBUTING.md](CONTRIBUTING.md) before sending a change, and
[AGENTS.md](AGENTS.md) for building, testing and the layout.

## License

Apache License 2.0; see [LICENSE](LICENSE).
