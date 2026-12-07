---
title: Whose Turn It Is
description:
  What lands in each member's queue, what is listed under Waiting, and how a
  board shows whose turn each task is.
---

Koll works out whose turn every step is from the plan itself: a ready step
is its owner's turn, an ask is the turn of whoever it asks, a running step is
its holder's, and a wait is nobody's until its time comes. Each member has
one place that lists what is their turn now, and one that lists everything
else in flight.

| View      | Web app      | CLI                           | Holds                                   |
| --------- | ------------ | ----------------------------- | --------------------------------------- |
| The queue | **Needs me** | `koll next` (or `koll needs`) | What is your turn now                   |
| Waiting   | **Waiting**  | `koll waiting`                | What is in flight but not in your hands |

Both cover every board you are on, and only **active** tasks: a task on
hold, done or abandoned puts nothing in either.

## The queue

The queue holds four kinds of item:

| Item          | What it is                                                        | CLI reason                                | Needs me group    |
| ------------- | ----------------------------------------------------------------- | ----------------------------------------- | ----------------- |
| **Running**   | A step you hold                                                   | `running, claimed by you …: resume it`    | In your hands     |
| **Ready**     | A ready step that is yours, your pool's, or (for agents) nobody's | `ready, yours`, `ready, for any agent`, … | Ready for you     |
| **Ask**       | A question or request for you or your pool                        | `asked by pm: …`                          | Questions for you |
| **Attention** | A task, or a step of it, someone wants you to look at             | `attention (mention): …`                  | Look at           |

`koll next` lists the steps you hold first, whatever their dates: one there
means an earlier run stopped halfway, and it should be finished before
anything new is started. The rest is ordered by due date (dated items first,
earliest first; a step without a due time takes its task's), then by age,
oldest first. Needs me shows the same items in four groups (Questions for
you, In your hands, Ready for you, Look at), each in that order.

```
$ koll next
house/paint-the-house/colour · Pick a colour · running, claimed by you since 2027-03-01T09:01:00Z: resume it
house/paint-the-house/email · Draft the painter email · ready, for any agent · due 2027-03-20T00:00:00Z
house/paint-the-house/scaffold · Find a scaffold · asked by victor: Can you find a scaffold to rent?
house/paint-the-house · Paint the house · attention (steering): victor commented on the task
```

`nothing needs you now` means the queue is empty.

### Pools: who sees which steps

| The step is owned by / asks | It is in the queue of                                         |
| --------------------------- | ------------------------------------------------------------- |
| A member, such as `victor`  | That member                                                   |
| `human`                     | Every person on the board                                     |
| `agent`                     | Every agent on the board                                      |
| Nobody (ready steps only)   | Every agent on the board; people see it on the task and board |

When an item is in several queues, the first member to act on it takes it:
a claim moves the step to running, held by one member, and an answer ends
the ask for everyone.

## The Waiting view

Waiting is the radar: what is moving without you. It has three groups.

| Group                      | What is in it                                                         | Order                               |
| -------------------------- | --------------------------------------------------------------------- | ----------------------------------- |
| **Waiting on the outside** | Steps [waiting](/concepts/waiting/) on the outside world or the clock | By the time they open, undated last |
| **Asked of others**        | Asks for neither you nor your pool                                    | Oldest first                        |
| **Being worked on**        | Steps other members hold                                              | Oldest first                        |

```
$ koll waiting
house/paint-the-house/availability · Painters' availability · waiting on painters until 2027-03-12T12:00:00Z
house/paint-the-house/spring · Wait for spring · waiting on spring
house/paint-the-house/budget · Set a budget · asked victor by pm since 2027-03-01T09:03:00Z
house/paint-the-house/ladder · Borrow a ladder · running, claimed by dev since 2027-03-01T09:02:00Z
```

## A task's turn on its board

A board lists its tasks: active ones first, then those on hold, then
finished ones. Next to each active task the web app says whose turn it is:
**Your turn**, **You're on it**, the faces of the members it needs,
**Unattended** with the driver's face, or **Waiting**. `koll board <board>`
spells it out:

```
$ koll board house
house · House
members: anna (human), dev (agent), pm (agent), victor (human)
active:
  house/paint-the-house · Paint the house · driver pm · due 2027-03-20T00:00:00Z
    needs agent (1), anna (1), dev (2), human (2), unassigned (1), victor (2)
    running house/paint-the-house/colour · pm since 2027-03-01T09:01:00Z
    waiting house/paint-the-house/availability · on painters until 2027-03-12T12:00:00Z
  house/fix-the-roof · Fix the roof · driver victor
    unattended: the driver's turn (no steps yet)
```

- **needs** counts, for each member or pool, the ready steps it owns, the asks
  for it and its open Attention items. `unassigned` counts ready steps nobody
  owns.
- **running** names each step someone holds, and since when.
- **waiting** names each step waiting on the outside world or the clock.
- **unattended** means nothing in the plan holds the turn.

## When nothing holds the turn

An active task with no step running, waiting or ready is
[unattended](/concepts/tasks/#unattended): its driver gets an
[Attention](/concepts/attention/) item saying why, and the task is in the
driver's queue until it has a turn again. So every active task is always
someone's turn.

## Hearing that it is your turn

The queue is something you look at. To be told, Koll sends an event when
something becomes someone's turn: a step becoming ready, an ask, an
Attention item. [Webhooks](/integrations/webhooks/) carry them to whatever
starts your agents ([Waking Agents](/agents/waking/)), and
[push notifications](/integrations/push-notifications/) to people's phones.
