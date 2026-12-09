import { createFileRoute, Link } from '@tanstack/react-router';
import { useState } from 'react';
import { IconArrowLeft, IconKey, IconLink } from '@tabler/icons-react';
import { $api, type schemas } from '../api/client';
import { useMe, useTimeZone } from '../api/me';
import { useAdminRefetch } from '../admin/refetch';
import { NotFound } from '../components/NotFound';
import { useNow } from '../now';
import { NtfySettings } from '../settings/Ntfy';
import { ago, moment } from '../time';
import {
  Button,
  Card,
  ConfirmButton,
  CopyField,
  ErrorLine,
  ErrorNote,
  Heading,
  inputCls,
  Loading,
  Page,
  Pill,
  Row,
  ShownOnce,
} from '../ui';

export const Route = createFileRoute('/admin/members/$handle')({
  component: MemberPage,
});

type Member = schemas['Member'];

// One member, as an admin manages them: admin rights and disabling, the
// boards they are on, and how they get in (sign-in links for people, API
// tokens for agents and CLI users, browser sessions) and hear about their
// turn (ntfy, for people).
function MemberPage() {
  const { handle } = Route.useParams();
  const q = $api.useQuery('get', '/api/v1/admin/members');
  const m = q.data?.members?.find((x) => x.handle === handle);
  if (q.isPending) return <Loading />;
  if (q.error)
    return (
      <Page title={handle}>
        <ErrorNote error={q.error} />
      </Page>
    );
  if (!m) return <NotFound />;
  const human = m.kind === 'human';
  return (
    <Page title={m.display_name} sub={`@${m.handle} · ${m.kind}`}>
      <Link
        to="/admin/members"
        className="-mt-3 mb-4 inline-flex items-center gap-1 text-sm font-medium text-ink-3 hover:text-ink"
      >
        <IconArrowLeft size={16} aria-hidden /> Members
      </Link>
      <Account m={m} />
      <Boards m={m} />
      {human && <SignInLinks m={m} />}
      <Tokens m={m} />
      {human && <Sessions m={m} />}
      {human && (
        <section className="mb-6">
          <Heading>Push notifications</Heading>
          <NtfySettings handle={m.handle} />
        </section>
      )}
    </Page>
  );
}

function Account({ m }: { m: Member }) {
  const me = useMe().data;
  const refetch = useAdminRefetch();
  const update = $api.useMutation('patch', '/api/v1/admin/members/{handle}', {
    onSuccess: () => void refetch(),
  });
  const self = me?.member.handle === m.handle;
  const params = { path: { handle: m.handle } };
  return (
    <section className="mb-6">
      <Heading>Account</Heading>
      <ul className="divide-y divide-hairline overflow-hidden rounded-2xl bg-surface shadow-card">
        {m.kind === 'human' && (
          <Row
            title={m.is_admin ? 'Admin' : 'Not an admin'}
            sub={
              self
                ? 'You cannot remove your own admin rights.'
                : 'Admins manage members, boards and webhooks.'
            }
            right={
              !self && (
                <Button
                  disabled={update.isPending}
                  onClick={() =>
                    update.mutate({ params, body: { is_admin: !m.is_admin } })
                  }
                >
                  {m.is_admin ? 'Remove admin' : 'Make admin'}
                </Button>
              )
            }
          />
        )}
        <Row
          title={m.disabled_at ? <Pill tone="err">Disabled</Pill> : 'Enabled'}
          sub={
            self
              ? 'You cannot disable yourself.'
              : m.disabled_at
                ? 'Their sessions and tokens do not work.'
                : 'Disabling stops their sessions and tokens at once.'
          }
          right={
            !self &&
            (m.disabled_at ? (
              <Button
                disabled={update.isPending}
                onClick={() =>
                  update.mutate({ params, body: { disabled: false } })
                }
              >
                Enable
              </Button>
            ) : (
              <ConfirmButton
                confirm="Disable"
                disabled={update.isPending}
                onConfirm={() =>
                  update.mutate({ params, body: { disabled: true } })
                }
              >
                Disable
              </ConfirmButton>
            ))
          }
        />
      </ul>
      <ErrorLine error={update.error ?? undefined} />
    </section>
  );
}

