# Concepts

## Boards and members

An instance has boards (`house`, `work`), and every task is on one board.
Every member is a human or an agent with a handle (`victor`, `pm`). Members
of a board are equal peers: each can see and change every task on it, and
nobody else can see the board at all. `human` and `agent` are pools: "any
human" or "any agent" on the board, usable as a step's owner and as whom an
`ask` goes to. Only admin humans manage members, boards and membership;
agents never do.

## References

Things are named by slug paths, the same everywhere:

- a board: `house`
- a task: `house/paint-the-house`
- a step, a section or a group of steps: `house/paint-the-house/call-painters`

You may leave out the board (`paint-the-house/call-painters`) when that is
unambiguous across your boards; an ambiguous reference is refused with the
full paths it could mean. Output always uses full paths. Slugs are made from
titles when something is created (`Måla huset` becomes `mala-huset`) and
never change, even when the title does. Artifacts have numbers instead:
`#3` or `3`.

## Tasks and the Task Brief

A task is one piece of ongoing work. At its top is its brief, which
`koll show <task>` prints first:

- **title** and **description**: the goal, plus the task's working rules,
  such as how much an agent may do without asking, and pointers such as a
  code repository. Read it before working on the task.
- **summary**: where things stand now, in 1-3 sentences
  (`koll summary set`).
- **Decisions**: lasting facts and choices as `key: value`, such as
  `budget_sek: 45000` (`koll decision set`, `koll decision unset`).

A task also has a **driver** (below), a **state**, an optional **due**
time, a plan, comments, artifacts and a history.

Task states: `active` (live work: its steps appear in queues), `on hold`
(not live: being planned, or paused; its steps leave every queue but keep
their state), `done` and `abandoned` (with an optional reason). Any member
can move a task to any state: `koll task hold|activate|done|abandon`.
`koll board <board>` lists a board's members and its tasks with whose turn
each is, and
`koll waiting` what is in flight but not your turn: wait steps and
timers, asks for others, and steps others hold.

Create a task with `koll task create`: with `--title` and no plan, from one
sentence (`koll task create --board house "I want my house painted next
year"`, which adds one step for an agent to scope the task and propose a
plan), or with its whole plan from a plan document (`-f plan.yaml`; see
`koll help plan-document`).

## The driver

Every task has one driver, a specific member (never a pool) who answers for
the task as a whole. It is the creator unless someone else is named, and
`koll driver set <task> <handle> --reason …` hands the task over.

