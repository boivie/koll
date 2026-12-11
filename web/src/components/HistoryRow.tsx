import { Link } from '@tanstack/react-router';
import { IconAlertTriangle, IconClock } from '@tabler/icons-react';
import { splitPath, type schemas } from '../api/client';
import { useTimeZone } from '../api/me';
import { entryMark } from '../history';
import { useNow } from '../now';
import { moment, readableTimes } from '../time';
import { plainText } from '../text';
import { Avatar } from './Avatar';

export type Entry = schemas['HistoryEntry'];

// One change, as the activity log and "since you last looked" show it: who
// made it (their avatar, then their name opening the sentence the server
// writes: "dev completed step …"), linking to the step it is about, why,
// and when on the right. A refused completion and an agent's change to a
// human's step say so under it, in words, in red and amber.
//
// Listed under its task, an entry need not name the task again: `task`
// (its path) is taken off the paths the text names, so "completed
// house/paint/quotes" reads "completed quotes".
export function HistoryRow({ entry, task }: { entry: Entry; task?: string }) {
  const tz = useTimeZone();
  const now = useNow();
  const mark = entryMark(entry);
  const step = entry.step ? splitPath(entry.step) : undefined;
  const actor = entry.actor;
  const text = readableTimes(
    plainText(task ? entry.text.split(`${task}/`).join('') : entry.text),
    now,
    tz
  );
  return (
    <li className="flex items-start gap-2.5 rounded-xl px-2.5 py-2">
      <span className="flex h-5 w-[18px] shrink-0 items-center justify-center">
        {actor ? (
          <Avatar
            who={actor}
            member={{
              handle: actor,
              display_name: actor,
              kind: entry.actor_kind ?? 'human',
            }}
            size={18}
          />
        ) : (
          <IconClock
            size={17}
            stroke={1.75}
            className="text-ink-3"
            aria-label="the clock"
          />
        )}
      </span>
      <div className="min-w-0 flex-1">
        <p className="text-sm leading-5 break-words text-ink-2">
          <span className="font-medium text-ink">{actor ?? 'The clock'}</span>{' '}
          {step?.step ? (
            <Link
              to="/$board/$task/$step"
              params={{ board: step.board, task: step.task, step: step.step }}
              className="hover:text-ink hover:underline"
            >
              {text}
            </Link>
          ) : (
            text
          )}
        </p>
        {entry.reason && (
          <p className="mt-0.5 text-[13px] leading-5 text-ink-3">
            “{entry.reason}”
          </p>
        )}
        {mark && (
          <p
            className={`mt-0.5 flex items-center gap-1 text-[13px] leading-5 font-medium ${mark === 'failed' ? 'text-err' : 'text-on-warn-soft'}`}
          >
            <IconAlertTriangle size={14} aria-hidden />
            {mark === 'failed'
              ? 'Refused'
              : 'An agent changed a step a human owns'}
          </p>
        )}
      </div>
      <time
        dateTime={entry.at}
        className="shrink-0 text-[13px] leading-5 text-ink-3 tabular-nums"
      >
        {moment(new Date(entry.at), now, tz)}
      </time>
    </li>
  );
}
