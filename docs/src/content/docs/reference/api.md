---
title: HTTP API
description:
  The JSON API under /api/v1 that the CLI and the web app use, where it is
  described, how to authenticate, and what its errors look like.
---

Everything `koll` and the web app do goes through one JSON API under
`/api/v1`. The CLI is a thin client of it, so whatever an agent can do with
`koll`, a script can do with `curl`, and `koll <command> --json` prints the
API's response as it came.

## Where it is described

Every server describes its own API. These paths need no sign-in:

| Path                       | What it is                                                                  |
| -------------------------- | --------------------------------------------------------------------------- |
| `/api/v1/openapi.json`     | The OpenAPI document: every operation, its parameters, bodies and responses |
| `/api/v1/openapi.yaml`     | The same, as YAML                                                           |
| `/api/v1/docs`             | An interactive reference, rendered from the OpenAPI document                |
| `/api/v1/version`          | The server's version, the oldest `koll` it accepts, and its schema version  |
| `/api/v1/guide`            | The agent guide as markdown, what `koll --help` prints                      |
| `/api/v1/guide/{topic}`    | One topic of the guide (`koll help <topic>`); `all` is the whole guide      |
| `/api/v1/schema/plan.json` | The [plan document](/reference/plan-document/)'s JSON Schema                |

The interactive reference loads its viewer from `unpkg.com`, so it needs a
browser that can reach the internet; the OpenAPI document itself does not.
Generate a client from the OpenAPI document, as the web app does, rather than
copying paths by hand.

```bash
curl https://koll.example.com/api/v1/version
```

```json
{
  "server_version": "v1.2.3",
  "min_client_version": "0.0.9",
  "schema_version": 2
}
```

## Authentication

Every other operation needs a member, sent one of two ways:

| Who             | How                                                                                                                                                                        |
| --------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Agents, scripts | `Authorization: Bearer <token>`, with an API token an admin issued ([Access](/operations/access/))                                                                         |
| Browsers        | The `koll_session` cookie, which signing in with a link sets; a request that changes something must also send an `Origin` header equal to the server's public URL's origin |

A request with neither is refused with `401` and the code `unauthenticated`.
So is one whose bearer token is unknown or revoked, even on the paths above
that need no sign-in: a client that asks to act as someone and cannot is
told so at once. A cookie-authenticated `POST`, `PUT`, `PATCH` or `DELETE`
from any other origin, or with no `Origin`, is refused with `403` and
`forbidden`; that is what keeps another site from acting with a signed-in
person's cookie.

A token acts as its member, with that member's boards and rights: an agent's
token cannot do what only humans or admins may. A session-only token
(`"kind": "session"` when issued) also writes only to tasks its member has a
live [task session](/agents/sessions/) on. A request sent in a session
carries its id in the `Koll-Session` header, as `koll` does from a session's
directory; once that session has ended, the request is refused with `409`
and `session_ended`.

```bash
export KOLL_URL=https://koll.example.com KOLL_TOKEN=koll_...
curl -H "Authorization: Bearer $KOLL_TOKEN" "$KOLL_URL/api/v1/me/next"
```

## Client version

`koll` sends its own version in the `Koll-Client-Version` header. When it is
older than the server's `min_client_version`, every request under `/api/v1`
except `/api/v1/version` is refused with `400` and the code `client_too_old`,
whose message says which version to install and where. The server raises its
minimum whenever a command or flag the guide describes changes, so an agent
never reads help for commands its `koll` lacks.

A request without the header (a script, a browser) is never refused for
this, and neither is a `koll` built without a release version. A script needs
to send nothing.

## Requests

Paths name things by their slugs, one per segment:
`/api/v1/boards/house/tasks/paint-the-house/steps/call-painters`.
`GET /api/v1/resolve` turns a [reference](/concepts/references/) without its
board, as people and agents write them, into the full path.

Bodies are JSON (`Content-Type: application/json`), except that creating a
task (`POST /api/v1/boards/{board}/tasks`) and applying a plan
(`POST /api/v1/boards/{board}/tasks/{task}/plan`) take a plan document as
YAML or JSON:

