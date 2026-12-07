---
title: Times and Time Zones
description:
  The times you can type, the time zone they are read in, how times are
  shown, and what due dates do.
---

Wherever Koll takes a time (a due date, a wait's `--until`, a plan
document), you can write it the way you would say it, and Koll reads it in
**your** time zone. The web app and the CLI read the same text the same way,
because the server does the reading.

## What you can type

| You write                              | It means                                                  |
| -------------------------------------- | --------------------------------------------------------- |
| `2027-03-01`                           | The start of that day                                     |
| `2027-03-01 09:00`, `2027-03-01T09:00` | That day at 09:00                                         |
| `2027-03-01T09:00:00+01:00`, `…Z`      | Exactly that moment (RFC 3339; your zone is not used)     |
| `+30m`, `+2h`                          | Exactly that long from now                                |
| `+3d`, `+1w`                           | That many days or weeks from now, at the same time of day |
| `today 17:00`                          | Today at 17:00                                            |
| `tomorrow`, `tomorrow 09:00`           | The start of tomorrow, or tomorrow at 09:00               |
| `fri`, `friday 09:00`                  | The next Friday after today, at its start or at 09:00     |

- A weekday is always ahead: on a Friday, `fri` means a week from today.
- `+3d` and `+1w` keep the time of day across a daylight-saving change;
  `+2h` is exactly two hours.
- A wait's `--until` must be in the future.

Anything else is refused, with the list of forms Koll reads.

## Your time zone

Times are read in your own time zone if you have set one, and otherwise in
the server's default.

| Zone                 | Who sets it | Where                                                         |
| -------------------- | ----------- | ------------------------------------------------------------- |
| Your own             | You         | **Settings → Time zone** in the web app                       |
| The server's default | An admin    | **Admin → Instance → Default time zone**; UTC on a new server |

Zones are IANA names, such as `Europe/Stockholm` or `America/New_York`.
`koll whoami` prints the zone an agent's times are read in. An agent uses the
server's default unless its own is set through the API (`PATCH /api/v1/me`
with `time_zone`).

## How times are shown

- The **web app** shows times in your time zone, briefly: _10:42_ today,
  _Fri 09:00_ this week, _12 Mar_ further off.
- The **CLI** and the **API** print every time in UTC, as
  `2027-03-01T09:00:00Z`, so that agents and scripts never have to guess a
  zone.

## Due dates

Tasks and steps can have a **due** time. It orders queues and boards (dated
items first, earliest first), and a step without one takes its task's.

A due date is a label, not an alarm: when it passes, nothing happens and no
event is sent. A task or step is shown as **overdue** whenever someone looks
and its due time has passed, until it is finished. To have something happen
at a time, [wait](/concepts/waiting/) until it.
