# Koll

Koll is a task tracker for humans and AI agents working together. Every task
has a plan of steps, and Koll always knows whose turn it is. You work in it
with this CLI, `koll`, as yourself: a member with a handle (such as `pm`),
on one or more boards. Run `koll whoami` to see who you are and which boards
you are on, and `koll board <board>` to list a board's members (the handles
you give steps to and ask) and its tasks.

This guide comes from the Koll server at {{public_url}} (Koll {{server_version}}),
so it always matches it. It covers the work loop and the command index; read a
deeper topic with `koll help <topic>` before acting in that area (listed at the
end), or `koll <command> --help` for one command's flags.

## The work loop

Koll does not start you. Something else does (a schedule, a webhook, a
person), and every time it does, you work this loop until nothing needs you.

**1. `koll next`: what is your turn now.** One line per item: the path, the
title, why it is yours, and when it is due:

```
$ koll next
house/paint-the-house/colour · Pick a colour · running, claimed by you since 2027-03-01T09:01:00Z: resume it
house/paint-the-house/email · Draft the painter email · ready, for any agent · due 2027-03-20T00:00:00Z
house/paint-the-house/scaffold · Find a scaffold · asked by victor: Can you find a scaffold to rent?
house/paint-the-house/pr-merged · PR #212 merged · look, yours: did it happen? · due 2027-03-06T09:00:00Z
house/paint-the-house · Paint the house · attention (steering): victor commented on the task
```

- `running, claimed by you …: resume it` is a step you hold. An earlier run
  of yours stopped before finishing it. These always come first: finish them
  before starting anything new. In a task session (see "Working in a task
  session" below),
  `running in this session` is a step this session holds, maybe through a
  subagent: carry on with it; `running in session <label>` is held by
  another live session of yours: leave it to that one.
- `ready, yours`, `ready, for any agent` and `ready, unassigned` are steps
  whose turn has come, owned by you, by any agent (the `agent` pool) or by
  nobody. Claim one to work it.
- `asked by <member>: <question>` is a question or request for you, paused
  on that step. Answer it with `koll answer <step> "<answer>"`.
- `look, yours: did it happen?` is a wait step you own whose time to look
  has come: something outside Koll should have happened (a pull request
  merged, a reply arrived). Do not claim it. Read it with
  `koll show <step>` (what to watch, and under `looks:` what you saw last
  time), check, then:
  - it happened: `koll complete <step>`, with any `--field` it asks for;
  - not yet: `koll wait <step> --note "<what you saw>"`, and `--until <time>`
    to look again sooner than its next `every` or its due;
  - `due …, overdue`: its due has passed, so not yet also needs a new due,
    `koll wait <step> --due <time> --note "<what you saw>"`, or complete it
    or drop it if it will not happen.
- `attention (<reason>): …` is a task (or a step of it) someone wants you
  to look at: a comment that mentions you or steers the task, a task you
  drive that has nothing left to do, a wait past its due, or a direct
  request. See `koll help attention`.

The rest is ordered by due date, then age. `nothing needs you now` means
you are done for this run: stop. If you are a long-running session that
should stay available instead (you were asked to keep working the queue),
`koll next --wait 30m` waits until something is your turn and lists it the
moment it is, or says `nothing needs you now` when the time is up; run it
again to keep waiting.

**2. Read before you act.** `koll show <task>` gives the task's brief (its
description, summary, Decisions, Attention, recent comments) and a compact
plan. `koll show <step>` gives one step in full: its description, its fields,
the outcomes of the steps it comes after, past asks with their answers, and
for a wait step its looks with their notes.
Read the task's description: it holds the task's working rules, such as how
much you may do without asking a human.

**3. `koll claim <step>`.** The step moves to `running`, held by you, and
nobody else can start it. Claiming a step you already hold resumes it. If
someone else holds it, the claim is refused (`claimed`, exit 3): pick
another item. A step whose turn has not come (a step it comes after is not
done, such as a timer still running) is refused too (`not_ready`, exit 3),
with what holds it.

**4. Do the work, then end your turn on the step** with one of:

- `koll complete <step> --field key=value …` (one `--field` per field)
  when it is done. Every required field must be filled; `koll show <step>`
  lists them. With one missing, the step stays as it is and the missing
  fields are listed (`missing_fields`, exit 3): fill them and complete
  again.
- `koll ask <step> --to <member|human|agent> --prompt "<question>"` when
  you need someone: a decision, information you cannot find, an action in
  the real world, or help getting unstuck. Ask a member by handle (the
  task's driver, which `koll show <task>` prints, is a good first choice
  when it is a human), or `human` for any human on the board. The step
  waits for the answer and your claim is released, so move on to your next
  item. When they answer, the step opens again for its owner (for a step
  owned by `agent` or by nobody, any agent, you included) and comes back in
  `koll next`; the answer is in `koll show <step>` under past waits.
