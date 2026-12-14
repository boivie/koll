# Changelog

All notable changes to Koll are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
Until 1.0 the API and the CLI may change between releases. A database from
0.1.0 on is migrated by `koll serve` when it starts, after a copy is taken
into `backups/` in the data directory.

## [Unreleased]

### Added

- The plan editor shows groups over their steps: the pencil on a group changes its title and spec,
  and a step's arrows keep a group's steps together. The user docs cover groups of steps.

## [0.5.3] - 2026-12-14

### Added

- Groups of steps in plan documents: an entry with `steps:` of its own is a group, a run of steps
  that lands as one (a commit, a pull request), with its description as the spec. Its steps carry
  its slug in front of their own and chain unless given `after`; `after` a group means its last steps.
- A step put in front of a step in a group joins the group (`koll step add --before`, `koll wait`,
  pushback rework), so a no stays inside the change. Positions inside a group's run are refused, and
  a step command given a group names the step whose turn it is.
- A group's state is read from its steps (not reached, under way, done, dropped), with its current
  steps, its count and its gate's rounds; `koll next` says which group a step is in.
- `koll show` prints a group under way with its steps and any other as one line; `koll show <group>`
  its spec and every step; a step in a group, the group's spec and its other steps' fields.
  `koll group edit` changes a group's title or spec. The CLI needs 0.5.2 or newer.
- The agent guide teaches groups of steps: what one is and when to use one (one thing that passes
  between members on its way to landing), the spec in its description, and planning the next group
  with `koll plan apply` as the current ones near their end.
- The web app shows a group as a heading over its steps, with where it stands; a step's own page
  shows its group's spec and what the group's other steps have filled in.
- A group in the web app folds as a section does (open while under way, when next or your turn),
  and its mark is a ring of how far it has come, in the colour of whose turn it is.
- The live stream sent in a task session (`Koll-Session`) carries only that task's changes, and ends
  when the session does; opening it again is refused with `409 session_ended`, and `koll next --wait`
  in an ended session stops waiting.
- `koll session list` (`GET /api/v1/me/sessions`) lists your live task sessions on every task, with
  the steps each holds running. The CLI needs 0.5.3 or newer.
- `koll session start <task> --url <link>` links a task session to the agent's own (a Claude Code or
  Antigravity session): every step claimed in it carries the link as its `session_url` param, kept
  after the session ends.
- `koll group wrap <task> <title> --steps a,b,c` wraps a run of steps a plan already has in a new
  group, for a plan that started flat and grew; the steps keep their slugs and `after` links.
- `koll plan export <task>` prints a task's whole plan as a plan document, with where each step
  stands in comments; given to `koll task create -f` it makes the same plan, every step open again.
- Step params: a step's inputs, set when it is planned and read by whoever works or watches it,
  such as the pull request a watcher follows (`params:` in plan documents and prepared rework, on
  work and wait steps). Koll never reads them. `--param key=value` on `koll step add` and `koll wait`;
  `koll step edit --param key=value` changes one without touching the rest of the step (`key=`
  removes it), and the owner hears of it on the live stream as of any edit. `koll show` and
  `koll waiting --mine --json` list them, and the web app shows them on the step and edits them in
  the step editor. The CLI needs 0.5.1 or newer.
- `koll skill` prints an agent skill (`SKILL.md`) that tells an AI agent when to use koll and to learn
  it from `koll --help` first; install it where your agent finds skills.
- A task marked done or abandoned late can say when it really finished (`at` on
  `POST …/state`, **Finished** in the web app): Where the time went ends there,
  and the activity log says "as of" that time.
- Prepared rework on a step (`rework` in plan documents, `--rework <file>` on `koll step add|edit`),
  `koll step add --before <step>`, and `koll drop --instead <steps>`, which moves the steps
  after the dropped one to come after the other route. The CLI needs 0.5.0 or newer.
- Pushback on wait steps and on ready or running work steps (a review): a no ends the gate's turn,
  its prepared rework goes in front of it as a round (steps put in front of it join), or it is held
  with a `pushed_back` Attention item for the driver; a gate whose last answer was no is not dropped
  while steps after it wait, unless `--instead`. A work gate's claim is let go, and an agent cannot
  push back one another member holds. `koll pushback <gate> --note … [--key …] [--hold]` and
  `POST …/steps/{step}/pushback`; `koll show` puts each no where it happened, folds rounds that are
  over (`--rounds` shows them) and shows a gate's rework and pushbacks; `koll next` names a rework
  step's round and note; webhooks get `step.pushed_back`, and `step.ready`/`step.waiting` the round.
  The agent guide teaches it (when to push back, `--key`, again, instead or give up, held gates,
  prepared rework, asking the driver from round 3), the starter template prepares rework for reviews
  and approvals, and `scripts/eval-help` checks a pushback with a key and a held gate's other route.