The driver does not own the steps. The driver holds the turn only when no
step does: an `active` task with no step `running`, `waiting` or ready is
**unattended**, and its driver gets an Attention item saying why ("no steps
yet", "no ready steps", or "all steps done: mark the task done or plan the
next phase"). `koll show` prints `unattended (the driver's turn)`.

## The plan: sections and steps

A task's plan is an ordered list of sections, each an ordered list of
steps. A simple task has one section, `steps`, which output does not show.
Positions count from 1; a position left out means last.

A step has a title; a markdown description that says what to do and, by
convention, when it is done ("Done when: …"); an optional **owner** (a
member's handle, `human`, `agent`, or nobody); an optional **due** time;
**fields**; **after** (the steps it comes after); artifacts; and a
**kind**:

| Kind    | What it is                     | Owner                                  | Ends when                                   |
| ------- | ------------------------------ | -------------------------------------- | ------------------------------------------- |
| `work`  | something a member does        | a member, a pool, or nobody            | someone completes it                        |
| `wait`  | something outside Koll happens | whoever will say it happened, or nobody | someone completes it, when it has happened  |
| `timer` | time passes                    | none                                   | its due passes and the clock completes it   |

Step states:

| State     | Meaning                                                                                     |
| --------- | ------------------------------------------------------------------------------------------- |
| `open`    | not started; **ready** once its task is active and every step in `after` is done or dropped |
| `running` | claimed by one member, who is working it (work steps only)                                  |
| `waiting` | a wait step or timer waiting for its time, or a step paused on an `ask`                     |
| `done`    | finished, with its required fields filled                                                   |
| `dropped` | no longer needed, with a reason                                                             |

`after` is the plan's order: it decides when a step's **turn** comes, and
a step is claimed or completed only once it is ready. Claiming or
completing one that is not is refused (`not_ready`, exit 3) with what
holds it and how each holder moves on. When the order itself is wrong,
change the plan (`koll step edit <step> --after …`). A dropped step does
not hold up the steps after it. Steps can run in parallel. An `open` step
that came back no with nothing in front of it is **held**: neither ready
nor waiting, until its driver says what follows (see "Pushback" below).

A step's turn comes when its task is active, it is `open`, and everything
in its `after` is finished. A work step then becomes ready. A wait step or
timer starts waiting instead, and times counted from its turn (`within`,
`for`) count from then.

Change a plan with `koll step add|edit|move`, `koll section
add|rename|move|delete`, or many changes at once with `koll plan apply`.
Agents give a `--reason` for every plan change.

## Groups of steps

A **group** holds a run of a section's steps for one thing that lands as
one but passes between members on the way: a commit that one member
writes, another polishes and opens as a pull request, and a review
approves; an order that is placed, delivered and paid. It has a slug, a
title and a description, which is the **spec** of the whole thing. Its
steps are ordinary steps (work, wait or timer), each with its own owner,
fields and `after`, and each says only its part. Groups go one level deep:
a group never holds a group.

**A group is not a step.** It has no owner, turn, due or fields of its
own, and it is never ready, claimed or worked: its steps are. A step
command given a group (`claim`, `complete`, `ask`, `wait`, `pushback`,
`drop`, `step edit`, …) is refused (`not_found`, exit 2) with where its
turn is:

```
error (not_found): work/fix-login-form/errors is a group, not a step; its turn is at work/fix-login-form/errors-implement
```

**Its state is read from its steps:**

| State         | When                                                  |
| ------------- | ----------------------------------------------------- |
| `not reached` | no step has had a turn                                |
| `under way`   | some step has had a turn, and some step is unfinished |
| `done`        | every step is finished, and at least one is done      |
| `dropped`     | every step is dropped                                 |

**Slugs.** A step in a group is stored with the group's slug and a dash in
front of its own: `implement` in group `validate` is
`validate-implement`, whether it is written in a plan document, added with
`--before`, or added as rework (`validate-address-the-review`). Steps
wrapped in a group after they were made keep the slugs they had. Slugs stay
unique in the task, and paths keep three segments:
`work/fix-login-form/validate` is the group,
`work/fix-login-form/validate-implement` a step in it.

**Order.** A step in a group comes after the step before it in the group
unless it says otherwise (`after: []` in a plan document says it does
not). A group's `after` is what its first steps come after, and `after` a
group means after its last steps: the next commit's first step comes after
the previous commit's "PR merged". Koll writes these as ordinary links
between steps when the plan is written, so a step's turn comes as for any
other step, and `koll show <step>` prints the links. To change what a
group comes after, edit its first step's `after`.

**Making and changing one.** Groups are made in plan documents (`koll
task create -f`, `koll plan apply`; see `koll help plan-document`), or
wrapped around steps the plan already has: `koll group wrap <task>
"<title>" --steps <step>,… --description "…"` takes steps that sit together
in one section and are in no group, and keeps their slugs and `after`
links. A group the task already has is never appended to. A step joins a
group only by being put in front of a step in it: `koll step add <task> "<title>"
--before <step>`, the wait step `koll wait <step> --on …` adds, and the
rework a pushback adds in front of a gate, so a no stays inside the group.
A step in a group moves only within the group's run (`koll step move
<step> --position <n>`), and a `--position` that lands inside a group's
run is refused: use `--before`. `koll group edit <group>` changes its
title or its description (`--version`, as for a step's description).

**Reading one.** In `koll show <task>` a group under way prints its steps
under it, and one that is done, dropped or not reached is one line with
its count (`done · 3 steps · 2 rounds`). `koll show <group>` prints its
description, what it comes after and every step in it. `koll show <step>`
of a step in a group prints the group's description, the spec, and the
fields the group's other steps have filled (the pull request's `pr_url`),
before the step's own description. `koll next` names a step's group:
`ready, yours; in validate (Validate the form on the server)`.

## Waiting: wait steps, timers and asks

Nothing waits without a time. Every wait step, timer and ask has a due, and
a wait never goes on past its due without someone moving it.

**Wait steps.** When something outside Koll must happen before work can go
on (a pull request merged, painters' quotes in, a deploy live), the plan
has a step for it, of kind `wait`:

- **Name it by the event**: "PR #212 merged", "Painters send their
  quotes", not what someone does meanwhile.
- **Its owner is whoever will say it happened**: the person who will see
  the quotes arrive, or an agent that watches the pull request. Koll never
  checks the outside world itself.
- **It has a due**: when it should have happened, as a time (`--due`) or
  counted from its turn (`--within 3d`). `--every 1d` has its owner look
  that often until then.
- **Its params say what to watch**: `--param
  pr_url=https://github.com/acme/app/pull/212`, so a watcher reads them
  rather than the description (see "Params" below).

On its turn a wait step starts waiting. It is in no queue while it waits.
At its next look (its `every`, or its due) it is ready for its owner, and
`koll next` lists it as `look, yours: did it happen?`. Then the owner:

- completes it when it happened (`koll complete <step> --field …`), which
  makes the steps after it ready;
- says "not yet" with `koll wait <step> [--until <time>] [--note "…"]`: it
  waits again until `--until`, or else its next `every` or its due. The
  note records what you saw ("2 of 3 quotes in");
- moves the due when it will take longer (`koll wait <step> --due <time>`,
  or `koll step edit <step> --due <time>`); or
- drops it when it will not happen and the plan must change.

Once its due has passed, a wait step is **overdue**: "not yet" then needs
a new due (`--due`). When its owner is not a person (an agent, the `agent`
pool, or nobody), the task's driver also gets an `overdue` Attention item.
Anyone may complete a wait step at any time, without waiting for a look,
even before its turn when the event happens early (the reply comes before
the email step is done): the steps after it still wait for everything else
they come after. Anyone may move its due.
Wait steps are never claimed.

**Timers.** A step of kind `timer` waits for time to pass: `--for 2d`
from its turn, or `--until <time>`. It has no owner and no fields, and the
clock completes it, which makes the steps after it ready. To put a step off
until a date, plan a timer in front of it:
`koll step add <task> "Not before May 1" --kind timer --until 2027-05-01`,
and give the step `--after` it. Until the timer is done, the step is not
ready and cannot be claimed. To start earlier than the timer allows (it
says Wednesday, and Tuesday turns out to suit), end it now with
`koll complete <timer>`, which is recorded, then claim the step. Or move
its due with `koll step edit <step> --until <time>`.

**`koll wait` on a work step.** When work you are doing turns out to need
something outside Koll first, `koll wait <step> --on "<event>" --until
<time> [--due <time>] [--owner <who>] [--param key=value]` adds a wait step
titled `--on` just before your step, owned by `--owner` or you, with its
first look at `--until`, its due at `--due` (or `--until`), and its params.
Your step comes after it, your claim is released, and it is ready again
for its owner once the wait step is done.

**Asks.** `ask` pauses a work or wait step in place on a question or
request to members (`--to victor`, `--to human`, or several:
`--to victor,pm`), and releases any claim. It shows up in their queues;
any of them, or any human, answers it with `koll answer`. The answer is
stored word for word on the step, which opens again for its owner, who
turns the answer into fields, Decisions or plan changes. An ask is for one
question or request, not a conversation. It is due in two days unless
`--due` says otherwise; past its due it is shown late, and the driver is
told unless they were asked.

`koll resume <step>` ends an ask early, without an answer; on a waiting
wait step it brings the look forward to now. `koll waiting` lists what is
in flight, a wait step whose look has come included (`look due`, `overdue`
past its due); `koll waiting --mine` the wait steps you own.

## Fields, params and Decisions

**Fields** are a step's structured outputs, such as `call_notes` or
`pr_url`: plain text, required unless optional. A step is done only when
every required field is filled. Fill them when completing
(`koll complete <step> --field call_notes="…"`) or one at a time
(`koll field set <step> <key> <value>`). Keys are snake_case.

A key ending in `_url` holds a link, for a field or a Decision alike: its
value is one full http or https URL, and anything else is refused. Humans
open it with a click, so prefer a link to a number or a name: `pr_url`
`https://github.com/acme/app/pull/42`, not `pr_number` `42`.

**Params** are a step's inputs, set when it is planned and read by whoever
works or watches it: the pull request a watcher follows (`pr_url`, `want:
merged`), the branch a work step builds on. What a machine needs to know to
work or watch a step goes in its params, never in a block in its
description, which is prose for people. Koll never reads them: the planner
and the reader agree on what a key means. Keys are snake_case (`_url` takes
one URL, as for fields); a value is one line of text. Give them with
`--param key=value` on `koll step add` and `koll wait`, or `params:` in a
plan document. When what to watch changes (the pull request was replaced),
change one param and nothing else: `koll step edit <step> --param
pr_url=… --reason "…"` (`--param key=` removes it); no version is needed.
The step's owner hears of the change as of any edit. A timer has none.
`koll show <step>` and `koll waiting --mine --json` list them.

**Decisions** are the task's lasting facts and choices
(`chosen_colour`, `budget_sek`, `chosen_sofa_url`), kept in the brief so a step's routine
outputs never clobber them. Read them from `koll show <task>`.

## Completing, dropping and reopening

`koll complete` is checked by Koll: with a required field still empty it is
refused, the step stays as it was, and the failed attempt is recorded. An
agent cannot complete or drop a step someone else holds.

A `done` step is final for agents: an agent cannot edit, refill or reopen
it. When one looks wrong, comment on the task about that step and
`@mention` a human, who can fix its fields or reopen it. A `dropped` step
can be reopened by anyone (`koll reopen <step> --reason …`).

Reopen is for a step that was not really done: the record was wrong. When
a step's turn ended in no (the review asked for changes, the store is out
of stock), the record is right, and the step is pushed back instead.

## Pushback: when the answer is no

What a wait step waits for, or what a reviewer checks, can come back no:
the pull request gets changes requested, the paint is out of stock, the
draft is not good enough. Then do not complete the step (it did not
happen), do not drop it (the steps after it waited for a yes, and a
dropped step holds nothing up) and do not only comment: push it back.

`koll pushback <step> --note "<what came back>" [--key <id>]` ends the
step's turn in no. The note is kept as a comment on the step (`@mentions`
work). The step goes back to `open`, the steps after it keep waiting, and
no done step changes. A step that has been pushed back is a **gate**.

