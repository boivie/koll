import { createFileRoute } from '@tanstack/react-router';
import { useState } from 'react';
import { IconChevronRight, IconClipboardList } from '@tabler/icons-react';
import { $api, errCode, type schemas } from '../api/client';
import { useHandle, useTimeZone } from '../api/me';
import { PresenceProvider } from '../components/PresenceProvider';
import type { MemberRef } from '../api/task';
import { useNow } from '../now';
import { dueText, shortDate } from '../time';
import { taskTurn, turnHint } from '../task/logic';
import { NotFound } from '../components/NotFound';
import { Avatar, Avatars } from '../components/Avatar';
import { ItemLink } from '../components/ItemLink';
import { TaskMark } from '../components/step/StepState';
import { BoardMark, BoardWash } from '../components/BoardMark';
import { boardHue } from '../boards';
import {
  Count,
  Empty,
  ErrorNote,
  Group,
  Heading,
  Line,
  Lines,
  Loading,
  Page,
} from '../ui';

export const Route = createFileRoute('/$board/')({ component: Board });

type Task = schemas['BoardTask'];
type Lookup = (handle: string) => MemberRef | undefined;

function Board() {
  const { board } = Route.useParams();
  const q = $api.useQuery('get', '/api/v1/boards/{board}/tasks', {
    params: { path: { board } },
  });

  if (errCode(q.error) === 'not_found') return <NotFound />;
  const tasks = q.data?.tasks ?? [];
  const members = q.data?.members ?? [];
  const member: Lookup = (h) => members.find((m) => m.handle === h);
  const active = tasks.filter((t) => t.state === 'active');
  const onHold = tasks.filter((t) => t.state === 'on_hold');
  const finished = tasks.filter(
    (t) => t.state === 'done' || t.state === 'abandoned'
  );

  return (
    <PresenceProvider board={board}>
      <Page
        title={q.data?.name ?? board}
        mark={<BoardMark slug={board} name={q.data?.name} size={28} />}
        above={<BoardWash hue={boardHue(board)} />}
        count={active.length}
        right={
          members.length > 0 && (
            <span
              title={members.map((m) => m.display_name || m.handle).join(', ')}
            >
              <Avatars
                who={members.map((m) => m.handle)}
                member={member}
                size={22}
                max={5}
                on="canvas"
              />
            </span>
          )
        }
      >
        {q.isPending ? (
          <Loading />
        ) : q.error ? (
          <ErrorNote error={q.error} />
        ) : tasks.length === 0 ? (
          <Empty
            icon={<IconClipboardList size={32} stroke={1.5} />}
            title="No tasks on this board yet"
          />
        ) : (
          <>
            {active.length > 0 && (
              <Group title="Active" count={active.length}>
                {active.map((t) => (
                  <TaskRow key={t.path} task={t} member={member} />
                ))}
              </Group>
            )}
            {onHold.length > 0 && (
              <Group title="On hold" count={onHold.length}>
                {onHold.map((t) => (
                  <TaskRow key={t.path} task={t} member={member} />
                ))}
              </Group>
            )}
            {finished.length > 0 && (
              <Finished tasks={finished} member={member} />
            )}
          </>
        )}
      </Page>
    </PresenceProvider>
  );
}

// Finished tasks are history: folded away under their heading until asked
// for, as the plan folds its finished steps.
function Finished({ tasks, member }: { tasks: Task[]; member: Lookup }) {
  const [open, setOpen] = useState(false);
  return (
    <section>
      <Heading>
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="-mx-2.5 flex h-8 items-center gap-1.5 rounded-full px-2.5 transition-colors hover:bg-sunken"
        >
          <IconChevronRight
            size={14}
            stroke={2.25}
            className={`text-ink-3 transition-transform ${open ? 'rotate-90' : ''}`}
            aria-hidden
          />
          Finished
          <Count n={tasks.length} />
        </button>
      </Heading>
      {open && (
        <Lines>
          {tasks.map((t) => (
            <TaskRow key={t.path} task={t} member={member} />
          ))}
        </Lines>
      )}
    </section>
  );
}

// A task on the board, as one of the plan's steps one level up: its mark
// says how far its plan has come, its summary is the line under it, and
// the right side says when it is due and whose turn it is. The pointer
// gets the turn in full.
function TaskRow({ task, member }: { task: Task; member: Lookup }) {
  const me = useHandle();
  const finished = task.state === 'done' || task.state === 'abandoned';
  return (
    <li title={task.turn ? turnHint(task.turn, task.driver, me) : undefined}>
      <ItemLink path={task.path}>
        <Line
          mark={
            <TaskMark
              state={task.state}
              done={task.progress.done}
              total={task.progress.total}
            />
          }
          title={
            <span
              className={
                task.state === 'abandoned'
                  ? 'line-through decoration-ink-3/50'
                  : ''
              }
            >
              {task.title}
            </span>
          }
          quiet={finished}
          meta={
            // Each line's avatars say who is online on that task, not on
            // the board: an agent in a session on another task is not.
            <PresenceProvider
              board={task.path.split('/')[0]}
              task={task.path.split('/')[1]}
            >
              <TaskMeta task={task} member={member} />
            </PresenceProvider>
          }
        >
          {task.summary && !finished && (
            <span className="mt-0.5 block truncate text-[13px] leading-5 text-ink-3">
              {task.summary}
            </span>
          )}
        </Line>
      </ItemLink>
    </li>
  );
}

// The right side of a task's line: when it is due, then whose turn it is.
// Only the member's own turn is in colour, and an overdue date; a task
// nothing moves on is back with its driver, said in the amber of a
// warning.
function TaskMeta({ task, member }: { task: Task; member: Lookup }) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const finished = task.state === 'done' || task.state === 'abandoned';
  if (finished) {
    return <span>{shortDate(new Date(task.updated_at), now, tz)}</span>;
  }
  const due = task.due && (
    <span className={task.overdue ? 'font-medium text-err' : ''}>
      {task.overdue
        ? 'Overdue'
        : dueText(new Date(task.due), false, now, tz).replace(/^due /, '')}
    </span>
  );
  if (!task.turn) {
    return (
      <>
        {due}
        <Avatar who={task.driver} member={member(task.driver)} size={20} />
      </>
    );
  }
  const t = taskTurn(task.turn, task.driver, me);
  let who;
  if (t.mine) {
    who = (
      <span className="font-medium text-primary">
        {t.mine === 'running' ? 'You’re on it' : 'Your turn'}
      </span>
    );
  } else if (t.with.length > 0) {
    who = <Avatars who={t.with} member={member} />;
  } else if (t.unattended) {
    who = (
      <>
        <span className="text-on-warn-soft">Unattended</span>
        <Avatar who={t.unattended} member={member(t.unattended)} size={20} />
      </>
    );
  } else if (t.waiting > 0) {
    who = <span>Waiting</span>;
  }
  return (
    <>
      {due}
      {who}
    </>
  );
}
