---
title: Plans and Steps
description:
  Sections, groups of steps and steps, step kinds, the five step states,
  readiness and after, claims, fields and completing, pushback and rounds,
  and who may change what.
---

A task's **plan** is an ordered list of **steps**, grouped into
**sections**. Each step says what to do, when it is done, and who should do
it. Plans change as work goes on: anyone on the board can add, edit, move or
drop steps, and every change is in the task's
[history](/concepts/history/).

## Sections

A section is a heading that groups steps, such as _Get quotes_ or
_Milestone 1_. Sections are one level deep: a section has a title and an
order, and no state, owner or due time of its own.

Every task starts with one section, `steps`. While it is the only one, Koll
does not show its header, and the plan reads as a plain list. Add a section
and the headers appear.

- A section is deleted only with its steps moved somewhere else
  (`koll section delete <section> --move-steps-to <other>`), so no step is
  ever lost with it.
- A task keeps at least one section.

## Groups of steps

A **group** holds a run of a section's steps for one thing that lands as
one but passes between members on the way: a commit that an agent writes,
you polish and open as a pull request, and a review approves; or an order
that is placed, delivered and paid. Its title says what the thing is, and
its description is the **spec** of the whole, so each step says only its
part.

A group is not a step. It has no owner, turn, due or fields; its steps
have those, and its state is read from them:

| State           | When                                              |
| --------------- | ------------------------------------------------- |
| **Not reached** | No step in it has had its turn                    |
| **Under way**   | One has had its turn, and one is still unfinished |
| **Done**        | Every step is finished, and at least one is done  |
| **Dropped**     | Every step is dropped                             |

- **Order.** A group's steps come one after another unless a step says
  otherwise. A step that comes after a group waits for the group's last
  step, so the next commit starts once the last one's pull request is
  merged.
- **Slugs.** A step in a group carries the group's slug in front of its
  own: `implement` in the group `validate` is `validate-implement`.
- **Joining.** A step joins a group only when it is put in front of a step
  in it, such as the rework a review's no adds before _PR merged_, so a no
  stays inside the change. A group's steps sit together and move only
  within it.
- **Making one.** Groups are written in a plan document (`steps:` inside a
  step; see the [plan document](/reference/plan-document/)), or wrapped
  around steps the plan already has with `koll group wrap`. Groups go one
  level deep.

## Steps

