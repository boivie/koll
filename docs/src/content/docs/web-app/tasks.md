---
title: Working on Tasks
description:
  Creating a task, reading the task page, and working its steps in the web
  app (answering, finishing, waiting, commenting, editing the plan and
  adding to the case file).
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

A task's page reads from top to bottom in the order you act on it:

| Part              | What it holds                                                |
| ----------------- | ------------------------------------------------------------ |
| The header        | The board, the title, the state, the due date and the driver |
| Questions for you | Anything on this task waiting on your answer                 |
| **The Brief**     | The summary, the Decisions and the description               |
| **For you**       | Why you are asked to look at the task                        |
| **Comments**      | The conversation about the task                              |
| **Plan**          | The steps, under their sections                              |
| **Case file**     | Notes, links, photos and files                               |
| **Activity**      | Every change, with who made it and why                       |

Parts with nothing in them are left out.

### Changing the task's state

The **⋯** beside the title changes the task's state. Choose one under
**Change the task to**, add a reason if you like (**Why (optional)**), and
press **Save**.

| State         | Meaning                                                       |
| ------------- | ------------------------------------------------------------- |
| **Active**    | Live work: its steps show up in Needs me and agents' queues   |
| **On hold**   | Paused: its steps are hidden from queues, keeping their state |
| **Done**      | Finished                                                      |
| **Abandoned** | Given up before it was finished                               |

See [Tasks and the Brief](/concepts/tasks/).

### The Brief

The Brief is where the task stands, at a glance.

- **The summary** is a sentence or three on where things stand. Tap it to
  edit it, or choose **Add a summary** when there is none.
- **Decisions** are lasting facts, as a key and a value (`budget_sek`
  `45000`). Tap one to change its value or **Remove** it. **Add a decision**
  asks for a key and a value; spaces and hyphens in the key become `_`.
  Decisions keep no versions: the last save wins.
- **The description** is the goal and the task's working rules. A long one
  is folded: tap **Show the full description**.

### For you

When you are asked to look at the task, a **For you** box says why, such as
_dev mentioned you in a comment_. Press **Got it** once you have seen it.
Anything else you do on the task clears it too. See
[Attention](/concepts/attention/).

When you drive the task and every step is finished, the box also offers
**Mark the task done**.

Under it, **Also asked to look** names others asked to look, and why.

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
if there is one, the description, **Fields**, the actions, **Comes after**
(the steps before it, with the values they produced), **Earlier questions
and waits**, **Files and notes**, and **Comments on this step**. If the task
is not active, the page says so: the step is in nobody's queue.

**Copy a link to it**, in a step's **⋯** menu, copies a link to the task
page that opens straight at that step.

### What you can do to a step

The buttons depend on the step's state. As a person you may act on any
step, including one an agent is working.

| State   | Actions                                              |
| ------- | ---------------------------------------------------- |
| Open    | **Mark done**, **Start**, **Wait**, **Drop**         |
| Running | **Mark done**, **Release**, **Wait**, **Drop**       |
| Asked   | **Send answer**, **Mark done**, **Resume**, **Drop** |
| Waiting | **Mark done**, **Resume**, **Drop**                  |
| Done    | **Reopen**                                           |
| Dropped | **Reopen**                                           |

| Action      | What it does                                                                        |
| ----------- | ----------------------------------------------------------------------------------- |
| **Start**   | Takes the step: it is yours, running, until you finish or release it                |
| **Release** | Lets go of a running step: it is open again, for its owner                          |
| **Resume**  | Ends a wait or a question: the step is open again                                   |
| **Drop**    | Asks **Why is it no longer needed?**, then **Drop the step**                        |
| **Reopen**  | Puts a finished step back to open, keeping its field values. The reason is optional |

What each state means is in [Plans and Steps](/concepts/plans-and-steps/).

### Marking a step done

Some steps have **fields**: results the step must produce, such as a quote
or a link. They are listed above the actions. An empty one is a text box;
type into it and press **Mark done**, and what you typed is saved with the
step.

A required field that is empty stops the step from being done: the field is
marked, with _Fill this in to mark the step done_. Optional fields say
**optional**.

A filled field shows its value and who filled it. Tap its pencil to change
it on its own, even after the step is done.

### Waiting on something

**Wait** pauses the step on the outside world or the clock:

- **Waiting on**: who or what, such as _3 painters for quotes_.
- **Until**: when the step opens again by itself. Type a time or tap **+1h**,
  **tomorrow 09:00**, **mon 09:00** or **+1w**. Leave it empty to wait until
  someone resumes the step.
- **Note**: optional.

Fill in at least one of **Waiting on** and **Until**, and press **Pause the
step**. The step moves to **Waiting**, where you can end the wait early. See
[Waiting: ask and wait](/concepts/waiting/).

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

### Adding steps

Press **Edit** on the **Plan** heading (or **Add steps** on a task with
none). Every section ends in **Add a step**: type a title, press **Add** or
Enter, and type the next. A step you add is **For** you unless you choose
someone else beside it. Set its description, due date and order by editing
it. Press **Done** to leave edit mode.

### Sections and order

In edit mode:

- **Add a section** at the foot.
- On a section: rename it (pencil), move it up or down (arrows), or delete
  it (bin). Deleting a section with steps asks which section they move to.
  A task's last section cannot be deleted.
- On a step: move it up or down within its section (arrows), or edit it
  (pencil).

Moves are one place at a time.

### Editing a step

Open the step's editor from **Edit the step** in its **⋯** menu, the pencil
on its page, or the pencil in edit mode.

| Field           | What it is                                                                |
| --------------- | ------------------------------------------------------------------------- |
| **Title**       | What the step is, in a few words                                          |
| **Description** | Markdown. Say what to do and when it is done                              |
| **For**         | **Nobody yet**, you, a person, an agent, **Any human** or **Any agent**   |
| **Section**     | Moves the step to the end of another section (with more than one section) |
| **Due**         | A time, with the same shortcuts as a new task; **No due** clears it       |
| **Comes after** | The steps that must be finished first                                     |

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
