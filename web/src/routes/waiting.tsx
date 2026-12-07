import { createFileRoute, Link } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import {
  IconCheck,
  IconDots,
  IconMoodEmpty,
  IconPlayerPlay,
} from '@tabler/icons-react';
import { $api, errCode, errText, splitPath, type schemas } from '../api/client';
import { useHandle, useTimeZone } from '../api/me';
import { useMember } from '../api/task';
import { useNow } from '../now';
import { ago, moment } from '../time';
import { kindOf, ownerText } from '../task/logic';
import { ItemLink } from '../components/ItemLink';
import { Who } from '../components/Avatar';
import { StepMark } from '../components/step/StepState';
import {
  DueNote,
  Empty,
  ErrorNote,
  Group,
  Line,
  LineSub,
  Loading,
  Menu,
  Page,
} from '../ui';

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
          icon={<IconMoodEmpty size={32} stroke={1.5} />}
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

// A line of the radar, drawn as the plan draws the step: its shape says
// who does the work, what is in it where it stands, and only work under
// way is in its doer's colour. Under the title: what it waits on, then the
// task and when it is due. A wait can be ended from its menu, for when the
// outside answers early.
function WaitingRow({ item }: { item: Item }) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const { board } = splitPath(item.path);
  const member = useMember(board);
  const who =
    item.kind === 'running' ? (item.claimed_by ?? '') : (item.owner ?? '');
  const kind = kindOf(who, member(who));
  const [error, setError] = useState<unknown>();

  let what;
  if (item.kind === 'wait') {
    what = item.waiting_on ? `On ${item.waiting_on}` : 'Waiting';
  } else if (item.kind === 'ask') {
    what = `Asked ${(item.to ?? []).map((t) => ownerText(t, me)).join(', ')}`;
  } else {
    what = (
      <>
        <Who who={who} board={board} /> is on it
      </>
    );
  }

  return (
    <li>
      <div className="flex items-start">
        <div className="min-w-0 flex-1">
          <ItemLink path={item.path}>
            <Line
              mark={
                <StepMark
                  state={
                    item.kind === 'wait'
                      ? 'paused'
                      : item.kind === 'ask'
                        ? 'asked'
                        : 'running'
                  }
                  kind={kind}
                  tone={item.kind === 'running' ? kind : 'quiet'}
                />
              }
              title={item.title}
              meta={
                <time dateTime={item.since}>
                  {ago(new Date(item.since), now, tz)}
                </time>
              }
            >
              <LineSub>
                {what}
                {item.until && `Opens ${moment(new Date(item.until), now, tz)}`}
                {item.due && <DueNote due={item.due} overdue={item.overdue} />}
                {item.task_title}
              </LineSub>
            </Line>
          </ItemLink>
        </div>
        {item.kind === 'wait' && <WaitMenu item={item} onError={setError} />}
      </div>
      {error !== undefined && (
        <div className="pr-2.5 pb-2 pl-[38px] text-sm">
          {errCode(error) === 'missing_fields' ? (
            <p className="text-on-warn-soft">
              This step has fields to fill first.{' '}
              <Link
                to="/$board/$task/$step"
                params={splitPath(item.path) as StepParams}
                className="font-medium underline"
              >
                Open it
              </Link>
            </p>
          ) : (
            <p role="alert" className="text-err">
              {errText(error)}
            </p>
          )}
        </div>
      )}
    </li>
  );
}

type StepParams = { board: string; task: string; step: string };

// The outside world answered early: resume the step (it is open again for
// its owner), or mark it done here and now.
function WaitMenu({
  item,
  onError,
}: {
  item: Item;
  onError: (e: unknown) => void;
}) {
  const qc = useQueryClient();
  const params = { path: splitPath(item.path) as StepParams };
  const done = () => {
    onError(undefined);
    // The live stream refetches too, but the person acting should not wait
    // for it to see the line go.
    void qc.invalidateQueries({
      predicate: (q) => String(q.queryKey[1]).startsWith('/api/v1/me/'),
    });
  };
  const resume = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/resume',
    { onSuccess: done, onError }
  );
  const complete = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/complete',
    { onSuccess: done, onError }
  );
  return (
    <Menu
      label={`End the wait on ${item.title}`}
      items={[
        {
          label: 'Resume: open it again',
          icon: <IconPlayerPlay size={18} />,
          onSelect: () => resume.mutate({ params }),
        },
        {
          label: 'Mark it done',
          icon: <IconCheck size={18} />,
          onSelect: () => complete.mutate({ params, body: {} }),
        },
      ]}
      className="mt-1 mr-0.5 flex size-8 items-center justify-center rounded-lg text-ink-3 hover:bg-sunken hover:text-ink"
    >
      <IconDots size={18} aria-hidden />
    </Menu>
  );
}
