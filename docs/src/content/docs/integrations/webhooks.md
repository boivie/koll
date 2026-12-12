---
title: Webhooks
description:
  Tell another system the moment something becomes someone's turn - signed
  HTTP deliveries, what they hold, and how they are retried.
---

A webhook makes Koll `POST` to a URL of yours whenever something becomes
someone's turn: a step is ready, someone asks or answers, a task needs a
member's attention, a wait starts or runs past its due. Use one to wake an
agent the moment it has work (see [Waking Agents](/agents/waking/)), to tell
a watcher what to watch, to post to a chat channel, or to keep a log.

A webhook needs a receiver Koll can reach. A program of yours that only
makes requests out can follow the [live stream](/reference/api/#the-live-stream)
with its member's token instead, as `koll next --wait` and
[watchers](/agents/watchers/) do. People get push notifications without
either: see [Push Notifications](/integrations/push-notifications/).

## Add a webhook

Webhooks are instance-wide, and only admins manage them. In the web app,
open **Admin → Delivery**, choose **Add a webhook**, and give:

| Setting | What it does                                                                              |
| ------- | ----------------------------------------------------------------------------------------- |
| URL     | Where deliveries are posted: an `http` or `https` URL the Koll server can reach.          |
| Boards  | Only events on the boards you tick. None ticked: every board, boards made later included. |
| Events  | Only the [event types](#events) you tick. None ticked: every type.                        |

Choose **Add**. Koll shows the webhook's **signing secret** once: copy it to
your receiver now, which uses it to [check](#verify-the-signature) that a
delivery came from Koll.

Then choose **Send a test**. Koll posts one `webhook.test` event at once and
says whether your receiver took it, or what went wrong.

The same is in the API, with an admin's token
([API](/reference/api/)):

```bash
curl -H "Authorization: Bearer $KOLL_TOKEN" -H 'Content-Type: application/json' \
  -X POST "$KOLL_URL/api/v1/admin/webhooks" \
  -d '{"url": "https://hooks.example.com/koll", "boards": ["house"], "event_types": ["step.ready", "step.asked"]}'
```

`PATCH /api/v1/admin/webhooks/{id}` changes a webhook's URL, boards and
event types, which the web app does not.

## Events

| Type                       | When                                                                                                                                                                                     | `members`: whom it concerns                                               |
| -------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------- |
| `step.ready`               | A step becomes ready: what it comes after is finished, its ask is answered, a wait step's look comes, or it is added ready                                                                | The step's owner: a handle, `human`, `agent`, or none when nobody owns it |
| `step.asked`               | Someone asks on a step                                                                                                                                                                   | Whom it asks                                                              |
| `step.answered`            | An ask is answered                                                                                                                                                                       | Who asked                                                                 |
| `attention.added`          | A member gets an [Attention](/concepts/attention/) item on a task: a mention, a steering comment, a task they drive with nothing left to do, becoming the driver, or someone adding them | That member                                                               |
| `task.state_changed`       | A task becomes active, on hold, done or abandoned                                                                                                                                        | The task's driver                                                         |
| `step.human_owned_changed` | An agent adds, edits, sets a field of, completes or drops a step owned by a person or by `human`                                                                                         | The step's human owners                                                   |
| `step.waiting`             | A wait step or timer starts waiting on its turn, or `koll wait` adds a wait step: a watcher learns what to watch                                                                         | The wait step's owner; none for a timer                                   |
| `step.overdue`             | A wait step passes its due and has not happened, once per due; or an ask passes its due unanswered                                                                                       | A wait step's owner or those asked, and the driver when told              |
| `step.pushed_back`         | A step whose turn came back no is [pushed back](/concepts/plans-and-steps/#when-the-answer-is-no): its rework goes in front of it, or it is held for the driver                        | The owners of the round's ready steps, and the task's driver              |

`members` holds handles and the pools `human` and `agent` as Koll wrote
them; Koll does not expand a pool to the board's members. The rework a
pushback puts in front of a step also sends `step.ready` (or
`step.waiting`) as any step does, so whatever wakes an agent for its ready
steps wakes it for rework too. Other changes,
such as a plan edit or a new file, make no event of their own, and a comment
makes one only through the Attention item it adds.

## What a delivery holds

Each delivery is a JSON object: its id, when the change was made, and the
events of that change. This is a real one, sent when Victor answered a
question `pm` had asked on a step; the answer also made the step ready
again:

```json
{
  "delivery_id": 3,
  "at": "2026-12-07T21:38:48.599125Z",
  "events": [
    {
      "id": 6,
      "type": "step.answered",
      "at": "2026-12-07T21:38:48.599125Z",
      "board": { "slug": "house", "name": "House" },
      "task": {
        "path": "house/renew-the-car-insurance-by-april-1",
        "title": "Renew the car insurance by April 1",
        "url": "https://koll.example.com/house/renew-the-car-insurance-by-april-1"
      },
      "step": {
        "path": "house/renew-the-car-insurance-by-april-1/scope-this-task",
        "title": "Scope this task and propose a plan",
        "owner": "agent",
        "url": "https://koll.example.com/house/renew-the-car-insurance-by-april-1/scope-this-task"
      },
      "members": ["pm"],
      "actor": "victor",
      "actor_kind": "human",
      "reason": "victor answered pm's ask"
    },
    {
      "id": 7,
      "type": "step.ready",
      "at": "2026-12-07T21:38:48.599125Z",
      "board": { "slug": "house", "name": "House" },
      "task": {
        "path": "house/renew-the-car-insurance-by-april-1",
        "title": "Renew the car insurance by April 1",
        "url": "https://koll.example.com/house/renew-the-car-insurance-by-april-1"
      },
      "step": {
        "path": "house/renew-the-car-insurance-by-april-1/scope-this-task",
        "title": "Scope this task and propose a plan",
        "owner": "agent",
        "url": "https://koll.example.com/house/renew-the-car-insurance-by-april-1/scope-this-task"
      },
      "members": ["agent"],
      "actor": "victor",
      "actor_kind": "human",
      "reason": "ready, for any agent"
    }
  ]
}
```

| Field                          | What it is                                                                                                                                                                                         |
| ------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `delivery_id`                  | The delivery's id. A retry sends the same id and the same body.                                                                                                                                    |
| `at`                           | When the change was made.                                                                                                                                                                          |
| `events[].id`                  | The event's id, unique on the server.                                                                                                                                                              |
| `events[].type`                | One of the [event types](#events).                                                                                                                                                                 |
| `events[].board`               | The board's slug and name.                                                                                                                                                                         |
| `events[].task`                | The task's path, title and web URL.                                                                                                                                                                |
| `events[].step`                | The step's path, title, owner (`""` for nobody) and web URL. Absent for task events.                                                                                                               |
| `events[].members`             | Whom the event concerns.                                                                                                                                                                           |
| `events[].actor`, `actor_kind` | Who made the change, and whether a `human` or an `agent`. Absent when the clock did, such as a timer ending or a look coming.                                                                                   |
| `events[].round`               | For a step in a round (`step.ready`, `step.waiting`) or the step a pushback sent round again (`step.pushed_back`): the gate's path (`gate`) and the round's number (`number`). Absent otherwise. |
| `events[].pushed_back`         | With `round`: the pushback that opened the round, its `by`, `at`, `note` and `comment_id`. |
| `events[].instead`             | On a `step.human_owned_changed` for a drop: the paths of the steps the dropped step was replaced by. |
| `events[].reason`              | A short line for a notification: `ready, for victor`, `pm asked victor`, `attention (mention): pm mentioned you in a comment`, `changed from active to done`, `pm changed a step owned by victor`, `waiting, next look 2027-03-03T09:00:00Z, due 2027-03-06T09:00:00Z`, `past its due, 2027-03-06T09:00:00Z`, `victor pushed back turn 1: round 2, with 1 step in front of it`. |

A delivery never holds task content: no descriptions, questions, answers,
comments or field values, only titles. The one exception is a pushback's
note, in `pushed_back`: it is what the rework's owner is woken to act on,
and the step means nothing without it. A receiver may pass it to a third
party (a chat service, a phone), so what it says stays short. To read more,
fetch the task from the [API](/reference/api/) with a token.

The test event has no board, task or step:

```json
{
  "delivery_id": 0,
  "at": "2026-12-07T21:38:56.289243Z",
  "events": [
    {
      "id": 0,
      "type": "webhook.test",
      "at": "2026-12-07T21:38:56.289243Z",
      "members": [],
      "reason": "a test event sent by an admin"
    }
  ]
}
```

## The request

Each delivery is a `POST` with these headers:

| Header             | Value                                                                                                    |
| ------------------ | -------------------------------------------------------------------------------------------------------- |
| `Content-Type`     | `application/json`                                                                                       |
| `User-Agent`       | `Koll-Webhook`                                                                                           |
| `X-Koll-Delivery`  | The delivery's id, as in the body                                                                        |
| `X-Koll-Timestamp` | When this attempt was sent, in Unix seconds                                                              |
| `X-Koll-Signature` | `sha256=` and the hex HMAC-SHA256 of the timestamp, a `.`, and the body, keyed with the webhook's secret |

## Verify the signature

Check every delivery before you act on it:

1. Take the body as raw bytes, before parsing it.
2. Compute the HMAC-SHA256 of `<X-Koll-Timestamp>.<body>` with the secret,
   and compare `sha256=<hex>` with `X-Koll-Signature` in constant time.
3. Refuse a timestamp more than a few minutes from your clock, so a captured
   delivery cannot be replayed later. Each retry is signed again with a new
   timestamp, so a late retry still passes.

A receiver in Python, with only the standard library. Run it with the secret
in `KOLL_WEBHOOK_SECRET`:

```python
import hashlib
import hmac
import json
import os
import time
from http.server import BaseHTTPRequestHandler, HTTPServer

SECRET = os.environ["KOLL_WEBHOOK_SECRET"].encode()
MAX_AGE = 300  # seconds: refuse a delivery signed longer ago than this


def verified(headers, body):
    timestamp = headers.get("X-Koll-Timestamp", "")
    signature = headers.get("X-Koll-Signature", "")
    if not timestamp.isdigit() or abs(time.time() - int(timestamp)) > MAX_AGE:
        return False
    mac = hmac.new(SECRET, timestamp.encode() + b"." + body, hashlib.sha256)
    return hmac.compare_digest("sha256=" + mac.hexdigest(), signature)


def handle(delivery):
    for event in delivery["events"]:
        print(event["type"], event.get("step", event.get("task", {})).get("path"),
              "for", event["members"], "-", event["reason"], flush=True)


class Receiver(BaseHTTPRequestHandler):
    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        if not verified(self.headers, body):
            self.send_response(401)
            self.end_headers()
            return
        self.send_response(204)
        self.end_headers()
        handle(json.loads(body))


HTTPServer(("127.0.0.1", 8090), Receiver).serve_forever()
```

The same in Node.js:

```js
import { createHmac, timingSafeEqual } from "node:crypto";
import { createServer } from "node:http";

const secret = process.env.KOLL_WEBHOOK_SECRET;
const maxAge = 300; // seconds: refuse a delivery signed longer ago than this

function verified(headers, body) {
  const timestamp = headers["x-koll-timestamp"] ?? "";
  const signature = Buffer.from(headers["x-koll-signature"] ?? "");
  if (!/^\d+$/.test(timestamp)) return false;
  if (Math.abs(Date.now() / 1000 - Number(timestamp)) > maxAge) return false;
  const mac = createHmac("sha256", secret).update(`${timestamp}.`).update(body);
  const expected = Buffer.from(`sha256=${mac.digest("hex")}`);
  return (
    signature.length === expected.length && timingSafeEqual(signature, expected)
  );
}

createServer((req, res) => {
  const chunks = [];
  req.on("data", (c) => chunks.push(c));
  req.on("end", () => {
    const body = Buffer.concat(chunks);
    if (!verified(req.headers, body)) {
      res.writeHead(401).end();
      return;
    }
    res.writeHead(204).end();
    for (const event of JSON.parse(body).events) {
      console.log(
        event.type,
        (event.step ?? event.task)?.path,
        "for",
        event.members,
        "-",
        event.reason,
      );
    }
  });
}).listen(8091, "127.0.0.1");
```

Both answer at once and do their work after, which the next section asks
of every receiver. Put them behind your web server or tunnel for a URL Koll
can reach.

## How deliveries behave

- **One delivery per change.** Everything one change makes, such as a plan
  that makes fifteen steps ready, is one delivery to each webhook that wants
  any of it, holding all its events. A change that is refused, or makes no
  event a webhook wants, sends it nothing.
- **At least once.** A delivery your receiver took can arrive again, for
  example when its answer was lost. Drop repeats by `delivery_id`, or by
  event `id`.
- **In no promised order.** Deliveries to one webhook go one at a time, but
  a failed one is retried while newer ones go ahead. Read the current state
  from Koll rather than trusting the order of events.
- **Success is a 2xx within 10 seconds.** Anything else is a failure: an
  error status, a timeout, a redirect (Koll follows none, since a redirected
  `POST` arrives as a `GET`). Answer first, then do slow work.
- **Retries back off, for about a day.** The first retry comes a minute after
  a failure, and each wait doubles, up to four hours. Once the next attempt
  would come more than 24 hours after the change, Koll gives up on that
  delivery.
- **Nothing is lost on restart.** Deliveries are written with the change
  itself, and a delivery cut short by a restart goes out after it.

## Failures

**Admin → Delivery** lists recent deliveries whose last attempt failed,
newest first: the URL, the error (such as `status 500: …` or
`connection refused`), the event types, the attempts, and whether it will be
retried, was given up on, or got through later. Failed deliveries are kept
for 30 days, and delivered ones for a week. The same list is at
`GET /api/v1/admin/webhooks/failures`, and the server exports delivery
counts as metrics (see [Monitoring](/operations/monitoring/)).

## Disable a webhook

**Disable** on the webhook's card stops deliveries to it and gives up on
those still pending, so nothing old piles up. **Enable** starts it again
from the next change, with no backlog. A webhook cannot be deleted; disable
it, and the test button still works on it.
