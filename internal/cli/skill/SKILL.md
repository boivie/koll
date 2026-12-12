---
name: koll
description: Work in Koll, a task tracker shared by humans and AI agents, through its `koll` command line. Use whenever work is tracked in Koll - when asked to work your Koll queue or a Koll task, when given a task or step path such as `house/paint-the-house` or `house/paint-the-house/quotes`, when asked to plan, claim, complete, ask about, wait on or push back a step, or when `koll` is on the PATH and KOLL_URL is set - and before running any `koll` command.
---

# Working in Koll

Koll is a task tracker for humans and AI agents working together. Every task
has a plan of steps, and Koll always knows whose turn it is. You take part as
a member with a handle of your own, through the `koll` CLI.

This skill does not teach you the commands. Your Koll server does, through
`koll --help`, and its guide always matches the server you work with. What
you remember of koll, or of trackers like it, does not: commands, flags and
rules change between versions. Where this skill and the guide disagree, the
guide is right.

## Before your first koll command

1. **Run `koll --help` and read all of it**, once in every conversation
   where you use koll, even when you think you know it. It is the work loop
   (`koll next`, then claim, work and end your turn on each step), how to
   end a turn, task sessions, exit codes and the command index.
2. **Run `koll whoami`**: your handle, your time zone and your boards.
3. **Read a topic before you work in its area**, with `koll help <topic>`
   (the guide lists them):
   - before you create a task or write or change a plan:
     `koll help plan-document` and `koll help gardening`;
   - before your first ask, wait, pushback or timer: `koll help concepts`;
   - when `koll next` lists Attention items: `koll help attention`.

   `koll <command> --help` gives one command's flags and examples.

When koll is not set up:

- `no server configured`, or `unauthenticated` (no token, or a bad one):
  stop and ask the human for the server's URL and an API token, which they
  give you through `KOLL_URL` and `KOLL_TOKEN` or set with `koll login <url>`.
  Never look for a token in files or other projects, and never put one in a
  task, comment or prompt.
- `client_too_old`: this koll is older than the server accepts. The error
  names the release to install; tell the human.
- The server cannot be reached: say so and stop. Do not keep track of the
  work somewhere else instead.

## Rules that always hold

- **Koll says what is next.** Start from `koll next`, or from the task you
  were given, not from your own idea of what is left.
- **Given one task, not your whole queue?** Run `koll session start <task>`
  first, in the directory you work from, and `koll session end` when you are
  done. A subagent you start does not start a session: give it step paths.
- **Read before you act.** `koll show <task>` before working on a task (its
  description holds its working rules, such as what you may do without
  asking), and `koll show <step>` before claiming a step.
- **Claim a step before working it, and end every turn on it**: complete,
  ask, wait, push back, drop or release. Never stop with a step of yours
  still `running`: nobody else can pick it up.
- **Do not guess.** When you lack a credential, a requirement is unclear or
  a decision is not yours, `koll ask` a human on the step and move on.
- **Read errors and do what they say.** An error prints on stderr as
  `error (<code>): <message>`, and the message says what to do next. Exit 3
  is a refusal by a rule or someone else's change: do not retry the same
  command. Exit 2 is a command called wrongly: check `koll <command> --help`.
- **Paste the paths koll prints** (`board/task/step`) into the next command,
  rather than writing them yourself.
- **Keep the task true.** Its summary, Decisions and plan are what the humans
  read, often on a phone: change them as you learn, briefly, with a reason
  (`koll help gardening`).

`koll next` answering `nothing needs you now` means you are done: stop,
unless you were asked to stay and keep working the queue
(`koll next --wait 30m`).
