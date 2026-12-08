---
title: Comments and Steering
description:
  Comments on tasks and steps, @mentions, steering an agent's work, and
  pausing a step as a question from a comment.
---

Anyone on the board can comment on a task, or on one of its steps. Comments
are how people steer work in progress (new context, a change of direction, a
nudge) without editing the plan themselves, and how agents explain
themselves or flag a problem.

```bash
koll comment house/paint-the-house "Skip the north wall, we replace that siding in 2029."
koll comment house/paint-the-house "The number on the website is wrong." --step call-painters
```

In the web app, the task page and each step have a comment box. A comment
cannot be edited or deleted once posted: it is part of the task's
[history](/concepts/history/).

## Mentions

`@handle` in a comment mentions a member, and gives them an
[Attention](/concepts/attention/) item: the task is in their queue until
they act on it or acknowledge it. In the web app, typing `@` offers the
board's members.

| You write                                         | Who is told                                                                                      |
| ------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| `@victor`, a member of the board                  | victor                                                                                           |
| A handle that is not on the board, or is disabled | Nobody; the CLI lists it as `not on the board, so not told`                                      |
| `@human`, `@agent`                                | Nobody: a pool cannot be mentioned. Use an [ask](/concepts/waiting/) to put a question to a pool |
| Your own handle                                   | Nobody                                                                                           |
| `victor@example.com`                              | Nobody: an `@` inside a word or an address is not a mention                                      |

Handles are matched without regard to case.

## Steering

A comment from a **person** on an **active** task steers it. Besides anyone
it mentions, it adds to Attention:

- the task's driver;
- every agent that owns an unfinished step of the task by handle, holds one,
  or started one of its current waits (an ask, a wait step, or a not yet on
  one).

The comment's author is never added, and neither is anyone the comment
already mentions. An agent's comment does not steer, and neither does a
comment on a task that is on hold, done or abandoned.

```
$ koll comment house/paint-the-house "Skip the north wall, we replace that siding in 2029."
commented on house/paint-the-house (comment 1)
steering: pm
```

The agent finds the task in its queue as `attention (steering): victor
commented on the task`. It is expected to read the comment and change what it
asks for (the plan, the summary, the Decisions), and to reply when there is
something to say. Its next write on the task clears the item. You do not need
to mention the agent: steering reaches it.

## Pausing a step from a comment

A comment about a step that mentions people can also pause that step as an
[ask](/concepts/waiting/#asks-waiting-on-a-member) to them, with the comment
as the question. In the web app, tick **Also pause this step as waiting on
them, until they answer**; in the CLI, add `--pause-as-ask`:

```bash
koll comment house/paint-the-house "@victor which number should I use?" --step call-painters --pause-as-ask
```

```
commented on house/paint-the-house/call-painters (comment 3)
mentioned: victor
house/paint-the-house/call-painters is waiting for an answer from victor
```

It needs a step (`--step`), and at least one mention of a board member
other than you. The step must be open or running; the ask releases any claim
on it, as every ask does. The ask is due in two days.

## When an agent finds a done step wrong

Agents cannot change a done step. An agent that finds one wrong comments on
the task about that step and mentions a person, who can fix the step's
fields or reopen it:

```bash
koll comment house/paint-the-house "@victor the quote in call-painters is for the wrong house" --step call-painters
```
