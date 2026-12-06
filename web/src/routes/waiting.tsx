import { createFileRoute, Link } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { IconCheck, IconPlayerPlay, IconMoodEmpty } from '@tabler/icons-react';
import { $api, errCode, errText, splitPath, type schemas } from '../api/client';
import { useTimeZone } from '../api/me';
import { useNow } from '../now';
import { ago, moment } from '../time';
import { ItemLink } from '../components/ItemLink';
import { Due, Empty, ErrorNote, Group, Loading, Page, Pill } from '../ui';

export const Route = createFileRoute('/waiting')({ component: Waiting });

type Item = schemas['WaitingItem'];

const groups: { kind: Item['kind']; title: string }[] = [
  { kind: 'wait', title: 'Waiting on the outside' },
  { kind: 'ask', title: 'Asked of others' },
  { kind: 'running', title: 'Being worked on' },
];

function Waiting() {
  const q = $api.useQuery('get', '/api/v1/me/waiting');
  const items = q.data?.items ?? [];

  return (
    <Page
      title="Waiting"
      count={items.length}
      sub="In flight, outside your hands"
    >
      {q.isPending ? (
        <Loading />
      ) : q.error ? (
        <ErrorNote error={q.error} />
      ) : items.length === 0 ? (
        <Empty
          icon={<IconMoodEmpty size={36} stroke={1.5} />}
          title="Nothing in flight"
        >
          Steps waiting on someone outside, questions to others and work held by
          others show up here.
        </Empty>
      ) : (
        groups.map((g) => {
          const rows = items.filter((i) => i.kind === g.kind);
          if (rows.length === 0) return null;
          return (
            <Group key={g.kind} title={g.title} count={rows.length}>
              {rows.map((it) => (
                <WaitingRow key={`${it.kind}:${it.path}`} item={it} />
              ))}
            </Group>
          );
        })
      )}
    </Page>
  );
}

function WaitingRow({ item }: { item: Item }) {
  const tz = useTimeZone();
  const now = useNow();
  const since = ago(new Date(item.since), now, tz);

  let what: string;
  if (item.kind === 'wait') {
    what = item.waiting_on ? `on ${item.waiting_on}` : 'waiting';
  } else if (item.kind === 'ask') {
    what = `asked ${(item.to ?? []).join(', ')}`;
  } else {
    what = `${item.claimed_by} is on it`;
  }

  return (
    <li>
      <ItemLink path={item.path} overdue={item.overdue}>
        <p className="truncate text-xs text-ink-3">{item.task_title}</p>
        <p className="mt-0.5 font-medium leading-snug">{item.title}</p>
        <div className="mt-2 flex flex-wrap items-center gap-1.5">
          <Pill tone={item.kind === 'running' ? 'primary' : 'neutral'}>
            {what}
          </Pill>
          {item.until && (
            <Pill tone={new Date(item.until) <= now ? 'warn' : 'neutral'}>
              check {moment(new Date(item.until), now, tz)}
            </Pill>
          )}
          <Due due={item.due} overdue={item.overdue} />
          <span className="ml-auto text-xs text-ink-3 tabular-nums">
            {since}
          </span>
        </div>
      </ItemLink>
      {item.kind === 'wait' && <WaitActions item={item} />}
    </li>
  );
}

// The outside world answered early: resume the step (it is open again for
// its owner), or mark it done here and now.
function WaitActions({ item }: { item: Item }) {
  const qc = useQueryClient();
  const params = {
    path: splitPath(item.path) as { board: string; task: string; step: string },
  };
  const [error, setError] = useState<unknown>();
  const done = () => {
    setError(undefined);
    // The live stream refetches too, but the person acting should not wait
    // for it to see the row go.
    void qc.invalidateQueries({
      predicate: (q) => String(q.queryKey[1]).startsWith('/api/v1/me/'),
    });
  };
  const resume = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/resume',
    {
      onSuccess: done,
      onError: setError,
    }
  );
  const complete = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/complete',
    {
      onSuccess: done,
      onError: setError,
    }
  );
  const busy = resume.isPending || complete.isPending;

  return (
    <div className="px-4 pb-3.5">
      <div className="flex gap-2">
        <button
          type="button"
          disabled={busy}
          onClick={() => resume.mutate({ params })}
          className="inline-flex h-9 flex-1 items-center justify-center gap-1.5 rounded-xl bg-sunken text-sm font-medium text-ink-2 active:bg-hairline disabled:opacity-50"
        >
          <IconPlayerPlay size={16} aria-hidden />
          Resume
        </button>
        <button
          type="button"
          disabled={busy}
          onClick={() => complete.mutate({ params, body: {} })}
          className="inline-flex h-9 flex-1 items-center justify-center gap-1.5 rounded-xl bg-primary text-sm font-medium text-white active:opacity-90 disabled:opacity-50"
        >
          <IconCheck size={16} aria-hidden />
          Done
        </button>
      </div>
      {error !== undefined &&
        (errCode(error) === 'missing_fields' ? (
          <p className="mt-2 text-sm text-on-warn-soft">
            This step has fields to fill first.{' '}
            <Link
              to="/$board/$task/$step"
              params={params.path}
              className="font-medium underline"
            >
              Open it
            </Link>
          </p>
        ) : (
          <p role="alert" className="mt-2 text-sm text-err">
            {errText(error)}
          </p>
        ))}
    </div>
  );
}
