import { createFileRoute, Link } from '@tanstack/react-router';
import { useState } from 'react';
import {
  IconChevronDown,
  IconChevronRight,
  IconClipboardList,
} from '@tabler/icons-react';
import { $api, errCode, type schemas } from '../api/client';
import { NotFound } from '../components/NotFound';
import { WhoseTurn } from '../components/WhoseTurn';
import { Due, Empty, ErrorNote, Group, Loading, Page, Pill } from '../ui';

export const Route = createFileRoute('/$board/')({ component: Board });

type Task = schemas['BoardTask'];

function Board() {
  const { board } = Route.useParams();
  const q = $api.useQuery('get', '/api/v1/boards/{board}/tasks', {
    params: { path: { board } },
  });

  if (errCode(q.error) === 'not_found') return <NotFound />;
  const tasks = q.data?.tasks ?? [];
  const active = tasks.filter((t) => t.state === 'active');
  const onHold = tasks.filter((t) => t.state === 'on_hold');
  const finished = tasks.filter(
    (t) => t.state === 'done' || t.state === 'abandoned'
  );

  return (
    <Page title={q.data?.name ?? board} count={active.length}>
      {q.isPending ? (
        <Loading />
      ) : q.error ? (
        <ErrorNote error={q.error} />
      ) : tasks.length === 0 ? (
        <Empty
          icon={<IconClipboardList size={36} stroke={1.5} />}
          title="No tasks on this board yet"
        />
      ) : (
        <>
          {active.length > 0 && (
            <Group title="Active" count={active.length}>
              {active.map((t) => (
                <TaskRow key={t.path} task={t} />
              ))}
            </Group>
          )}
          {onHold.length > 0 && (
            <Group title="On hold" count={onHold.length}>
              {onHold.map((t) => (
                <TaskRow key={t.path} task={t} />
              ))}
            </Group>
          )}
          {finished.length > 0 && <Finished tasks={finished} />}
        </>
      )}
    </Page>
  );
}

// Finished tasks are history: folded away until asked for.
function Finished({ tasks }: { tasks: Task[] }) {
  const [open, setOpen] = useState(false);
  if (!open) {
    return (
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="flex w-full items-center gap-1.5 px-1 py-2 text-sm font-medium text-ink-3"
      >
        <IconChevronDown size={16} aria-hidden />
        Show {tasks.length} finished
      </button>
    );
  }
  return (
    <Group title="Finished" count={tasks.length}>
      {tasks.map((t) => (
        <TaskRow key={t.path} task={t} />
      ))}
    </Group>
  );
}

const stateLabel: Record<Task['state'], string> = {
  active: 'Active',
  on_hold: 'On hold',
  done: 'Done',
  abandoned: 'Abandoned',
};

function TaskRow({ task }: { task: Task }) {
  const [board, slug] = task.path.split('/');
  const finished = task.state === 'done' || task.state === 'abandoned';
  return (
    <li>
      <Link
        to="/$board/$task"
        params={{ board, task: slug }}
        className={`relative flex items-center gap-3 px-4 py-3.5 transition-colors hover:bg-sunken/60 active:bg-sunken ${task.overdue ? 'before:absolute before:inset-y-0 before:left-0 before:w-1 before:bg-err' : ''}`}
      >
        <div className="min-w-0 flex-1">
          <div className="flex items-start gap-2">
            <p
              className={`min-w-0 flex-1 font-medium leading-snug ${finished ? 'text-ink-3' : ''}`}
            >
              {task.title}
            </p>
            <Due due={task.due} overdue={task.overdue} />
          </div>
          {task.summary && (
            <p className="mt-0.5 line-clamp-2 text-sm text-ink-2">
              {task.summary}
            </p>
          )}
          <div className="mt-2">
            {task.turn ? (
              <WhoseTurn turn={task.turn} driver={task.driver} />
            ) : (
              <div className="flex flex-wrap gap-1.5">
                <Pill tone={task.state === 'done' ? 'ok' : 'neutral'}>
                  {stateLabel[task.state]}
                </Pill>
                <span className="self-center text-xs text-ink-3">
                  driven by {task.driver}
                </span>
              </div>
            )}
          </div>
        </div>
        <IconChevronRight
          size={18}
          className="shrink-0 text-ink-3"
          aria-hidden
        />
      </Link>
    </li>
  );
}
