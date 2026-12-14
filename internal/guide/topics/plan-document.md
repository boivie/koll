# Plan documents

A plan document creates a task with its whole plan in one call, or adds
sections and steps to a task that exists. It is YAML or JSON, from a file
or stdin (`-f -`):

- `koll task create -f plan.yaml` creates the task (on `--board`, or the
  document's `board`).
- `koll plan apply <task> -f plan.yaml --reason "…"` adds the document's
  sections and steps to the task. It takes only `sections`.
- `koll plan export <task>` prints a task's whole plan as a document, with
  where each step stands in comments: read a large plan in one piece, or
  give it to `koll task create -f` (after changing its `slug`) to plan a
  copy anew. It makes the same plan there, with every step open again.

The document is checked as a whole before anything changes: a document with
mistakes changes nothing and is refused (`invalid`) with every mistake
listed by where it is, such as `sections[0].steps[1].after[0]`. Fix them
all and send it again. The plan a task is created with needs no reason;
`plan apply` needs one from agents.

## Example

```yaml
board: house
title: Paint the house
slug: paint-the-house # optional; generated from the title if left out
description: |
  Exterior, summer 2027. PM may contact painters by email drafts only;
  a human sends them.
driver: pm
summary: Scoping; need painter quotes.
decisions:
  budget_sek: "45000"
sections:
  - slug: quotes
    title: Get quotes
    steps:
      - slug: list-painters
        title: Find three local painters
        owner: pm
        fields:
          - { key: painters, label: Painters and phone numbers }
      - slug: call-painters
        title: Phone the painters
        owner: human
        after: [list-painters]
        description: |
          Script: …
          Done when: all three have answered or declined.
        fields:
          - { key: call_notes }
          - { key: quotes, optional: true }
      - slug: quotes-in
        title: Painters send their quotes
        kind: wait # something outside Koll happens
        owner: victor # who will say it happened
        after: [call-painters]
        within: 5d # the due, counted from its turn
        every: 2d # victor looks every two days until then
        fields:
          - { key: quotes }
  - slug: paint
    title: Paint
    steps:
      - slug: not-before
        title: Not before May 1
        kind: timer # the clock completes it
        until: 2027-05-01
      - slug: paint-house
        title: Paint the house
        owner: human
        after: [not-before, quotes-in]
```

A step's turn comes when the steps in its `after` are finished. A wait
step then starts waiting, and its owner is asked to look at each `every`
and at its due. A timer waits until its time, and the clock completes it.
See "Waiting" in `koll help concepts`.

## Prepared rework

When a step's answer may be no (a review, an approval, a supplier's
confirmation), give it `rework`: what follows a no. Every pushback
(`koll pushback`) adds these steps in front of it afresh, and its turn
comes again when they are done. Say in its description when to push back:

```yaml
sections:
  - slug: steps
    title: Steps
    steps:
      - slug: write-the-code
        title: Write the code
        owner: claude
      - slug: send-pr-for-review
        title: Send PR for review
        owner: victor
        after: [write-the-code]
      - slug: pr-approved
        title: PR approved
        kind: wait
        owner: github
        after: [send-pr-for-review]
        within: 2d
        params: # what the watcher watches; send-pr-for-review adds pr_url
          want: approved
        rework: # added in front of this step at every pushback
          - slug: address-the-review
            title: Address the review
            owner: claude
            description: |
              The pushback's note links the review. Push the fixes and
              re-request review.
        description: |
          Done when: the PR is approved.
          Changes requested: push back with the review's link, keyed by its id.
      - slug: merge-pr
        title: Merge PR
        owner: victor
        after: [pr-approved]
```

A rework entry takes a step's keys except `after`, `due`, `until` and
`rework`: its links are made at each pushback. Its `slug` is optional, and
when it is taken the step gets `-2`, `-3` (`address-the-review`, then
`address-the-review-2`). `koll step add|edit --rework <file>` takes the
same list, on its own, as a YAML file.

## Groups of steps

Anything that holds steps has `steps:`. A section does, a group does, and
a step never does: an entry in a section's `steps` that has `steps` of its
own is a group (see "Groups of steps" in `koll help concepts`). A group
takes only `slug`, `title`, `description` (the spec of the whole thing),
`after` and `steps`; owners, kinds, fields and rework go on its steps.

A change made in three commits, each written by claude, polished and
opened as a pull request by victor, and reviewed on GitHub:

```yaml
sections:
  - slug: commits
    title: Commits
    steps:
      - slug: validate
        title: Validate the form on the server
        description: |
          Check the email and password in the handler before the session
          is made; model it on the signup handler.
          Gate: go test ./auth green.
        steps:
          - slug: implement
            title: Implement it
            owner: claude
            description: "Done when: the gate is green and the change is one commit."
          - slug: open-the-pr
            title: Polish and open the PR
            owner: victor
            fields:
              - { key: pr_url }
          - slug: pr-merged
            title: PR merged
            kind: wait
            owner: github
            within: 2d
            rework:
              - { title: Address the review, owner: claude }
            description: |
              Done when: merged. Changes requested: push back with the
              review's link, keyed by its id.
      - slug: errors
        title: Show the errors next to the fields
        after: [validate]
        description: |
          …
        steps:
          - { slug: implement, title: Implement it, owner: claude }
          - { slug: open-the-pr, title: Polish and open the PR, owner: victor, fields: [{ key: pr_url }] }
          - slug: pr-merged
            title: PR merged
            kind: wait
            owner: github
            within: 2d
            rework: [{ title: Address the review, owner: claude }]
```

