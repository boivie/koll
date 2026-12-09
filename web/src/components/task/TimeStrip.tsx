import { useState } from 'react';
import { useTimeZone } from '../../api/me';
import { useTaskTime, type Task } from '../../api/task';
import { useNow } from '../../now';
import {
  drawnTo,
  kindLabel,
  kindWords,
  lengthWords,
  queueWords,
  spanMs,
  timeKinds,
  totals,
  workShare,
  type Segment,
  type TimeKind,
} from '../../task/strip';
import { moment } from '../../time';
import { Card, Heading } from '../../ui';

// The colours match the marks: work in iris, as what someone is on; the
// world in the quiet ink of a waiting diamond; an ask in a person's clay,
// as most are put to people; a queue in a calm amber, the waiting worth
// fixing; nothing barely there.
const kindCls: Record<TimeKind, string> = {
  work: 'bg-primary',
  ask: 'bg-human',
  world: 'bg-ink-3/45',
  queue: 'bg-warn',
  nothing: 'bg-hairline',
};

// Where the time went: a strip of what the task was doing at each moment,
// read from its history, and under it the share that was work and the time
// ready steps waited for someone. Pointing at a stretch, or tapping it,
// says what it was, which steps, and from when to when. A tap only ever
// selects: on a touch screen it comes with a pointer entering as well.
export function TimeStrip({ task }: { task: Task }) {
  const q = useTaskTime(task.board, task.slug);
  const now = useNow();
  const tz = useTimeZone();
  const [active, setActive] = useState<number>();
  if (!q.data) return null;
  const segs = drawnTo(q.data, now);
  if (segs.length === 0) return null;
  const t = totals(segs);
  const all = timeKinds.reduce((n, k) => n + t[k], 0);
  if (all < 60_000) return null;
  const sel = active !== undefined ? segs[active] : undefined;
  const ended = q.data.ended;
  const when = (iso: string) => moment(new Date(iso), now, tz);

  return (
    <section>
      <Heading>Where the time went</Heading>
      <Card className="px-4 pt-3 pb-3.5">
        <p className="text-sm text-ink-2">
          <span className="font-medium text-ink">{workShare(t)}%</span> work
          <span className="text-ink-3"> · </span>
          <span className={t.queue >= 60_000 ? 'font-medium text-ink' : ''}>
            {queueWords(t.queue)}
          </span>
        </p>
        <div
          className="mt-2.5 flex h-6 items-center gap-px"
          onMouseLeave={() => setActive(undefined)}
        >
          {segs.map((s, i) => (
            <button
              key={s.from}
              type="button"
              aria-label={segmentText(s, when, i === segs.length - 1 && !ended)}
              aria-pressed={active === i}
              onMouseEnter={() => setActive(i)}
              onFocus={() => setActive(i)}
              onClick={() => setActive(i)}
              style={{ flexGrow: spanMs(s), flexBasis: 0 }}
              className="flex h-full min-w-[3px] items-center outline-none first:[&>span]:rounded-l-full last:[&>span]:rounded-r-full focus-visible:[&>span]:ring-2 focus-visible:[&>span]:ring-primary/40"
            >
              <span
                className={`block w-full transition-[height] ${kindCls[s.kind]} ${active === i ? 'h-3.5 rounded-sm' : 'h-2'}`}
              />
            </button>
          ))}
        </div>
        <div className="mt-0.5 flex justify-between text-xs text-ink-3">
          <span>{when(q.data.from)}</span>
          <span>{ended ? when(q.data.to) : 'now'}</span>
        </div>
        <div className="mt-2.5 min-h-10 text-[13px] text-ink-3">
          {sel ? (
            <SegmentLine
              seg={sel}
              when={when}
              live={active === segs.length - 1 && !ended}
            />
          ) : (
            <ul className="flex flex-wrap gap-x-4 gap-y-1">
              {timeKinds
                .filter((k) => t[k] >= 60_000)
                .map((k) => (
                  <li key={k} className="flex items-center gap-1.5">
                    <span className={`size-2 rounded-full ${kindCls[k]}`} />
                    {kindLabel[k]}
                    <span className="text-ink-2">{lengthWords(t[k])}</span>
                  </li>
                ))}
            </ul>
          )}
        </div>
      </Card>
    </section>
  );
}

function segmentText(
  s: Segment,
  when: (iso: string) => string,
  live: boolean
): string {
  const steps = s.steps.map((x) => x.title).join(', ');
  return `${kindWords[s.kind]}${steps ? `: ${steps}` : ''}, ${when(s.from)} to ${live ? 'now' : when(s.to)}, ${lengthWords(spanMs(s))}`;
}

// SegmentLine says what one stretch was: which steps, from when to when.
function SegmentLine({
  seg,
  when,
  live,
}: {
  seg: Segment;
  when: (iso: string) => string;
  live: boolean;
}) {
  return (
    <div>
      <p className="flex items-center gap-1.5 text-ink-2">
        <span className={`size-2 shrink-0 rounded-full ${kindCls[seg.kind]}`} />
        <span className="min-w-0 truncate">
          <span className="font-medium text-ink">{kindWords[seg.kind]}</span>
          {seg.steps.length > 0 &&
            `: ${seg.steps.map((x) => x.title).join(', ')}`}
        </span>
      </p>
      <p className="mt-0.5 pl-3.5">
        {when(seg.from)} – {live ? 'now' : when(seg.to)} ·{' '}
        {lengthWords(spanMs(seg))}
      </p>
    </div>
  );
}
