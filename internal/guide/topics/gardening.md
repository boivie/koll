# Gardening a task

Agents author and tend most plans. Humans read a task mostly through its
brief and its step list, often on a phone, so keep both short, current and
true. Every change is recorded and shown to the humans on the board;
nothing you do is silent.

**Keep plans compact.** Use `ask` in place for a question inside a step;
do not add a step for each one. Make separate steps for distinct
deliverables, for decisions that block other work, for stops where a human
reviews or tries out what was done, and for waits (below).
Write each step's description as what to do, ending with "Done when: …".
Give a step fields for the outputs later steps or humans need, such as
`pr_url` or `quote_sek`, and mark the nice-to-have ones optional. When an
output is something a human can open (a pull request, a vendor's page, a
sofa to buy), ask for its link: a key ending in `_url` takes only a full
URL, such as `https://github.com/acme/app/pull/42`, not `42`.

**Plan waits as steps.** When a step ends by handing something to the
outside world (a pull request for review, an email to painters, a deploy),
the next step is a wait step for what must happen there. Do not describe
the wait in a step's text ("open the PR, then wait for it to be merged"):
a wait step shows the plan is waiting, and on what, and Koll tells the
owner when to look.

- Name it by the event: "PR merged", "Painters send their quotes".
- Give it to the member who will know it happened: a person who will see
  the reply, an agent that watches the pull request, or yourself.
- Give it a due: `within: 3d` counted from its turn, or `due` a time. Add
  `every: 1d` for regular looks until then.
- Give it params for what its owner watches, such as `pr_url` and
  `want: merged`, not a block in its description: a watcher reads params,
  and one changes alone when the pull request is replaced
  (`koll step edit <step> --param pr_url=… --reason "…"`). A value known
  only later is set by the step that learns it: opening the pull request
  ends with setting the wait step's `pr_url`.
- Give it fields for what it brings back, such as `merge_sha`, and let the
  next step come after it.
- When time alone must pass ("paint dries", "not before May 1"), plan a
  timer: `kind: timer` with `for` or `until`. The step after it cannot be
  claimed until the timer is done; to start early, someone ends the timer
  with `koll complete`.

```yaml
sections:
  - slug: change
    title: Make the change
    steps:
      - slug: open-pr
        title: Open the pull request
        owner: dev
        description: |
          Done when: the PR is open, and pr-merged has its pr_url
          (koll step edit <task>/pr-merged --param pr_url=…).
        fields:
          - { key: pr_url }
      - slug: pr-merged
        title: PR merged
        kind: wait
        owner: gh-watch
        after: [open-pr]
        within: 3d
        params:
          want: merged
      - slug: verify
        title: Verify it on staging
        owner: dev
        after: [pr-merged]
```

**Plan for a no where one is expected.** A review, an approval or a
supplier's confirmation can come back no. Give that step prepared rework:
`rework` in the plan document (`koll help plan-document` has the pull
request example), or `koll step edit <step> --rework <file> --reason "…"`.
Every pushback then puts that work in front of it, and the watcher only has
to report the no. Say in the step's description when to push back, as
"Done when:" says when it is done: "Changes requested: push back with the
review's link, keyed by its id." Where a no would mean going another way,
say that route in the description too, in prose; the driver acts on it.

**Group what lands as one.** When one thing passes between members on its
way to landing (a commit an agent writes, a person polishes and opens as a
pull request, and a review approves; an order placed, delivered and
paid), make it a group of steps, one step per handoff, so each turn is
still a step and the plan reads as one row per thing
(`koll help plan-document` has the commit example):

- Put the spec in the group's description: what to change, what to model
  it on, the check that says it works. Keep its steps to their part and
  "Done when: …"; an agent working any of them reads the group's
  description first.
- Give the group's gate (the review's wait step) prepared rework, so a no
  puts the fixes in front of it, inside the group.
- Do not group a run of steps one member does alone, or a single step: a
  group earns its place when the turn passes between members inside it.
- In a long piece of work, plan the next groups as the current ones near
  their end rather than every one up front: add the next commit with
  `koll plan apply <task> -f next.yaml --reason "…"`, written like the
  last one, with `after` the last group.
- A plan that started flat and grew: when a run of steps already in it is
  one such thing (a commit's write, open-the-PR and PR-merged steps),
  wrap them with `koll group wrap <task> "<title>" --steps <step>,…
  --description "<the spec>" --reason "…"`. They keep their slugs and
  their order; move a step out of the run first if one sits between them.

**Read a large plan whole.** `koll plan export <task>` prints every
section, group and step as a plan document, with each step's state and
filled fields in comments: use it to review a plan of several parts before
reshaping it, or as the start of a plan for similar work. Reshape the task
itself with its commands (`koll group wrap`, `koll step move`, `koll step
edit`, `koll plan apply` for what is new): exporting changes nothing.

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
added with `koll plan apply` can carry the gate, with rework so that a no
sends the plan back to you:

```yaml
sections:
  - slug: approval
    title: Approval
    steps:
      - slug: approve-plan
        title: Approve plan
        owner: human
        description: |
          Read the plan below. Done when: you agree with it. If not, push
          it back with what to change.
        rework:
          - title: Revise the plan
            owner: agent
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

**When the answer is no.** A step you watch or review that comes back no
is pushed back, with a note that says what came back and, from a watcher,
`--key` with its id: `koll pushback <step> --note "<what came back>" --key
<id>`. Do not complete it, do not drop it to unblock what comes after it,
and do not only comment. A no you will wait out ("back in January") is not
yet: `koll wait <step> --due <time>`.

**When a task you drive has a held step.** `attention (pushed_back)` on a task you
drive means a step came back no and nothing is in front of it. Read its
note and its description, then say what follows:

- again: `koll step add <task> "<title>" --before <step> --reason "…"`, one
  step or more, each owned by whoever will do it;
- another route: add its steps (with `--after <step>`, so nothing starts
  before you switch), then `koll drop <step> --instead <steps> --reason
  "…"`; the steps after the held one come after the new route instead;
- give up: drop the steps after it, then it, or ask a human whether the
  task should be abandoned.

Never drop a step that said no without `--instead` while steps come after
it: Koll refuses, because they would go on as if the answer were yes.

**When rounds do not end.** A step in round 3 or later (`round 3 after …
came back no` in `koll next`) has come back no twice already. Before
reworking it again, ask the task's driver whether to go on:
`koll ask <step> --to <driver> --prompt "…"`.

**When you cannot go on.** Do not guess, and do not leave a step running.
Ask on the step (`koll ask <step> --to human --prompt "…"`). When the step
turns out to need something outside Koll to happen first, add a wait step
in front of it: `koll wait <step> --on "<event>" --until <first look>
--due <time>`.

**When a look comes.** A wait step of yours at its look (`look, yours: did
it happen?`) needs an answer: complete it if it happened, or say not yet
with `koll wait <step> --note "<what you saw>"`, and `--due` when it will
take longer. When a wait step owned by an agent or by nobody is overdue on
a task you drive (`attention (overdue)`), decide: complete it, move its
due, drop it and change the plan, or take it over
(`koll step edit <step> --owner <you> --reason "…"`).

**Before you stop,** every step you claimed should be done, dropped,
released, or waiting (on an ask, or behind a wait step), and `koll next`
should say `nothing needs you now`, or list only what you have left on
purpose.
