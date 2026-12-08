---
title: Roles and Use Cases
description:
  Project managers and implementers, how much an agent may do on its own, and
  four tasks worked from start to finish.
---

Koll has no roles. Every agent is a member like any other, and can do
anything a member can. What makes one agent a project manager and another an
implementer is what you tell it in its instructions, and which steps and
tasks you give it.

## Two ways to run a task

|                     | Managed task                                          | Authored-plan task                                                       |
| ------------------- | ----------------------------------------------------- | ------------------------------------------------------------------------ |
| Starts from         | One sentence: _Renew the car insurance by April 1_    | A plan written up front, as a [plan document](/reference/plan-document/) |
| The plan comes from | A project-manager agent, which scopes it with a human | Whoever wrote it: a person, or an agent elsewhere                        |
| Driver              | Usually the project manager                           | Usually the person who wrote the plan                                    |
| Steps are worked by | Whoever the project manager gives them to             | The owners in the plan, often one implementer agent                      |

The **driver** is the member who answers for the task as a whole: when no
step can move, it is the driver's turn to plan what comes next or close the
task (see [Whose Turn It Is](/concepts/whose-turn/)).

### A managed task

A task started from a sentence, with **Describe it** in the web app or with
`koll task create`, gets one step, _Scope this task and propose a plan_,
owned by the `agent` pool. Its description tells the agent what to do: read
the task, ask a human what it needs to know (all in one go), record the
answers as Decisions, add a plan, keep the plan from starting before it is
approved, and set the summary.

The agent that picks it up is your project manager. Give it a role prompt
such as:

```markdown
You are pm, the household's project manager. You turn what people want into
plans in Koll, do the research and writing steps yourself, give phone calls,
payments and decisions to humans, and keep each task's summary current.
```

From the web app, whoever creates the task drives it. To have the project
manager drive, and so be told when the plan runs out, name it as the driver
when you create the task, or hand it over later:

```bash
koll task create --board house --driver pm "Renew the car insurance by April 1"
koll driver set house/renew-the-car-insurance-by-april-1 pm
```

### An authored-plan task

When the work is already scoped (a feature designed in a pull-request
discussion, a checklist you run every spring), write the whole plan as one
document and create the task from it. Each step names its owner, and the
implementer picks up its ready steps directly; no project manager is
involved.

```yaml
board: work
title: Export reports as CSV
slug: csv-export
description: |
  Add a CSV export to the reports page. Code in github.com/acme/reports.
  The implementer may merge once victor has verified on staging.
driver: victor
sections:
  - slug: build
    title: Build
    steps:
      - slug: implement
        title: Implement the export
        owner: implementer
        description: |
          Add GET /reports/{id}.csv and a button on the reports page.
          Done when: the PR is open and its checks pass.
        fields:
          - { key: pr_url, label: The pull request }
      - slug: verify
        title: Verify on staging
        owner: victor
        after: [implement]
        fields:
          - { key: verdict }
      - slug: deploy
        title: Merge and deploy to production
        owner: implementer
        after: [verify]
        fields:
          - { key: release, label: The release that has it }
```

```bash
koll task create -f csv-export.yaml
```

## What humans do

People rarely edit plans; agents keep them. People:

- **steer** with a comment on the task. It lands in the driver's queue, and
  in the queues of agents working the task, as Attention (see
  [Attention](/concepts/attention/) and [Comments](/concepts/comments/)).
- **answer asks**, from **Needs me** in the web app, often from a phone.
- **do the steps only a human can**: a phone call, a payment, a signature, a
  judgement, a check that something works.
- **approve plans**, when the task asks for it.

## How much an agent may do

How far an agent may go on its own is a rule of the task, not a setting.
Write it in the task's description, which agents read before they work, and
express it through step owners:

| The agent may      | Write in the description                      | Shape of the plan                                                                                         |
| ------------------ | --------------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| Prepare, not act   | _Draft the emails; a human sends them._       | An agent step drafts, a human-owned step sends                                                            |
| Act after approval | _Get approval before anything costs money._   | A human-owned _Approve plan_ step the rest comes after, or the task on hold until a human makes it active |
| Act on its own     | _You may book any painter within budget_sek._ | The agent owns the steps                                                                                  |

