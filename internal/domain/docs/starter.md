This task was started from one sentence, its description. Scope it with
{human} and propose a plan.

1. Read the task:

       koll show {task}

2. Ask about anything you need and cannot find out yourself (the goal,
   budget, deadline, constraints), all in one go. This step waits until
   they answer; or discuss it elsewhere, if that is how you work together.

       koll ask {step} --to {to} --prompt "…"

3. Record what you learn as Decisions:

       koll decision set {task} <key> <value> --reason "…"

4. Draft the plan as a plan document (sections and steps, with owners,
   `after` links and fields) and add it. Plan each wait as a step of its
   own: after a step that hands something to the outside world (an email
   sent, a pull request opened) comes a wait step (`kind: wait`), named by
   what must happen, owned by whoever will know it happened, with a due
   (`within: 5d`). Time that must pass is a timer (`kind: timer`, with
   `for` or `until`). Where the answer may be no (a review, an approval,
   a supplier's confirmation), give the step `rework`: the steps a
   pushback puts in front of it, such as "Address the review", and say in
   its description when to push back. `koll help plan-document` has
   examples.

       koll plan apply {task} -f plan.yaml --reason "…"

5. Keep the plan from starting before it is approved: make a human-owned
   "Approve plan" step that the other steps come after, with `rework` (a
   "Revise the plan" step for you) so that a no sends the plan back to
   you; or put the task on hold and ask {human} to make it active again
   once the plan is right:

       koll task hold {task}

6. Set the summary, then complete this step:

       koll summary set {task} "…" --version <n>
       koll complete {step}

Done when: the task has a plan that cannot start before it is approved, and
its summary says where things stand.
