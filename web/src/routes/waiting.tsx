import { createFileRoute, Link } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import {
  IconCheck,
  IconDots,
  IconMoodEmpty,
  IconEye,
} from '@tabler/icons-react';
import { $api, errCode, errText, splitPath, type schemas } from '../api/client';
import { useHandle, useTimeZone } from '../api/me';
import { useMember } from '../api/task';
import { useNow } from '../now';
import { ago, moment } from '../time';
import {
  dueFraction,
  lateWords,
  untilWords,
  waitingGroup,
  waitingWhen,
  type TimeGroup,
} from '../task/waits';
import { kindOf, ownerText } from '../task/logic';
import { ItemLink } from '../components/ItemLink';
import { Avatar, Who } from '../components/Avatar';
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

const groups: { group: TimeGroup; title: string }[] = [
  { group: 'late', title: 'Late' },
  { group: 'today', title: 'Today' },
  { group: 'week', title: 'This week' },
  { group: 'later', title: 'Later' },
];

const kindOrder: Item['kind'][] = ['wait', 'ask', 'running'];

// The radar, grouped by when something comes back: what is already late,
// today, within the week, and later. Within a group, wait steps and
// timers first (each with who watches it), then questions put to others,
// then steps others hold; each by its time.
function Waiting() {
  const tz = useTimeZone();
  const now = useNow();
  const q = $api.useQuery('get', '/api/v1/me/waiting');
  const items = q.data?.items ?? [];
  const order = (x: Item, y: Item) =>
    kindOrder.indexOf(x.kind) - kindOrder.indexOf(y.kind) ||
    (waitingWhen(x) ?? '\uffff').localeCompare(waitingWhen(y) ?? '\uffff');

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
          Wait steps and timers, questions to others and work held by others
          show up here.
        </Empty>
      ) : (
        groups.map((g) => {
          const rows = items
            .filter((i) => waitingGroup(i, now, tz) === g.group)
            .sort(order);
          if (rows.length === 0) return null;
          return (
            <Group key={g.group} title={g.title} count={rows.length}>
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

// A line of the radar, drawn as the plan draws the step: a wait step or a
// timer is a diamond (red once late), an ask or held work the shape of
// whose work it is, and only work under way is in its doer's colour. On
// the right, a wait's owner and when it comes back, or how late it is.
// Under the title: whom an ask is for or who holds the step, then the task
// and when it is due. A wait can be ended from its menu, for when the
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
  const owner = kindOf(item.owner ?? '', member(item.owner));
  const [error, setError] = useState<unknown>();

  const timer = item.step_kind === 'timer';
  let what;
  if (item.kind === 'wait') {
    what = timer ? 'Timer' : undefined;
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
                item.kind === 'running' ? (
                  <StepMark state="running" kind={kind} tone={kind} />
                ) : (
                  <StepMark
                    state={
                      item.kind === 'ask'
                        ? 'asked'
                        : item.overdue
                          ? 'late'
                          : item.look_due
                            ? 'ready'
                            : 'waiting'
                    }
                    kind={
                      item.step_kind === 'wait' || item.step_kind === 'timer'
                        ? 'wait'
                        : kind
                    }
                    tone={
                      item.overdue && item.kind === 'wait'
                        ? 'late'
                        : item.look_due
                          ? item.owner === me
                            ? 'mine'
                            : owner
                          : 'quiet'
                    }
                    fill={
                      item.kind === 'wait' && !timer
                        ? dueFraction(item, now)
                        : undefined
                    }
                    clock={item.step_kind === 'timer'}
                  />
                )
              }
              title={item.title}
              meta={
                item.kind === 'wait' ? (
                  <>
                    {!timer && item.owner && (
                      <Avatar
                        who={item.owner}
                        member={member(item.owner)}
                        size={18}
                      />
                    )}
                    <span
                      className={`min-w-0 truncate ${item.overdue ? 'font-medium text-err' : ''}`}
                    >
                      {item.overdue && item.due
                        ? lateWords(item.due, now)
                        : item.look_due
                          ? 'Did it happen?'
                          : item.until &&
                            (timer
                              ? untilWords(item.until, now, tz)
                              : `Look ${moment(new Date(item.until), now, tz)}`)}
                    </span>
                  </>
                ) : (
                  <time dateTime={item.since}>
                    {ago(new Date(item.since), now, tz)}
                  </time>
                )
              }
            >
              <LineSub>
                {what}
                {item.due &&
                  !(item.kind === 'wait' && (item.overdue || timer)) && (
                    <DueNote due={item.due} overdue={item.overdue} />
                  )}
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

// The outside world answered early: look now (the wait step is ready for
// its owner), or say it happened here and now. A timer can only be ended.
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
        // Look now is for a wait still waiting; one whose look has come is
        // already its owner's to answer.
        ...(item.step_kind === 'timer' || item.look_due
          ? []
          : [
              {
                label: 'Look now',
                icon: <IconEye size={18} />,
                onSelect: () => resume.mutate({ params }),
              },
            ]),
        {
          label: item.step_kind === 'timer' ? 'End it now' : 'It happened',
          icon: <IconCheck size={18} />,
          onSelect: () => complete.mutate({ params, body: {} }),
        },
      ]}
      className="mt-1 mr-0.5 flex size-8 items-center justify-center rounded-full text-ink-3 hover:bg-sunken-2 hover:text-ink"
    >
      <IconDots size={18} aria-hidden />
    </Menu>
  );
}
