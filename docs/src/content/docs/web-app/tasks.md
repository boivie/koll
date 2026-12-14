---
title: Working on Tasks
description:
  Creating a task, reading the task page, and working its steps in the web
  app (answering, finishing, wait steps and timers, pushing back, commenting,
  editing the plan and adding to the case file).
---

This page is the task page and the step page, from top to bottom, and what
you can do on each. The rules behind them (what a state means, what clears
attention) are in the [concept pages](/concepts/tasks/); this page says where
the buttons are.

## Creating a task

Choose **New task** in the top bar (a **+** on a phone). On a board's page,
the new task goes on that board.

1. **Pick the board**, if you are on more than one.
2. **Choose how it starts:**

   | Choice          | What you write                        | What you get                                                            |
   | --------------- | ------------------------------------- | ----------------------------------------------------------------------- |
   | **Describe it** | What you want done, in your own words | A task with one step for an agent: _Scope this task and propose a plan_ |
   | **Blank**       | A title                               | A task with no steps. You add them                                      |

3. **Due** is optional. Type a time, such as `fri 09:00`, `+3d` or
   `2027-03-01`, or tap one of **today 17:00**, **tomorrow 09:00**,
   **fri 09:00** and **+1w**. The times Koll reads are in
   [Times and Time Zones](/concepts/times/).
4. Press **Create task** (or ⌘ Enter while describing it).

The task opens, and you are its driver. With **Describe it**, an agent picks
up the scoping step, asks you what it needs to know, and proposes a plan.
Its questions show up in **Needs me**, and it proposes a plan for you to
approve before the work starts.

## The task page

A task's page reads from top to bottom in the order you act on it while
its plan runs: what needs you, where the task stands and the plan first;
what is read now and then below them.

| Part                    | What it holds                                                    |
| ----------------------- | ---------------------------------------------------------------- |
| The header              | The board, the title, the state, the due date and the driver     |
| **The summary**         | Where things stand, in a sentence or three, under the title      |
| Questions for you       | Anything on this task waiting on your answer                     |
| **For you**             | Why you are asked to look at the task                            |
| **Plan**                | The steps, under their sections and groups                       |
| **Comments**            | The conversation: the newest comment, earlier ones on request    |
| **People**              | Who is involved in the task, and which of them are online        |
| **Decisions**           | Lasting facts, as a key and a value                              |
| **Description**         | The goal and the task's working rules, folded to its first lines |
| **Where the time went** | What the task was doing, from its start to now                   |
| **Case file**           | Notes, links, photos and files                                   |
| **Activity**            | Every change, with who made it and why                           |

Parts with nothing in them are left out. On a wide screen the state, whose
turn it is, the due date and the progress, with People, the Decisions, the
case file and the agents' sessions, sit in a column beside the page.

### People

