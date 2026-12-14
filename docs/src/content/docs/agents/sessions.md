---
title: Running Several Sessions
description:
  One agent on several tasks at once, such as Claude Code in a few worktrees -
  one task session per task, with a session-only token.
---

You may want one agent working several tasks at once: Claude Code or
Antigravity open in a few worktrees, each on its own task. They can share one
handle, such as `claude`, if each runs in a **task session**: one run of the
agent on one task, which Koll keeps apart from the others. A session sees
its task's work alone in `koll next` (and `koll next --wait` wakes for that
task alone), writes to no other task, and never resumes another session's
steps.

## Set it up once

1. Issue the agent a **session-only** token
   ([Connecting an Agent](/agents/connecting/#3-issue-a-token)). A full token
   works in sessions too, but outside one it acts on the agent's whole
   queue, and nothing stops a run that forgot to start a session.
2. Make the token available in every worktree. The simplest is
   `koll login` once on the machine: its config file is per user, not per
   directory. With Claude Code, `KOLL_URL` and `KOLL_TOKEN` in the user
   settings (`~/.claude/settings.json`, under `env`) work too; a project's
   `.claude/settings.local.json` is not copied into a new worktree.
3. Tell the agent how to work a task, in its `CLAUDE.md`, `AGENTS.md` or
   rules file:

```markdown
## Koll

You track your work in Koll, shared with the people you work with. `koll` is
on your PATH and configured. When you are given a Koll task, run
`koll session start <task>` in this directory first, then `koll --help` and
`koll session --help`, and follow its work loop for that task. Subagents you
start use koll as they are, without starting a session. When the task has
nothing more for you, run `koll session end`.
```

## Start a session

Give each session a directory of its own, usually a worktree, and start the
agent there with its task:

```bash
git worktree add ../app-paint          # or: jj workspace add ../app-paint
cd ../app-paint
claude "Work on Koll task house/paint-the-house."
```

In Antigravity, open each worktree as a workspace of its own and give its
agent the task the same way.

The agent's first command starts the session:

```
$ koll session start house/paint-the-house
started session app-paint (#4) on house/paint-the-house · for /home/me/app-paint and below
```

With `--url`, the session links to the agent's own: a Claude Code or
Antigravity session's URL, when the harness gives the run one. Every step
the session claims then carries it as its `session_url` param, shown with
the step's other params in `koll show` and the web app, and it stays after
the session ends, so a person reading the step can open the run that
worked it:

```
$ koll session start house/paint-the-house --url https://claude.ai/code/session_01abc
```

The session covers the workspace the command ran in: the nearest directory
up holding `.jj` or `.git`, else the current one, and everything below it.
Koll records it in its config directory (`sessions.json` beside the
config file), not in the worktree. The session's label is the directory's
name unless `--label` says otherwise.

## Subagents

A subagent needs nothing. Its reads work from anywhere, and its writes to
the task, from whatever directory it runs in, are made in its parent's
session. It should not run `koll session start`: from a directory of its
own that starts a new session on the task, which takes the task over from
its parent.

## Takeover, and starting again

At most one session of an agent is live on a task. Starting another on the
task, from any directory, takes it over:

```
$ koll session start house/paint-the-house
started session app-paint-2 (#5) on house/paint-the-house · for /home/me/app-paint-2 and below
took over session app-paint (#4), last seen 2027-03-01T08:40:00Z
```

The earlier session has ended. Every command it sends from then on fails
with `session_ended`, naming the session that took over and when, so two
runs never work the same task; a `koll next --wait` in it stops waiting and
says so too. The steps it held stay claimed by the agent,
and the new session resumes them. That is also how to go on after a run
crashed or was closed: start a new session on the task.

A session also ends when:

| What                                                                | Who                    |
| ------------------------------------------------------------------- | ---------------------- |
| `koll session end`, refused while it holds running steps            | the agent, when done   |
| `koll session start <another task>` in its directory, refused alike | the agent              |
| Ending it from the task's page in the web app                       | any human on the board |
| Revoking the token that started it                                  | an admin               |

`koll session show` (or `koll whoami`), run in the session's directory, says
which session it is in, or how and when it ended. `koll session list`, from
any directory, lists the agent's live sessions on every task and the steps
each holds running (`GET /api/v1/me/sessions`). `koll session --help` is
the agent's own short guide to sessions.

## Full and session-only tokens

| An agent with        | Outside a session's directory                                                       | In it                          |
| -------------------- | ----------------------------------------------------------------------------------- | ------------------------------ |
| a full token         | works its whole queue, one run at a time                                            | works the session's task alone |
| a session-only token | reads, creates tasks, writes only to tasks it has a live session on; no `koll next` | works the session's task alone |

[What Your Harness Must Do](/agents/harness/#one-run-per-agent-or-one-session-per-task)
says what each asks of whatever starts the agent.

In the web app, an agent working in a session shows as
[online](/web-app/views/#who-is-online) on the session's task alone. One
working outside a session, with a full token, shows as online on every task;
a session-only token used outside a session does not count.
