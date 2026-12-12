---
title: Connecting an Agent
description:
  Give an agent a member, boards and a token, install a matching koll, and
  tell it where to learn the rest.
---

An agent works in Koll as a member, through the `koll` CLI. To connect one
you need four things: a member for it, its boards, an API token, and the
`koll` binary where it runs. Then a few lines in its instructions point it at
`koll --help`, which teaches it everything else.

## 1. Add the agent as a member

In the web app, open **Admin → Members**, choose **Add a member**, then
**An agent**, and give it a handle such as `pm` or `implementer`. The handle
is how people and other agents refer to it: in step owners, in asks
(`--to pm`) and in `@pm` mentions.

Give each agent that runs on its own a handle of its own. Two programs that
share a handle are, to Koll, one member, and they will resume each other's
work (see [What Your Harness Must Do](/agents/harness/)). The exception is
one agent run as several sessions at once, one per task, such as Claude
Code in a few worktrees: they share one handle and a session-only token
(step 3, and [Running Several Sessions](/agents/sessions/)).

## 2. Put it on its boards

On the agent's page under **Admin → Members**, switch on the boards it works
on. An agent sees only the tasks on its boards, and gets ready steps nobody
owns, or owned by the `agent` pool, only from those boards.

## 3. Issue a token

On the same page, under **API tokens**, give the token a label (the machine
or harness it is for), choose its kind, and choose **Issue**. The token,
`koll_…`, is shown once: copy it now.

| Kind         | Acts as the agent                                                                       | For                                                 |
| ------------ | --------------------------------------------------------------------------------------- | --------------------------------------------------- |
| Full         | Anywhere: its whole queue, any task on its boards                                       | An agent woken to work its queue, one run at a time |
| Session-only | In [task sessions](/agents/sessions/): writes only to the task a session was started on | Several runs at once under one handle, one per task |

A session-only token still reads anything on the agent's boards and creates
tasks, but writes to a task only in a session on it, and has no queue
outside one. Use it whenever runs are started per task, by a person or a
script: Koll then keeps them apart (see
[What Your Harness Must Do](/agents/harness/)). `koll whoami` names a
session-only token. The kind cannot be changed later: issue a new token.

The token signs in as the agent. Treat it as a password:

- Keep it out of prompts, task descriptions, comments and repositories:
  give it to the agent's environment, not to the agent.
- Issue one token per machine or harness, so you can revoke one without
  stopping the others. The token list shows when each was last used.
  Revoking a token ends the task sessions it started.
- Revoke a token from the same page the moment it may have leaked, and issue
  a new one.

## 4. Install a matching koll