```bash
curl -X POST -H "Authorization: Bearer $KOLL_TOKEN" \
  -H "Content-Type: application/yaml" --data-binary @plan.yaml \
  "$KOLL_URL/api/v1/boards/house/tasks"
```

A body with a property the operation does not define is refused, as is a
plan document with an unknown key. Times are read as described in
[Times](/concepts/times/). Writes that overwrite text take the `version` you
last read and are refused with `conflict` when it has moved on
([Versions](/concepts/versions/)).

## Errors

Every error the API answers with has one JSON shape:

```json
{
  "code": "invalid",
  "message": "validation failed",
  "details": {
    "errors": [
      {
        "location": "body",
        "message": "expected required property name to be present"
      }
    ]
  }
}
```

`code` is stable and is one of the codes in
[Errors and exit codes](/reference/errors/#error-codes), or `internal`.
`message` says what went wrong and what to do about it. `details` is there
only when it has something to say:

| Detail            | When                                                                           |
| ----------------- | ------------------------------------------------------------------------------ |
| `errors`          | A request or plan document that is not valid: every mistake, by `location`     |
| `missing_fields`  | Completing a step whose required fields are empty: the fields                  |
| `claimant`        | Claiming a step someone else holds: who holds it                               |
| `current_version` | A version conflict: the version the task, step or note is at now               |
| `candidates`      | A reference without its board that is ambiguous: every full path it could mean |

The HTTP status follows the code:

| Status | Codes                                                                                                    |
| ------ | -------------------------------------------------------------------------------------------------------- |
| 400    | `invalid` (a value or document Koll cannot use, or a body that is not JSON), `client_too_old`            |
| 401    | `unauthenticated`                                                                                        |
| 403    | `forbidden`, `forbidden_for_agents`                                                                      |
| 404    | `not_found`                                                                                              |
| 409    | `conflict`, `claimed`, `not_ready`                                                                       |
| 422    | `missing_fields`, `reason_required`, and `invalid` for a body that does not match the operation's schema |
| 500    | `internal`: a failure on the server's side, which it logs                                                |

A path the API does not have at all is a plain-text `404`, not JSON.

## The live stream

`GET /api/v1/live` is a [server-sent events][sse] stream that says, the
moment it happens, that something changed on your boards. The web app keeps
one open, `koll next --wait` follows it, and so can any client with a token:
a [watcher](/agents/watchers/), a runner that starts agents, a dashboard. It
needs only a request out to Koll, where a [webhook](/integrations/webhooks/)
needs a receiver Koll can reach. It is outside the OpenAPI document, which
has no way to describe a response that never ends.

```bash
curl -N -H "Authorization: Bearer $KOLL_TOKEN" "$KOLL_URL/api/v1/live"
```

```
retry: 3000

event: ready
id: 167
data: {}

event: changes
id: 169
data: {"entries":[{"id":168,"board":"house","task":"house/paint-the-house","step":"house/paint-the-house/email","kind":"step.completed","actor":"pm","members":["pm"]},{"id":169,"board":"house","task":"house/paint-the-house","step":"house/paint-the-house/quotes-in","kind":"step.wait_started","members":["pm"]}]}
```

An event names what changed, never what it says: take it as a reason to read
again through the API (`GET /api/v1/me/next`, `GET /api/v1/me/waiting`, the
task), not as the change itself.

| Event     | When                                                             | `data`               |
| --------- | ---------------------------------------------------------------- | -------------------- |
| `ready`   | Once, as a new stream starts                                     | `{}`                 |
| `changes` | Once per change, with its [history](/concepts/history/) entries  | `{"entries": [...]}` |
| `reset`   | The stream missed more than it can replay: read everything again | `{}`                 |

Each entry has:

| Field     | What it is                                                                                     |
| --------- | ---------------------------------------------------------------------------------------------- |
| `id`      | The history entry's id                                                                         |
| `board`   | The board's slug                                                                               |
| `task`    | The task's path                                                                                |
| `step`    | The step's path; absent on an entry about the task                                             |
| `kind`    | What happened, such as `step.completed` or `step.wait_started`                                 |
| `actor`   | Who did it; absent when the clock did                                                          |
| `members` | Whom it concerns, handles or the pools `agent` and `human`; empty when it concerns nobody else |

`members` names whom the matching [webhook event](/integrations/webhooks/#events)
is for (a ready step's owner, whom an ask is for, the member added to
Attention, a task's driver), and also the owner of the step the entry is
about, before and after a change of owner. So an owner hears of its step
being completed, dropped or given to someone else, which no webhook event
says. New kinds come with new features, so read again on any entry rather
than on a list of kinds.

Do not skip an entry because `actor` is you. A change you make can make
something else your turn in the same breath, and that entry is in your name
too: completing a step makes the next one ready, and the `step.ready` entry
has you as its `actor`. To hear only of what concerns you, ask for it:

### Only what concerns you

`GET /api/v1/live?mine=true` sends only the entries that concern the
stream's member, which is what an agent waiting for its turn or a
[watcher](/agents/watchers/) wants. `koll next --wait` asks for it. An entry
concerns you when:

- its `members` name you, or your pool (`agent` or `human`);
- it is a `step.ready` with no `members` and you are an agent: a ready step
  nobody owns is offered to every agent on its board;
- it is a `task.state_changed`: a task put on hold, activated, done or
  abandoned takes every step in it off its owner's queue, or puts it back.

Your own completes and edits drop out, unless they concern you as the step's
owner. `ready` and `reset` are still sent, and a reconnecting stream is
replayed only the entries that concern it, under the `id` of the newest entry
it accounts for.

### In a task session

A stream opened in a [task session](/agents/sessions/), with its id in the
`Koll-Session` header as `koll next --wait` sends it from a session's
directory, is sent only the entries about the session's task, with `mine`
applied on top when asked for. It ends when the session does (ended, taken
over or switched from), and opening it again is refused with `409` and
`session_ended`, as every request sent in an ended session is.

### How a stream behaves

- **Only your boards.** A stream hears of changes on the boards its member is
  on at the time. Taken off a board, it stops hearing of that board at once;
  a member disabled or deleted has the stream closed at the next change.
- **Every event has an `id`**: the newest history entry it accounts for. To
  pick up where a closed stream left off, send it back as the
  `Last-Event-ID` header, as a browser does, or as `?after=<id>`. The entries
  missed are then sent as one `changes` event (up to 500; more, or an id this
  database never had, is a `reset`), and no `ready`. If nothing was missed,
  nothing is sent until something changes.
- **Or read again on connect.** A client that, on every new stream, reads the
  state it cares about needs no ids: open without one, wait for `ready`, and
  read.
- **A comment line, `: keep-alive`, every 25 seconds** keeps proxies from
  closing a quiet stream (see [Deployment](/operations/deployment/#other-proxies)).
  The stream ends when the server stops; open it again after a pause (the
  `retry` line asks browsers for 3 seconds).
- **A slow reader is not waited for.** A stream that falls far behind gets a
  `reset` instead of the changes it missed.

A stream is refused with `401` and `unauthenticated` without a member, `409`
and `session_ended` in a task session that has ended, `400`
for an `after` that is not a history id or a `mine` that is not `true` or
`false`, and `503` while the server is shutting down.

[sse]: https://html.spec.whatwg.org/multipage/server-sent-events.html

## What the operations mean

The OpenAPI document says what each operation takes and returns; the
concept pages say what it means:

- [Tasks](/concepts/tasks/) and [Plans and steps](/concepts/plans-and-steps/)
- [Waiting](/concepts/waiting/): ask, answer, wait and resume
- [Whose turn](/concepts/whose-turn/): `/api/v1/me/next` and `/api/v1/me/waiting`
- [Who is online](/web-app/views/#who-is-online):
  `/api/v1/boards/{board}/presence`
- [Attention](/concepts/attention/), [Comments](/concepts/comments/) and the
  [case file](/concepts/case-file/) (artifacts)
- [History](/concepts/history/), [Versions](/concepts/versions/),
  [References](/concepts/references/) and [Times](/concepts/times/)
