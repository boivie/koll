import { createFileRoute, Link } from '@tanstack/react-router';
import { IconLayoutKanban } from '@tabler/icons-react';
import { $api, type schemas } from '../api/client';
import { useHandle, useMe } from '../api/me';
import { Empty, ErrorNote, Group, Line, lineCls, Loading, Page } from '../ui';

export const Route = createFileRoute('/boards')({ component: Boards });

function Boards() {
  const me = useMe();
  const boards = me.data?.boards ?? [];
  const open = boards.filter((b) => !b.archived_at);
  const archived = boards.filter((b) => b.archived_at);

  return (
    <Page title="Boards" count={open.length}>
      {me.isPending ? (
        <Loading />
      ) : me.error ? (
        <ErrorNote error={me.error} />
      ) : boards.length === 0 ? (
        <Empty
          icon={<IconLayoutKanban size={32} stroke={1.5} />}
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
            <Group title="Archived" count={archived.length}>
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

// A board's mark: its initial on a small tile, square-cornered so it is
// never taken for a person or a step.
function BoardMark({ name, quiet }: { name: string; quiet?: boolean }) {
  return (
    <span
      aria-hidden
      className={`flex size-[18px] items-center justify-center rounded-[5px] text-[10px] leading-none font-semibold ${quiet ? 'bg-sunken text-ink-3' : 'bg-ink-2 text-surface'}`}
    >
      {[...name.trim()][0]?.toUpperCase() ?? '?'}
    </span>
  );
}

// A board, with how many of its tasks need the member and how many are
// active. Only what needs them is in colour, and what is overdue.
function BoardRow({ board }: { board: schemas['Board'] }) {
  const handle = useHandle();
  const q = $api.useQuery('get', '/api/v1/boards/{board}/tasks', {
    params: { path: { board: board.slug } },
  });
  const active = (q.data?.tasks ?? []).filter((t) => t.state === 'active');
  const needsMe = active.filter((t) =>
    t.turn?.needs?.some((n) => n.who === handle)
  ).length;
  const overdue = active.filter((t) => t.overdue).length;
  const archived = !!board.archived_at;

  return (
    <li>
      <Link to="/$board" params={{ board: board.slug }} className={lineCls}>
        <Line
          mark={<BoardMark name={board.name} quiet={archived} />}
          title={board.name}
          quiet={archived}
          meta={
            q.data && (
              <>
                {needsMe > 0 && (
                  <span className="font-medium text-primary">
                    {needsMe} {needsMe === 1 ? 'needs' : 'need'} you
                  </span>
                )}
                {overdue > 0 && (
                  <span className="font-medium text-err">
                    {overdue} overdue
                  </span>
                )}
                <span>{active.length} active</span>
              </>
            )
          }
        />
      </Link>
    </li>
  );
}
