import { Link } from '@tanstack/react-router';
import { splitPath, type schemas } from '../api/client';
import { useTimeZone } from '../api/me';
import { entryMark } from '../history';
import { useNow } from '../now';
import { moment } from '../time';
import { Pill } from '../ui';

export type Entry = schemas['HistoryEntry'];

// One change, as the activity log and "since you last looked" show it:
// what happened (linking to the step it is about), why, who and when. A
// refused completion and an agent's change to a human's step stand out
// with a coloured edge.
export function HistoryRow({ entry }: { entry: Entry }) {
  const tz = useTimeZone();
  const now = useNow();
  const mark = entryMark(entry);
  const edge =
    mark === 'failed'
      ? 'before:bg-err'
      : mark === 'agent-edit'
        ? 'before:bg-amber-400'
        : '';
  const step = entry.step ? splitPath(entry.step) : undefined;
  return (
    <li
      className={`relative px-4 py-3 ${edge ? `before:absolute before:inset-y-0 before:left-0 before:w-1 ${edge}` : ''}`}
    >
      <p className="text-[15px] leading-snug break-words">
        {step?.step ? (
          <Link
            to="/$board/$task/$step"
            params={{ board: step.board, task: step.task, step: step.step }}
            className="hover:underline"
          >
            {entry.text}
          </Link>
        ) : (
          entry.text
        )}
      </p>
      {entry.reason && (
        <p className="mt-1 text-sm text-ink-2 italic">“{entry.reason}”</p>
      )}
      <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-xs text-ink-3">
        {mark === 'failed' && <Pill tone="err">refused</Pill>}
        {mark === 'agent-edit' && (
          <Pill tone="warn">an agent changed a human's step</Pill>
        )}
        <span>
          {entry.actor ? `@${entry.actor}` : 'the clock'}
          {entry.actor_kind === 'agent' && ' (agent)'}
        </span>
        <span aria-hidden>·</span>
        <time dateTime={entry.at} className="tabular-nums">
          {moment(new Date(entry.at), now, tz)}
        </time>
      </div>
    </li>
  );
}
