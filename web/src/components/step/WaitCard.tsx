import type { ReactNode } from 'react';
import { splitPath } from '../../api/client';
import { useHandle, useTimeZone } from '../../api/me';
import { useMember, type Step, type Wait } from '../../api/task';
import { useNow } from '../../now';
import { ownerText } from '../../task/logic';
import {
  dayOf,
  durationWords,
  lateWords,
  tookWords,
  waitPhase,
} from '../../task/waits';
import { moment } from '../../time';
import { Avatar } from '../Avatar';

// looks are a wait step's "not yet"s, oldest first: every wait it had that
// began after its turn (the wait its turn started is not a look), or that
// carries a note.
function looks(step: Step): Wait[] {
  const start = step.started_at ? new Date(step.started_at).getTime() : 0;
  const all = [...step.past_waits, ...(step.wait ? [step.wait] : [])];
  return all.filter(
    (w) =>
      w.flavor === 'wait' &&
      (!!w.note || new Date(w.created_at).getTime() - start > 1000)
  );
}

// What a wait step or a timer is waiting for, on the step itself: who will
// say it happened, when its turn came, its due and its next look, and the
// looks so far with what was seen. A timer has only its times.
export function WaitCard({ step }: { step: Step }) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const member = useMember(splitPath(step.path).board);
  const phase = waitPhase(step, now);
  const timer = step.kind === 'timer';
  const seen = timer ? [] : looks(step);
  const start = step.started_at ? new Date(step.started_at).getTime() : 0;
  const at = (t: string) => moment(new Date(t), now, tz);

  let headline: string;
  switch (phase) {
    case 'before':
      headline = timer
        ? 'Starts when the steps before it are finished'
        : 'Starts waiting when the steps before it are finished';
      break;
    case 'waiting':
      headline = timer ? 'The clock completes it' : 'Waiting';
      break;
    case 'look':
      headline =
        step.owner === me || step.owner === 'human'
          ? 'Your look: did it happen?'
          : `${ownerText(step.owner, me)} to look: did it happen?`;
      break;
    case 'overdue':
      headline = `${lateWords(step.due!, now)}: did it happen?`;
      break;
    case 'asked':
      headline = 'Paused on a question';
      break;
    case 'done':
      headline = tookWords(step.started_at, step.finished_at) ?? 'Done';
      break;
    default:
      headline = 'Dropped';
  }
  const live = phase !== 'done' && phase !== 'dropped';
  const overdue = phase === 'overdue';
  const days =
    step.started_at && step.due && live
      ? dayOf(step.started_at, step.due, now, tz)
      : undefined;

  return (
    <div className="rounded-2xl bg-sunken/70 p-4 text-[15px]">
      <p className={`font-medium ${overdue ? 'text-err' : 'text-ink'}`}>
        {headline}
      </p>
      <dl className="mt-2.5 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-sm">
        {!timer && (
          <Row label="Who looks">
            {step.owner ? (
              <span className="inline-flex items-center gap-1.5">
                <Avatar
                  who={step.owner}
                  member={member(step.owner)}
                  size={18}
                />
                {ownerText(step.owner, me)}
              </span>
            ) : (
              'Nobody yet'
            )}
          </Row>
        )}
        {step.started_at && <Row label="Started">{at(step.started_at)}</Row>}
        {step.due ? (
          <Row label={timer ? 'Ends' : 'Due'}>
            <span className={overdue ? 'font-medium text-err' : ''}>
              {at(step.due)}
            </span>
            {days && <span className="text-ink-3"> · {days}</span>}
          </Row>
        ) : step.within || step.for ? (
          <Row label={timer ? 'Lasts' : 'Due'}>
            {timer
              ? durationWords(step.for)
              : `${durationWords(step.within)} after it starts`}
          </Row>
        ) : null}
        {!timer && live && (
          <Row label="Next look">
            {phase === 'look' || overdue
              ? 'Now'
              : step.wait?.flavor === 'wait' && step.wait.until
                ? at(step.wait.until)
                : step.every
                  ? `Every ${durationWords(step.every)}`
                  : 'At its due'}
          </Row>
        )}
        {!timer && step.every && live && (
          <Row label="Looks">Every {durationWords(step.every)}</Row>
        )}
      </dl>
      {seen.length > 0 && (
        <ol className="mt-3 space-y-2 border-t border-hairline pt-3 text-sm">
          {seen.map((w) => (
            <li key={w.id}>
              <p className="text-ink-3">
                {ownerText(w.created_by, me)}{' '}
                {Math.abs(new Date(w.created_at).getTime() - start) <= 1000
                  ? 'added it'
                  : 'looked'}{' '}
                · {at(w.created_at)}
                {w.until && ` · next look ${at(w.until)}`}
              </p>
              {w.note && <p className="text-ink">{w.note}</p>}
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-ink-3">{label}</dt>
      <dd className="min-w-0 text-ink-2">{children}</dd>
    </>
  );
}
