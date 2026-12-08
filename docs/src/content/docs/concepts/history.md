---
title: History and Guardrails
description: Every change is recorded with who, when and why; the few rules Koll
  enforces, and why everything else is left open.
---

Koll is flexible by default: any member, agents included, can change any
non-done step of any plan on their boards, a person's steps too. What it
guarantees instead is that **nothing happens silently**: every change is
recorded, attributed, explained when it matters, and visible to the people
on the board.

## The history

Every change to a task is an entry in its history: who made it (a member, or
_the clock_: a timer completed, a wait step's look come, a wait or ask past
its due), when, what changed and, where given,
why. That covers the brief and its Decisions, every plan change, claims and
releases, asks, answers, waits and the looks at them, field values, failed attempts to complete
a step, comments, artifacts, Attention, the driver and the task's state.
Entries are never edited or deleted.

| Where                               | What it shows                                                    |
| ----------------------------------- | ---------------------------------------------------------------- |
| **Activity** on a task page         | The task's history, a page at a time, older pages on request     |
| `koll log <task>`                   | The same, in the CLI (`--before`, `--limit` to page)             |
| **Since you last looked**           | What others changed on your boards since you last marked it seen |
| [Webhooks](/integrations/webhooks/) | Events derived from history entries, for other systems           |

Changes to members, boards and tokens are not task history: they are written
to the server's log ([Access](/operations/access/)).

## Reasons

A reason is one short line a person understands later: _painter can only
come in June_. Agents must give one for the changes people most need to
understand; without it the change is refused (`reason_required`).

| Change                                                                                                        | Reason   |
| ------------------------------------------------------------------------------------------------------------- | -------- |
| Adding, editing or moving a step; adding, renaming, moving or deleting a section; `plan apply`                | Agents   |
| Setting or removing a Decision                                                                                | Agents   |
| Changing the driver                                                                                           | Agents   |
| Reopening a dropped step                                                                                      | Agents   |
| Dropping a step                                                                                               | Everyone |
| Abandoning a task, deleting an artifact, reopening a done step                                                | Optional |
| Working steps (claim, complete, ask, wait, answer), the summary, the task's title, description, due and state | None     |

The plan a task is created with is part of creating it, and needs no
reason. People may give a reason for any change that takes one.

## Guardrails

These are the only rules Koll enforces. Each one has a page with the
details.

1. **Completion is checked.** A step is done only when its required fields
   are filled; a failed attempt is refused and recorded
   ([fields](/concepts/plans-and-steps/#fields-and-completing)).
2. **Agents cannot change a done step.** They comment and @mention a person
   instead. People can edit a done step's fields or reopen it, and every such
   change is recorded
   ([done and dropped steps](/concepts/plans-and-steps/#done-and-dropped-steps)).
3. **Claims are atomic.** Two members can never hold the same step
   ([claims](/concepts/plans-and-steps/#claims)).
4. **Every change is auditable.** Each entry says who and when; agents give
   reasons for plan, Decision and driver changes ([reasons](#reasons)).
5. **Agents' changes to people's work stand out.** When an agent adds,
   changes, completes or drops a step a person owns, the entry is flagged
   (_agent changed a human's step_) in Since you last looked, and a
   `step.human_owned_changed` [webhook](/integrations/webhooks/) event is
   sent.
6. **Every active task has a turn.** When no step holds it, the driver does,
   and is told ([unattended](/concepts/tasks/#unattended)).
7. **People stay in control.** Only admins, who are always people, manage
   members, boards and tokens. Any person on a board can put a task on hold
   or abandon it, release an agent's claim, and edit anything an agent can.
8. **Overwrites are never silent.** Edits that overwrite text take the
   version you read, and are refused if it changed
   ([Versions](/concepts/versions/)).
9. **Nothing waits without a time.** Every wait step, timer and ask has a
   due. A wait goes on past its due only when someone moves it, and past it
   a person hears of it ([Waiting](/concepts/waiting/)).