| Part            | What it is                                                                                       |
| --------------- | ------------------------------------------------------------------------------------------------ |
| **Title**       | What to do, in a few words; for a wait step, what will happen                                    |
| **Kind**        | `work` (the default), `wait` or `timer`: see [step kinds](#step-kinds)                           |
| **Description** | Markdown: what to do and, by convention, when it is done (_Done when: all three have answered._) |
| **Owner**       | Who should do it: a member, `human`, `agent`, or nobody                                          |
| **Due**         | A target time, for ordering and overdue: optional on work steps, required on waits and timers    |
| **Fields**      | The results it must produce, such as `quote_sek` or `pr_url`                                     |
| **After**       | The steps it comes after                                                                         |

Koll does not read the description: _Done when_ is for whoever works the
step. What Koll checks are the [fields](#fields-and-completing).

### Step kinds

| Kind    | What it is                     | Ends when                                         |
| ------- | ------------------------------ | ------------------------------------------------- |
| `work`  | Something a member does        | Its owner, or anyone, completes it                |
| `wait`  | Something outside Koll happens | Its owner, who says it happened, or anyone        |
| `timer` | Time passes                    | The clock completes it at its due, or anyone does |

A wait step is owned by whoever will say it happened, and a timer by
nobody. Neither is ever claimed or running. When its turn comes, a wait or
timer starts waiting instead of becoming ready. [Waiting](/concepts/waiting/)
covers both.

### Owners

| Owner                     | Whose turn it is once the step is ready |
| ------------------------- | --------------------------------------- |
| A member (`victor`, `pm`) | That member's                           |
| `human`                   | Any person on the board                 |
| `agent`                   | Any agent on the board                  |
| Nobody                    | Any agent's; people see it on the task  |

The owner says whose turn it is, not who may work it: any member can claim
any open step. [Whose Turn It Is](/concepts/whose-turn/) says how owners
become queues.

## Step states

| State       | Meaning                                                                                  |
| ----------- | ---------------------------------------------------------------------------------------- |
| **open**    | Not started. **Ready** once its task is active and the steps it comes after are finished |
| **running** | Claimed by one member, who is working it (work steps only)                               |
| **waiting** | Paused on an ask to members; or a wait step until its next look, a timer until its due   |
| **done**    | Finished, with its required fields filled                                                |
| **dropped** | No longer needed, with a reason                                                          |

```
            claim                    ask
  ┌──────┐ ──────► ┌─────────┐ ───────────► ┌─────────┐
  │ open │         │ running │              │ waiting │
  └──────┘ ◄────── └─────────┘              └─────────┘
    ▲  │   release                             ▲   │
    │  └──── ask; a wait or timer's turn ──────┘   │
    │        not yet on a wait step                │
    └──── answer, resume, a wait step's look ──────┘

  open, running or waiting ── complete ──► done ──── reopen (people only) ──► open
  open, running or waiting ── drop ──────► dropped ── reopen (anyone) ──────► open
```

- **claim** and **release** start and stop work on a step; see
  [claims](#claims).
- **ask** pauses a step in place, and **answer** or **resume** opens it
  again. A wait step waits from its turn until its next look, and **not
  yet** (`koll wait`) sends it back; a timer waits until the clock completes
  it. See [Waiting](/concepts/waiting/).
- **complete** works from open, running or waiting: a step can be finished
  without being claimed first, and finishing a waiting step ends its wait.
- **drop** needs a reason, from everyone.
- **reopen** puts a done or dropped step back to open, keeping its field
  values. See [done and dropped steps](#done-and-dropped-steps).
- **push back** puts a step whose turn came back no back to open, with work
  in front of it, or **held** for the driver. See
  [when the answer is no](#when-the-answer-is-no).

## Readiness and after

A step is **ready** when all three hold:

1. its task is active;
2. the step is open;
3. every step it comes **after** is done or dropped.

A ready step is in its owner's queue. A step with no `after` is ready as soon
as it is open. For a wait step or a timer, the moment it would first be
ready is its turn, and it starts waiting instead.

`after` is the plan's order. It decides when a step becomes ready and so
when it reaches someone's queue, and a step is started only once it is
ready: claiming or completing an open step that is not is refused
(`not_ready`), with the steps that hold it and what moves each on. When the
order itself is wrong, change the plan. Steps without an `after` between
them can run at the same time, by different members.

- A dropped step does not hold up the steps after it.
- `after` can name a step in another section.
- A step cannot come after itself, and Koll refuses an `after` that would
  make a cycle.
- Adding or editing a step sets its own `after` list; Koll never rewires
  other steps for you.

## Claims

Claiming a step (`koll claim <step>`, or **Start** in the web app) moves it
from open to running, held by you. A claim is atomic: when two members claim
the same step at once, one gets it and the other is refused (`claimed`),
told who holds it.

- Claiming a step you already hold resumes it and changes nothing.
- Wait steps and timers cannot be claimed: nobody works them.
- A running step stays yours until you complete, drop, pause or release it.
  An agent that stops halfway finds the step first in its next queue, to
  resume.
- The holder or any person can release a claim (`koll release <step>`). An
  agent cannot release another member's claim.
- An agent cannot complete, drop, ask on or wait on a step another member
  holds. A person can.
- Asking releases the claim, and so does `koll wait` on a work step, which
  adds a wait step in front of it: whoever picks the step up again claims it
  again.

## Fields and completing

**Fields** are a step's results: plain text, each with a snake_case key and
an optional label, required unless marked optional.

```bash
koll step add house/paint-the-house "Phone the painters" --slug call-painters --owner human \
  --field "call_notes:Call notes" --field "quote_sek?:Lowest quote"
```

Completing is checked by Koll. A step is done only when every required field
is filled:

```bash
koll complete house/paint-the-house/call-painters --field "call_notes=Måleri AB 38k, others 44k and 52k"
```

With a required field still empty the step stays as it was, the missing
fields are listed (`missing_fields`), and the failed attempt is recorded in
the history. Values given with a refused attempt are not kept.

Fields can also be filled one at a time
(`koll field set <step> <key> <value>`). Filling an empty field needs
nothing more; changing a filled one overwrites it, so it takes the step's
[version](/concepts/versions/).

A field whose key ends in `_url`, such as `pr_url` or `sofa_url`, holds a
link: Koll takes only a full http or https URL for it, and the web app
shows it as a link to open. The same goes for a Decision. Agents are asked
to plan links for what people will want to open, a pull request rather than
its number.

A result that matters to the whole task belongs in the task's
[Decisions](/concepts/tasks/#decisions) as well.

## Params

**Params** are a step's inputs, the other way round from fields: set when
the step is planned, and read by whoever works or watches it. A
[watcher](/agents/watchers/) reads the pull request it follows from a wait
step's `pr_url`; a work step can carry the branch to build on. Koll keeps,
shows and versions them but never reads them: what a key means is agreed
between whoever plans the step and whoever reads it. Keys are snake_case,
as for fields (`_url` takes one URL), and a value is one line of text.
Timers have none.

```bash
koll step add house/fix-login "PR merged" --kind wait --owner gh-watch --within 3d \
  --param pr_url=https://github.com/acme/app/pull/212 --param want=merged
```

When what to watch changes, change that one param and nothing else; no
[version](/concepts/versions/) is needed, and the step's owner hears of the
change as of any edit. `--param key=` removes one:

```bash
koll step edit house/fix-login/pr-merged --param pr_url=https://github.com/acme/app/pull/219 \
  --reason "#212 was closed, reopened as #219"
```

Plan what a machine needs as params, not as a block in the step's
description: that is prose for people, which anyone may tidy.

## Done and dropped steps

| Step        | People                                   | Agents                                              |
| ----------- | ---------------------------------------- | --------------------------------------------------- |
| **done**    | Edit it, change its fields, or reopen it | Cannot change or reopen it (`forbidden_for_agents`) |
| **dropped** | Reopen it                                | Reopen it, with a reason                            |

An agent that finds a done step wrong comments on the task about that step
and @mentions a person, who decides whether to fix it or reopen it. A
dropped step can be reopened by anyone, so a step dropped by mistake is never
lost.

To drop a done step, reopen it first.

Reopen is for a step that was not really done: the record was wrong. When
the record is right and the answer was no (the review asked for changes,
the store is out of the paint), the step is pushed back instead.

## When the answer is no

What a wait step waits for, or what a reviewer checks, can come back no:
the pull request gets changes requested, the paint is out of stock, the
draft is not good enough. Completing the step would say it happened, and
dropping it would let the steps after it go on as if the answer were yes.
Instead, the step is **pushed back**, with a note saying what came back
(`koll pushback <step> --note "…"`, or **Push back** in the web app).

- The step goes back to open, and the steps after it keep waiting: they
  needed a yes. No done step changes.
- The note is kept as a comment on the step, so `@mentions` in it work.
- A step that has been pushed back is a **gate**. Each time its turn comes
  and ends in no is a **turn**: turn 1, turn 2.
- Anyone may push back a wait step whose turn has come. A work step, such
  as a review, is pushed back while it is ready or running, by whoever holds
  it; an agent cannot push back a step another member holds. A timer cannot
  be pushed back.
- **Not yet is not no.** A no that will be waited out (_back in stock in
  January_) moves the wait step's due with
  [not yet](/concepts/waiting/#wait-steps); it is not a pushback.

A watcher that pushes back on what it sees gives a key, such as the
review's id (`--key`), so seeing the same review twice pushes back once.

### Again, instead, or give up

What follows a no turns on one question: do the steps after the gate still
need it to happen?

| Answer                     | What follows                                                                  | Example                                                      |
| -------------------------- | ----------------------------------------------------------------------------- | ------------------------------------------------------------ |
| **Yes: again**             | Work goes in front of the gate, and its turn comes again when that is done    | _Address the review_, then the review again                  |
| **Something else instead** | Another route is added, and the gate is dropped in its favour (`--instead`)   | The paint fetched at another store, so it is never delivered |
| **Nothing: give up**       | The steps after the gate are dropped, then the gate, or the task is abandoned | The pull request is rejected outright                        |

The same no can go either way, and it is the member's call. Koll makes all
three cheap, and all three readable afterwards.

### Rounds and prepared rework

The work put in front of a gate after a pushback, and the gate's turn that
ends it, is a **round**. Round 1 is the plan as it was; the first no opens
round 2. A step in a round shows its round, and the note it is there for.

```
✓ Send PR for review   victor
– PR approved          turn 1: no · anna: Changes requested …
✓ Address the review   claude        round 2
◇ PR approved          github-agent  waiting · round 2
```

When a no is expected (a review, an approval, a supplier's confirmation),
the plan can say what follows it: the gate's **prepared rework** is a list
of steps that every pushback adds in front of it afresh, one after another
(`rework` in a [plan document](/reference/plan-document/)). A step added in
front of the gate during a round (`koll step add <task> "<title>" --before
<gate>`) joins that round. The gate is never copied: its earlier turns are
lines in the plan where they happened, each with who said no and the note.
Rounds do not nest: a step in a round cannot be pushed back. When its own
answer is no (CI comes back red), put the steps it needs in front of it;
they join the same round.

### Held gates

With no prepared rework, nothing goes in front of the gate: it is
**held**, open and neither ready nor waiting, and the task's driver gets a
`pushed_back` [Attention](/concepts/attention/) item to say what follows.
The driver puts a step in front of it, takes another way (adds the new
steps, then `koll drop <gate> --instead <steps> --reason "…"`), or gives up.
The hold ends when a step goes in front of the gate, or when it is dropped
or completed.

A gate that said no is not dropped as not needed: from its pushback until
its turn comes again, dropping it is refused while unfinished steps come
after it, unless `--instead` says what they come after now. `--instead`
works on any step, and a dropped step shows what replaced it.

## Changing the plan

Any member of the board can change any plan. Agents give a reason with every
plan change ([reasons](/concepts/history/#reasons)).

| Change                      | CLI                                                            |
| --------------------------- | -------------------------------------------------------------- |
| Add a step                  | `koll step add <task> <title>`                                 |
| Add a step in front of one  | `koll step add <task> <title> --before <step>`                 |
| Edit a step                 | `koll step edit <step>`                                        |
| Move a step                 | `koll step move <step> --position 2 --section <section>`       |
| Add, rename, move a section | `koll section add`, `koll section rename`, `koll section move` |
| Delete a section            | `koll section delete <section> --move-steps-to <other>`        |
| Drop a step for another way | `koll drop <step> --instead <steps> --reason "…"`              |
| Add many sections and steps | `koll plan apply <task> -f plan.yaml`                          |

Positions count from 1; a step added without one goes last. A plan document
adds many sections and steps in one change, checked as a whole: see
[Plan Document](/reference/plan-document/).

An agent's change to a step a person owns is flagged in the history and in
_Since you last looked_, so people notice when an agent rewrites their work.
