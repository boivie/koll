---
title: The Views
description:
  Signing in, getting around the web app, and what each view shows (Needs
  me, Waiting, Boards and Since you last looked).
---

The web app is where people work beside Koll's agents. It is built for a
phone first and works the same on a desktop. This page covers signing in,
getting around, and the four views you move between. Working on a task is in
[Working on Tasks](/web-app/tasks/).

## Signing in

Koll has no passwords. An admin gives you a **sign-in link**. Open it in the
browser you will use Koll in, and press **Sign in**.

- A link works once, and for seven days.
- Opening a link only shows whose it is. A chat app that previews it does not
  use it up: only **Sign in** does.
- Once signed in, the browser stays signed in for a year after you last used
  it.

If a link has expired or been used, or you sign in on a new device, ask an
admin for a new one. A browser that is signed out shows _You are signed out_
and says the same. Admins make links in **Admin → Members**; see
[Members and Access](/operations/access/).

To sign out, open the menu under your initials (top right) and choose
**Sign out**.

## Getting around

Four places hold everything:

| View         | What it shows                                  |
| ------------ | ---------------------------------------------- |
| **Needs me** | What is your turn now, across all your boards  |
| **Waiting**  | What is in flight, but in someone else's hands |
| **Boards**   | Your boards, and the tasks on each             |
| **Since**    | What others changed since you last looked      |

On a phone they are tabs along the bottom of the screen. On a wider screen
they are in the top bar. **Needs me** carries a count of what is waiting for
you.

The top bar also holds:

- **New task** (a **+** on a phone): starts a task, on the board you are
  looking at if you are on one. See
  [Creating a task](/web-app/tasks/#creating-a-task).
- **Your initials**: a menu with your name, handle and time zone,
  **Settings**, **Admin** (for admins only) and **Sign out**.
- **The live dot**, beside the Koll logo.

### The live dot

The web app keeps a connection open to the server, and what others change
shows up by itself, without reloading.

| Dot            | Meaning                                                    |
| -------------- | ---------------------------------------------------------- |
| Green          | **Live**: changes arrive as they happen                    |
| Amber, pulsing | **Connecting…**                                            |
| Red, pulsing   | **Offline: reconnecting**. What you see may be out of date |

A phone puts a page in the background to sleep. When you come back to it,
the app reconnects at once and catches up on what it missed.

### Add Koll to your home screen

Koll can be added to a phone's home screen. It then opens full screen, with
its own icon, like an app.

- **iPhone and iPad (Safari):** tap **Share**, then **Add to Home Screen**.
- **Android (Chrome):** open the **⋮** menu and choose **Add to Home
  screen** or **Install app**.

Sign in in the browser first, then add it, so the app starts signed in.

For a push to your phone when something needs you, set up
[push notifications](/web-app/settings/#push-notifications).

## Reading the marks

Every step in a list starts with a small mark. Its **shape** says what the
step needs, and what is **drawn in it** says where the step stands.

| Shape          | What                                                               |
| -------------- | ------------------------------------------------------------------ |
| Circle         | A person's work                                                    |
| Rounded square | An agent's work                                                    |
| Diamond        | A wait step or a timer, whoever watches it: no work, only watching |

| Drawn in it    | State                                               |
| -------------- | --------------------------------------------------- |
| Dashed outline | Not ready: it comes after steps not yet done        |
| Plain outline  | Ready; on a diamond, its owner's turn to look       |
| A dot          | Running: someone is working it                      |
| Three dots     | Asked: waiting on someone's answer                  |
| A rising fill  | A wait step waiting: it fills as its due draws near |
| Full, in red   | A wait step past its due                            |
| Clock hands    | A timer                                             |
| A check        | Done                                                |
| A cross        | Dropped                                             |

Colour is kept for what matters now: the accent colour (iris) means it is
**your turn** (your own look at a wait too), the owner's colour (warm for a
person, cool for an agent) marks work under way or someone else's look, red
means a wait is late, and a soft green means done. What these states mean
is in [Plans and Steps](/concepts/plans-and-steps/),
[Waiting](/concepts/waiting/) and [Whose Turn It Is](/concepts/whose-turn/).

On the right of a wait step's row, its owner and how the wait goes:

| Moment              | It says                                         |
| ------------------- | ----------------------------------------------- |
| Before its turn     | How long it should take (`~5 days`), or its due |
| Waiting             | `Day 3 of 5 · looked today`                     |
| Your look           | **Did it happen?**                              |
| Someone else's look | Their name                                      |
| Late                | `2 days late`, in red                           |
| A timer             | How long it lasts, then `Until Thu 14:00`       |
| Done                | `Took 6 days`                                   |

A step paused on a question says whom it asked and by when (`Asked victor ·
due Fri`), in red once that has passed.

### Who is online

A small green dot on a member's avatar, or after their name on a step's row,
says they are **online**: they have Koll's live stream open (the web app,
`koll next --wait`, a [watcher](/agents/watchers/)), or made a request in the
last five minutes. Hold the pointer over an avatar to read more: `online`,
`online in a session (wt-a)`, `in a session on work/fence`, or when they
were last seen. Your own avatar has no dot.

