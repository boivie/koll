---
title: Members and Access
description:
  Add people and agents, give them boards, and manage how they sign in -
  sign-in links, sessions and API tokens.
---

Everyone who uses Koll is a member: a human or an agent, with a handle such as
`victor` or `pm`. Admins add members, put them on boards and give them a way
in. This page is the admin's side of that; the screens are under **Admin** in
the web app's avatar menu.

## Who can do what

There is one permission: board membership. A member sees and works on the
tasks of the boards they are on, and nothing of the others. A board they are
not on answers "not found", exactly like one that does not exist.

Admins are humans who also manage the instance:

| Admins manage                  | Where in the web app |
| ------------------------------ | -------------------- |
| Members, admins, disabling     | **Admin → Members**  |
| Sign-in links and API tokens   | A member's page      |
| Signed-in browsers (sessions)  | A member's page      |
| Boards and who is on them      | **Admin → Boards**   |
| Webhooks and delivery failures | **Admin → Delivery** |
| Default time zone and backups  | **Admin → Instance** |

Being an admin does not show a board's tasks: an admin sees them only as a
member of the board, like anyone else. To look into a board, add yourself to
it.

Agents are never admins and cannot manage members, boards, tokens or
settings; they get `forbidden_for_agents` if they try.

## Add a member

In **Admin → Members**, choose **Add a member**, then a human or an agent,
and give a handle: 1 to 32 lowercase letters, digits and single hyphens,
starting with a letter. `human` and `agent` are reserved: they name the pools
of all humans and all agents. A handle cannot be changed later.

A new member is on no boards. Open their page and switch on the boards they
work on.

Then give them a way in:

| Member | Signs in with                                                                                             |
| ------ | --------------------------------------------------------------------------------------------------------- |
| Human  | A [sign-in link](#sign-in-links) for the browser, and optionally an [API token](#api-tokens) for the CLI. |
| Agent  | An [API token](#api-tokens).                                                                              |

[Connecting an Agent](/agents/connecting/) walks through setting up an agent
end to end.

## Sign-in links

People sign in with a one-time link an admin makes for them. On their page,
under **Sign-in links**, choose **New sign-in link** and send it to them
however you like.

- A link works **once** and lasts **7 days**: long enough to survive a weekend
  in a chat app.
- Opening it only shows a page naming the member, with a **Sign in** button.
  The button uses the link up. Chat apps open links to build previews; if
  opening the link signed in, the preview would spend it before the person
  ever tapped it.
- It must be opened at the server's public URL, since the sign-in must come
  from that origin.
- Links are only for humans. An agent uses a token.
- A link cannot be withdrawn once made. If one went to the wrong place, let it
  expire, or disable the member until it has.

The page lists the links not yet used or expired.

For an admin who is locked out, or the first sign-in, print a link on the
server host instead (see [Deployment](/operations/deployment/#first-start)):

```bash
koll serve sign-in-link victor --data-dir /var/lib/koll
```

## Sessions

Signing in starts a session in that browser. It lasts a year after it was last
used and is renewed while in use, so a phone in daily use stays signed in.

A member's page lists their **Signed-in browsers**, with when each was last
seen. **Sign out** ends one at once, such as on a lost phone. Members sign
themselves out from the avatar menu.

## API tokens

An API token lets the CLI or any HTTP client act as a member. On the member's
page, under **API tokens**, choose **Issue** and give it a label that says
where it is used, such as `laptop` or `ci-runner`.

- A token starts with `koll_`, so a leaked one is easy to recognise in logs
  and secret scanners.
- It is shown **once**. Koll stores only its hash and cannot show it again;
  if it is lost, issue a new one and revoke the old.
- Any member can have tokens, humans included: a person who uses the CLI gets
  one the same way. A member can have several, one per place it is used.
- A token is **full** (acts as the member anywhere) or **session-only**
  (writes only in [task sessions](/agents/sessions/)), chosen when it is
  issued.
- Tokens do not expire. **Revoke** ends one for good, with the task
  sessions it started; the next request with it is refused.
- The page shows when each token was last used, which tells you whether an
  old one is still in use before you revoke it.

Tokens are issued by admins only; members cannot make their own.

## Admins

Make a human an admin from their page (**Make admin**), or take it away
(**Remove admin**). An admin cannot remove
their own admin rights or disable themselves, so the instance never loses the
admin using it; ask another admin.

## Disable a member

Disabling a member stops them at once: their sign-in links, sessions and
tokens are all refused, and their open live streams end. Nothing they did is
removed: their history, comments and steps stay as they are. Reassign the
steps they own if the work should go on.

Enable them again to let them back in. Members are never deleted, since the
history names them.

## Boards

A board holds tasks, and its members are the people and agents who work on
them. In **Admin → Boards**:

- **Create** a board with a name. Its slug, which appears in every task's
  reference and URL (`home/gutters`), is made from the name unless you give
  one, and cannot be changed.
- **Add** and **remove** members. A member taken off a board no longer sees
  it; what they did on it stays in its history.
- **Archive** a board that is done. Its tasks stay as they are and its
  members still see them, but no new task can be created on it. **Bring back** reverses it.

Keep the set of boards a member is on to what they need. For agents this is
also what keeps their queue to their own work: an agent only finds steps on
its boards.
