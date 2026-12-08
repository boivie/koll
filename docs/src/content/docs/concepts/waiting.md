---
title: "Waiting: ask and wait"
description:
  How a step pauses on a person, the outside world or the clock, and how it
  opens again.
---

A step that cannot go on right now is paused in place: it moves to
**waiting**, and says what it waits on. There is one waiting state for every
kind of pause, instead of separate _blocked_, _snoozed_ and _waiting for
reply_ states, so a paused step always answers the question "waiting on
what?".

| Pause    | Waits on                              | Shows up                             | Ends when                                                |
| -------- | ------------------------------------- | ------------------------------------ | -------------------------------------------------------- |
| **ask**  | Members: a question or a request      | In the queue of everyone asked       | Someone answers, or anyone resumes it                    |
| **wait** | The outside world, the clock, or both | In nobody's queue; under **Waiting** | Its time comes, or anyone resumes, completes or drops it |

Pausing a step releases any claim on it. Anyone on the board may pause a
step that is open or running, except that an agent cannot pause a step
another member holds. A step is paused once at a time: end one wait before
starting another.

## Ask: waiting on a member

An **ask** puts one question or request to one or more members, and the step
waits for the answer:

```bash
koll ask house/paint-the-house/colour --to victor --prompt "Which colour, and what is the budget?"
```

- **Whom to ask.** A member of the board by handle (`victor`), a pool
  (`human` for any person on the board, `agent` for any agent), or several
  (`--to victor,anna`). The ask shows up in each of their queues.
- **What to ask.** Anything from a yes-or-no question to a phone script. An
  agent asks when it needs a decision, information it cannot find, an action
  in the real world, or help getting unstuck, rather than guessing.
- **Who may answer.** Anyone the ask is for (a named member, or any member of
  a named pool), and any person on the board. In the web app the question is
  under **Questions for you** in Needs me; in the CLI,
  `koll answer <step> "<answer>"`.
- **What the answer does.** It is stored on the step word for word, and the
  step opens again. It is the turn of the step's owner, who turns the answer
  into fields, [Decisions](/concepts/tasks/#decisions) or plan changes. For
  a step owned by `agent` or by nobody, any agent may pick it up.

Past asks and their answers stay on the step (`koll show <step>`, or the step
page).

An ask is one question, not a conversation. For a follow-up, ask again; for a
discussion, [comment](/concepts/comments/) on the task.

## Wait: the outside world and the clock

A **wait** pauses a step on something outside Koll, on the clock, or both:

| Flag      | What it says                                | Example                                  |
| --------- | ------------------------------------------- | ---------------------------------------- |
| `--on`    | What the step waits on                      | `--on "3 painters for quotes"`           |
| `--until` | When it opens again by itself               | `--until "fri 09:00"`, `--until +1h`     |
| `--note`  | Anything worth knowing meanwhile (optional) | `--note "Chase them by phone on Friday"` |

Give `--on`, `--until` or both. `--until` must be in the future, and is read
in your time zone ([Times](/concepts/times/)).

A waiting step leaves every queue, so it makes no noise. It is listed under
**Waiting** in the web app and by `koll waiting`, and in the task's turn on
its board ([Whose Turn It Is](/concepts/whose-turn/#the-waiting-view)).

- **With `--until`**, the step opens again by itself at that time and is
  back in its owner's queue (once the steps it comes after are finished).
  Its owner hears of it like any step becoming ready: through
  [webhooks](/integrations/webhooks/) and
  [push notifications](/integrations/push-notifications/). If the server was
  down at that time, it catches up when it starts again.
- **Without `--until`**, it waits until someone ends it.

A wait with a time is also how an agent checks back on something: wait
`--until +1h`, and when the step opens, check, then complete it or wait
again.

## Ending a wait early

| To                                | Do                                                                                      |
| --------------------------------- | --------------------------------------------------------------------------------------- |
| Open the step again               | `koll resume <step>`, or **Resume** on the step. Works on an ask too, without an answer |
| Finish it, because the reply came | `koll complete <step> --field …`: the wait ends with it                                 |
| Give it up                        | `koll drop <step> --reason …`: the wait ends with it                                    |

Anyone on the board may do any of these. A waiting step cannot be claimed:
open it first.

## Putting a step off

To keep a step out of the way until a date, plan a timer in front of it.
The clock completes the timer at its time, and the step after it is ready
then:

```bash
koll step add house/paint-the-house "Not before spring" --slug spring --kind timer --until 2028-04-15
koll step add house/paint-the-house "Paint the house" --after spring
```

A timer can also wait a while from its turn, when the steps before it are
finished: `--for 2d`. In a [plan document](/reference/plan-document/) a
timer is a step with `kind: timer` and `until` or `for`.

## Asking from a comment

A comment about a step that @mentions people can also pause that step as an
ask to them, with the comment as the question: tick **Also pause this step
as waiting on them, until they answer** in the web app, or
`koll comment <task> "@victor which number should I use?" --step call --pause-as-ask`.
See [Comments and Steering](/concepts/comments/#pausing-a-step-from-a-comment).

## Example: painting the house

The task _Paint the house_ has two steps for the agent `pm`: _Pick a colour_
(`colour`, with a field `colour`) and _Get quotes_ (`quotes`, with a field
`quotes`). Here `pm`'s time zone is UTC and today is Monday 1 March 2027.

The colour is victor's choice, so `pm` asks him:

```bash
koll claim house/paint-the-house/colour
koll ask house/paint-the-house/colour --to victor --prompt "Which colour, and what is the budget?"
```

```
house/paint-the-house/colour is waiting for an answer from victor
```

The question is in victor's Needs me, and `koll needs` prints:

```
house/paint-the-house/colour · Pick a colour · asked by pm: Which colour, and what is the budget?
```

He answers:

```bash
koll answer house/paint-the-house/colour "Falu red. At most 45000 SEK."
```

```
answered house/paint-the-house/colour (open, ready)
```

The step is open again and back in `pm`'s queue. `pm` reads the answer
(`koll show house/paint-the-house/colour`), records the budget as a Decision
and completes the step:

```bash
koll claim house/paint-the-house/colour
koll decision set house/paint-the-house budget_sek 45000 --reason "victor's answer"
koll complete house/paint-the-house/colour --field "colour=Falu red"
```

Meanwhile `pm` emails three painters. The replies will take days, so the
quotes step waits on them, until Friday morning at the latest:

```bash
koll claim house/paint-the-house/quotes
koll wait house/paint-the-house/quotes --on "3 painters for quotes" --until "fri 09:00" --note "Chase anyone who has not replied."
```

```
house/paint-the-house/quotes is waiting on 3 painters for quotes until 2027-03-05T09:00:00Z
```

The step leaves `pm`'s queue. Victor sees it under Waiting; `koll waiting`
prints:

```
house/paint-the-house/quotes · Get quotes · waiting on 3 painters for quotes until 2027-03-05T09:00:00Z
```

On Friday at 09:00 the step opens by itself and is in `pm`'s queue again:

```
house/paint-the-house/quotes · Get quotes · ready, yours
```

`pm` checks its email. With all three quotes in, it completes the step; with
one still missing, it waits again. Had the quotes all arrived on Wednesday,
anyone could have completed the step then, and the wait would have ended
with it.
