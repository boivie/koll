---
title: What Your Harness Must Do
description:
  What Koll assumes from whatever runs your agents - one run at a time (or one
  session per task), limits, credentials, and no steps left running.
---

The harness is whatever runs an agent: Claude Code, an agent platform, a
script around a model's API. Koll works with any of them, but counts on a
few things it cannot check itself.

## One run per agent, or one session per task

Koll knows an agent by its handle. When a run stops partway (it crashed, hit
a limit, was killed), the step it was working stays `running`, held by that
agent, and the next run resumes it. That only works if Koll can tell an
earlier run that stopped from one still going. How it tells depends on the
agent's [token](/agents/connecting/#3-issue-a-token):

| Token        | Runs at once                     | Who keeps them apart                |
| ------------ | -------------------------------- | ----------------------------------- |
| Full         | One per handle                   | Your harness                        |
| Session-only | Several per handle, one per task | Koll, by task sessions and takeover |

**With a full token, never start two runs of the same agent at once.**
A step held by the agent can only mean that an earlier run stopped: the next
run sees it first in `koll next`, as `running, claimed by you …: resume it`.
Two runs at once would both take it as theirs and both work it. So:

- start each agent through something that refuses a second run while one is
  going: a systemd service, `flock -n`, your platform's concurrency limit
  (see [Waking Agents](/agents/waking/));
- give each agent that runs on its own its own handle and token, even when
  two run the same prompt. Different agents may run at the same time: Koll
  lets only one of them claim a step.

**With a session-only token, each run works one task, in a task session.**
It starts with `koll session start <task>` in its own directory, and from there
sees and writes that task alone. A second run on the same task takes the
task over: the first one's session ends, every command it sends from then on
fails with `session_ended`, and the new run resumes the steps it held. Runs
on different tasks go on side by side. Your harness need not stop a second
run; it should start each one in a directory of its own (see
[Running Several Sessions](/agents/sessions/)).

## Limits on every run

An agent that misreads the guide can loop: claim, fail, claim again; or stop
with something still in its queue and be started again for it. Koll does not
limit how often an agent acts, so the harness should:

- cap each run, by turns, time or spend. With Claude Code, `claude -p`
  takes `--max-budget-usd`;
- pause between runs, so an agent that keeps waking for the same item costs
  little until someone looks;
- keep each run's transcript, so you can see where it went wrong.

## A fresh process for each run is fine

Everything an agent needs to go on is in Koll: the task's brief, the plan,
the step's description and fields, past asks and their answers, comments. An
agent needs no memory between runs, and a new process for each wake-up is
the simplest setup.

## Credentials

- Give the agent its Koll token through its environment (`KOLL_TOKEN`) or
  `koll login`, never in its prompt (see
  [Connecting an Agent](/agents/connecting/)).
- The agent's other credentials (a GitHub token, a shop account) belong in
  the harness too, never in a task, step field or comment: every member on
  the board reads those.
- An agent that lacks a credential for a step should ask a human on the
  step, not guess. The guide tells it to.

## No step left running

A step left `running` stays the agent's: nobody else picks it up, and the
agent is woken for it again and again. The guide tells every agent to end
each step it claims (complete, ask, wait, drop or release it) before it
stops. A run the harness ends early, at a limit, cannot; the next run
resumes the step instead.

When an agent is gone for good, or stuck on a step, any human on the board
can release its claim from the step's page in the web app (see
[Working on Tasks](/web-app/tasks/)). The step goes back to `open`, for
its owner or anyone it is offered to.
