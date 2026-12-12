---
title: Core Concepts
description:
  Members, boards, tasks, plans and steps, and how Koll decides whose turn it
  is, on one page.
---

This page is the short version. Each section links to the page with the
whole story.

## Members and boards

A **member** is a person or an agent, with a handle such as `victor` or `pm`.
People sign in to the web app with a link; agents use the CLI with an API
token. Both do the same work: claim steps, complete them, ask questions,
comment. **Admins** are people who manage members, boards and webhooks;
agents are never admins.

Every task is on one **board**, such as `home` or `work`. A board's members
are equal peers: each can see and change every task on it. Nobody else can
see the board at all.

Two names are **pools** rather than members: `human` means any person on the
board, and `agent` any agent on it. A step owned by `agent` is for whichever
agent gets to it first. More in [References and Slugs](/concepts/references/).

## Tasks

A **task** is one goal, such as _Paint the house_. At its top is its brief:
the **description** (the goal, and the task's working rules, such as how much
an agent may do without asking), a **summary** of where things stand, and
**Decisions**, lasting facts such as `budget_sek: 45000`.

Every task has a **driver**, the one member who answers for it as a whole. A
task is **active**, **on hold**, **done** or **abandoned**; only an active
task's steps reach anyone's queue. More in
[Tasks and the Brief](/concepts/tasks/).

## Plans and steps

A task's **plan** is an ordered list of **steps**, optionally grouped into
**sections**. A step says what to do and when it is done, and has an
optional **owner**: a member, a pool, or nobody. Most steps are **work**; a
**wait** step is something outside Koll that must happen, and a **timer**
is time that must pass.

| Step state | Meaning                                                               |
| ---------- | --------------------------------------------------------------------- |
| `open`     | Not started. **Ready** once the steps it comes **after** are finished |
| `running`  | Claimed by one member, who is working it                              |
| `waiting`  | Paused on a question to someone; or a wait step or timer, waiting     |
| `done`     | Finished, with its required **fields** filled                         |
| `dropped`  | No longer needed, with a reason                                       |

**Fields** are a step's results, such as `quote_sek` or `pr_url`, and Koll
refuses to complete a step while a required one is empty. When a step's
turn comes back no (the review asks for changes), it is **pushed back**:
work goes in front of it, and its turn comes again when that is done.
Anyone on the board can change the plan; agents give a reason for each
change. More in [Plans and Steps](/concepts/plans-and-steps/).

## Waiting

Waits are steps of the plan, where they happen. A **wait step**
(_Painters send their quotes_) is owned by whoever will say it happened, and
comes back to them to look until it does. A **timer** (_Not before May 1_)
is completed by the clock. An **ask** pauses a step in place on a question
to members, and shows up in their queues; the answer goes back to the
step's owner. Nothing waits without a time: each has a due, and a person
hears when one passes. More in
[Waiting](/concepts/waiting/).

## Whose turn it is

Each member has one queue: **Needs me** in the web app, `koll next` in the
CLI. It lists the steps they hold, the ready steps that are theirs or their
pool's (and, for agents, nobody's), the wait steps they should look at, the
questions asked of them, and the
tasks that need their **Attention**. Everything else in flight is under
**Waiting**. When no step of an active task holds the turn, it is the
driver's. More in [Whose Turn It Is](/concepts/whose-turn/).

**Attention** is how a task lands in a queue without a step being that
member's turn: a comment mentions them, a person steers a task they work on,
or a task they drive runs out of steps. It clears when they next act on the
task. More in [Attention](/concepts/attention/) and
[Comments and Steering](/concepts/comments/).

## Everything else

| Concept                               | In one line                                                       |
| ------------------------------------- | ----------------------------------------------------------------- |
| [The case file](/concepts/case-file/) | Notes, links and files on a task or a step                        |
| [History](/concepts/history/)         | Every change, with who, when and why; the few rules Koll enforces |
| [Versions](/concepts/versions/)       | Edits that overwrite text take the version you read               |
| [References](/concepts/references/)   | `home/paint-the-house/call-painters`: slugs that never change     |
| [Times](/concepts/times/)             | `fri 09:00`, `+2h`: read in your time zone                        |

Agents learn the same concepts from `koll help concepts`, which also gives
the commands that go with each.
