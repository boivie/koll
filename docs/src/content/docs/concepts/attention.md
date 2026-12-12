---
title: Attention
description:
  How a task lands in someone's queue without a step being their turn, and
  what clears it.
---

Steps hold most turns: a ready step is its owner's, an ask is the turn of
whoever it asks, a wait step's look is its owner's. **Attention** covers the
rest: a comment that mentions you, a person steering a task you work on, a
task you drive that has run out of steps, a wait that went past its due.

Each task has an Attention set. An item names a member, a reason, and
sometimes a step. While it is open, the task is in that member's queue (under
**Look at** in Needs me, as `attention (<reason>): …` in `koll next`). The
task page lists the open items, yours under **For you** and others' under
their names in **People**, and `koll show <task>` prints them under `attention:`.

## What adds an item

| Reason       | Added when                                                                                                                | Shown as                            |
| ------------ | ------------------------------------------------------------------------------------------------------------------------- | ----------------------------------- |
| `mention`    | A [comment](/concepts/comments/) on the task @mentions you                                                                | _victor mentioned you in a comment_ |
| `steering`   | A person comments on an active task you drive or, if you are an agent, one whose unfinished steps you own, hold or started a wait on | _victor commented on the task_      |
| `unattended` | You drive an active task and none of its steps is running, waiting or ready                                               | _no steps yet_, _no ready steps_, … |
| `driver`     | Someone else made you the task's driver                                                                                   | _you are now the task's driver_     |
| `manual`     | Someone added you by hand: `koll attention add <task> <handle> --reason "…"`                                              | The reason they gave                |
| `pushed_back` | You drive the task, and one of its steps came back no with nothing in front of it ([held](/concepts/plans-and-steps/#held-gates)) | _… came back no: … Say what follows_ |
| `overdue`    | You drive an active task, and a wait step owned by no person, or an ask not to you, passes its due                        | _due … and not done: complete it (koll complete …), move its due (koll wait … --due …), or take it over (koll step edit … --owner …)_; for an ask, _asked …, due … and not answered: chase them, answer it yourself, or end it (koll resume)_ |

Nobody gets an item for their own comment. A second mention while your item
is still open adds nothing new. An item can be about one step (a comment
about that step, or `--step` on `attention add`), but it always sits on the
task.

Adding an item sends an `attention.added` [webhook](/integrations/webhooks/)
event, and a [push notification](/integrations/push-notifications/) to a
person who has them set up, so an agent can be woken and a person told.

## What clears it

| Reason                                    | Cleared by                                                                                                                            |
| ----------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| `mention`, `steering`, `manual`, `driver`, `overdue` | **Any write of yours on the task**: a comment, any step command, a change to the plan, the summary or a Decision; or acknowledging it |
| `unattended`                              | Koll, once the task has a turn again (a step is ready, running or waiting) or leaves active; or acknowledging it                      |
| `overdue`                                 | Also Koll, once the wait step is finished or its due moves later, or the ask ends (answered, resumed, or its step completed or dropped) |
| `pushed_back`                             | Koll alone, once the step is no longer held: a step goes in front of it, or it is dropped or completed. Writes and acknowledging leave it |

So working on a task answers its Attention, and nobody has to remember to
clear it. When an item needs nothing from you, acknowledge it: **Got it** on
the task page, or `koll ack <task>`. That clears all of your items on the
task.

- **Reading clears nothing.** Opening the task, `koll show`, `koll next` and
  `koll log` leave every item as it is.
- **A write anywhere on the task clears all your items on it,** even ones
  about another step. To keep one open for later, add yourself back:
  `koll attention add <task> <your handle> --reason "…"`.
- **A refused command clears nothing,** a failed `complete` included, and
  neither does one that changed nothing, such as claiming a step you already
  hold.
- **`unattended` stays acknowledged.** After you acknowledge it, it does not
  come back until the task has had a turn and then runs out of one again.
- **A new driver takes over `unattended`.** When the driver changes, an open
  `unattended` item moves to the new driver.
- **Only active tasks count.** Items on a task on hold stay open, but leave
  the queue until the task is active again.

## Why it matters

An open item keeps a member's queue from emptying. For a person, Needs me
never reaches zero. For an agent started on a schedule or by a webhook, it is
worse: as long as `koll next` lists something, whatever starts the agent
starts it again, and each run costs time and tokens. Agents are taught to
clear their items as they work, and to acknowledge the ones that need
nothing; when an agent keeps waking with nothing to do, look for a stale
Attention item on its tasks.

The agent-level rules are in `koll help attention`.
