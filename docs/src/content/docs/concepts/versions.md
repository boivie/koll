---
title: Versions and Conflicts
description:
  Why edits that overwrite text take the version you read, which edits need
  one, and what to do about a conflict.
---

A person editing a step's description on their phone and an agent gardening
the same task can easily overwrite each other. Koll stops that: an edit that
overwrites text takes the **version** you last read, and is refused if
someone changed the thing since.

Tasks, steps and notes each have a version, a number that goes up with every
change to them. `koll show` prints it (`version 3`), and the API returns it
as `version`.

## What needs a version

| Change                                                        | Version                                                  |
| ------------------------------------------------------------- | -------------------------------------------------------- |
| A task's title, description or due (`koll task edit`)         | Required                                                 |
| A task's summary (`koll summary set`)                         | Checked when given; a summary is meant to be overwritten |
| A step's description (`koll step edit --description`)         | Required                                                 |
| A step's title, owner, due, after or fields                   | Checked when given                                       |
| Changing a field that is already filled (`koll field set`)    | Required                                                 |
| A note's text or title (`koll artifact edit-note`)            | Required                                                 |
| Adding things: steps, sections, comments, artifacts           | None                                                     |
| Filling an empty field, completing, claiming, asking, waiting | None                                                     |
| Decisions, moves, task and step states                        | None                                                     |

An edit that changes nothing writes nothing, and needs no version.

The version belongs to the whole task, step or note, not to one part of it:
setting a task's summary moves the task's version on, so an edit of its
description made against the older version is refused too. That is coarse on
purpose, and rarely gets in the way.

## A conflict

When the version you send is not the current one, the edit is refused and
nothing changes:

```
$ koll task edit house/paint-the-house --description "Three walls only." --version 2
error (conflict): task house/paint-the-house changed since you read it (you sent version 2; it is at version 3): show it again, then retry
```

The error is `conflict` (exit code 3); the API gives the current version in
`details.current_version`. Read the thing again, see what changed, and send
your edit again with the new version.

Leaving out a version where one is required is refused as `invalid` (exit
code 2), with a reminder to send the version you read.

The web app sends the version it showed you. When someone else got there
first, it says so (_Someone changed this step while you were editing_) and
keeps what you typed: **Save mine** saves it over the newer step, **Take the
newer step** drops it.
