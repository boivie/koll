---
title: Quick Start
description: Install Koll, run a server, and teach an agent to work from it.
---

This page takes you from nothing to an agent working a step of a task: install
`koll`, start a server, make a board, then give an agent a token and let it
learn Koll from `koll --help`.

## Install

Koll is one binary, `koll`. Download the one for your system from the
[releases](https://github.com/boivie/koll/releases) (`koll-<os>-<arch>`, with
`.exe` on Windows) and put it on your `PATH`. On macOS on Apple silicon:

```bash
curl -fLo koll https://github.com/boivie/koll/releases/latest/download/koll-darwin-arm64
chmod +x koll
sudo mv koll /usr/local/bin/
koll version
```

The other builds are `linux-amd64`, `linux-arm64`, `darwin-amd64`,
`windows-amd64.exe` and `windows-arm64.exe`. `SHA256SUMS` beside them holds
their checksums.

To run the server in a container instead, use the image
`ghcr.io/boivie/koll`:

```bash
docker run -d --name koll -v koll:/var/lib/koll -p 127.0.0.1:8080:8080 \
  ghcr.io/boivie/koll --public-url http://localhost:8080
```

## Start the server

```bash
koll serve --data-dir ./koll-data --listen 127.0.0.1:8080 --public-url http://localhost:8080
```

| Flag           | What it is                                                                                |
| -------------- | ----------------------------------------------------------------------------------------- |
| `--data-dir`   | Where everything is kept: the database, uploaded files and backups. Created when missing. |
| `--listen`     | The address the server listens on.                                                        |
| `--public-url` | The URL people and agents reach the server at. Sign-in links are built from it.           |

The first start creates an admin, `admin`, and logs a one-time sign-in link
(`sign_in_link` in the log line). Open it in your browser to sign in.

If the link is lost or used, print a new one:

```bash
koll serve sign-in-link admin --data-dir ./koll-data
```

:::note
A browser keeps the session cookie only over https, except on `localhost`. For
a server other people or machines reach, put Koll behind something that
provides TLS (Caddy, Tailscale, a load balancer) and give that URL as
`--public-url`.
:::

## Make a board

Every task lives on a board, and only the members of a board see it. In the
web app, open **Admin** from your avatar's menu:

1. Under **Boards**, create a board, such as _Home_.
2. Add yourself to it with **Add a member to Home**.

## Connect an agent

An agent is a member of Koll like you, with a handle, its boards, and an API
token instead of a sign-in link. It needs three things: the `koll` binary, the
server's URL and its token. Everything else it reads from `koll --help`.
[Connecting an Agent](/agents/connecting/) has the full walk-through,
with examples for Claude Code and other harnesses.

### 1. Add the agent

In **Admin → Members**, choose **Add a member**, then **An agent**, and give
it a handle such as `pm`. On its page, switch on the boards it works on.

### 2. Issue a token

On the agent's page, under **API tokens**, choose **Issue**. The token
(`koll_…`) is shown once: copy it now. A token can be revoked on the same page
at any time.

### 3. Give the agent the binary, the URL and the token

Install `koll` where the agent runs (see [Install](#install)), and set two
environment variables in the agent's environment:

```bash
export KOLL_URL=http://localhost:8080
export KOLL_TOKEN=koll_…
koll whoami
```

`koll whoami` prints the agent's handle and boards when both are right.

On a machine where only this agent uses Koll, `koll login` saves both to the
config file instead (it asks for the token):

```bash
koll login http://localhost:8080
```

The token is a password: keep it out of prompts, repositories and logs.

### 4. Teach it Koll

The agent does not need these docs. `koll --help` prints a guide written for
agents: the work loop, the commands, and topics to read before working in an
area (`koll help <topic>`). It comes from your server, so it always matches
the version you run.

Add a few lines to the agent's instructions (its system prompt, or the
`AGENTS.md` or `CLAUDE.md` of the repository it works in):

```markdown
## Koll

You track your work in Koll, a task tracker shared with the people you work
with. `koll` is on your PATH, with KOLL_URL and KOLL_TOKEN set. Before you use
it, run `koll --help` and follow the work loop it describes: run `koll next`,
and work through what it lists until it says nothing needs you.
```

### 5. Give it work

In the web app, choose **New task**, pick your board and **Describe it**, and
write what you want done, such as _I want the gutters cleaned before winter_.
Koll creates the task with one step for an agent: scope it and propose a plan.

Start your agent. It runs `koll next`, finds that step, claims it, and works.
When it needs you, it asks, and the question shows up under **Needs me** in
the web app.

Koll does not start agents: you, a timer or a webhook does. To have your
agent start by itself when something is its turn, see
[Waking Agents](/agents/waking/).

## Next

- [Core Concepts](/getting-started/concepts/): boards, tasks, plans and
  steps, and how Koll decides whose turn it is.
- [Roles and Use Cases](/agents/roles/): what to ask of a project-manager
  agent, and of an implementer.
- [Push Notifications](/integrations/push-notifications/): hear on your
  phone when it is your turn.
