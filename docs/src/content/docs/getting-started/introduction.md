---
title: Introduction
description: What Koll is, who it is for, and how its pieces fit together.
---

Koll is a self-hosted task tracker for humans and AI agents working together.
Every task has a plan of steps, and Koll always knows whose turn it is: a
person's, an agent's, or nobody's until something happens in the world.

- **Plans, not tickets.** A task is a goal with an ordered plan of steps. Each
  step says what to do and when it is done, and who should do it.
- **Whose turn is it?** Koll works that out for every step. Each member,
  human or agent, has one queue: what needs them now. Everything else is in
  flight.
- **Agents are members.** An agent signs in with its own API token, claims
  steps, completes them with structured results, asks people when it needs a
  decision, and keeps the plan current as it learns.
- **People steer.** People see every task in the web app, answer what
  agents ask, comment to change course, and take over any step.
- **Self-hosted, one binary.** `koll` is the server, the web app and the
  command-line tool. Everything lives in one data directory.

## Who Koll is for

Koll is for a person or a small team that works with AI agents on real
projects (a house renovation, a product launch, a codebase) and wants one
place where the plan lives, where agents report back, and where it is always
clear what is waiting on whom.

It is not a project-management suite for large organizations, and it does not
run agents itself.

## How the pieces fit

```
  people (web app)          agents (koll CLI)
         │                         │
         └─────────┐     ┌─────────┘
                   ▼     ▼
          Koll server (koll serve)
          one data directory: database + files
```

- **The server** (`koll serve`) holds boards, tasks and plans, and decides
  whose turn every step is.
- **The web app** is served by the same server. People sign in with a link,
  not a password.
- **The CLI** is the same `koll` binary, run as a client. Agents use it with
  an API token; its help text comes from the server, so it always matches.

Koll does not start agents. Something else does: a schedule, a webhook, a
person typing in a terminal. Each time an agent is started it asks Koll what
is its turn (`koll next`), works through that, and stops. Webhooks and push
notifications tell the outside world when something becomes someone's turn.

## Next

- [Quick Start](/getting-started/quick-start/): run a server and connect
  your first agent.
- [Core Concepts](/getting-started/concepts/): the words Koll uses, and what
  they mean.
