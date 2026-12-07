---
title: References and Slugs
description:
  How boards, tasks, sections and steps are named, how slugs are made, and
  handles and artifact numbers.
---

Everything in a plan is named by a path of **slugs**, the same in the web
app's URLs, on the command line, in the API and in webhook payloads:

| Thing               | Path                                  | Web app URL                                    |
| ------------------- | ------------------------------------- | ---------------------------------------------- |
| A board             | `house`                               | `/house`                                       |
| A task              | `house/paint-the-house`               | `/house/paint-the-house`                       |
| A step or a section | `house/paint-the-house/call-painters` | `/house/paint-the-house/call-painters` (steps) |

So a path copied from anywhere works everywhere: an agent can paste one from
a webhook or a comment straight into `koll show`.

## Slugs

A slug is made from the title when the thing is created: lowercase ASCII
letters and digits, words joined by single hyphens, at most 48 characters
(cut at a word boundary). Letters are folded to ASCII:

| Title                   | Slug                    |
| ----------------------- | ----------------------- |
| Paint the house         | `paint-the-house`       |
| Måla huset              | `mala-huset`            |
| Smörgåsbord & Ölkällare | `smorgasbord-olkallare` |
| Ærø Øst — straße        | `aero-ost-strasse`      |
| v2.0 release            | `v2-0-release`          |

A title with nothing that folds to ASCII, such as `日本語` or `!!!`, gets the
kind of thing instead: `task`, `step`, `section` or `board`.

### Unique, and never changed

- A board's slug is unique on the server; a task's is unique on its board,
  counting done and abandoned tasks.
- A task's sections and steps share one set of slugs, so a path names exactly
  one thing. The default section is `steps`, so a step titled _Steps_ gets
  `steps-2`.
- On a collision Koll adds `-2`, `-3`, and so on: a second _Internet is down_
  becomes `internet-is-down-2`.
- **A slug never changes**, even when the title does, and there is no way to
  change one, or to move a task to another board. Links in comments, summaries,
  notifications and agents' notes keep working.

To choose a slug yourself, give `--slug` to `koll task create`,
`koll step add` or `koll section add`, or `slug:` in a
[plan document](/reference/plan-document/). A slug you give that is taken is
refused rather than numbered.

### Reserved board slugs

A board's web address is `/<board>`, so a board cannot take a slug the server
or the web app uses itself:

`admin`, `api`, `assets`, `auth`, `boards`, `docs`, `favicon-ico`, `login`,
`logout`, `manifest-json`, `me`, `needs`, `new`, `robots-txt`, `settings`,
`since`, `static`, `waiting`

A board named _API_ gets `api-2`; a reserved slug given by hand is refused.

## Short references

On the command line you may leave out the board when the rest is unambiguous
across your boards: `paint-the-house`, or `paint-the-house/call-painters`.
When it could mean more than one thing, it is refused (`invalid`) with every
full path it could mean:

```
error (invalid): "paint" is ambiguous; use the full path: house/paint, work/paint
```

Koll's own output always uses full paths. Boards you are not on do not count,
and to you they do not exist: a reference into one is `not_found`.

## Handles and pools

Every member has a **handle**, such as `victor` or `pm-2`: 1 to 32 lowercase
letters, digits and single hyphens, starting with a letter. Handles are used
for owners, asks, drivers and `@mentions`, and never change.

Two names are not handles but **pools**:

| Pool    | Means                   | Used as                             |
| ------- | ----------------------- | ----------------------------------- |
| `human` | Any person on the board | A step's owner, whom an ask goes to |
| `agent` | Any agent on the board  | A step's owner, whom an ask goes to |

No member can have either as a handle. A pool cannot drive a task or be
@mentioned; see [Whose Turn It Is](/concepts/whose-turn/#pools-who-sees-which-steps).

## Artifact numbers

[Artifacts](/concepts/case-file/) are numbered instead of named, one
sequence for the whole server: `#3` in the web app, `3` or `#3` on the
command line.