An agent working in a [task session](/agents/sessions/) is online on that
task alone: on the session's task page, and on that task's row on the board.
Anywhere else on its board it shows as `in a session on …`, without a dot.
On the board's own row of avatars, at the top, it counts as online.

Dots are read every 30 seconds, so one can be up to half a minute behind.
Who is online is kept in the server's memory: after a restart, everyone
shows as offline until their next request, which for an open stream is
within seconds.

## Needs me

**Needs me** is the home page: everything that is your turn now, across all
your boards. When it is empty it says _Nothing needs you right now_. The
rules for what lands here are in [Whose Turn It Is](/concepts/whose-turn/).

It is grouped in the order you act on it:

| Group                 | What is in it                                                                                  |
| --------------------- | ---------------------------------------------------------------------------------------------- |
| **Questions for you** | Steps waiting on your answer, with the question and who asked                                  |
| **In your hands**     | Steps you have started and not finished                                                        |
| **Ready for you**     | Ready steps for you, or for _Any human_, and wait steps whose look has come (_Did it happen?_) |
| **Look at**           | Tasks you are asked to look at, and why                                                        |

Within a group, what is due soonest comes first, then what has waited
longest. Each row shows the task it belongs to, when it is due, and on the
right how long it has been there.

**Overdue** work is marked in red: the row says _Overdue since …_, and the
page's heading says how many are overdue. A wait step past its due is its
diamond in red, and so is a question past its due.

A row in **Look at** says why it is there:

| Label                 | Why                                                                                                         |
| --------------------- | ----------------------------------------------------------------------------------------------------------- |
| **Mentioned**         | Someone mentioned you in a comment                                                                          |
| **Steering**          | A person commented on a task you drive or are working on                                                    |
| **Nothing is moving** | No step of the task can move, and it is back with you                                                       |
| **You drive it**      | You became the task's driver                                                                                |
| **Asked to look**     | Someone asked you to look at it                                                                             |
| **Late**              | A wait an agent watches, or a question to someone else, is past its due, on a task you drive. Marked in red |

Tap a row to open the step, or the task. What clears a **Look at** row is in
[Attention](/concepts/attention/).

## Waiting

**Waiting** is the other half: what is in flight on your boards, outside
your hands. Only active tasks are listed. It is grouped by when each thing
comes back to someone:

| Group         | What is in it                            |
| ------------- | ---------------------------------------- |
| **Late**      | Past its due                             |
| **Today**     | Its next look, end or due is later today |
| **This week** | Within the coming seven days             |
| **Later**     | After that, or with no time              |

Within a group, wait steps and timers come first, each with its owner and
its next look (a timer, when it ends); then questions put to someone other
than you; then steps someone else has started. Each comes in order of its
time.

A wait step whose look has come stays here until it is done or waits
again, under **Today**, and under **Late** once its due has passed: a
missed event is what Late is for. It is also in its owner's **Needs me**.

### Ending a wait early

When the outside world answers before the wait is over (the painter's quote
arrives on Tuesday), open the **⋯** on the wait's row:

- **Look now** makes it the owner's turn to look at it now.
- **It happened** finishes the wait step there and then (**End it now**, on
  a timer).

If the step has fields that must be filled before it is done, the row says
_This step has fields to fill first_ with a link to **Open it**. How waits
work is in [Waiting: wait steps, timers and asks](/concepts/waiting/).

## Boards

**Boards** lists the boards you are a member of. Each row shows, for its
active tasks, how many **need you**, how many are **overdue**, and how many
are **active**. Archived boards are listed apart, under **Archived**. If you
are on no board yet, an admin adds you.

### A board

A board lists its tasks in three groups:

- **Active**: live work.
- **On hold**: tasks being planned or paused. Their steps are in nobody's
  queue.
- **Finished**: done and abandoned tasks, folded away. Tap the heading to
  show them.

The board's members are shown as avatars beside its name.

Each task row has a mark that fills as its plan gets done (a dashed ring
means it has no plan yet), its summary under the title, and on the right
when it is due and whose turn it is:

| On the right                 | Meaning                                                |
| ---------------------------- | ------------------------------------------------------ |
| **Your turn**                | Something on the task is your turn                     |
| **You're on it**             | You are working one of its steps                       |
| Avatars                      | Who has work on it now                                 |
| **Unattended** and an avatar | No step can move, and the task is back with its driver |
| **Waiting**                  | Everything left is a wait step, a timer or a question  |
| **Overdue**                  | The task is past its due date                          |

Hold the pointer over a task (on a desktop) to see its turn in full, such as
_Needs victor (1) · Waiting on painters_.

## Since you last looked

**Since** shows what others changed on your boards since you last marked it
seen: steps completed, plan changes, Decisions and comments. Your own changes
are left out. Changes are grouped by task, oldest first, each with who made
it, why if they gave a reason, and when.

Two kinds of change are flagged under the line:

- **An agent changed a step a human owns**, in amber: an agent added,
  changed or dropped a step that is a person's.
- **Refused**, in red: someone tried to complete a step without its required
  fields.

Nothing is marked seen by looking. When you have read the page, press
**Mark all N as seen** at its foot (**Mark it as seen** when there is one).
A change that arrives while the page is open is added to it, so what you
mark is what you saw. When there is more than one page of changes, the
button reads **Mark N as seen, show more**.

When nothing is new, the page says _You are up to date_.