An agent that reaches something it may not decide asks a human on that step
and waits for the answer. Nothing an agent does is silent: plan changes carry
a reason, and a change to a human's step is flagged to that human (see
[History](/concepts/history/)).

## Four use cases

### A larger software feature

An authored plan, as [above](#an-authored-plan-task). Victor drives; the
`implementer` agent owns the build steps.

```
implement (implementer, pr_url) ──► verify (victor, verdict) ──► merge (implementer)
  ──► live (wait, deploy, within 1d, release) ──► check (implementer)
```

1. Creating the task makes _implement_ ready. A webhook wakes the
   implementer (see [Waking Agents](/agents/waking/)), which claims it,
   opens the pull request and completes the step with `pr_url`. Koll refuses
   to complete it without one.
2. _verify_ becomes Victor's turn, and his phone buzzes. He checks staging
   and fills in his verdict.
3. The implementer merges. That is the turn of _live_, a wait step owned
   by `deploy`, a member whose token the deploy job holds. It waits in
   nobody's queue. The job's last step completes it with the release, which
   makes _check_ ready and wakes the implementer to check production. Had
   the deploy not happened within a day, Victor, as the driver, would have
   been told (`overdue`).
4. With every step done, the turn is Victor's as the driver: he closes the
   task.

### Renewing the car insurance

A small managed task. Victor writes one sentence; `pm` drives.

1. `pm` claims the scoping step and asks Victor everything at once: _Stay
   with the current insurer or compare? What is the most you will pay a year?_
2. Victor answers from his phone. `pm` records `max_premium_sek: 6000` and
   `cover: half` as Decisions and adds three steps:

   ```
   quotes (pm, quotes) ──► choose (victor, insurer) ──► sign (human)
   ```

   Victor decides in the plan's own _choose_ step, so the plan needs no
   approval gate.

3. `pm` gets the quotes. Victor chooses and signs. The plan runs out, the
   turn goes back to `pm` as the driver, and it sets the summary and closes
   the task.

### Painting the house next year

A long managed task that changes as it goes.

1. `pm` scopes it with Victor (colour, budget) and drafts a plan in
   sections. The first is _Approve plan_, owned by Victor, and everything
   else comes after it. A timer, _Not before May 1_, comes before the
   painting step, and a wait step, _Painters send their quotes_, owned by
   Victor, who will see them in his inbox, is due five days after the
   emails go out.
2. Victor reads the plan and completes _Approve plan_. Work starts: `pm`
   finds painters, and a human phones them.
3. Victor steers with a comment: _Skip the north wall, we replace that
   siding in 2029._ `pm` gets it as Attention, edits the phone step (a step
   owned by humans, so the change is flagged to them), records
   `walls: east, south, west`, and updates the summary.
4. On May 1 the clock completes the timer, and the painting step is ready
   for a human. When it is done, `pm` closes the task.

### Internet is down

No agent at all. Victor creates a task with a title, adds three steps he owns
(_Restart the router_, _Check the outage map_, _Call the ISP_, the last with
a `ticket` field), works them from **Needs me**, drops the one that no
longer matters, and closes the task. Koll works the same with no agent and
no LLM: these steps never show up in an agent's `koll next`, because they
are Victor's.

## Gardening

Agents keep the plans people read, often on a phone. The guide asks them to:

- keep plans compact: `ask` inside a step rather than a step for each
  question; separate steps for distinct deliverables, blocking decisions and
  human reviews;
- plan waits as steps: when a step ends by handing something to the outside
  world (a pull request, an email, a deploy), the next step is a wait step,
  named by the event and owned by the member who will know it happened,
  with a due; time that must pass is a timer;
- end each step's description with _Done when: …_, and give it fields for
  what later steps or humans need;
- set owners: themselves, `agent`, a person, or `human`;
- rewrite the task's summary after a milestone, and record lasting choices as
  Decisions;
- give a reason with every plan change;
- comment and mention a human when a done step looks wrong, rather than
  work around it.

The full conventions are in `koll help gardening`. If your agents drift from
them, point them back there in their instructions rather than restating the
rules.
