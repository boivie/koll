import { createContext, useContext } from 'react';
import type { schemas } from './client';

// Whether a member is online where the reader is looking, and what to say
// about it in a tooltip.
export type Presence = { online: boolean; note: string };

// PresenceContext answers a member's presence; PresenceProvider fills it.
export const PresenceContext = createContext<
  ((handle: string) => Presence | undefined) | undefined
>(undefined);

// usePresence is a member's presence under the nearest PresenceProvider, or
// undefined outside one, or for a pool.
export function usePresence(handle: string): Presence | undefined {
  return useContext(PresenceContext)?.(handle);
}

// usePresenceOf answers any member's presence, for a list of them; it
// answers undefined for everyone outside a PresenceProvider.
export function usePresenceOf(): (handle: string) => Presence | undefined {
  const lookup = useContext(PresenceContext);
  return (handle) => lookup?.(handle);
}

// presenceOf says whether a member is online on the task `here`
// (board/task), or on the board when it is undefined: online itself, or in
// a session there. Offline, it says where else it is in a session, or when
// it was last seen; `ago` writes a time as "now", "5m", "3h", "2d" or a date.
export function presenceOf(
  m: schemas['MemberPresence'],
  here: string | undefined,
  ago: (t: Date) => string
): Presence {
  if (m.online) return { online: true, note: 'online' };
  const live = (m.sessions ?? []).filter((s) => s.online);
  const there = here ? live.filter((s) => s.task === here) : live;
  if (there.length > 0) {
    const s = there[0];
    const where = here ? '' : ` on ${s.task}`;
    const label = s.label ? ` (${s.label})` : '';
    return { online: true, note: `online in a session${where}${label}` };
  }
  if (live.length > 0)
    return { online: false, note: `in a session on ${live[0].task}` };
  const seen = [
    m.last_seen_at,
    ...(m.sessions ?? []).map((s) => s.last_seen_at),
  ]
    .filter((t): t is string => !!t)
    .map((t) => Date.parse(t));
  if (seen.length === 0) return { online: false, note: 'offline' };
  const when = ago(new Date(Math.max(...seen)));
  if (when === 'now') return { online: false, note: 'last seen just now' };
  if (/^\d+[mhd]$/.test(when))
    return { online: false, note: `last seen ${when} ago` };
  return { online: false, note: `last seen ${when}` };
}
