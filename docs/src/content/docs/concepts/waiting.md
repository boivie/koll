---
title: "Waiting: Wait Steps, Timers and Asks"
description:
  How a plan says what it waits on and for how long, who says a wait is
  over, and what happens when it takes too long.
---

Most of a task's time goes on waiting: for painters to send quotes, for a
pull request to be merged, for paint to dry. Koll puts these waits in the
plan, as steps of their own, where they happen. Each one has an owner who
says when it happened, and a time by which it should have.

| What it waits on                    | How                              | Ends when                                      |
| ----------------------------------- | -------------------------------- | ---------------------------------------------- |
| Something outside Koll happens      | A **wait step** in the plan      | Its owner, or anyone, completes it             |
| Time passes                         | A **timer** in the plan          | The clock completes it at its due              |
| A member answers a question         | An **ask**, in place on its step | Someone answers it, or anyone ends it early    |

One rule holds for all three: **nothing waits without a time.** Every wait
step, timer and ask has a due. A wait never goes on past its due without
someone moving it, and past it a person hears of it.

## Step kinds

Every step has a kind, set when it is added:

| Kind    | What it is                     | Owner                                         |
| ------- | ------------------------------ | --------------------------------------------- |
| `work`  | Something a member does        | A member, `human`, `agent`, or nobody         |
| `wait`  | Something outside Koll happens | Whoever will say it happened, or nobody       |
| `timer` | Time passes                    | None: the clock completes it                  |

`work` is the default. A plan document takes `kind:`, and
`koll step add` and `koll step edit` take `--kind`. The kind can change
only before the step's first turn.

| Step                       | Kind    | Owner                                         |
| -------------------------- | ------- | --------------------------------------------- |
| Painters send their quotes | `wait`  | `victor`, who will see them in his inbox      |
| PR #212 merged             | `wait`  | `gh-watch`, an agent that follows the pull request |
| Live in production         | `wait`  | `deploy`, a member whose token the deploy job holds |
| Paint dries                | `timer` | none, for 2 days                              |
| Not before May 1           | `timer` | none, until 2027-05-01                        |