// The boards the member is on, each switched on or off here.
function Boards({ m }: { m: Member }) {
  const q = $api.useQuery('get', '/api/v1/admin/boards');
  const refetch = useAdminRefetch();
  const add = $api.useMutation(
    'put',
    '/api/v1/admin/boards/{board}/members/{handle}',
    {
      onSuccess: () => void refetch(),
    }
  );
  const remove = $api.useMutation(
    'delete',
    '/api/v1/admin/boards/{board}/members/{handle}',
    { onSuccess: () => void refetch() }
  );
  const busy = add.isPending || remove.isPending;
  const boards = q.data?.boards ?? [];
  return (
    <section className="mb-6">
      <Heading>Boards</Heading>
      {q.isPending ? (
        <Loading rows={1} />
      ) : q.error ? (
        <ErrorNote error={q.error} />
      ) : boards.length === 0 ? (
        <Card className="p-4 text-sm text-ink-3">
          No boards yet.{' '}
          <Link to="/admin/boards" className="text-primary underline">
            Create one
          </Link>
        </Card>
      ) : (
        <ul className="divide-y divide-hairline overflow-hidden rounded-2xl bg-surface shadow-card">
          {boards.map((b) => {
            const on = (b.members ?? []).some((x) => x.handle === m.handle);
            const params = { path: { board: b.slug, handle: m.handle } };
            return (
              <li key={b.slug}>
                <label className="flex items-center gap-3 px-4 py-3">
                  <input
                    type="checkbox"
                    checked={on}
                    disabled={busy}
                    onChange={() =>
                      on ? remove.mutate({ params }) : add.mutate({ params })
                    }
                    className="size-5"
                  />
                  <span className="min-w-0 flex-1 truncate">
                    {b.name}{' '}
                    <span className="text-sm text-ink-3">/{b.slug}</span>
                  </span>
                  {b.archived_at && <Pill>archived</Pill>}
                </label>
              </li>
            );
          })}
        </ul>
      )}
      <ErrorLine error={add.error ?? remove.error ?? undefined} />
    </section>
  );
}

function SignInLinks({ m }: { m: Member }) {
  const tz = useTimeZone();
  const now = useNow();
  const q = $api.useQuery('get', '/api/v1/admin/sign-in-links');
  const refetch = useAdminRefetch();
  const [url, setUrl] = useState<{ url: string; expires: string }>();
  const create = $api.useMutation(
    'post',
    '/api/v1/admin/members/{handle}/sign-in-links',
    {
      onSuccess: (l) => {
        setUrl({ url: l.url ?? '', expires: l.expires_at });
        void refetch();
      },
    }
  );
  const links = (q.data?.links ?? []).filter(
    (l) => l.member === m.handle && !l.used_at && new Date(l.expires_at) > now
  );
  return (
    <section className="mb-6">
      <Heading>Sign-in links</Heading>
      <Card className="p-4">
        {url ? (
          <div>
            <p className="mb-2 text-sm text-ink-2">
              Send this link to {m.display_name}. It signs in once, on the
              device it is opened on, until{' '}
              {moment(new Date(url.expires), now, tz)}. It is shown only now.
            </p>
            <CopyField value={url.url} label="Sign-in link" />
            <p className="mt-2 text-xs text-ink-3">
              Safe to paste in a chat app: opening the link only shows a page
              with a Sign in button, so a link preview does not use it up.
            </p>
            <Button
              tone="ghost"
              className="mt-2"
              onClick={() => setUrl(undefined)}
            >
              Done
            </Button>
          </div>
        ) : (
          <Button
            tone="primary"
            disabled={create.isPending || !!m.disabled_at}
            onClick={() =>
              create.mutate({ params: { path: { handle: m.handle } } })
            }
          >
            <IconLink size={16} aria-hidden />
            New sign-in link
          </Button>
        )}
        <ErrorLine error={create.error ?? undefined} />
        {links.length > 0 && (
          <p className="mt-3 text-sm text-ink-3">
            {links.length === 1 ? 'One link' : `${links.length} links`} not yet
            used, the newest until{' '}
            {moment(
              new Date(
                Math.max(...links.map((l) => new Date(l.expires_at).getTime()))
              ),
              now,
              tz
            )}
            .
          </p>
        )}
      </Card>
    </section>
  );
}

type TokenKind = schemas['APIToken']['kind'];

// The kinds of API token: a full one acts as its member anywhere; a
// session-only one writes only to tasks its member has a live session on
// (koll session start), for an agent run once per task.
const tokenKinds: { kind: TokenKind; label: string; about: string }[] = [
  { kind: 'full', label: 'Full', about: 'Acts as them on every task.' },
  {
    kind: 'session',
    label: 'Session-only',
    about: 'Writes only to a task it has a live session on.',
  },
];

const kindLabel = (k: TokenKind) =>
  tokenKinds.find((x) => x.kind === k)?.label ?? k;

