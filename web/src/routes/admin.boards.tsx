import { createFileRoute, Link } from '@tanstack/react-router';
import { useState } from 'react';
import { IconPlus, IconX } from '@tabler/icons-react';
import { $api, type schemas } from '../api/client';
import { useAdminRefetch } from '../admin/refetch';
import {
  Button,
  Card,
  ErrorLine,
  ErrorNote,
  Heading,
  inputCls,
  Loading,
  Page,
  Pill,
} from '../ui';

export const Route = createFileRoute('/admin/boards')({ component: Boards });

type Board = schemas['Board'];
type Member = schemas['Member'];

// Every board with its members: create, archive, and put members on and
// off a board.
function Boards() {
  const q = $api.useQuery('get', '/api/v1/admin/boards');
  const members = $api.useQuery('get', '/api/v1/admin/members');
  const boards = [...(q.data?.boards ?? [])].sort(
    (a, b) =>
      Number(!!a.archived_at) - Number(!!b.archived_at) ||
      a.name.localeCompare(b.name)
  );
  return (
    <Page title="Boards" count={boards.length}>
      <CreateBoard />
      {q.isPending ? (
        <Loading />
      ) : q.error ? (
        <ErrorNote error={q.error} />
      ) : (
        boards.map((b) => (
          <BoardCard
            key={b.slug}
            board={b}
            everyone={(members.data?.members ?? []).filter(
              (m) => !m.disabled_at
            )}
          />
        ))
      )}
    </Page>
  );
}

function CreateBoard() {
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const refetch = useAdminRefetch();
  const create = $api.useMutation('post', '/api/v1/admin/boards', {
    onSuccess: () => {
      setName('');
      setSlug('');
      void refetch();
    },
  });
  return (
    <section className="mb-6">
      <Heading>New board</Heading>
      <Card className="p-4">
        <form
          className="space-y-3"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate({
              body: { name: name.trim(), slug: slug.trim() || undefined },
            });
          }}
        >
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Name, such as House"
            aria-label="Board name"
            className={inputCls}
          />
          <input
            value={slug}
            onChange={(e) => setSlug(e.target.value.toLowerCase())}
            placeholder="Slug in URLs (optional, made from the name)"
            aria-label="Board slug"
            autoCapitalize="none"
            spellCheck={false}
            className={inputCls}
          />
          <Button
            type="submit"
            tone="primary"
            disabled={create.isPending || !name.trim()}
          >
            <IconPlus size={16} aria-hidden />
            Create
          </Button>
          <ErrorLine error={create.error ?? undefined} />
        </form>
      </Card>
    </section>
  );
}

function BoardCard({ board, everyone }: { board: Board; everyone: Member[] }) {
  const refetch = useAdminRefetch();
  const done = { onSuccess: () => void refetch() };
  const archive = $api.useMutation(
    'patch',
    '/api/v1/admin/boards/{board}',
    done
  );
  const add = $api.useMutation(
    'put',
    '/api/v1/admin/boards/{board}/members/{handle}',
    done
  );
  const remove = $api.useMutation(
    'delete',
    '/api/v1/admin/boards/{board}/members/{handle}',
    done
  );
  const on = board.members ?? [];
  const off = everyone.filter((m) => !on.some((o) => o.handle === m.handle));
  const busy = archive.isPending || add.isPending || remove.isPending;
  const at = (handle: string) => ({ path: { board: board.slug, handle } });
  return (
    <section className="mb-4">
      <Card className="p-4">
        <div className="flex items-start gap-3">
          <div className="min-w-0 flex-1">
            <p className="truncate font-medium">
              {board.name} {board.archived_at && <Pill>archived</Pill>}
            </p>
            <p className="text-sm text-ink-3">/{board.slug}</p>
          </div>
          <Button
            disabled={busy}
            onClick={() =>
              archive.mutate({
                params: { path: { board: board.slug } },
                body: { archived: !board.archived_at },
              })
            }
          >
            {board.archived_at ? 'Bring back' : 'Archive'}
          </Button>
        </div>
        <div className="mt-3 flex flex-wrap gap-1.5">
          {on.length === 0 && (
            <span className="text-sm text-ink-3">No members yet.</span>
          )}
          {on.map((m) => (
            <span
              key={m.handle}
              className="inline-flex items-center gap-1 rounded-full bg-sunken py-0.5 pr-1 pl-2.5 text-sm"
            >
              <Link
                to="/admin/members/$handle"
                params={{ handle: m.handle }}
                className="hover:underline"
              >
                @{m.handle}
              </Link>
              {m.kind === 'agent' && (
                <span className="text-xs text-ink-3">agent</span>
              )}
              <button
                type="button"
                disabled={busy}
                aria-label={`Take @${m.handle} off ${board.name}`}
                title={`Take @${m.handle} off ${board.name}`}
                onClick={() => remove.mutate({ params: at(m.handle) })}
                className="rounded-full p-1 text-ink-3 hover:bg-hairline hover:text-ink"
              >
                <IconX size={14} aria-hidden />
              </button>
            </span>
          ))}
        </div>
        {off.length > 0 && (
          <select
            value=""
            disabled={busy}
            aria-label={`Add a member to ${board.name}`}
            onChange={(e) =>
              e.target.value && add.mutate({ params: at(e.target.value) })
            }
            className={`${inputCls} mt-3`}
          >
            <option value="">Add a member…</option>
            {off.map((m) => (
              <option key={m.handle} value={m.handle}>
                {m.display_name} (@{m.handle}
                {m.kind === 'agent' ? ', agent' : ''})
              </option>
            ))}
          </select>
        )}
        <ErrorLine
          error={archive.error ?? add.error ?? remove.error ?? undefined}
        />
      </Card>
    </section>
  );
}
