import { createFileRoute, Link, useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { IconChevronRight, IconUserPlus } from '@tabler/icons-react';
import { $api } from '../api/client';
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

export const Route = createFileRoute('/admin/members/')({ component: Members });

// Every member, humans first, each opening to their boards, sign-in
// links, tokens, sessions and pushes.
function Members() {
  const q = $api.useQuery('get', '/api/v1/admin/members');
  const members = [...(q.data?.members ?? [])].sort(
    (a, b) =>
      Number(!!a.disabled_at) - Number(!!b.disabled_at) ||
      (a.kind === b.kind ? 0 : a.kind === 'human' ? -1 : 1) ||
      a.handle.localeCompare(b.handle)
  );
  return (
    <Page title="Members" count={members.length}>
      <AddMember />
      {q.isPending ? (
        <Loading />
      ) : q.error ? (
        <ErrorNote error={q.error} />
      ) : (
        <ul className="divide-y divide-hairline overflow-hidden rounded-2xl bg-surface shadow-card">
          {members.map((m) => (
            <li key={m.handle}>
              <Link
                to="/admin/members/$handle"
                params={{ handle: m.handle }}
                className="flex items-center gap-3 px-4 py-3 hover:bg-sunken/60"
              >
                <div className="min-w-0 flex-1">
                  <p className="truncate font-medium">{m.display_name}</p>
                  <p className="truncate text-sm text-ink-3">@{m.handle}</p>
                </div>
                <div className="flex shrink-0 gap-1.5">
                  <Pill tone={m.kind === 'agent' ? 'primary' : 'neutral'}>
                    {m.kind}
                  </Pill>
                  {m.is_admin && <Pill tone="ok">admin</Pill>}
                  {m.disabled_at && <Pill tone="err">disabled</Pill>}
                </div>
                <IconChevronRight
                  size={18}
                  className="text-ink-3"
                  aria-hidden
                />
              </Link>
            </li>
          ))}
        </ul>
      )}
    </Page>
  );
}

function AddMember() {
  const [open, setOpen] = useState(false);
  const [handle, setHandle] = useState('');
  const [name, setName] = useState('');
  const [kind, setKind] = useState<'human' | 'agent'>('human');
  const [admin, setAdmin] = useState(false);
  const refetch = useAdminRefetch();
  const navigate = useNavigate();
  const create = $api.useMutation('post', '/api/v1/admin/members', {
    onSuccess: (m) => {
      void refetch();
      void navigate({
        to: '/admin/members/$handle',
        params: { handle: m.handle },
      });
    },
  });
  if (!open) {
    return (
      <div className="mb-4">
        <Button tone="primary" onClick={() => setOpen(true)}>
          <IconUserPlus size={16} aria-hidden />
          Add a member
        </Button>
      </div>
    );
  }
  return (
    <section className="mb-6">
      <Heading>Add a member</Heading>
      <Card className="p-4">
        <form
          className="space-y-3"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate({
              body: {
                handle: handle.trim(),
                display_name: name.trim() || undefined,
                kind,
                is_admin: kind === 'human' && admin,
              },
            });
          }}
        >
          <div className="flex gap-2" role="radiogroup" aria-label="Kind">
            {(['human', 'agent'] as const).map((k) => (
              <Button
                key={k}
                role="radio"
                aria-checked={kind === k}
                tone={kind === k ? 'primary' : 'neutral'}
                onClick={() => setKind(k)}
              >
                {k === 'human' ? 'A person' : 'An agent'}
              </Button>
            ))}
          </div>
          <label className="block">
            <span className="mb-1 block text-sm font-medium">Handle</span>
            <input
              value={handle}
              onChange={(e) => setHandle(e.target.value.toLowerCase())}
              placeholder={kind === 'human' ? 'ada' : 'pm'}
              autoCapitalize="none"
              autoComplete="off"
              spellCheck={false}
              className={inputCls}
            />
            <span className="mt-1 block text-xs text-ink-3">
              Used for @mentions and owners: lowercase letters, digits and
              hyphens.
            </span>
          </label>
          <label className="block">
            <span className="mb-1 block text-sm font-medium">
              Name <span className="font-normal text-ink-3">(optional)</span>
            </span>
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              className={inputCls}
            />
          </label>
          {kind === 'human' && (
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={admin}
                onChange={(e) => setAdmin(e.target.checked)}
                className="size-4"
              />
              Admin: can manage members, boards and webhooks
            </label>
          )}
          <div className="flex gap-2">
            <Button
              type="submit"
              tone="primary"
              disabled={create.isPending || !handle.trim()}
            >
              Add
            </Button>
            <Button tone="ghost" onClick={() => setOpen(false)}>
              Cancel
            </Button>
          </div>
          <ErrorLine error={create.error ?? undefined} />
        </form>
      </Card>
    </section>
  );
}
