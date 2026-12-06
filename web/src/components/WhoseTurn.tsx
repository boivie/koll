import {
  IconAlertCircle,
  IconClockPause,
  IconHandFinger,
  IconPlayerPlayFilled,
} from '@tabler/icons-react';
import type { schemas } from '../api/client';
import { useHandle, useTimeZone } from '../api/me';
import { useNow } from '../now';
import { moment } from '../time';
import { Pill } from '../ui';

type Turn = schemas['Turn'];

function whoLabel(who: string, handle?: string): string {
  if (who === handle) return 'Needs you';
  if (who === 'human') return 'Needs any human';
  if (who === 'agent') return 'Needs any agent';
  if (who === 'unassigned') return 'Unassigned';
  return `Needs ${who}`;
}

// Whose turn a task is, one chip per branch of the plan that is moving:
// whom it needs, who is working, what it waits on; and when nothing moves,
// that it is its driver's turn.
export function WhoseTurn({ turn, driver }: { turn: Turn; driver: string }) {
  const handle = useHandle();
  const tz = useTimeZone();
  const now = useNow();

  // Yours first: it is what a person scans the board for.
  const needs = [...(turn.needs ?? [])].sort(
    (a, b) => Number(b.who === handle) - Number(a.who === handle)
  );
  return (
    <div className="flex flex-wrap gap-1.5">
      {needs.map((n) => (
        <Pill key={n.who} tone={n.who === handle ? 'primary' : 'neutral'}>
          <IconHandFinger size={13} aria-hidden />
          {whoLabel(n.who, handle)} ({n.count})
        </Pill>
      ))}
      {(turn.running ?? []).map((r) => (
        <Pill key={r.step} tone={r.member === handle ? 'primary' : 'ok'}>
          <IconPlayerPlayFilled size={11} aria-hidden />
          {r.member === handle ? 'you' : r.member} running · since{' '}
          {moment(new Date(r.since), now, tz)}
        </Pill>
      ))}
      {(turn.waiting ?? []).map((w) => (
        <Pill key={w.step}>
          <IconClockPause size={13} aria-hidden />
          {w.waiting_on ? `waiting on ${w.waiting_on}` : 'waiting'}
          {w.until && ` · check ${moment(new Date(w.until), now, tz)}`}
        </Pill>
      ))}
      {turn.unattended && (
        <>
          <Pill tone={driver === handle ? 'primary' : 'warn'}>
            <IconAlertCircle size={13} aria-hidden />
            Unattended → {driver === handle ? 'you' : driver}
          </Pill>
          {turn.why && (
            <span className="self-center text-xs text-ink-3">{turn.why}</span>
          )}
        </>
      )}
    </div>
  );
}
