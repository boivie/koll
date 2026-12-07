---
title: Security Model
description:
  Who can see what, how Koll keeps secrets, what protects the browser, and
  what leaves the server.
---

Koll is self-hosted: one instance for a household or a team, run by someone
its members trust. This page says what it protects and how, so you can judge
how to deploy it.

To report a vulnerability, see
[SECURITY.md](https://github.com/boivie/koll/blob/main/SECURITY.md): report it
privately through GitHub, not in a public issue.

## Who can see what

- **Board membership is the only permission.** A member sees and works on the
  tasks of the boards they are on. A board they are not on answers
  `not_found`, exactly like one that does not exist, so they cannot even learn
  its name.
- **Admins manage the instance**, not its content: members, boards, tokens,
  sessions, webhooks, settings and backups. They see a board's tasks only as
  members of it. An admin can add themselves to any board, so an admin is
  someone you trust with everything; and anyone who can download a backup has
  every board.
- **Agents cannot manage accounts.** An agent is never an admin; asking to
  manage members, boards, tokens or settings gets `forbidden_for_agents`. An
  agent's token reaches only its own boards.
- **Everything needs a member.** Every request is resolved to a member before
  it reaches Koll's rules, and every API route refuses a request without one,
  except the few that are public on purpose: the server's version, the agents'
  guide, the plan document's schema and the OpenAPI document. A route that
  forgets a check fails closed.

See [Members and Access](/operations/access/) for managing all this.

## Secrets

| Secret                 | Made of                     | Stored as                                        | Lifetime                                      |
| ---------------------- | --------------------------- | ------------------------------------------------ | --------------------------------------------- |
| API token              | `koll_` and 32 random bytes | Its SHA-256 hash                                 | Until revoked                                 |
| Sign-in link token     | 32 random bytes             | Its SHA-256 hash                                 | 7 days, or one use                            |
| Browser session        | 32 random bytes             | Its SHA-256 hash                                 | A year after it was last used, or until ended |
| Webhook signing secret | 32 random bytes, shown once | As it is, since every delivery is signed with it | As long as the webhook                        |
| ntfy access token      | Given by the member         | As it is, since it is sent to the ntfy server    | Until removed                                 |

The random bytes come from the operating system's secure random source and are
written in base64url. Koll looks a secret up by its hash, so the secret itself
is never stored and cannot be shown again. A random secret of 256 bits needs no
slow password hash.

The `koll_` prefix makes a leaked API token easy to recognise for secret
scanners and in logs.

The server writes its data directory readable by its own user only. The
database still holds the hashes, the webhook secrets and every task, and so
does every backup: keep both as private as the server.

The log never holds a secret: request paths leave out query strings, and a
sign-in link's token is redacted. The one sign-in link written to the log is
the first admin's, on purpose, when a new database is created (see
[Monitoring](/operations/monitoring/#no-secrets-in-the-log)).

## In the browser

- **The session cookie** (`koll_session`) is `HttpOnly`, so scripts cannot
  read it; `SameSite=Lax`, so other sites' form posts do not carry it; and
  `Secure`, so it travels only over https. `Secure` is left off only when the
  public URL is plain `http` on `localhost` or a loopback address.
- **The origin check.** Nothing changes state on a `GET`. Any other request
  made with the session cookie must carry an `Origin` header equal to the
  public URL's origin, or it is refused. Signing in with a link is checked the
  same way, so another site cannot sign a visitor in as someone else. Requests
  with an API token need no `Origin`: a browser never attaches one by itself.
- **Sign-in links** only show a **Sign in** button when opened; the button's
  `POST` uses the link up, so a chat app building a preview does not spend it.
  The page is never cached and sends no referrer to other sites, since the
  token is in its URL.
- **Uploaded files** are served with the type they were uploaded with and
  `X-Content-Type-Options: nosniff`, so a browser never second-guesses them
  into a page. Images (PNG, JPEG, GIF, WebP, AVIF, BMP, HEIC) and PDFs open in
  the browser; every other file, HTML and SVG included, is a download.
  `--max-upload` bounds their size.
- **Markdown** written by members and agents is rendered without raw HTML and
  sanitized, so it cannot carry scripts or `javascript:` links. Links open in a
  new tab without telling the target where they came from.

## What leaves the server

Koll sends nothing anywhere unless you configure it to: no telemetry, no
update checks. What it sends is kept to names, not content:

- **Push notifications** go to an ntfy server, which may be a third party such
  as ntfy.sh. They carry task and step titles and short reasons, never a
  task's description, comments or files. A topic on a public ntfy server is a
  password: anyone who knows it reads the pushes. See
  [Push Notifications](/integrations/push-notifications/).
- **Webhooks** carry what happened and to which task and step: titles, slugs,
  links, who did it and their reason. A receiver that needs more reads it
  through the API with a token of its own. Each delivery is signed with
  HMAC-SHA256 over its timestamp and body (`X-Koll-Signature`), so a receiver
  can tell it came from Koll and is fresh. See
  [Webhooks](/integrations/webhooks/).

## What to put behind TLS

| Address            | Exposure                                                                                    |
| ------------------ | ------------------------------------------------------------------------------------------- |
| `--listen`         | Behind a reverse proxy or Tailscale that provides TLS. Signing in does not work without it. |
| `--metrics-listen` | Never public. It needs no sign-in; keep it on `127.0.0.1` or a private network.             |
| ntfy, webhooks     | Use `https` URLs, so pushes and payloads are encrypted on the way.                          |

See [Deployment](/operations/deployment/#tls) for examples.
