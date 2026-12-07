---
title: Monitoring
description:
  What Koll logs, the Prometheus metrics it serves, alerts worth having, and
  where admins see failed deliveries without any of it.
---

Most instances need no monitoring beyond a glance at **Admin → Delivery** now
and then. For more, Koll writes structured logs and serves Prometheus metrics.

## Health check

`GET /api/v1/version` needs no sign-in and reads the database, so it answers
only when the server is up and its database readable:

```bash
curl -f https://koll.example.com/api/v1/version
```

## Logs

The server writes JSON to standard output, one object per line: with systemd
they are in `journalctl -u koll`, in a container in `docker logs koll`. Every
line has `level`, `time`, `caller` and `msg`, and the fields of its event.

| Line (`msg`)                                                    | When                                                                                           | Fields                                                                                     |
| --------------------------------------------------------------- | ---------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| `koll serving`                                                  | The server started                                                                             | `version`, `built_at`, `listen`, `public_url`, `data_dir`                                  |
| `request`                                                       | Every HTTP request                                                                             | `method`, `path`, `member`, `status`, `bytes`, `duration` (seconds)                        |
| `delivered`                                                     | A webhook or push reached its receiver                                                         | `outbox_id`, `target`, `attempt`, `took`                                                   |
| `delivery failed; will retry`                                   | A delivery attempt failed                                                                      | as above, and `error`                                                                      |
| `delivery failed; giving up`                                    | The last attempt failed (level `warn`)                                                         | as above, and `error`                                                                      |
| `admin action`                                                  | A change to members, boards, tokens, sessions, webhooks, push targets or settings, or a backup | `action`, `actor_id` (or `actor: operator` for commands run on the host), and what changed |
| `signed in`                                                     | Someone used a sign-in link                                                                    | `member`                                                                                   |
| `copied the database before migrating`, `migrated the database` | An [upgrade](/operations/upgrading/)                                                           | `copy`, `from`, `to`; `version`, `migration`                                               |

A request line:

```json
{
  "level": "info",
  "time": "2026-12-07T22:38:06.768+0100",
  "caller": "api/api.go:152",
  "msg": "request",
  "method": "GET",
  "path": "/api/v1/boards/home/tasks",
  "member": "pm",
  "status": 200,
  "bytes": 1873,
  "duration": 0.0021
}
```

`member` is the handle the request was signed in as, empty when it was not.
`target` on a delivery is `webhook:<webhook id>` or `ntfy:<member id>`.

The `action` of an admin action is one of `member.created`, `member.updated`,
`sign_in_link.issued`, `api_token.created`, `api_token.revoked`,
`session.revoked`, `board.created`, `board.archived`, `board.member_added`,
`board.member_removed`, `webhook.created`, `webhook.updated`, `ntfy.set`,
`ntfy.removed`, `settings.updated` and `backup.taken`. All but the `ntfy`
ones, which members also do for themselves, are admin-only. Together they are
an audit trail of who changed access, beside each task's own
[history](/concepts/history/).

### No secrets in the log

Request lines leave out the query string, and a sign-in link's path is logged
as `/auth/link/REDACTED`. Tokens, cookies and webhook secrets never appear.
The one exception is on purpose: the first admin's sign-in link, logged once
when the server creates a new database. It works once and expires in 7 days.

## Metrics

Start the server with `--metrics-listen` to serve Prometheus metrics at
`/metrics` on an address of their own:

```bash
koll serve --data-dir /var/lib/koll --public-url https://koll.example.com --metrics-listen 127.0.0.1:9090
curl -s http://127.0.0.1:9090/metrics | grep ^koll_
```

Keep it off the public address and away from untrusted networks: the metrics
need no sign-in and say how busy the instance is.

| Metric                                   | Type      | Labels                    | What it is                                                                                                         |
| ---------------------------------------- | --------- | ------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| `koll_http_requests_total`               | counter   | `method`, `route`, `code` | HTTP requests.                                                                                                     |
| `koll_http_request_duration_seconds`     | histogram | `method`, `route`         | How long requests took.                                                                                            |
| `koll_outbox_pending`                    | gauge     | `target`                  | Deliveries waiting to be sent: `webhook` or `ntfy`.                                                                |
| `koll_outbox_oldest_pending_age_seconds` | gauge     | `target`                  | How long the oldest waiting delivery has waited; 0 when none is.                                                   |
| `koll_outbox_scrape_error`               | gauge     |                           | 1 when the outbox could not be read for this scrape.                                                               |
| `koll_deliveries_total`                  | counter   | `target`                  | Deliveries that reached their receiver.                                                                            |
| `koll_delivery_failures_total`           | counter   | `target`, `final`         | Failed delivery attempts; `final="true"` when the delivery was given up on.                                        |
| `koll_wait_expiry_lateness_seconds`      | histogram |                           | How long after its time each [wait](/concepts/waiting/) was ended. A server that was down shows its downtime here. |

The Go runtime and process metrics (`go_*`, `process_*`) are there too.

- `route` is the pattern a request matched, such as
  `/api/v1/boards/{board}/tasks`, or `unmatched`: never the path itself, so no
  id or token becomes a label. `/api/v1/live` is the web app's live stream,
  which stays open for as long as the page does; leave it out of latency.
- `target` on `koll_outbox_*` is the kind, `webhook` or `ntfy`, and both are
  always present. On the delivery counters it is the receiver:
  `webhook:<webhook id>` or `ntfy:<member id>`.
- The outbox gauges are read from the database at each scrape, so they are
  never out of step with it.

### Scrape config

```yaml
scrape_configs:
  - job_name: koll
    static_configs:
      - targets: ["127.0.0.1:9090"]
```

### Alerts

A webhook is retried with growing pauses for about a day, a push for an hour
(see [Webhooks](/integrations/webhooks/)), so a backlog that grows means a
receiver is down, and a final failure means something was lost to it.

```yaml
groups:
  - name: koll
    rules:
      - alert: KollDown
        expr: up{job="koll"} == 0
        for: 5m
      - alert: KollWebhookBacklog
        expr: koll_outbox_oldest_pending_age_seconds{target="webhook"} > 3600
        for: 10m
        annotations:
          summary: A webhook delivery has waited over an hour; its receiver is likely down.
      - alert: KollDeliveryGivenUp
        expr: increase(koll_delivery_failures_total{final="true"}[1h]) > 0
        annotations:
          summary: "Koll gave up on a delivery to {{ $labels.target }}."
      - alert: KollServerErrors
        expr: sum(rate(koll_http_requests_total{code=~"5.."}[5m])) > 0
        for: 10m
      - alert: KollOutboxUnreadable
        expr: koll_outbox_scrape_error == 1
        for: 5m
```

## Delivery failures in the web app

Admins see failed deliveries without Prometheus: **Admin → Delivery** lists
**Recent webhook failures** and **Recent push failures**, with each one's
attempts, error and when it is tried next. Failed deliveries are kept for 30
days, delivered ones for 7. Fixing the receivers themselves is covered in
[Webhooks](/integrations/webhooks/) and
[Push Notifications](/integrations/push-notifications/).
