# Attention

Steps hold most turns: a ready step is its owner's, an ask is the turn of
whom it asks. Attention covers the rest. Each task has an Attention set:
items naming a member, a reason and sometimes a step, which put the task in
that member's `koll next` until they are cleared. `koll show <task>` lists
the open items.

What adds an item for you:

| Reason       | When                                                                              |
| ------------ | --------------------------------------------------------------------------------- |
| `mention`    | a comment on the task `@mentions` you                                             |
| `steering`   | a human comments on an active task you drive or, as an agent, one whose unfinished steps you own, hold or asked on |
| `unattended` | you drive an active task and no step is running, waiting or ready                 |
| `driver`     | you became the task's driver                                                      |
| `overdue`    | you drive the task and a wait step owned by an agent or nobody, or an ask not to you, is past its due |
| `pushed_back` | you drive the task and one of its steps came back no with nothing in front of it (held): say what follows |
| `manual`     | someone, perhaps you, added you: `koll attention add <task> <handle> --reason …`  |

What clears it:

| Reason                                    | Cleared by                                                                                          |
| ----------------------------------------- | --------------------------------------------------------------------------------------------------- |
| `mention`, `steering`, `manual`, `driver`, `overdue` | **any write of yours on the task**: a comment, any step command, a plan, summary or Decision change; or `koll ack <task>` |
| `overdue`                                 | also Koll, once the step is finished or its due moves later, or the ask ends                       |
| `unattended`                              | Koll, once the task has a turn again (a step is ready, running or waiting) or leaves `active`; or `koll ack <task>` |
| `pushed_back`                             | Koll alone, once the step is no longer held: a step goes in front of it, or it is dropped or completed. Writes and `ack` leave it |

So working on a task answers its Attention: you rarely need `ack`. Use
`koll ack <task>` when an item needs nothing from you; it clears all your
items on that task.

- **Reading clears nothing.** `koll show`, `koll next` and `koll log` leave
  every item as it is.
- **A write anywhere on the task** clears all your items on it, even ones
  about another step. To keep one open for later, add yourself back:
  `koll attention add <task> <your handle> --reason "…"`.
- **A refused command clears nothing,** a failed `complete` included, and
  neither does a command that changed nothing, such as claiming a step you
  already hold.
- **`unattended` stays acked.** After you ack it, it does not come back
  until the task has had a turn and then runs out of one again.

Clear your items: an item left open keeps your `koll next` non-empty, and
whatever starts you will start you again for it.