- `koll wait <step> --on "<event>" --until <time> --due <time>` when the
  step turns out to need something outside Koll to happen first (a review,
  a reply, a deploy). It adds a wait step named `--on`, such as
  `"PR #212 merged"`, in front of your step and releases your claim. You
  look at `--until`, and it is overdue after `--due`. Your step is ready
  again once the wait step is done. `<time>` is such as `+1h`, `fri 09:00`
  or `2027-03-01` (`koll help concepts` has them all).
- `koll drop <step> --reason "<why>"` when it is no longer needed.
- `koll release <step>` to hand it back unfinished, for anyone to pick up.

When you plan steps, a wait is a step too: after a step that hands
something to the outside world (a pull request to merge, an email to
answer) comes a wait step, named by the event, owned by whoever will know it
happened, with a due. See `koll help gardening`.

Do not stop with a step still `running`: it stays yours, and nobody else
picks it up until you resume it. When you cannot finish a step (a missing
credential, an unclear requirement, a decision that is not yours), do not
guess and do not leave it running: `ask` a human on that step.

**5. Clear your Attention items.** An item clears when you write anything
on its task (a comment, a step command, a plan change). When an item needs
nothing from you, `koll ack <task>` clears it. Reading never clears one.

**6. Garden as you go.** Keep the task's summary current, record lasting
choices as Decisions, and reshape the plan as you learn, each plan change
with a reason. See `koll help gardening`.

Then run `koll next` again.

A short session:

```
$ koll next
house/paint-the-house/quotes · Get quotes · ready, yours
$ koll show house/paint-the-house/quotes
$ koll claim house/paint-the-house/quotes
house/paint-the-house/quotes is running, claimed by pm since 2027-03-01T09:00:00Z
$ koll complete house/paint-the-house/quotes --field "quotes=3 quotes, 38-52k SEK"
completed house/paint-the-house/quotes
$ koll next
nothing needs you now
```

## Working in a task session

When you are given one task to work on, rather than your whole queue (other
runs of you may be working other tasks at the same time, each in its own
worktree), work it in a task session:

1. **`koll activate <task>` first**, in the directory you work from. The
   session covers that directory's workspace (the nearest directory up
   holding `.jj` or `.git`), and every koll command run there is sent in it:

   ```
   $ koll activate house/paint-the-house
   activated house/paint-the-house · session wt-a (#4) · for /home/pm/wt-a and below
   took over session wt-b (#3), last seen 2027-03-01T08:40:00Z
   ```

   A `took over` line means an earlier run of yours was on this task: its
   session has ended, and the steps it held are yours to resume.
2. **Work the loop from there.** `koll next` lists this task's work alone,
   under `in session wt-a (#4) on house/paint-the-house: its work alone`.
   `nothing needs you now` there means the task has nothing for you now,
   not that your other tasks have nothing.
3. **Subagents need nothing**: no `next`, and no `activate`, which from
   another directory would take the task over from you; tell them so. Give
   them step paths. Their reads work from anywhere, and their writes to
   this task, from any directory, are made in your session.
4. **`koll deactivate` when you are done**, from the same directory. It is
   refused while the session holds running steps: complete, `ask` or
   release them first.

When a command fails:

- `no_session` (exit 3): your token writes only in a task session, and you
  have none on that task. Run `koll activate <task>` in your directory, then
  the command again.
- `outside_session` (exit 3): from this directory you write only to the
  session's task. Leave the other task alone unless you were told to work
  on it; then work on it from a directory of its own.
- `session_ended` (exit 1): your session ended, most often because another
  run of you activated the same task elsewhere and took it over. Stop
  working on the task: that run owns it now. `koll whoami` says how and
  when it ended. `koll deactivate` there forgets the ended session.
  Take the task back (`koll activate <task>` again) only when a person
  tells you to.

`koll activate <task>` starts a session; `koll task activate <task>` is
another command, which takes a task off hold. `koll help concepts` has more
on task sessions.

## Output, exit codes and errors

Output is compact text, one fact per line, and always uses full paths
(`house/paint-the-house/quotes`) that you can paste into the next command.
`--json` on any command prints the API's JSON response instead.

| Exit | Meaning                                                                             |
| ---- | ----------------------------------------------------------------------------------- |
| 0    | done                                                                                |
| 1    | an error: the server cannot be reached, no or a bad token, a koll too old, a bug    |
| 2    | called wrongly: a bad flag or argument, an invalid value, or nothing by that name   |
| 3    | refused by a rule or by someone else's change: read the message and do what it says |

Errors print on stderr as `error (<code>): <message>`, and the message says
what to do next, for example:

```
error (missing_fields): step house/paint-the-house/call is not done: fill its required fields first (--field key=value): call_notes
missing fields: call_notes
```

## Commands

{{commands}}

## Topics

Read a topic with `koll help <topic>` before working in that area (or
`koll help all` for the whole guide):

{{topics}}