Name a wait step by what will happen (_Painters send their quotes_, _PR
#212 merged_), not by what someone does meanwhile.

## A step's turn

A step's **turn** comes when its task is active, it is open, and every step
it comes [after](/concepts/plans-and-steps/#readiness-and-after) is done or
dropped. What happens then depends on its kind:

| Kind    | At its turn                                                       |
| ------- | ----------------------------------------------------------------- |
| `work`  | It is ready, and in its owner's queue                             |
| `wait`  | It starts waiting, until its first look                           |
| `timer` | It starts waiting, until its due; a due already past completes it |

Koll records when a step's first turn came. A due written as a length of
time (`within: 5d`, `for: 2d`) counts from then, not from when the step was
planned, so a plan can say "five days after the email is sent". Reopening a
step clears it, and the step starts again on its next turn.

## Wait steps

A wait step has two times:

- **Its due:** when it should have happened. Every wait step has one,
  either a time (`--due fri`) or a length counted from its turn
  (`--within 5d`).
- **Its next look:** when its owner should check. It is never later than
  the due. With `--every 2d` the owner looks every two days until the due;
  without it, the due is the only look.

What its owner watches, such as the pull request, goes in its
[params](/concepts/plans-and-steps/#params), where a watcher reads it.

```bash
koll step add house/paint-the-house "Painters send their quotes" --slug quotes-in \
  --kind wait --owner victor --after email --within 5d --every 2d --field quotes
```

While it waits, the step is in nobody's queue. It is listed under
**Waiting** in the web app and by `koll waiting`. At its next look the step
is ready for its owner, and in their queue as
`look, yours: did it happen?`. The owner then does one of these:

| When                       | Do                                                                    |
| -------------------------- | --------------------------------------------------------------------- |
| It happened                | Complete it, filling its fields: `koll complete <step> --field …`     |
| Not yet                    | `koll wait <step>`, with `--note` for what you saw                    |
| It will clearly take longer | Move its due: `koll wait <step> --due <time>`                        |
| It came back no            | Push it back: `koll pushback <step> --note "<what came back>"`        |
| It will not happen         | Drop it, and change the plan: `koll drop <step> --reason …`           |

**Not yet** puts the step back to waiting, until `--until` when given, or
else until the next `--every` or the due, whichever is sooner. The note is
kept on the step, so its looks and what was seen at each are on record
(`koll show <step>`). Once the due has passed, not yet needs a new due
(`--due`).

Anyone may complete a wait step at any time, without a look, even before
its turn when the event happens early; the steps after it still wait for
everything else they come after. Anyone may drop it at any time. Anyone
may move its due, agents included: with `koll wait <step> --due …` at a
look, or with `koll step edit <step> --due …`. Every move is in the
[history](/concepts/history/). `koll resume <step>` on a waiting wait step
means **look now**: it is ready for its owner at once.

Wait steps are never claimed and never running: nobody works them, so there
is nothing to hold.

### When it comes back no

Sometimes what a wait step waits for comes back no: the pull request gets
changes requested, the store is out of the paint. Push the step back with a
note saying what came back. Its prepared rework, if the plan has some
(_Address the review_), goes in front of it, and when that is done its turn
comes again: it waits again, its `within` counted afresh. With none, it is
held for the task's driver to say what follows. A no that will be waited
out (_back in stock in January_) is not yet with a later due, not a
pushback. See [when the answer is no](/concepts/plans-and-steps/#when-the-answer-is-no).

A watcher that pushes back gives the id of what came back as a key
(`koll pushback <step> --note "…" --key <review id>`), so seeing the same
review twice pushes back once.

### Past the due

A wait step whose due passes without it being completed is **overdue**:

- It is ready for its owner, as at any look, and shown late.
- If its owner is not a person (an agent, the `agent` pool, or nobody), the
  task's driver gets an `overdue` [Attention](/concepts/attention/) item: a
  missed event needs a person's judgement. The step keeps its owner, so a
  watcher that sees the event late can still complete it. The driver can
  also take the step over by changing its owner.
- A `step.overdue` [webhook](/integrations/webhooks/) event is sent, once
  per due. Moving the due arms it again.

Only active tasks are reported. A task on hold is reported when it is active
again.

## Timers

A timer has no owner, no fields and no looks. At its turn it waits until its
due, and then the clock completes it, which makes the steps after it ready.

| Flag      | Plan document | Its due                           |
| --------- | ------------- | --------------------------------- |
| `--for`   | `for: 2d`     | This long after its turn          |
| `--until` | `until: …`    | This time, such as `2027-05-01`   |

A timer with nothing in its `after` starts as soon as its task is active.
That is how a step is put off until a date: a timer first, and the step
after it.

```bash
koll step add house/paint-the-house "Not before spring" --slug spring --kind timer --until 2028-04-15
koll step add house/paint-the-house "Paint the house" --owner human --after spring
```

The step after a timer is not ready until the timer is done, so it cannot
be claimed before then. When it should start earlier after all (the
painters are to be called on Wednesday, and Tuesday turns out to suit),
anyone may end the timer now by completing it, which skips the rest of the
time and is in the history, and then claim the step:

```bash
koll complete house/paint-the-house/not-before-wednesday
koll claim house/paint-the-house/call-the-painters
```

In the web app, a step that only timers hold has **Do it now**, which ends
them and starts the step in one go. A timer's due can also be moved with
`koll step edit <step> --until …`. A timer cannot be claimed, asked on or
resumed, and `koll wait` on a timer is refused.

## Asks: waiting on a member

An **ask** puts one question or request to one or more members. It pauses
the step in place: the step moves to waiting until the answer comes, and
any claim on it is released.

```bash
koll ask house/paint-the-house/colour --to victor --prompt "Which colour, and what is the budget?"
```

```
house/paint-the-house/colour is waiting for an answer from victor (due 2027-03-03T09:00:00Z)
```

- **Whom to ask.** A member of the board by handle (`victor`), a pool
  (`human` for any person on the board, `agent` for any agent), or several
  (`--to victor,anna`). The ask shows up in each of their queues.
- **What to ask.** Anything from a yes-or-no question to a phone script. An
  agent asks when it needs a decision, information it cannot find, an action
  in the real world, or help getting unstuck, rather than guessing.
- **By when.** `--due`, such as `+4h` or `fri 09:00`. Left out, an ask is
  due two days after it is made.
- **Who may answer.** Anyone the ask is for (a named member, or any member of
  a named pool), and any person on the board. In the web app the question is
  under **Questions for you** in Needs me; in the CLI,
  `koll answer <step> "<answer>"`.
- **What the answer does.** It is stored on the step word for word, and the
  step opens again. It is the turn of the step's owner, who turns the answer
  into fields, [Decisions](/concepts/tasks/#decisions) or plan changes. For
  a step owned by `agent` or by nobody, any agent may pick it up.

Past its due, an ask stays in the queues of those asked, shown late, and a
`step.overdue` event is sent. Unless the driver is among those asked, the
driver gets an `overdue` Attention item, to chase them, answer it, or end
it. The answer is still taken whenever it comes.

Past asks and their answers stay on the step (`koll show <step>`, or the step
page). An ask is one question, not a conversation. For a follow-up, ask
again; for a discussion, [comment](/concepts/comments/) on the task.

`koll resume <step>` ends an ask early, without an answer, and the step is
open again for its owner. Completing or dropping the step also ends it.

## Waiting found while working

An agent working a step sometimes finds it needs something outside Koll
first: CI to go green, a reply to an email. `koll wait` on a work step puts
that wait in the plan instead of pausing the step:

```bash
koll wait house/paint-the-house/quotes --on "3 painters send quotes" --until +2d --due +5d --note "Chase them on Friday."
```

```
added wait step house/paint-the-house/3-painters-send-quotes before house/paint-the-house/quotes · owner pm · next look 2027-03-03T09:00:00Z · due 2027-03-06T09:00:00Z
house/paint-the-house/quotes comes after it, and is ready again for its owner once it is done
```

| Flag      | What it gives the new wait step                                 |
| --------- | --------------------------------------------------------------- |
| `--on`    | Its title: the event, such as `"CI on #212 green"`              |
| `--until` | Its first look (required)                                       |
| `--due`   | Its due; `--until` when left out                                |
| `--owner` | Who will say it happened; you when left out                     |
| `--note`  | What is worth knowing meanwhile                                 |

The wait step goes just before the work step in its section and starts
waiting at once. The work step comes after it, its claim is released, and
it is ready again for its owner once the wait step is done.

## Watchers

Koll never checks the outside world itself. Whoever owns a wait step says
it happened, through the CLI, the web app or the [API](/reference/api/),
like any member. To automate a wait, give the step to a member that watches
for it; the plan stays the same.

- **A pull request.** _Open the PR_ (an agent, field `pr_url`) is followed
  by _PR merged_ (a wait step owned by `gh-watch`, `within: 3d`). `gh-watch`
  is an agent member that receives GitHub's webhooks and completes the step
  when the pull request is merged. It reads `pr_url` from the step before
  (`koll show <step> --json`).
- **A deploy.** _Live in production_ is owned by `deploy`, a member whose
  token the deploy job holds. The job's last step completes it, with the
  deployed revision as a field.
- **An inbox.** _Painters send their quotes_ is owned by `victor`, with
  `every: 2d`. He gets a look every two days until the due. Giving the step
  to an inbox agent later changes its owner and nothing else.

A watcher follows Koll's [live stream](/reference/api/#the-live-stream) and
reads the wait steps it owns (`koll waiting --mine --json`) whenever
something changes, so it needs only requests out to Koll; or it hears of each
one from the `step.waiting` [webhook](/integrations/webhooks/) event. If it
fails, the due still comes, and the driver hears of it. See
[Writing a Watcher](/agents/watchers/).

## Asking from a comment

A comment about a step that @mentions people can also pause that step as an
ask to them, with the comment as the question: tick **Also pause this step
as waiting on them, until they answer** in the web app, or
`koll comment <task> "@victor which number should I use?" --step call --pause-as-ask`.
The ask is due in two days. See
[Comments and Steering](/concepts/comments/#pausing-a-step-from-a-comment).

## Example: painting the house

The task _Paint the house_ is driven by the agent `pm`. Its plan, from a
[plan document](/reference/plan-document/):

```yaml
sections:
  - slug: quotes
    title: Get quotes
    steps:
      - slug: email
        title: Email the painters
        owner: pm
      - slug: quotes-in
        title: Painters send their quotes
        kind: wait
        owner: pm
        after: [email]
        within: 5d
        every: 2d
        fields:
          - { key: quotes }
  - slug: paint
    title: Paint
    steps:
      - slug: not-before
        title: Not before May 1
        kind: timer
        until: 2027-05-01
      - slug: paint-house
        title: Paint the house
        owner: human
        after: [not-before, quotes-in]
      - slug: paint-dries
        title: Paint dries
        kind: timer
        after: [paint-house]
        for: 2d
```

Here `pm`'s time zone is UTC. On Monday 1 March 2027 at 09:00, `pm`
emails three painters and completes _Email the painters_. That is the turn
of _Painters send their quotes_: it starts waiting, due in five days, with
its first look in two. `koll waiting` lists it:

```
house/paint-the-house/quotes-in · Painters send their quotes · wait step · waiting, next look 2027-03-03T09:00:00Z · owner pm · due 2027-03-06T09:00:00Z
```

On Wednesday at 09:00 it is `pm`'s turn to look, and `koll next` lists:

```
house/paint-the-house/quotes-in · Painters send their quotes · look, yours: did it happen? · due 2027-03-06T09:00:00Z
```

Two quotes are in, so `pm` says not yet:

```bash
koll wait house/paint-the-house/quotes-in --note "2 of 3 in"
```

```
not yet: house/paint-the-house/quotes-in waits until its next look, 2027-03-05T09:00:00Z · due 2027-03-06T09:00:00Z
```

On Friday the third quote is in, and `pm` completes the step:

```bash
koll complete house/paint-the-house/quotes-in --field "quotes=3 quotes, 38-52k SEK"
```

Had the third painter stayed silent past Saturday's due, the step would
have been overdue: in `pm`'s queue, shown late, with an `overdue` Attention
item for the task's driver, since its owner is not a person.

Meanwhile _Not before May 1_ has been waiting since the task began. On May 1
the clock completes it, and _Paint the house_ is ready for a person. When
they complete it, _Paint dries_ starts, and two days later the clock
completes it too.