- **Not yet is not no.** A no you will wait out ("back in stock in
  January") is `koll wait <step> --due <time>`, not a pushback.
- **Who.** Anyone may push back a wait step whose turn has come (waiting,
  or at its look). A work step (a review) is pushed back while it is ready
  or running, by whoever holds it; an agent cannot push back one another
  member holds. A timer, a step whose turn has not come, and a held gate
  are refused.
- **`--key`** names what came back: the review's id, the email's
  message-id. A second pushback with a key the step used already changes
  nothing, so a watcher that sees the same review twice pushes back once.
  A watcher always gives one.

**Again, instead, or give up.** What follows a no turns on one question:
do the steps after the gate still need it to happen?

- **Yes: again.** Work goes in front of the gate ("Address the review"),
  and the gate's turn comes again when that work is done: the wait step
  waits again, its `within` counted afresh; the review is ready again.
- **They need something else: instead.** Another route gives the later
  steps what they need (the paint fetched at another store, so it will
  never be delivered). Add the route's steps, then
  `koll drop <gate> --instead <steps> --reason "…"`: the unfinished steps
  after the gate come after the named steps instead.
- **Nothing: give up.** Drop the steps after the gate, then the gate, or
  abandon the task.

**Prepared rework.** When a no is expected (a review, an approval, a
supplier's confirmation), the plan says what follows it: the gate's
`rework` is a list of steps that every pushback adds in front of it,
chained, the last just before it (`rework` in a plan document, or
`--rework <file>` on `koll step add|edit`). Each pushback adds them afresh,
named as any added step: `address-the-review`, then `address-the-review-2`.
`koll show <step>` lists a step's rework; `koll show <task>` marks the gate
`on no: Address the review (claude)`. `koll pushback --hold` adds none of
it, for a pusher who will put its own steps in front of the gate.

**Rounds.** The work put in front of the gate after a pushback, and the
gate's turn that ends it, is a **round**. Round 1 is the plan as it was;
the first no opens round 2. A step added in front of the gate during a
round (`koll step add <task> "<title>" --before <gate>`), or in front of a
step of the round, joins it. A step in a round shows its round and the
note in `koll next` and `koll show`:

```
work/fix-login/address-the-review · Address the review · ready, yours; round 2 after pr-approved came back no: Changes requested by anna: https://github.com/acme/app/pull/212#pullrequestreview-881
```

Rounds do not nest: a step in a round cannot be pushed back. When its own
answer is no (CI comes back red), put the steps it needs in front of it
with `--before`; they join the same round. `koll show <task>` prints each
turn that ended in no where it happened, before the work it led to, and
folds rounds that are over into one line (`--rounds` shows them):

```
work/fix-login/send-pr-for-review · Send PR for review · done · owner victor · after work/fix-login/write-the-code
turn 1 of work/fix-login/pr-approved (PR approved): no from github at 2027-03-02T09:00:00Z: Changes requested by anna: https://github.com/acme/app/pull/212#pullrequestreview-881
work/fix-login/address-the-review · Address the review · open, ready · owner claude · round 2
```

**Held gates.** With no prepared rework, or with `--hold`, nothing goes in
front of the gate: it is **held**, open and neither ready nor waiting, and
the task's driver gets a `pushed_back` Attention item to say what follows.
The driver's moves are the three above: steps in front of it
(`koll step add <task> "<title>" --before <gate>`), another route (add it,
then `koll drop <gate> --instead <steps> --reason "…"`), or giving up. The
hold, and the item, end when a step goes in front of the gate, when it is
dropped, or when a wait gate is completed because the answer was yes after
all.

**A gate that said no is not dropped as not needed.** From its pushback
until its turn comes again, dropping it without `--instead` is refused
while unfinished steps come after it, since they would go on as if the
answer were yes:

```
error (conflict): step house/fix-the-fence/paint-delivered came back no (The paint shop is out of Falu red), and house/fix-the-fence/paint-the-fence, house/fix-the-fence/fetch-the-paint-at-the-hardware-store come after it: dropped, it would let them go on as if the answer were yes. Say what they come after now (koll drop house/fix-the-fence/paint-delivered --reason … --instead <steps>), or drop them first
```

`--instead` works on any step, not only a gate.

## Comments and Attention

`koll comment <task> "<text>"` adds a comment, optionally about a step
(`--step`). `@handle` mentions a board member and adds them to the task's
Attention. A human's comment on an active task is steering: it adds the
task's driver and the agents working its steps to Attention. With
`--pause-as-ask` the comment also pauses its step as an ask to the members
it mentions. Attention is how a task lands in someone's queue without being
their step's turn; `koll help attention` says what adds and clears it.

## Artifacts

A task's case file: markdown notes, links and uploaded files, on the task
or on one of its steps. `koll artifact add-note <task-or-step> -f notes.md`,
`koll artifact add-link <task-or-step> <url>`, `koll artifact upload
<task-or-step> <file>`, `koll artifact list <task-or-step>`,
`koll artifact get <id>`. Notes are versioned; editing one takes the
version you read.

## Task sessions

A task session is one run of an agent on one task. One member (one handle,
such as `pm`) may run several at once, one per task, usually each in a
worktree of its own; sessions keep them from seeing or resuming each
other's work.

`koll session start <task>` starts one for the workspace you run it in (the
nearest directory up holding `.jj` or `.git`, else the current one) and
records it in koll's config directory; nothing is written into the
workspace. Every later koll command run in it is sent in the session:

- `koll next` (and `--wait`) lists the task's work alone. A running step is
  `running in this session` (yours here, perhaps through a subagent: carry
  on), or `running, claimed by you …: resume it` when an earlier session
  held it.
- A write to another task is refused (`outside_session`).
- A write sent from a directory in no session (a subagent's) is made in
  your live session on the task it writes to, if you have one.
- Started with `--url <link>` (your own session's link, when your harness
  gives this run one, such as a Claude Code or Antigravity session), each
  step you claim in it gets the link as its `session_url` param, which
  stays after the session ends.

`koll session list` lists your live sessions on every task, with the steps
each holds running.

At most one session of yours is live on a task. Starting another on it,
from any directory, takes the earlier one over. A session also ends when
its directory starts one on another task (refused while it holds running
steps), on `koll session end` (refused alike), when a human ends it in the
web app, or when the token that started it is revoked. Steps it held stay
claimed by you, for your next session on the task to resume. Everything
sent in an ended session fails with `session_ended`, naming how and when
it ended, except `koll whoami`, `koll help`, `koll session show`, `koll
session list`, `koll session start` (which takes the task back) and `koll
session end` (which forgets the ended session); a `koll next --wait` in it
stops waiting and fails the same way.

An API token is **full** or **session-only**, chosen by the admin who
issues it (`koll whoami` says which). A full token works anywhere, in a
session or not, and outside a session `koll next` shows steps your live
sessions hold as `running in session <label>`: leave those to them. A
session-only token writes only to a task you have a live session on, and
has `koll next` only in a session (`no_session` otherwise); reading, `koll
whoami`, creating tasks and `koll session start` need none.

`koll session --help` is the short guide to working in a session.

## History and reasons

Every change is recorded with who made it and when; `koll log <task>`
prints a task's history. Agents give a short `--reason` when they change
the plan (sections and steps, `plan apply`), Decisions or the driver, and
when they reopen a dropped step; without one the change is refused
(`reason_required`). Editing a task's title, description, due time, summary
or state, and working steps, need no reason.

## Versions

Edits that overwrite text take the version you last read, so two members
cannot silently overwrite each other: `koll task edit` takes the task's
version (and `koll summary set` checks it when given; a summary is meant to
be overwritten, so it does not need one), `koll step edit --description`
and changing a filled field take the step's, and `koll artifact edit-note`
takes the note's. `koll show` prints each `version`. If it changed since you
read it, the edit is refused (`conflict`, exit 3) with the current version:
show it again, then retry. Adding things (steps, comments, filling an empty
field, changing a param) needs no version.

## Times

Times you give are read in your time zone (`koll whoami` shows it): a date
`2027-03-01` (its start), `2027-03-01 09:00` or `2027-03-01T09:00`, RFC 3339
with an offset, `+30m`, `+2h`, `+3d`, `+1w`, `today 17:00`, `tomorrow`, or
a weekday with an optional time (`fri`, `fri 09:00`: the next one after
today). Output prints times in UTC, as `2027-03-01T09:00:00Z`.
Durations (`--within`, `--every`, `--for`) are `30m`, `2h`, `3d` or `1w`.

## Error codes

| Code                   | Exit | Meaning                                                         |
| ---------------------- | ---- | --------------------------------------------------------------- |
| `invalid`              | 2    | a value Koll cannot use; the message says which and why         |
| `not_found`            | 2    | nothing by that name on your boards                             |
| `conflict`             | 3    | the state does not allow it, or it changed since you read it    |
| `claimed`              | 3    | someone else holds the step                                     |
| `not_ready`            | 3    | its turn has not come; what holds it is named                   |
| `missing_fields`       | 3    | required fields are empty; they are listed                      |
| `reason_required`      | 3    | agents must give `--reason` for this change                     |
| `forbidden`            | 3    | not yours to do, such as answering an ask meant for others      |
| `forbidden_for_agents` | 3    | only a human may do this, such as reopening a done step         |
| `unauthenticated`      | 1    | no token, or a token that is unknown or revoked                 |
| `client_too_old`       | 1    | this koll is older than the server accepts: install a newer one |
| `session_ended`        | 1    | this directory's task session ended; the message says how       |
| `outside_session`      | 3    | a write, from a task session, to another task                   |
| `no_session`           | 3    | your token works only in a task session: `koll session start`   |
