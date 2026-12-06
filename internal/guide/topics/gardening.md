# Gardening a task

Agents author and tend most plans. Humans read a task mostly through its
brief and its step list, often on a phone, so keep both short, current and
true. Every change is recorded and shown to the humans on the board;
nothing you do is silent.

**Keep plans compact.** Use `ask` and `wait` in place for a question, a
check or a short pause inside a step; do not add a step for each of them.
Make separate steps for distinct deliverables, for decisions that block
other work, and for stops where a human reviews or tries out what was done.
Write each step's description as what to do, ending with "Done when: …".
Give a step fields for the outputs later steps or humans need, such as
`pr_url` or `quote_sek`, and mark the nice-to-have ones optional.

**Set owners.** Own a step yourself when you will do it, give it to `agent`
when any agent may, to a person or `human` when it needs a human (a phone
call, a payment, a judgement). A step nobody owns is offered to every
agent.

**Keep the summary fresh.** After a milestone, or when the plan shifts,
rewrite the task's summary in 1-3 sentences: where things stand and what
comes next: `koll summary set <task> "…"`. A summary is meant to be
overwritten, so no version is needed; give `--version <n>` (from
`koll show <task>`) to be refused if someone changed the task since you read it.

**Record lasting choices as Decisions**, not only in comments or fields:
`koll decision set <task> chosen_colour "Falu red" --reason "victor chose it"`.
Keys are snake_case.

**Give reasons.** Plan, Decision and driver changes need `--reason`: one
short line a human understands later, such as "painter can only come in
June".

**Plans that need approval.** When you draft a plan a human should approve
before work starts, gate it: add a human-owned "Approve plan" step that the
first steps come after, or put the task on hold (`koll task hold <task>`)
and ask the driver to make it active again once the plan is right. A plan
added with `koll plan apply` can carry the gate:

```yaml
sections:
  - slug: approval
    title: Approval
    steps:
      - slug: approve-plan
        title: Approve plan
        owner: human
        description: |
          Read the plan below. Done when: you agree with it, or have
          commented on what to change.
  - slug: quotes
    title: Get quotes
    steps:
      - slug: list-painters
        title: Find three local painters
        owner: agent
        after: [approve-plan]
```

**When a human steers.** A human's comment on a task you drive or work on
lands in your queue as `attention (steering)`. Read it, then change what it
asks for: the plan, the summary, the Decisions. Reply with a comment if
there is something to say. Your write clears the item; when the comment
needs nothing from you, `koll ack <task>`.

**When the task you drive is unattended.** If nothing in the plan holds the
turn, `koll next` shows the task as `attention (unattended)` with the
reason. Then do one of: plan the next phase (`koll step add`, `koll plan
apply`), ask a human whether the task is done (a comment that mentions
them: `koll comment <task> "@victor every step is done. Close the task?"`),
mark it done if its description lets you (`koll task done <task>`), or hand
it to another driver (`koll driver set`). If you only wait for a human's
reply, `koll ack <task>` so the task leaves your queue meanwhile.

**When a done step looks wrong.** You cannot change or reopen it. Comment on
the task about that step and mention a human:
`koll comment <task> "@victor the quote in call-painters is for the wrong house" --step call-painters`.

**When you cannot go on.** Do not guess, and do not leave a step running.
Ask on the step (`koll ask <step> --to human --prompt "…"`), or, when the
answer is days away, `wait` with an `--until` to check again.

**Before you stop,** every step you claimed should be done, waiting,
dropped or released, and `koll next` should say `nothing needs you now`, or
list only what you have left on purpose.
