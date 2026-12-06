import { createFileRoute, Link } from '@tanstack/react-router';
import { IconChevronRight, IconLayoutKanban } from '@tabler/icons-react';
import { $api, type schemas } from '../api/client';
import { useHandle, useMe } from '../api/me';
import { Empty, ErrorNote, Group, Loading, Page, Pill } from '../ui';

export const Route = createFileRoute('/boards')({ component: Boards });

function Boards() {
  const me = useMe();
  const boards = me.data?.boards ?? [];
  const open = boards.filter((b) => !b.archived_at);
  const archived = boards.filter((b) => b.archived_at);

  return (
    <Page title="Boards" count={boards.length}>
      {me.isPending ? (
        <Loading />
      ) : me.error ? (
        <ErrorNote error={me.error} />
      ) : boards.length === 0 ? (
        <Empty
          icon={<IconLayoutKanban size={36} stroke={1.5} />}
          title="You are on no boards yet"
        >
          An admin adds you to the boards you work on.
        </Empty>
      ) : (
        <>
          {open.length > 0 && (
            <Group title="Your boards">
              {open.map((b) => (
                <BoardRow key={b.slug} board={b} />
              ))}
            </Group>
          )}
          {archived.length > 0 && (
            <Group title="Archived">
              {archived.map((b) => (
                <BoardRow key={b.slug} board={b} />
              ))}
            </Group>
          )}
        </>
      )}
    </Page>
  );
}

// A board, with how many tasks are active on it and how many need you.
function BoardRow({ board }: { board: schemas['Board'] }) {
  const handle = useHandle();
  const q = $api.useQuery('get', '/api/v1/boards/{board}/tasks', {
    params: { path: { board: board.slug } },
  });
  const active =
    (q.data?.tasks ?? []).filter((t) => t.state === 'active') ?? [];
  const needsMe = active.filter((t) =>
    t.turn?.needs?.some((n) => n.who === handle)
  ).length;
  const overdue = active.filter((t) => t.overdue).length;

  return (
    <li>
      <Link
        to="/$board"
        params={{ board: board.slug }}
        className="flex items-center gap-3 px-4 py-4 transition-colors hover:bg-sunken/60 active:bg-sunken"
      >
        <div className="min-w-0 flex-1">
          <p className="truncate font-medium">{board.name}</p>
          <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
            {q.data ? (
              <>
                <Pill>{active.length} active</Pill>
                {needsMe > 0 && <Pill tone="primary">{needsMe} need you</Pill>}
                {overdue > 0 && <Pill tone="err">{overdue} overdue</Pill>}
              </>
            ) : (
              <span className="text-xs text-ink-3">/{board.slug}</span>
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