function Tokens({ m }: { m: Member }) {
  const tz = useTimeZone();
  const now = useNow();
  const q = $api.useQuery('get', '/api/v1/admin/tokens');
  const refetch = useAdminRefetch();
  const [label, setLabel] = useState('');
  const [kind, setKind] = useState<TokenKind>('full');
  const [secret, setSecret] = useState<string>();
  const create = $api.useMutation(
    'post',
    '/api/v1/admin/members/{handle}/tokens',
    {
      onSuccess: (t) => {
        setSecret(t.token);
        setLabel('');
        void refetch();
      },
    }
  );
  const revoke = $api.useMutation('post', '/api/v1/admin/tokens/{id}/revoke', {
    onSuccess: () => void refetch(),
  });
  const tokens = (q.data?.tokens ?? []).filter(
    (t) => t.member === m.handle && !t.revoked_at
  );
  return (
    <section className="mb-6">
      <Heading>API tokens</Heading>
      {secret && (
        <div className="mb-3">
          <ShownOnce
            title={`API token for @${m.handle}`}
            value={secret}
            onDone={() => setSecret(undefined)}
          >
            Give it to the agent or CLI as KOLL_TOKEN.
          </ShownOnce>
        </div>
      )}
      <Card className="p-4">
        <form
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate({
              params: { path: { handle: m.handle } },
              body: { label: label.trim() || undefined, kind },
            });
          }}
        >
          <input
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            placeholder="What it is for (optional)"
            aria-label="Token label"
            className={`${inputCls} min-w-0 flex-1`}
          />
          <Button
            type="submit"
            tone="primary"
            className="h-auto shrink-0"
            disabled={create.isPending || !!m.disabled_at}
          >
            <IconKey size={16} aria-hidden />
            Issue
          </Button>
        </form>
        <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1">
          <div
            role="radiogroup"
            aria-label="Kind of token"
            className="flex rounded-lg bg-sunken p-0.5"
          >
            {tokenKinds.map((k) => (
              <button
                key={k.kind}
                type="button"
                role="radio"
                aria-checked={kind === k.kind}
                onClick={() => setKind(k.kind)}
                className={`rounded-md px-2.5 py-1 text-sm font-medium ${kind === k.kind ? 'bg-surface text-ink shadow-card' : 'text-ink-3 hover:text-ink'}`}
              >
                {k.label}
              </button>
            ))}
          </div>
          <p className="text-sm text-ink-3">
            {tokenKinds.find((k) => k.kind === kind)?.about}
          </p>
        </div>
        <ErrorLine error={create.error ?? undefined} />
      </Card>
      {tokens.length > 0 && (
        <ul className="mt-3 divide-y divide-hairline overflow-hidden rounded-2xl bg-surface shadow-card">
          {tokens.map((t) => (
            <Row
              key={t.id}
              title={t.label || `Token ${t.id}`}
              sub={`${kindLabel(t.kind)} · made ${ago(new Date(t.created_at), now, tz)} · ${
                t.last_used_at
                  ? `used ${ago(new Date(t.last_used_at), now, tz)}`
                  : 'never used'
              }`}
              right={
                <ConfirmButton
                  confirm="Revoke"
                  disabled={revoke.isPending}
                  onConfirm={() =>
                    revoke.mutate({ params: { path: { id: t.id } } })
                  }
                >
                  Revoke
                </ConfirmButton>
              }
            />
          ))}
        </ul>
      )}
      <ErrorLine error={revoke.error ?? undefined} />
    </section>
  );
}

function Sessions({ m }: { m: Member }) {
  const tz = useTimeZone();
  const now = useNow();
  const q = $api.useQuery('get', '/api/v1/admin/sessions');
  const refetch = useAdminRefetch();
  const revoke = $api.useMutation(
    'post',
    '/api/v1/admin/sessions/{id}/revoke',
    {
      onSuccess: () => void refetch(),
    }
  );
  const sessions = (q.data?.sessions ?? []).filter(
    (s) => s.member === m.handle && !s.revoked_at
  );
  return (
    <section className="mb-6">
      <Heading>Signed-in browsers</Heading>
      {sessions.length === 0 ? (
        <Card className="p-4 text-sm text-ink-3">Not signed in anywhere.</Card>
      ) : (
        <ul className="divide-y divide-hairline overflow-hidden rounded-2xl bg-surface shadow-card">
          {sessions.map((s) => (
            <Row
              key={s.id}
              title={`Signed in ${moment(new Date(s.created_at), now, tz)}`}
              sub={`last seen ${ago(new Date(s.last_seen_at), now, tz)}`}
              right={
                <ConfirmButton
                  confirm="Sign out"
                  disabled={revoke.isPending}
                  onConfirm={() =>
                    revoke.mutate({ params: { path: { id: s.id } } })
                  }
                >
                  Sign out
                </ConfirmButton>
              }
            />
          ))}
        </ul>
      )}
      <ErrorLine error={revoke.error ?? undefined} />
    </section>
  );
}
