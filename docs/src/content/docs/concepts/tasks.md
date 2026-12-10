---
title: Tasks and the Brief
description:
  What a task holds, who drives it, the four task states, and the ways to
  create one.
---

A **task** is one goal on one board, such as _Paint the house_ or _Ship
dark mode_. It has a brief at the top, a driver, a state, a
[plan](/concepts/plans-and-steps/), [comments](/concepts/comments/), a
[case file](/concepts/case-file/) and a [history](/concepts/history/).

## The brief

The brief is what a person returning to the task, or an agent starting a
fresh run, reads first. `koll show <task>` prints it before the plan, and the
web app shows its summary under the task's title.

| Part            | What it holds                                                             |
| --------------- | ------------------------------------------------------------------------- |
| **Title**       | The goal, in a few words                                                  |
| **Description** | The goal in full, and the task's working rules                            |
| **Summary**     | Where things stand now, in one to three sentences                         |
| **Decisions**   | Lasting facts and choices, as `key: value`                                |
| **Due**         | An optional target time, for ordering and for showing the task as overdue |

### Description: the task's working rules

The description is where you tell agents how to work on this task: how much
they may do without asking, what they must never do, where the code lives.
Agents are told to read it before they act.

```markdown
Exterior, summer 2027. Budget at most 45 000 SEK.

The PM may contact painters by email drafts only; a human sends them.
Ask victor before booking anything.
```

### Summary

The summary is a snapshot, rewritten as things change: _Got 1 of 3 painter
quotes at 42k SEK; waiting on the other two by Friday._ Agents are asked to
keep it current after each milestone. It is meant to be overwritten, so it
needs no [version](/concepts/versions/) unless you want the check.

### Decisions

Decisions are the facts later steps depend on: `chosen_colour: Falu red`,
`budget_sek: 45000`. They live on the task, not on a step, so a step's
routine outputs never overwrite them. Keys are snake_case; values are text.

A step's results go in its [fields](/concepts/plans-and-steps/#fields-and-completing)
instead. When an answer or a result settles something for the whole task,
record it as a Decision too.

Agents give a reason when they set or remove a Decision
([reasons](/concepts/history/#reasons)).

## The driver

Every task has one **driver**: the member who answers for the task as a
whole. It is always one specific member, a person or an agent, never the
`human` or `agent` pool.

- **Who it is.** The member who creates the task, unless they name another
  member of the board. A task an agent manages is often driven by a
  project-manager agent such as `pm`.
- **What it means.** The driver does not own the steps, and may own none of
  them. The driver holds the turn only when no step does: then the task is
  [unattended](#unattended) and it is the driver's turn to plan what comes
  next or close the task.
- **Handing over.** Any member can make another board member the driver
  (`koll driver set <task> <handle>`, or the task page). Agents give a
  reason. The new driver gets an [Attention](/concepts/attention/) item,
  unless they made the change themselves.

## Task states

| State         | What it means                     | Its steps in queues                                |
| ------------- | --------------------------------- | -------------------------------------------------- |
| **active**    | Live work                         | Ready steps, asks and Attention items show up      |
| **on hold**   | Being planned, or paused          | Hidden from every queue; each step keeps its state |
| **done**      | Finished                          | Hidden                                             |
| **abandoned** | Given up, with an optional reason | Hidden                                             |

A new task is active unless it is created on hold. Any member can move a task
to any state, and back:

```bash
koll task hold house/paint-the-house
koll task activate house/paint-the-house
koll task done house/paint-the-house
koll task abandon house/paint-the-house --reason "Selling the house instead"
```

Putting a task on hold is the way to keep a draft plan from starting: its
steps keep their states but leave every queue until the task is active again.
A task on hold gives no step its turn, so no wait step or timer starts
waiting. Those already waiting go on: a timer's due can pass, and the clock
completes it; a wait step's look can come, and it is ready for its owner
once the task is active again. An overdue wait or ask is reported when the
task is active again.

## Unattended

An active task is **unattended** when none of its steps is running, waiting
or ready. Nothing in the plan holds the turn, so it is the driver's: Koll adds
the driver to the task's Attention with one of three reasons.

| Reason                                                      | When                                                      |
| ----------------------------------------------------------- | --------------------------------------------------------- |
| _no steps yet_                                              | The task has no steps                                     |
| _all steps done: mark the task done or plan the next phase_ | Every step is done or dropped                             |
| _no ready steps_                                            | The open steps all come after steps that are not finished |

The driver then plans more steps, marks the task done, asks a person what
next, or hands the task to someone else. The item clears by itself as soon as
the task has a turn again (a step is ready, running or waiting) or leaves
active. A driver who acknowledges it is not asked again until the task has
had a turn in between. [Attention](/concepts/attention/) has the details.

So every active task always has a turn: a step's, or its driver's.

## Creating a task

| How                  | Web app (**New task**) | CLI                                                        | What you get                                         |
| -------------------- | ---------------------- | ---------------------------------------------------------- | ---------------------------------------------------- |
| From a sentence      | **Describe it**        | `koll task create --board house "I want …"`                | A task with one step for an agent: scope it          |
| With a title         | **Blank**              | `koll task create --board house --title "Paint the house"` | An empty plan; you add the steps                     |
| From a plan document | —                      | `koll task create -f plan.yaml`                            | The task with its whole plan, sections and Decisions |

With a title or a sentence, `--driver`, `--due` and `--hold` set the driver,
the due time and whether the task starts on hold; a plan document has keys
for them instead.

### From a sentence

Write what you want, as you would to a colleague:

```bash
koll task create --board house "I want my house painted next year. Budget about 45k."
```

Koll makes the task from a starter template:

- the sentence becomes the description;
- its first sentence (up to 80 characters) becomes the title, here _I want my
  house painted next year_;
- the plan is one step, `scope-this-task`, _Scope this task and propose a
  plan_, owned by `agent`.

The step's description tells the agent what to do: read the task, ask a
person what it needs to know (the driver; else the person who created the
task; else any person on the board), record the answers as Decisions, draft
a plan, keep it from starting until a person approves it, and set the
summary. The first agent that runs [`koll next`](/concepts/whose-turn/)
picks it up.

### From a plan document

A plan document is YAML or JSON with the task, its Decisions and its whole
plan. Koll checks it as a whole and creates nothing until every mistake is
fixed. See [Plan Document](/reference/plan-document/).