What Koll makes of it:

- **Slugs:** a step in a group is stored with the group's slug in front:
  `implement` under `validate` is `validate-implement`, and under `errors`
  `errors-implement`. Name steps by their stored slug outside the group;
  inside it, either works.
- **Chaining:** a step in a group without `after` comes after the step
  before it in the group, so a commit's steps need no `after` at all.
  `after: []` says a step does not chain; it comes after what the group
  comes after.
- **`after` and a group:** a group's `after` is given to its first steps,
  and `after: [validate]` on a step or a group means after `validate`'s last
  step (`validate-pr-merged`). `after` never names a section.
- **Appending:** in `plan apply`, a group whose slug the task has is
  refused; a group is never appended to. Add the next commit as a new
  group, after the last one, as `errors` is above. To add a step inside a
  group, put it in front of one of its steps with
  `koll step add <task> "<title>" --before <step>`.

## Keys

The task (all optional except `title`; none of them in `plan apply`):

| Key           | Value                                                                                  |
| ------------- | -------------------------------------------------------------------------------------- |
| `board`       | the board's slug; when given with `--board`, they must match                           |
| `title`       | the task's title (required, unless `sentence`)                                         |
| `sentence`    | instead of `title`, `description` and `sections`: start from one sentence, with one step for an agent to scope the task |
| `slug`        | the task's slug; made from the title when left out                                     |
| `description` | markdown: the goal and the task's working rules                                        |
| `driver`      | a board member's handle; you when left out                                             |
| `due`         | a time, such as `2027-06-01` or `+3d`                                                  |
| `on_hold`     | `true` to create the task on hold                                                      |
| `summary`     | where things stand, in 1-3 sentences                                                   |
| `decisions`   | a map of snake_case keys to text; quote numbers (`"45000"`); a key ending in `_url` takes only a full URL |
| `sections`    | the plan, in order                                                                     |

A section: `slug` (made from the title when left out), `title` (required
for a new section; in `plan apply`, a section whose slug the task already
has is appended to and may leave it out), and `steps`, in order: steps and
groups of steps. Creating a
task, the document's sections replace the default section `steps`; with no
sections the task gets the default one, empty.

A step:

| Key           | Value                                                                                   |
| ------------- | --------------------------------------------------------------------------------------- |
| `title`       | required                                                                                |
| `slug`        | unique among the task's sections, groups and steps; give one to name the step in `after`; in a group, stored with the group's slug and a dash in front |
| `description` | markdown: what to do, and "Done when: …"                                                |
| `owner`       | a board member's handle, `human` or `agent`; nobody when left out                       |
| `after`       | slugs of the steps it comes after: in this document (earlier or later) or, in `plan apply`, steps the task has; a group named here means its last steps. In a group, left out means after the step before it, and `[]` after what the group comes after |
| `due`         | a time                                                                                  |
| `fields`      | a list of `{ key, label, optional }`; `key` is snake_case (one ending in `_url` takes only a full URL), and fields are required unless `optional: true` |
| `params`      | the step's inputs, read by whoever works or watches it, such as `pr_url` for a watcher: a mapping of key to one line of text (a number or a boolean is kept as its text), keys as for fields, in the order written; not on a timer |
| `kind`        | `work` (the default); `wait`: something outside Koll happens, and its owner completes it; `timer`: time passes, and the clock completes it (no owner, fields or params) |
| `within`      | a wait step's due, counted from its turn (when the steps it comes after are finished), such as `5d`; a wait step needs `due` or `within` |
| `every`       | a wait step's owner looks this often until its due, such as `2d`                        |
| `for`         | a timer waits this long from its turn, such as `2d`                                     |
| `until`       | a timer waits until this time; a timer needs `for` or `until`                           |
| `rework`      | prepared rework: a list of steps that every pushback of this step adds in front of it, chained, the last just before it; each a step without `after`, `due` or `until`, and none on a timer (below) |

A group (an entry with `steps`):

| Key           | Value                                                                                   |
| ------------- | --------------------------------------------------------------------------------------- |
| `title`       | required                                                                                |
| `slug`        | as for a step; its steps' slugs start with it                                           |
| `description` | markdown: the spec of the whole thing, which an agent working any of its steps reads    |
| `after`       | slugs of the steps or groups it comes after; given to its first steps                   |
| `steps`       | its steps, in order: at least one, each a step, never a group                           |

Times are read in your time zone, as on the command line (see
`koll help concepts`). Values are text: a YAML date such as `2027-03-01`
stays a time for Koll to read, not a timestamp. Unknown keys are refused.
The full JSON Schema is at {{public_url}}/api/v1/schema/plan.json.
