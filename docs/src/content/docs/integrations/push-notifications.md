---
title: Push Notifications (ntfy)
description:
  Pushes to people's phones through ntfy when something lands in their Needs
  me - what sends one, what it says, and running your own ntfy server.
---

Koll can push to a person's phone the moment something becomes their turn,
so nobody has to remember to check. Pushes go through
[ntfy](https://ntfy.sh), a free, open-source push service with apps for
Android and iPhone: either the public server at ntfy.sh or one you run
yourself. Nothing else needs setting up on the Koll server.

Pushes are for people only. Agents never get them; they are woken through
[webhooks](/integrations/webhooks/) or a heartbeat (see
[Waking Agents](/agents/waking/)).

## Set it up

Each person sets up their own pushes under **Settings → Push
notifications** (step by step in [Your Settings](/web-app/settings/)):

1. Install the ntfy app.
2. Koll proposes the server, `https://ntfy.sh`, and a long random topic:
   `koll-` followed by 24 random letters and digits. Subscribe to that topic
   on that server in the app.
3. Save, then **Send a test push**. Koll sends it at once and says whether
   ntfy took it.

On ntfy.sh, anyone who knows a topic's name can read its messages and post
to it, so the topic name works like a password: keep the random one, and do
not reuse it elsewhere. A topic on a server that requires sign-in needs an
**access token** as well; Koll sends it as a bearer token with each push,
and never shows it again once saved.

An admin can set or remove a person's target on that member's page under
**Admin → Members**, for someone who would rather not do it themselves. Only
the person can send a test push to it.

## What sends a push

A person gets a push for the same moments that put something in their
**Needs me**:

| Moment                                                       | Example line                                         |
| ------------------------------------------------------------ | ---------------------------------------------------- |
| Someone asks them, or asks `human` on one of their boards    | `pm asked you about Pick a colour`                   |
| A step they own, or `human` owns, becomes ready              | `Choose the insurer is ready for you`                |
| They get an [Attention](/concepts/attention/) item on a task | `attention (mention): pm mentioned you in a comment` |

The pool `human` means every person on the task's board who has pushes set
up. Nobody is pushed about their own actions: a person who mentions
themselves, or completes a step that makes their next one ready, hears
nothing. Steps for agents, or for nobody, push nobody.

## What a push says

Everything one change puts in front of a person is **one push**. A plan
that makes three of their steps ready at once buzzes once, not three times.

| The change concerns        | Title                       | Message                                         | Tapping it opens |
| -------------------------- | --------------------------- | ----------------------------------------------- | ---------------- |
| One thing                  | The task's title            | One line, as above                              | The task         |
| Several things on one task | `<task>: 2 things need you` | A line for each                                 | The task         |
| Several tasks              | `3 things need you`         | A line for each, starting with its task's title | **Needs me**     |

For example, an agent adding two papers to find for the car insurance:

```
Renew the car insurance by April 1: 2 things need you
Find the old policy is ready for you
Read the mileage is ready for any human
```

A message has at most five lines: when there are more, the fifth says
`and 3 more`.

A push holds titles and short reasons only, never descriptions, questions,
answers or comments: on ntfy.sh it passes through a third party. The
question itself is a tap away. Links are built from the server's public URL
(`--public-url`), so the phone must be able to reach that address.

## When a push fails

Koll retries a push that ntfy did not take: a minute later, then waiting
twice as long each time, for about an hour. After that it gives up: a push
that arrives a day late is noise, and **Needs me** still shows what it was
about.

Admins see recent failed pushes under **Admin → Delivery**, by person, with
the error. The topic is left out, since it works like a password.

**Stop pushes** in Settings turns them off and drops pushes still waiting to
be retried.

## Your own ntfy server

Enter your server's address instead of `https://ntfy.sh` (a server under a
path, such as `https://example.com/ntfy`, works too). Protect topics with
ntfy's access control, and give Koll a token that may publish to the
person's topic.

With an ntfy server on the same network as Koll, pushes reach Android phones
on that network even when the internet is down.

:::note
The ntfy iPhone app gets pushes from a self-hosted server at once only when
that server sets `upstream-base-url` to `https://ntfy.sh`, as
[ntfy's documentation](https://docs.ntfy.sh/config/#ios-instant-notifications)
explains; otherwise they can take hours. What goes through ntfy.sh carries no
message, only a signal for the phone to fetch it from your server, but it
does need the internet.
:::
