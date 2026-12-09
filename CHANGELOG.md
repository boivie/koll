# Changelog

All notable changes to Koll are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
Until 1.0 the API and the CLI may change between releases. A database from
0.1.0 on is migrated by `koll serve` when it starts, after a copy is taken
into `backups/` in the data directory.

## [Unreleased]

### Added

- Step kinds. A step is `work` (as every step was), a `wait` (something
  outside Koll happens; its owner, whoever will say it happened, completes
  it) or a `timer` (time passes; the clock completes it). A wait step or
  timer starts waiting on its turn, when the steps it comes after are
  finished, so a plan can say "five days after the email". Every wait step
  has a due (`due`, or `within` counted from its turn) and may look more
  often (`every`); a timer waits `for` a while from its turn or `until` a
  time. `koll step add|edit` take `--kind`, `--within`, `--every`, `--for`
  and `--until`, plan documents take the same keys, and steps carry `kind`,
  `started_at`, `within`, `every` and `for` in the API.
- Looks. At its next look a waiting wait step is ready for its owner, and
  `koll next` lists it as "look, yours: did it happen?". The owner
  completes it, or says not yet with `koll wait <wait-step> [--until]
  [--note] [--due]`: it waits again until the time given, its next `every`
  or its due (`step.looked` in history). `koll resume` on a waiting wait
  step is "look now".
- Past its due a wait step is reported once per due: `step.overdue` in
  history, and, when its owner is not a person, an `overdue` Attention item
  for the task's driver, cleared when the step finishes or its due moves
  later. Not yet past the due needs a new due.
- Webhook events `step.waiting` (a wait step or timer starts waiting, so a
  watcher learns what to watch) and `step.overdue`.
- Asks have a due: `koll ask --due`, two days from now when left out (an
  ask made by `koll comment --pause-as-ask` too). Past it the ask stays in
  the queues of those asked, shown late, is reported once (`step.overdue`),
  and the task's driver gets an `overdue` Attention item unless they were
  asked. The answer is taken whenever it comes. Asks current at the
  upgrade are due two days after it.
- `koll waiting --mine` lists the waiting wait steps you own: what a
  watcher reads when it starts. `koll waiting` and a task's turn show wait
  steps and timers with their owner, next look and due.
- The web app draws every wait step and timer as a diamond, whoever owns
  it, so watching never reads as work: dashed before its turn, filling as
  its due draws near, in its owner's colour (iris if yours) at a look, red
  once late, with clock hands for a timer. Its row says how the wait goes
  ("Day 3 of 5 · looked today", "Did it happen?", "2 days late", "Until Thu
  14:00", "Took 6 days"), and an ask says whom and by when. An open wait
  step shows who looks, when it started, its due, its next look and the
  looks so far with their notes, with It happened, Not yet (next look,
  note, a new due) and Drop. Needs me draws a look as its diamond and an
  overdue item in red, and times in Attention texts are read in your zone.
- The web app's plan editor adds a step, a wait or a timer, with the times
  each needs: a wait has a due (in a week until you change it) and may be
  looked at every so often; a timer lasts a while or runs until a time.
  Editing a step changes its kind and those times before its turn.

### Changed

- The web app offers Start and Mark done only on a ready step. A step that
  is not ready says what it comes after; one that only running timers hold
  says until when, and has Do it now, which ends the timers and starts it
  in one change. A timer before its turn can only be dropped; a wait step
  before its turn can be marked as happened, or dropped.
- A step is claimed, or completed while open, only once it is ready: its
  task is active and every step it comes after is done or dropped. Until
  now `after` was advice, which let a claim skip a timer ("let it soak")
  by accident. The refusal is the new code `not_ready` (exit 3, HTTP 409),
  and it names each step that holds it and how it moves on: a timer is
  ended early with `koll complete <timer>`, a wait step is completed by its
  owner once it has happened. A wait step is the exception to the rule: its
  event can happen before its turn (the reply comes before the email step
  is done), so it can be completed then, and the steps after it still wait
  for everything else they come after. `POST …/steps/{step}/start-now` ends the
  timers holding a step and claims it in one change.
- The web app's Waiting view keeps a wait step whose look has come: under
  Today ("Did it happen?", in its owner's colour), and under Late once past
  its due. Its diamonds fill towards their due, and Look now is offered
  only while a wait is still waiting. A wait step's looks are told from
  the server's `look`, with any due they moved.
- `koll show <step>` lists a wait step's looks (`looks:`: when, who, not
  yet, the next look chosen, the due if it moved, and the note), so a
  watcher coming back sees what it saw last time; a step whose look has
  come says how to answer it. In a task's plan a wait step whose look has
  come is `open, look due`, an overdue one `due …, overdue`, and before
  its turn a wait step or timer shows its `within`, `every` or `for`.
  Waits carry `turn`, `look`, `due_before` and `due_moved`, and steps
  `overdue`, in the API.
- The wait a step's turn starts is recorded by the clock, not by whoever
  finished the step before it, and `koll show` says it began at the
  step's turn.
- The `overdue` Attention item names the commands that settle it:
  `koll complete`, `koll wait --due`, and `koll step edit --owner`.
- The agent guide's work loop shows a look in `koll next` and says how to
  answer one: complete it, not yet with a note, or past its due a new due.
- `koll waiting` (`GET /me/waiting`) keeps a wait step whose look has come
  until it is done or waits again: "look due", and overdue once past its
  due, so a missed event stays on the radar. `--mine` lists them too.
  Waiting items carry `started_at` and `look_due`; a timer's time is
  printed once.
- The web app's Waiting view is grouped by when each thing comes back:
  Late, Today, This week and Later; wait steps and timers first, each with
  its owner and next look, then asks for others, then steps others hold.
  Its menu offers Look now and It happened (End it now on a timer).
- The web app's Wait on a work step adds a wait step in front of it, as
  `koll wait` does: what has to happen, when to look again, an optional
  due and who looks.
- `npm run gen:api` formats the client it generates, so regenerating it
  shows only what the API changed.
- `koll wait` on a work step adds a wait step just before it, titled
  `--on`, owned by `--owner` or you, waiting until `--until` (now required)
  with its due at `--due`; the work step comes after it, is released, and
  is ready again once the wait is done. It no longer pauses the step in
  place; only asks do.
- The agent guide (`koll --help`), the starter template a scoping agent
  follows and the user documentation teach waits as steps: when a step
  hands something to the outside world, the next step is a wait step named
  by the event, owned by whoever will know it happened, with a due.
  Claiming a wait step, or answering one or a timer as if it were an ask,
  now says what to do instead.
- Waits on the outside world and on the clock are planned as steps rather
  than set on a step as it is made: `koll step add|edit` lose `--wait-on`
  and `--wait-until`, and plan documents lose `wait:`. Put a step off until
  a date with a timer in front of it. The CLI must be 0.3.0 or newer.
- Upgrading turns each step paused on the outside world or the clock into
  a step of its own in front of it: a pause with only a time becomes a
  timer due then, any other a wait step titled with what it waited on, due
  at its time or a week after the upgrade. The step comes after the new one
  and is open. Asks are unchanged.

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

[Unreleased]: https://github.com/boivie/koll/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/boivie/koll/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/boivie/koll/releases/tag/v0.1.0
