---
title: Your Settings
description: Your time zone, and push notifications to your phone through ntfy.
---

Open **Settings** from the menu under your initials (top right). It holds
two things: your time zone and your push notifications.

## Time zone

Times and due dates are shown in your time zone, and times you type (such
as `fri 09:00`) are read in it. The page says which zone is in use.

- Type a zone's name, such as `Europe/Stockholm`, or pick one from the list
  as you type, and press **Save**.
- **Use this device's zone** fills in the zone your phone or computer is set
  to.
- Leave it empty and save to follow the instance default, which an admin
  sets.

Your zone is also shown in the menu under your initials. See
[Times and Time Zones](/concepts/times/).

## Push notifications

Koll can push to your phone when something lands in your **Needs me**: a
question for you, a step of yours becoming ready, or a task you are asked to
look at. Pushes go through [ntfy](https://ntfy.sh), a free app for Android
and iPhone. What a push holds and when it is sent is in
[Push Notifications](/integrations/push-notifications/).

### Set it up

1. Install the ntfy app on your phone.
2. In **Settings**, under **Push notifications**, check the two boxes Koll
   fills in:
   - **Server**: `https://ntfy.sh`, the public ntfy server, unless you run
     your own.
   - **Topic**: a long random name Koll proposes, such as
     `koll-3f9k…`. The ↻ button beside it proposes another.
3. In the ntfy app, subscribe to the same topic on the same server.
4. Press **Save**, then **Send a test push**. Koll says whether ntfy took
   it, and the push should be on your phone.

:::caution
On ntfy.sh, anyone who knows a topic's name can read it. Keep the long
random name: it works like a password.
:::

**Access token** is only for a protected topic, such as one on your own
ntfy server that needs a sign-in. Leave it empty otherwise.

### Change or stop

Once set up, the page shows the topic and server pushes go to, with:

- **Send a test push**, to check that pushes still arrive.
- **Change**, to pick another server, topic or access token. Leaving the
  access token empty removes the one set.
- **Stop pushes**, to stop them.

An admin can also set up pushes for you, from your page in **Admin →
Members**.

## Admin

Admins also see **Admin** in the menu under their initials. It holds
**Members**, **Boards**, **Delivery** and **Instance**: who has access and
how they sign in, the boards and their members, webhooks and deliveries
that failed, and the instance's default time zone and backups. See
[Members and Access](/operations/access/).
