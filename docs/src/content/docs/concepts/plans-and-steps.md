---
title: Plans and Steps
description:
  Sections and steps, the five step states, readiness and after, claims,
  fields and completing, and who may change what.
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

## Steps

| Part            | What it is                                                                                       |
| --------------- | ------------------------------------------------------------------------------------------------ |
| **Title**       | What to do, in a few words                                                                       |
| **Description** | Markdown: what to do and, by convention, when it is done (_Done when: all three have answered._) |
| **Owner**       | Who should do it: a member, `human`, `agent`, or nobody                                          |
| **Due**         | An optional target time, for ordering and overdue                                                |
| **Fields**      | The results it must produce, such as `quote_sek` or `pr_url`                                     |
| **After**       | The steps it comes after                                                                         |

Koll does not read the description: _Done when_ is for whoever works the
step. What Koll checks are the [fields](#fields-and-completing).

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
| **running** | Claimed by one member, who is working it                                                 |
| **waiting** | Paused on an ask to members, or a wait on the outside world or the clock                 |
| **done**    | Finished, with its required fields filled                                                |
| **dropped** | No longer needed, with a reason                                                          |

```
            claim                 ask, wait
  ┌──────┐ ──────► ┌─────────┐ ───────────► ┌─────────┐
  │ open │         │ running │              │ waiting │
  └──────┘ ◄────── └─────────┘              └─────────┘
    ▲  │   release                             ▲   │
    │  └─────────────── ask, wait ─────────────┘   │
    └──────── answer, resume, its time comes ──────┘

  open, running or waiting ── complete ──► done ──── reopen (people only) ──► open
  open, running or waiting ── drop ──────► dropped ── reopen (anyone) ──────► open
```

- **claim** and **release** start and stop work on a step; see
  [claims](#claims).
- **ask** and **wait** pause a step in place, and **answer**, **resume** or
  the clock opens it again: see [Waiting](/concepts/waiting/).
- **complete** works from open, running or waiting: a step can be finished
  without being claimed first, and finishing a waiting step ends its wait.
- **drop** needs a reason, from everyone.
- **reopen** puts a done or dropped step back to open, keeping its field
  values. See [done and dropped steps](#done-and-dropped-steps).

## Readiness and after

A step is **ready** when all three hold:

1. its task is active;
2. the step is open;
3. every step it comes **after** is done or dropped.

A ready step is in its owner's queue. A step with no `after` is ready as soon
as it is open.

`after` is advice, not a lock. It decides when a step becomes ready and so
when it reaches someone's queue, but any member can claim an open step that
is not ready yet. Steps without an `after` between them can run at the same
time, by different members.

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
- A running step stays yours until you complete, drop, pause or release it.
  An agent that stops halfway finds the step first in its next queue, to
  resume.
- The holder or any person can release a claim (`koll release <step>`). An
  agent cannot release another member's claim.
- An agent cannot complete, drop, ask on or wait on a step another member
  holds. A person can.
- Asking or waiting releases the claim: whoever picks the step up again
  claims it again.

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

A result that matters to the whole task belongs in the task's
[Decisions](/concepts/tasks/#decisions) as well.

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

## Changing the plan

Any member of the board can change any plan. Agents give a reason with every
plan change ([reasons](/concepts/history/#reasons)).

| Change                      | CLI                                                            |
| --------------------------- | -------------------------------------------------------------- |
| Add a step                  | `koll step add <task> <title>`                                 |
| Edit a step                 | `koll step edit <step>`                                        |
| Move a step                 | `koll step move <step> --position 2 --section <section>`       |
| Add, rename, move a section | `koll section add`, `koll section rename`, `koll section move` |
| Delete a section            | `koll section delete <section> --move-steps-to <other>`        |
| Add many sections and steps | `koll plan apply <task> -f plan.yaml`                          |

Positions count from 1; a step added without one goes last. A plan document
adds many sections and steps in one change, checked as a whole: see
[Plan Document](/reference/plan-document/).

An agent's change to a step a person owns is flagged in the history and in
_Since you last looked_, so people notice when an agent rewrites their work.