**People** lists everyone involved in the task, each once: its driver,
whoever owns or holds a step still to do (a wait step included), has a
question on it to answer or is asked to look at it, members in a session on
it, and anyone who has changed it. A step
for any human or any agent names no one, until someone takes it. Those
[online](/web-app/views/#who-is-online) on this task come first, with a
green dot, and the heading counts them (`4 · 2 online`). Under each name: what
they are to the task (`driver`, `2 steps to do`, `a question to answer`, or
`took part`), whether they are online or when they were last seen, and, for
anyone else asked to look at the task, why (_Asked to look: victor commented
on the task_).

### Changing the task's state

The state under the title (in the column beside the page, on a wide
screen) changes the task's state. Choose one under
**Change the task to**, add a reason if you like (**Why (optional)**), and
press **Save**.

| State         | Meaning                                                       |
| ------------- | ------------------------------------------------------------- |
| **Active**    | Live work: its steps show up in Needs me and agents' queues   |
| **On hold**   | Paused: its steps are hidden from queues, keeping their state |
| **Done**      | Finished                                                      |
| **Abandoned** | Given up before it was finished                               |

Marking it done or abandoned late? Give **Finished** the time it really
finished, such as `2027-03-01 17:00`, or press **When the last step
finished**. [Where the time went](#where-the-time-went) ends then; the
activity log dates the change when you made it, _as of_ the time you gave.

See [Tasks and the Brief](/concepts/tasks/).

### The Brief

The Brief is where the task stands, at a glance: the summary under the
title, the Decisions and the description below the plan.

- **The summary** is a sentence or three on where things stand. Tap it to
  edit it, or choose **Add a summary** when there is none.
- **Decisions** are lasting facts, as a key and a value (`budget_sek`
  `45000`). Tap one to change its value or **Remove** it. **Add a decision**
  asks for a key and a value; spaces and hyphens in the key become `_`.
  Decisions keep no versions: the last save wins.
- **The description** is the goal and the task's working rules. It is
  folded to its first lines: tap **Show the full description**.

### For you

When you are asked to look at the task, a **For you** box says why, such as
_dev mentioned you in a comment_. Press **Got it** once you have seen it.
Anything else you do on the task clears it too. See
[Attention](/concepts/attention/).

When you drive the task and every step is finished, the box also offers
**Mark the task done**.

Who else is asked to look, and why, is under their name in **People**: in
the column beside the page, or below the plan on a phone.

### Where the time went

A strip of what the task was doing at each moment, read from its activity
log. Each moment counts as the first of these that applies: **Work**
(someone held a step), **Ask** (a step waited on an answer), **World** (a
wait step or timer was waiting), **Queue** (a step was ready and nobody had
taken it) and **Nothing** (none of these, or the task was on hold). Above
it are the share of the time that was work and the time spent in a queue:
the waiting worth fixing. Point at a stretch, or tap it, to see which steps
and from when to when. The strip ends when the task is done or abandoned,
or when it really finished, if you said so when you marked it.

A step that was [pushed back](#pushing-back) is named with the round of
each turn, and each turn is a stretch of its own: _Waiting on the world: PR
approved (round 1)_, then _Worked on: Address the review (round 2)_, then
_PR approved (round 2)_. So a review that came round three times shows how
long each wait for it took, and how long the work between them.

A ready step's row in the plan says how long it has waited for someone,
such as _Ready 3 days_, once that is an hour or more.

### Activity

The activity log is folded: press **Show the activity log**. It lists every
change to the task, oldest first, with who made it, their reason, and when.
**Show earlier** loads older changes. Refused completions and agents'
changes to people's steps are flagged, as in
[Since you last looked](/web-app/views/#since-you-last-looked). See
[History and Guardrails](/concepts/history/).

## Steps

A step appears in two places:

- **In the plan.** Tap a step to open it in place. It shows its
  description, fields and actions, with **Comment** and a **⋯** menu at its
  foot.
- **On its own page**, which **Needs me** and **Waiting** lead to. Choose
  **Open on its own page** from a step's **⋯** menu to get there from the
  plan.

The step page shows, from the top: the task it belongs to (tap to go back),
the step's state, due date and whom it is for, then the question to answer
if there is one, what a wait step or timer waits for, the description,
**Fields**, the actions, **Comes after**
(the steps before it, with the values they produced), **Earlier questions
and waits**, **Files and notes**, and **Comments on this step**. If the task
is not active, the page says so: the step is in nobody's queue.

**Copy a link to it**, in a step's **⋯** menu, copies a link to the task
page that opens straight at that step.

A step in a [group](/concepts/plans-and-steps/#groups-of-steps) also shows
the group's spec and what its other steps have filled in, such as the pull
request's link.

### What you can do to a step

The buttons depend on the step's kind and state. As a person you may act on
any step, including one an agent is working or watching.

| Step                         | Actions                                                     |
| ---------------------------- | ----------------------------------------------------------- |
| Work, open                   | **Mark done**, **Start**, **Wait on something**, **Drop**   |
| Work, running                | **Mark done**, **Release**, **Wait on something**, **Drop** |
| Asked                        | **Send answer**, **Mark done**, **Resume**, **Drop**        |
| Wait step, at a look or late | **It happened**, **Not yet**, **Drop**                      |
| Wait step, waiting           | **It happened**, **Look now**, **Not yet**, **Drop**        |
| Held after a no              | **Add a step in front**, **Go another way**, **Drop**       |
| Wait step, before its turn   | **It happened**, **Drop**                                   |
| Timer                        | **End it now**, **Drop**                                    |
| Done or dropped              | **Reopen**                                                  |

| Action          | What it does                                                                         |
| --------------- | ------------------------------------------------------------------------------------ |
| **Start**       | Takes the step: it is yours, running, until you finish or release it                 |
| **Release**     | Lets go of a running step: it is open again, for its owner                           |
| **Resume**      | Ends a question early: the step is open again                                        |
| **It happened** | Completes a wait step, with its fields                                               |
| **Not yet**     | Puts a wait step off until its next look (below)                                     |
| **Look now**    | Brings a waiting wait step's look forward: it is ready for its owner now             |
| **End it now**  | Completes a timer early; the steps after it are ready                                |
| **Push back**   | Says its turn came back no, with what to do first: see [pushing back](#pushing-back) |
| **Drop**        | Asks **Why is it no longer needed?**, then **Drop the step**                         |
| **Reopen**      | Puts a finished step back to open, keeping its field values. The reason is optional  |

A ready or running work step, and a wait step whose turn has come, also
have **Push back**, unless the step is itself in a round.

What each kind and state means is in [Plans and Steps](/concepts/plans-and-steps/)
and [Waiting](/concepts/waiting/).

### Marking a step done

Some steps have **fields**: results the step must produce, such as a quote
or a link. They are listed above the actions. An empty one is a text box;
type into it and press **Mark done** (**It happened** on a wait step), and
what you typed is saved with the step.

A required field that is empty stops the step from being done: the field is
marked, with _Fill this in to mark the step done_. Optional fields say
**optional**.

A filled field shows its value and who filled it. Tap its pencil to change
it on its own, even after the step is done.

### A wait step

A wait step is something outside Koll that has to happen, such as _Painters
send their quotes_ or _PR #212 merged_. Its owner is whoever will say it
happened. Opened, it shows:

| Line          | What it says                                                                           |
| ------------- | -------------------------------------------------------------------------------------- |
| The top line  | Where it stands: _Waiting_, _Your look: did it happen?_, _2 days late: did it happen?_ |
| **Who looks** | The owner                                                                              |
| **Started**   | When its turn came: the steps before it were finished                                  |
| **Due**       | When it should have happened, red once it has passed                                   |
| **Next look** | When the owner is next asked to look, or _Now_                                         |
| The looks     | Each **Not yet** so far, who said it, when, and what they saw                          |

At a look, press **It happened** if it did. If not, **Not yet** asks:

- **What did you see?**: optional, such as _2 of 3 quotes in_.
- **Look again**: a time, or **+1h**, **tomorrow 09:00**, **mon 09:00** or
  **+1w**. Left empty, the next look is the step's own (every few days, if
  it has one) or its due.
- **Move the due**: when it will clearly take longer. Past the due it is
  required (**New due**): a wait never goes on past its due unless someone
  moves it.

A timer shows when it started and when it ends; the clock completes it.

### Waiting on something

A work step can turn out to need something first: CI to go green, a reply.
**Wait on something** adds a wait step for it just before the step:

- **What has to happen**: the wait step's title, such as _CI on #212
  green_. Left empty, it is _Check back on_ the step.
- **Look again**: when to look, with the same shortcuts as **Not yet**.
  Required.
- **Due**: when it should have happened; left empty, the time you look
  again.
- **Who looks**: you, unless you choose someone else, such as an agent
  that watches pull requests.
- **Note**: optional.

Press **Add the wait**. The step now comes after the new wait step, is let
go if it was running, and is ready again for its owner once the wait is
done. See [Waiting found while working](/concepts/waiting/#waiting-found-while-working).

### Pushing back

When a step's turn comes back no (the review asks for changes, the store is
out of the paint, the draft is not good enough), press **Push back**
instead of **Mark done**, **It happened** or **Drop**. It asks:

- **What came back?**: required, such as _Changes requested by anna_ and a
  link to the review. It is kept as a comment on the step, and shown with
  the work it leads to. `@mentions` in it work.
- **In front of it**: the steps to do first, each a title and whose step it
  is. They start as the step's prepared rework, if its plan has some, and
  go in front of it one after another; its turn comes again when they are
  done. **Add a step** adds one, and **Remove** takes one out.

With no steps in front of it, the step is **held**, and the task's driver
is asked to say what follows. See
[when the answer is no](/concepts/plans-and-steps/#when-the-answer-is-no).

#### What the plan shows

| In the plan                | What it says                                                                                                       |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| A turn that ended in no    | A line where it happened, not a step: _PR approved · turn 1: no_, who said no and the note. Tap it for the comment |
| A step in a round          | _round 2_ beside it; opened, the round, the step it is in front of and the note, at the top                        |
| The step that said no      | Its current round beside it, and its prepared rework under its title: _On no: Address the review · claude_         |
| A held step                | _No: … · waiting for a plan_, under its title                                                                      |
| A step dropped another way | _Replaced by …_, under its title                                                                                   |

#### A held step

A held step came back no with nothing in front of it. It is neither ready
nor waiting, and its driver has it in **Needs me**. Opened, it offers:

- **Add a step in front**: **What has to be done first?** and **Whose
  step**, then **Add it in front**. The step's turn comes again once it is
  done; more steps can go in front of it the same way.
- **Go another way**: **Why not this way?**, and **The plan goes on by**
  steps already in the plan or a new one, then **Drop it and go this way**.
  The steps that came after the dropped step come after the new way
  instead.
- **Drop**, to give up on it. A step that came back no is dropped with the
  same form while steps still come after it, since they waited for a yes.

### Answering a question

A question for you is drawn as a box with who asked, the question, and a
text box. Type your answer and press **Send answer**. It is stored on the
step, and the step goes back to its owner.

Questions show up in **Needs me**, at the top of their task's page, and on
the step. You may also answer a question put to someone else: the box then
says _Answer for them…_.

## Comments

Press **Comment** on the **Comments** heading of a task, on **Comments on
this step** on a step page, or at the foot of an open step. Comments are in
Markdown.

- Type **@** to pick a member of the board to mention. They are asked to
  look at the task.
- A comment from a person on an active task also reaches its driver and the
  agents on its unfinished steps, so they can change course.
- Press **Post**. Under the comments, Koll says who will see it, and which
  `@handles` reached nobody because they are not on the board.

A task shows its newest three comments; **Show N earlier** shows the rest.

### Pausing a step as a question

On a step that is open or running, a comment that mentions someone offers
**Also pause this step as waiting on them, until they answer.** Tick it and
the button becomes **Post and ask**: the step waits on their answer, with
your comment as the question.

See [Comments and Steering](/concepts/comments/).

## Editing the plan

The plan reads as a list. A plan in sections shows each section with its
progress (_3/5_), and a section whose steps are all finished starts folded. A
plan that is one plain list folds its finished steps under **N finished**.

A [group](/concepts/plans-and-steps/#groups-of-steps) is a row over its
steps, which sit indented under it. Its ring fills as its steps finish, in
the colour of whose turn it is, and the row says where it stands (_Under
way, 2 of 3_, _Done · 3 steps_). A group folds as a section does: it starts
open while it is under way, when it is next, or when it holds your turn,
and a link to one of its steps opens it. Hover the row, or open a step in it, to read its spec.

### Adding steps

Press **Edit** on the **Plan** heading (or **Add steps** on a task with
none). Every section ends in **Add a step**: type a title, press **Add** or
Enter, and type the next. Under the title, choose what kind of step it is:

| Kind      | For                                  | Its times                                                                                                                                                          |
| --------- | ------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **Step**  | Something a member does              | None here; set a due by editing it                                                                                                                                 |
| **Wait**  | Something outside Koll has to happen | **Due**: `1w` (in a week) until you change it; a duration like `5d` counts from its turn, a time like `fri 09:00` is fixed. **Look every**: optional, such as `2d` |
| **Timer** | Time has to pass                     | **Lasts, or until**: a duration such as `2d`, or a time such as `2027-05-01`                                                                                       |

A step or a wait is **For** you (**Who looks**, for a wait) unless you
choose someone else; a timer has no owner. A wait or a timer starts when
the steps it comes after are finished. Set a step's description and order
by editing it. Press **Done** to leave edit mode.

### Sections and order

In edit mode:

- **Add a section** at the foot.
- On a section: rename it (pencil), move it up or down (arrows), or delete
  it (bin). Deleting a section with steps asks which section they move to.
  A task's last section cannot be deleted.
- On a group: change its title or its spec (pencil). Groups are made, and
  steps wrapped in one, from the CLI.
- On a step: move it up or down within its section (arrows), or edit it
  (pencil).

Moves are one place at a time, but a group's steps sit together: a step in
a group moves only within it, and a step in none moves past a whole group
at once.

### Editing a step

Open the step's editor from **Edit the step** in its **⋯** menu, the pencil
on its page, or the pencil in edit mode.

| Field                             | What it is                                                                                             |
| --------------------------------- | ------------------------------------------------------------------------------------------------------ |
| **Title**                         | What the step is, in a few words                                                                       |
| **Description**                   | Markdown. Say what to do and when it is done                                                           |
| **Kind**                          | Step, wait or timer; only before the step's turn has come                                              |
| **For**                           | **Nobody yet**, you, a person, an agent, **Any human** or **Any agent** (**Who looks**, on a wait)     |
| **Section**                       | Moves the step to the end of another section (with more than one section)                              |
| **Due after its turn**, **Lasts** | A wait's due, or a timer's length, counted from its turn, such as `5d`; only before its turn           |
| **Look every**                    | How often a wait step's owner is asked to look                                                         |
| **Due**                           | A time, with the same shortcuts as a new task (**Until**, on a timer); **No due** clears a work step's |
| **Comes after**                   | The steps that must be finished first                                                                  |

For **Comes after**, press **Choose steps** and tick them. Steps that already
come after this one cannot be chosen (_comes after this_): that would be a
loop. With nothing chosen, the step _can start any time_.

Press **Save**. To drop a step, use **Drop** among its actions.

## When someone else changed it first

The summary, a step, a field or a note may change while you are editing it,
by an agent or another person. Koll never saves over their change unseen.
Instead it keeps what you wrote, shows the newer version, and lets you
choose:

| Editing     | Keep yours    | Keep theirs             |
| ----------- | ------------- | ----------------------- |
| The summary | **Use mine**  | **Keep the newer one**  |
| A field     | **Use mine**  | **Keep the newer one**  |
| A note      | **Use mine**  | **Keep the newer one**  |
| A step      | **Save mine** | **Take the newer step** |

Saving a step over a newer one changes only what you changed. See
[Versions and Conflicts](/concepts/versions/).

## The case file

The **Case file** holds a task's notes, links, photos and files, and those
of its steps. A step has its own under **Files and notes**. See
[The Case File](/concepts/case-file/).

To add something, press **Add** on the heading (or open a step's **⋯**
menu):

| Choice            | What it does                                                    |
| ----------------- | --------------------------------------------------------------- |
| **Take a photo**  | Opens the camera on a phone, and uploads the photo              |
| **Upload a file** | Picks one or more files from the device, and uploads them       |
| **Write a note**  | A title and a Markdown text; **Preview** shows how it will look |
| **Add a link**    | A URL, with an optional title and note                          |

Uploads start at once and show their progress. What is added to a step's
case file belongs to that step, and the task's case file lists it too.

Tap an item to open it in place:

- **A photo** shows in full; tap it, or **Open full size**, for the original.
- **A PDF** opens with **Open the PDF**; other files with **Download**.
- **A link** shows its note and **Open the link**.
- **A note** shows its text, with **Edit**.

Every item has **Delete**, which asks once more.

### Versions of a note

Every save of a note keeps the version before it. Once a note has been
edited, it shows **N versions**: press it to page through them, newest
first, with who saved each and when. **Close the history** goes back.