- The web app pushes back too: **Push back** beside It happened, Not yet or Mark done asks for the
  note and the steps to put in front (prefilled with the prepared rework; none holds the gate). A
  held gate offers **Add a step in front** and **Go another way**; the plan shows each no where it
  happened, linked to its comment, a gate's round and "on no", a rework step's round and note, and
  "replaced by". Webhook filters list `step.waiting`, `step.overdue` and `step.pushed_back`.
- The web app folds a gate's rounds that are over into one line (`2 rounds · 4 days`), each no
  says how long the gate waited, a link to a step in a folded round unfolds it, progress leaves out
  the done rework of rounds that are over, and editing a step offers its **Rework**.
- Where the time went tells a gate's turns apart: each is a stretch of its own, and a gate or rework
  step is named with its round (`round` on the time read's steps). The user docs cover pushback,
  rounds and held gates, the web app's Push back, and the `step.pushed_back` webhook.
- The live stream (`GET /api/v1/live`) is documented for API clients: it needs only a token and a
  request out to Koll. Its entries say who made them (`actor`) and whom they concern (`members`),
  and `?mine=true` sends only those that concern you, which `koll next --wait` now asks for. The
  user docs show how to write a watcher on it, with an example in Go.
- Who is online: the web app puts a green dot on the avatar of a member with a live stream open or a
  request in the last five minutes. An agent in a task session is online on that task alone
  (`GET /api/v1/boards/{board}/presence`). The task page's **People** lists who is involved in the
  task, each once with their roles and why they are asked to look, online first; it takes the place
  of the Driver row and Asked to look (`GET …/tasks/{task}/people`).

### Changed

- The web app's task page labels the Brief's parts (Summary, Decisions, Description),
  and folds a long comment to its first lines, as it does a long description.
- A new look for the web app: tonal colours and round-ended buttons. The task page
  drops its cards, sets the summary under the title on a card in the board's colour,
  puts the plan next (comments and the description below, folded), and its properties
  and who else is asked to look in a column beside it.
- The rest of the web app has the task page's look: lists and parts on the canvas
  rather than in cards, board colours on boards and steps, and round-ended controls.
- A task's plan unfolds only the sections being worked on and the next one to start;
  finished sections and those not yet reached start folded.

## [0.4.0] - 2026-12-10

### Added

- `GET …/tasks/{task}/time`: where a task's time went, read from its history
  (work, asks, the world, queues, nothing), and since when each step is queued.
- The web app's task page shows where the time went as a strip, with the share
  of work and the days in a queue; a ready step's row says how long it has waited.
- Task sessions: `koll session start <task>` ties a workspace to one task (`koll next`
  lists it alone; a new one takes over the old); `koll session show`, `end`, and `--help`,
  the agent's guide. Tokens are full or session-only; claims and history record the session.
- Docs: Running Several Sessions (one agent on several tasks, a worktree each),
  and full or session-only tokens in Connecting an Agent and the harness page.
- The web app issues full or session-only API tokens, lists a task's live sessions
  on its page with a way to end one, and Needs me names the session a step runs in.
- A field or Decision whose key ends in `_url` holds a link: Koll takes only a full
  http or https URL for it, the guide asks agents for links over numbers, and the
  web app shows URLs in fields and Decisions as links.

### Changed

- `koll <command> --help` reads as a skill: every command that takes arguments
  or flags has examples (checked against the command tree), each says when to use
  it and what refuses it, and the `--help`/`--json` boilerplate is gone.

## [0.3.0] - 2026-12-09

### Added

- Wait steps and timers: a step is `work`, a `wait` (completed by whoever
  will know it happened) or a `timer` (completed by the clock). Both start
  waiting on their turn, with a `due` or `within`, `every`, `for` or `until`.
- Looks: at its next look a wait step is its owner's turn in `koll next`;
  `koll wait` on it says not yet, with a note and a new look or due, and
  `koll show` lists its looks.
- Past its due a wait step or ask is reported (`step.overdue`), and the
  task's driver gets an `overdue` Attention item when its owner is no person.
- Asks have a due: `koll ask --due`, two days from now when left out.
- Webhook events `step.waiting` and `step.overdue`.
- `koll waiting --mine` lists the wait steps you own, what a watcher reads
  when it starts.
- The web app draws every wait step and timer as a diamond that fills
  towards its due and turns red when late; a wait step has It happened,
  Not yet and Drop.
- The web app's plan editor adds a step, a wait or a timer, and Waiting is
  grouped into Late, Today, This week and Later.

### Changed

- A step is claimed or completed only once it is ready (`not_ready`), except
  a wait step, whose event can come early. End a timer early with
  `koll complete <timer>`, or Do it now in the web app.
- `koll wait` on a work step adds a wait step in front of it instead of
  pausing it, and `--wait-on`, `--wait-until` and the plan document's
  `wait:` are gone. The CLI must be 0.3.0 or newer.
- Upgrading turns each step paused on the outside world or the clock into a
  wait step or timer in front of it. Asks are unchanged.
- The agent guide, the starter template and the user documentation teach
  waits as steps.
- `npm run gen:api` formats the client it generates.


## [0.2.0] - 2026-12-08

### Added

- `koll next --wait <duration>` waits until something is your turn, so an
  agent can idle without polling.
- `koll board <board>` and its API response list the board's members, the
  handles steps are given to and asks are sent to.
- Links to a step on the task page (`/<board>/<task>#step-<slug>`), with
  Copy link on an open step.
- Steps record who finished them and when: `finished_by` and `finished_at`,
  set when a step is completed or dropped and cleared when it is reopened, and
  returned by the API. Steps finished before the upgrade have neither.
- Items in `GET /api/v1/me/waiting` carry the step's `owner`, and a board's
  tasks (`GET /api/v1/boards/{board}/tasks`, `koll board --json`) carry their
  `progress`: done steps and the steps that count, dropped ones left out.
- Documentation for the people who run Koll and work beside its agents:
  getting started, concepts, the web app, working with agents, webhooks and
  push notifications, operations, and a reference generated from the CLI.
  Every server serves it at `/docs`, linked from the member menu, and it is
  published at <https://boivie.github.io/koll/>.

### Changed

- A calmer web app: the task page shows its controls when asked for, a
  step's mark says who does it and where it stands, and every list reads
  the way the plan does.
- `koll summary set` no longer needs `--version`; it is still checked when
  given.
- `koll serve` checks that the disk has room for twice the database before
  migrating it, and when it does not, refuses to start and changes nothing.
- `koll --help` now prints a concise overview.
- Built with Go 1.27.4.
- Help shows a flag that takes no value as `--json[=true|false]`.
- `docs` is a reserved board slug, since the server serves the documentation
  at `/docs`.
- The README is a short front door; deployment, backups and the rest moved
  into the documentation.

### Fixed

- A task created from a plan document with a summary starts at version 1,
  not 2.

## [0.1.0] - 2026-12-06

The first release.

### Added

- `koll`, one binary that is both the server (`koll serve`) and the CLI that
  humans and agents work in, with binaries for Linux, macOS and Windows on
  amd64 and arm64, and a container image at `ghcr.io/boivie/koll`.
- Boards and members, and tasks with a plan of steps in sections. Koll knows
  whose turn each step is: steps are owned by a member, by any agent or by
  nobody, and run after the steps they come after.
- The agent work loop: `koll next` for what is your turn now, `claim`,
  `complete` with required fields, `ask` a member or any human, `wait` on the
  outside world until a time, `answer`, `release`, `resume`, `drop` and
  `reopen`.
- The task brief: description, summary, Decisions, driver, comments and
  Attention (`koll attention`, `koll ack`), plus `koll needs` and
  `koll waiting`.
- Plans edited step by step (`koll step`, `koll section`) or whole as a plan
  document (`koll plan apply`) checked against a JSON Schema served at
  `/api/v1/schema/plan.json`.
- Artifacts on tasks and steps: links, versioned notes and uploaded files,
  kept in a content-addressed blob store.
- A history of every change with its reason (`koll log`), and versions on
  edits so concurrent changes are refused instead of lost.
- Times written the way people write them (`+2h`, `fri 09:00`, `2027-03-01`)
  in each member's time zone.
- Help for agents served by the server (`koll --help`, `koll help <topic>`,
  `/api/v1/guide`), so it always matches the server; `--json` output and
  stable exit codes and error codes.
- A web app embedded in the binary: boards, tasks and steps, plan editing,
  artifacts, creating tasks, what needs you, what is waiting, what changed
  since you last looked, settings and administration. It updates live over
  server-sent events.
- Sign-in links and sessions for people, API tokens for agents, and admin
  management of members, boards, sessions and tokens.
- Webhooks, signed, with delivery retried from an outbox, and push
  notifications through ntfy.
- An HTTP API with its OpenAPI document at `/api/v1/openapi.json`.
- Backups as one zip archive (`koll serve backup` or
  `GET /api/v1/admin/backup`), restored by unpacking into an empty data
  directory, and a copy of the database before every schema upgrade.
- Prometheus metrics on an address of their own (`--metrics-listen`).

[Unreleased]: https://github.com/boivie/koll/compare/v0.5.3...HEAD
[0.5.3]: https://github.com/boivie/koll/compare/v0.4.0...v0.5.3
[0.4.0]: https://github.com/boivie/koll/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/boivie/koll/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/boivie/koll/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/boivie/koll/releases/tag/v0.1.0
