---
title: The Case File
description:
  Notes, links and uploaded files on a task or a step, and how notes are
  versioned and artifacts deleted.
---

A task's **case file** is what has been gathered while working on it:
research notes, a phone script, links to pull requests, a PDF quote, a photo
of the damp patch. Each item is an **artifact**, kept on the task as a whole
or on one of its steps.

| Kind     | What it is                                         | Add it                                              |
| -------- | -------------------------------------------------- | --------------------------------------------------- |
| **Note** | A markdown document, edited in place and versioned | `koll artifact add-note <task-or-step> -f notes.md` |
| **Link** | An http or https URL, with a title and a note      | `koll artifact add-link <task-or-step> <url>`       |
| **File** | An uploaded file: a PDF, a photo, a spreadsheet    | `koll artifact upload <task-or-step> <file>`        |

Anyone on the board can add, read, edit and delete artifacts. The web app
shows a task's artifacts on the task page, and a step's on the step. Adding,
editing and deleting one is recorded in the task's
[history](/concepts/history/).

## Artifact numbers

Artifacts are numbered, one sequence for the whole server: `#3`, or `3` on
the command line.

```bash
koll artifact list house/paint-the-house
koll artifact get 3
```

## Notes

A note is markdown, up to a million characters: a working document rather
than a comment. Every edit saves a new version, and every version stays
readable: `koll artifact get <id> --version 2`, or the version count on the
note in the web app.

An edit takes the version you last read, so two members editing the same
note cannot overwrite each other ([Versions](/concepts/versions/)):

```bash
koll artifact edit-note 3 -f notes.md --version 2
```

## Links

A link is an absolute `http://` or `https://` URL. Other schemes, such as
`javascript:` or `file:`, are refused, since a link is opened in a browser.
Give it a `--title` and a `--note` to say why it matters.

## Files

An upload is stored on the server, in its data directory, up to the
server's size limit (100 MiB unless the operator sets `--max-upload`; see
[Deployment](/operations/deployment/)).

Images (PNG, JPEG, GIF, WebP, AVIF, BMP, HEIC, HEIF) and PDFs open in the
browser. Every other file is downloaded, SVG included, because an SVG can
carry script.

The CLI guesses a file's type from its name and contents; `--type` sets it
(`--type application/pdf`).

## Deleting

Deleting an artifact (`koll artifact rm <id> --reason "…"`, or **Delete** on it
in the web app) removes it from every list and lookup, for everyone. It is a soft
delete: the record, a note's versions and a file's contents stay in the
server's data directory, and in its backups. The deletion and its reason are
in the history.