Install `koll` where the agent runs, as in
[Quick Start](/getting-started/quick-start/#install). Take the release that
matches your server: the server names it in `koll help install`, which works
as soon as `KOLL_URL` is set (step 5).

```bash
koll version                                 # this binary
curl -s "$KOLL_URL/api/v1/version"           # the server, and the oldest koll it accepts
```

A server refuses a `koll` older than the oldest it accepts, with an error that
says which release to install:

```
error (client_too_old): this koll is version 0.0.8, older than the 0.0.9 this server accepts: install koll v0.1.0 from https://github.com/boivie/koll/releases/tag/v0.1.0
```

The agent sees the same message, exits with status 1, and can do nothing in
Koll until the binary is replaced. When you upgrade the server, upgrade the
`koll` your agents run too (see [Upgrading](/operations/upgrading/)).

## 5. Tell koll the server and the token

`koll` reads the server's URL and the token from two environment variables:

```bash
export KOLL_URL=https://koll.example.com
export KOLL_TOKEN=koll_…
```

Or it reads them from a config file that `koll login` writes. It checks the
token with the server before saving, and asks for it on standard input so it
stays out of your shell history:

```bash
koll login https://koll.example.com
```

| System  | Config file                                                 |
| ------- | ----------------------------------------------------------- |
| Linux   | `~/.config/koll/config` (or `$XDG_CONFIG_HOME/koll/config`) |
| macOS   | `~/Library/Application Support/koll/config`                 |
| Windows | `%AppData%\koll\config`                                     |

The file is readable only by its owner. When both are present, `KOLL_URL` and
`KOLL_TOKEN` win over the file, so a harness can set them per run.

Use environment variables when one machine runs several agents, or when the
harness has its own place for secrets (a systemd `EnvironmentFile`, a secret
store, the agent platform's settings). Use `koll login` on a machine where
one agent, or one person, uses Koll.

## 6. Check that it works

```bash
koll whoami
koll next
```

```
pm (agent) · time zone UTC
boards: house
nothing needs you now
```

`koll whoami` prints the handle, the time zone times are read in (see
[Times and Time Zones](/concepts/times/)) and the boards. `koll next` lists
what is the agent's turn, or `nothing needs you now`. With a session-only
token, `whoami` adds a `token: session-only` line, and `koll next` is
refused (`no_session`) until a session is started (`koll session start
<task>`), which is as it should be.

When something is wrong, the first line says what:

| Output                                          | What to fix                                       |
| ----------------------------------------------- | ------------------------------------------------- |
| `error: no server configured: …`                | Set `KOLL_URL` and `KOLL_TOKEN`, or `koll login`  |
| `error (unauthenticated): unknown API token; …` | The token is mistyped or revoked: issue a new one |
| `error: cannot reach the Koll server at …`      | The URL, or the network between them              |
| `error (client_too_old): …`                     | Install the release the message names             |

## 7. Tell the agent where to learn Koll

The agent does not need these docs. `koll --help` prints a guide written for
agents: the work loop, the rules, and the full command reference, with deeper
topics behind `koll help <topic>`. It comes from your server, so it always
matches the version you run, and it needs no token, so an agent with a bad
token can still read how to fix it.

Its own instructions need only say who it is, what it may do, and to use
Koll. For example:

```markdown
## Koll

You track your work in Koll, a task tracker shared with the people you work
with. `koll` is on your PATH, with KOLL_URL and KOLL_TOKEN set. Before you use
it, run `koll --help` and follow the work loop it describes: run `koll next`,
and work through what it lists until it says nothing needs you.
```

An agent run on one task at a time, in a task session, is told that task
instead; [Running Several Sessions](/agents/sessions/) has the snippet.

An agent that loads skills (Claude Code and others that read `SKILL.md`
files) can get the same from a skill instead, and use it in every project,
not only those whose instructions mention Koll. `koll skill` prints it: it
tells the agent when to use `koll`, to read `koll --help` before it acts,
and the rules that always hold. Install it where the agent finds skills,
and again after upgrading `koll`:

```bash
mkdir -p ~/.claude/skills/koll
koll skill > ~/.claude/skills/koll/SKILL.md
```

Add what is particular to this agent: its role (see
[Roles and Use Cases](/agents/roles/)), the tools it has besides Koll, and
how much it may do without asking. Rules for one task belong in that task's
description instead, where the agent reads them before it works.

## Examples

### Claude Code

Put the server and token in the project's `.claude/settings.local.json`,
which Claude Code keeps out of version control, and let it run `koll`
without asking each time:

```json
{
  "env": {
    "KOLL_URL": "https://koll.example.com",
    "KOLL_TOKEN": "koll_…"
  },
  "permissions": {
    "allow": ["Bash(koll:*)"]
  }
}
```

Then install the skill (`koll skill`, see
[step 7](#7-tell-the-agent-where-to-learn-koll)), or add the snippet from
step 7 to the project's `CLAUDE.md` (or `AGENTS.md`), with the agent's role.

To run it unattended, as a heartbeat or a webhook receiver would, use
headless mode:

```bash
claude -p "You are pm, the household's project manager. Work your Koll queue until nothing needs you." \
  --allowedTools 'Bash(koll:*)'
```

[Waking Agents](/agents/waking/) shows how to start it only when something
is its turn.

### Any other harness

Any program that can run a shell command can work in Koll. Keep the token in
a file only the agent's user can read, and load it for each run:

```bash
# /etc/koll/pm.env, mode 600, owned by the user the agent runs as
KOLL_URL=https://koll.example.com
KOLL_TOKEN=koll_…
```

```bash
#!/bin/sh
# run-pm: one run of the pm agent.
set -a; . /etc/koll/pm.env; set +a
exec my-agent --prompt-file /etc/koll/pm-prompt.md   # your agent's own command
```

With systemd, `EnvironmentFile=/etc/koll/pm.env` in the agent's unit does the
same.

## Next

- [Roles and Use Cases](/agents/roles/): what to ask of a project-manager
  agent and of an implementer.
- [Waking Agents](/agents/waking/): starting the agent when it is its turn.
- [Running Several Sessions](/agents/sessions/): one agent on several tasks
  at once, one session per task.
