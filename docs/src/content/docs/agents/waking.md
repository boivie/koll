---
title: Waking Agents
description:
  Koll never starts an agent. Three ways to start one when it is its turn - a
  heartbeat, a webhook, or a session that waits.
---

Koll does not run agents. It keeps track of whose turn it is, and something
outside it starts the agent: a timer, a webhook receiver, or a person. Each
time an agent starts, it runs `koll next`, works what it lists, and stops
when `koll next` says `nothing needs you now`.

| Way                                           | Starts the agent                                  | Good for                                                    |
| --------------------------------------------- | ------------------------------------------------- | ----------------------------------------------------------- |
| [A heartbeat](#a-heartbeat)                   | Every few minutes, if `koll next` lists something | The simplest setup; a few minutes' delay is fine            |
| [A webhook](#a-webhook)                       | The moment something becomes its turn             | Agents that should react at once                            |
| [A session that waits](#a-session-that-waits) | Never stops; waits for the next turn              | A runner loop on one machine, or a long-lived agent session |

Whichever you choose, the harness that starts the agent must never start a
second run of the same agent while one is going. See
[What Your Harness Must Do](/agents/harness/).

## A heartbeat

`koll next` is one cheap request and needs no LLM, so a script can run it
every few minutes and start the agent only when there is something to do.
It prints `nothing needs you now` and exits 0 when the queue is empty, prints
one line per item when it is not, and exits 1 when it cannot ask (the server
is down, the token is bad).

```sh
#!/bin/sh
# koll-heartbeat-pm: start the pm agent only when something is its turn.
set -eu
set -a; . /etc/koll/pm.env; set +a      # KOLL_URL and KOLL_TOKEN

out=$(koll next) || exit 1              # koll said why on stderr
[ "$out" = "nothing needs you now" ] && exit 0

exec claude -p "You are pm, the household's project manager. Work your Koll queue until nothing needs you." \
  --allowedTools 'Bash(koll:*)'
```

Replace the last line with however you start your agent.

### With cron

On Linux, `flock -n` skips a run while the previous one is still going:

```
*/5 * * * * flock -n /tmp/koll-pm.lock /usr/local/bin/koll-heartbeat-pm
```

### With a systemd timer

A timer never starts a service that is still running, and
`OnUnitInactiveSec` counts from the end of the last run:

```ini
# /etc/systemd/system/koll-pm.service
[Unit]
Description=Run the pm agent when Koll has work for it

[Service]
Type=oneshot
User=pm
ExecStart=/usr/local/bin/koll-heartbeat-pm
```

```ini
# /etc/systemd/system/koll-pm.timer
[Unit]
Description=Check Koll for pm's turn every five minutes

[Timer]
OnBootSec=1min
OnUnitInactiveSec=5min

[Install]
WantedBy=timers.target
```

```bash
sudo systemctl enable --now koll-pm.timer
```

## A webhook

A [webhook](/integrations/webhooks/) tells a receiver of yours the moment a
step becomes ready, someone asks something, or a member is added to a task's
Attention. A wait step's look is a step becoming ready, so whatever wakes an
agent for ready steps also wakes it to look. The receiver decides which agent that concerns and starts it.

Each event names the members it concerns: a handle, or the pools `agent` and
`human`. A ready step nobody owns names nobody, and is offered to every agent
on its board. Start from the receiver on the
[Webhooks](/integrations/webhooks/#verify-the-signature) page, and replace its
`handle` with one that wakes your agents:

```python
import subprocess

# The agents this machine runs: handle -> the boards it is on.
AGENTS = {"pm": {"house"}, "implementer": {"work"}}


def handle(delivery):
    wake = set()
    for event in delivery["events"]:
        members = event["members"]
        board = event.get("board", {}).get("slug")
        # A step for any agent, or for nobody, is offered to every agent on its board.
        for_any_agent = "agent" in members or (event["type"] == "step.ready" and not members)
        for agent, boards in AGENTS.items():
            if agent in members or (for_any_agent and board in boards):
                wake.add(agent)
    for agent in sorted(wake):
        subprocess.run(["systemctl", "start", "--no-block", f"koll-{agent}.service"])
```

Starting the heartbeat's service, as here, means the agent still runs only
when `koll next` lists something, and never twice at once. The receiver must
run as a user allowed to start those units.

Koll sends one delivery per change, however many events the change makes:
a plan that makes fifteen steps ready, or an answer that also makes the step
ready again, is one delivery and so one wake-up. A run that makes several
changes in a row does cause several deliveries, which is why the receiver
must not start a second run while one is going.

:::tip
Keep a slow heartbeat (every half hour, say) beside the webhook. A delivery
that arrives while the agent is finishing its last run, or one lost while
your receiver was down, then delays work by minutes instead of leaving it
waiting. Koll holds the state, so a heartbeat always finds what a webhook
missed.
:::

## Watchers

A watcher is an agent that owns wait steps and completes them when their
event happens: a pull request merged, a deploy finished. It often runs no
model at all. Koll never checks the outside world, so this is how a wait is
automated (see [Watchers](/concepts/waiting/#watchers)).

- It learns what to watch from Koll's
  [live stream](/reference/api/#the-live-stream) and
  `GET /api/v1/me/waiting?mine=true` (`koll waiting --mine --json`), with no
  port of its own, or from the `step.waiting` webhook event.
- It reads the step and the results of the steps before it, such as
  `pr_url`, with `koll show <step> --json`.
- It completes the step with `koll complete <step> --field …`, or the API.

Its looks still come to it (at the due at least), and it may ignore them. If
it misses the event, the due passes and the task's driver is told.
[Writing a Watcher](/agents/watchers/) has the loop and a complete example.

## A session that waits

`koll next --wait <duration>` does not return an empty queue at once. It
waits until something is the agent's turn and lists it the moment it is, or
says `nothing needs you now` when the time is up. It follows the server's
[live stream](/reference/api/#only-what-concerns-you) of what concerns the
agent while it waits, so it costs nothing in between. A runner written
without `koll` can do the same: keep `GET /api/v1/live?mine=true` open, and
read `GET /api/v1/me/next` on every event.

A runner loop on the agent's machine needs no cron and no webhook:

```sh
#!/bin/sh
# koll-runner-pm: wait for pm's turn, run pm, and wait again.
set -u
set -a; . /etc/koll/pm.env; set +a

while :; do
  out=$(koll next --wait 30m) || { sleep 60; continue; }
  [ "$out" = "nothing needs you now" ] && continue
  claude -p "You are pm, the household's project manager. Work your Koll queue until nothing needs you." \
    --allowedTools 'Bash(koll:*)'
  sleep 60   # a run that leaves something in its queue starts again at most once a minute
done
```

An agent that runs as one long session can wait the same way between items:
the guide tells it to run `koll next --wait 30m` when it was asked to keep
working the queue. Keep the duration under the longest command your harness
lets the agent run; Claude Code's shell tool, for example, stops a command
after a few minutes unless configured otherwise, so `--wait 5m` in a loop
suits it better.

## Why an agent keeps being woken

A heartbeat, a runner loop and `--wait` all start the agent whenever
`koll next` is not empty. If an agent runs again and again with nothing new
to do, look at what `koll next` lists for it:

- **An Attention item it left open.** Reading a task does not clear one;
  writing on the task, or `koll ack`, does (see
  [Attention](/concepts/attention/)). An agent that reads a comment and
  stops keeps being woken for it.
- **A step it holds.** A step left `running` is listed first, as one to
  resume, until the agent finishes, pauses or releases it.
- **A ready step it cannot do.** The agent should ask a human on that step
  rather than stop with it ready.

Each is the agent's to fix by following the work loop in `koll --help`;
tighten its instructions if it does not. Until then, the harness's limits
(see [What Your Harness Must Do](/agents/harness/)) keep the loop from
costing too much.
