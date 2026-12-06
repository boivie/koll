# Contributing

Koll is early and shaped by one person's needs, so open an issue to talk
about a change before writing much code; small fixes are welcome as pull
requests straight away.

- [AGENTS.md](AGENTS.md) covers building, testing and the code layout, and
  the rules the tests enforce. It is written for coding agents and humans
  alike.
- `scripts/ci.sh` runs every check CI runs; a pull request needs it green.
- The CLI's output is the contract agents work from: a change to it shows up
  as a golden-file diff (`go test ./internal/cli ./cmd/koll -update`), and a
  changed command or flag raises `version.MinClientVersion`.

Report security problems privately, as [SECURITY.md](SECURITY.md) describes.

By contributing you agree that your contribution is licensed under the
Apache License 2.0, as the rest of Koll is.
