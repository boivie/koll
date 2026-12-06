import { useQueryClient } from '@tanstack/react-query';
import { useId, useState } from 'react';
import { IconBell, IconRefresh, IconTrash } from '@tabler/icons-react';
import { $api, type schemas } from '../api/client';
import { Button, Card, ErrorLine, ErrorNote, inputCls, Loading } from '../ui';
import { NTFY_SH, randomTopic, splitTopicURL, topicURL } from './topic';

type Target = schemas['NtfyTarget'];

const isNtfyQuery = (key: readonly unknown[]) =>
  typeof key[1] === 'string' && key[1].endsWith('/ntfy');

// useTarget reads and changes the caller's own target, or a member's as an
// admin when handle is given.
function useTarget(handle?: string) {
  const qc = useQueryClient();
  const refetch = () =>
    qc.invalidateQueries({ predicate: (q) => isNtfyQuery(q.queryKey) });
  const path = { params: { path: { handle: handle ?? '' } } };
  const mine = $api.useQuery(
    'get',
    '/api/v1/me/ntfy',
    {},
    { enabled: !handle }
  );
  const theirs = $api.useQuery(
    'get',
    '/api/v1/admin/members/{handle}/ntfy',
    path,
    { enabled: !!handle }
  );
  const putMine = $api.useMutation('put', '/api/v1/me/ntfy', {
    onSuccess: refetch,
  });
  const putTheirs = $api.useMutation(
    'put',
    '/api/v1/admin/members/{handle}/ntfy',
    {
      onSuccess: refetch,
    }
  );
  const delMine = $api.useMutation('delete', '/api/v1/me/ntfy', {
    onSuccess: refetch,
  });
  const delTheirs = $api.useMutation(
    'delete',
    '/api/v1/admin/members/{handle}/ntfy',
    {
      onSuccess: refetch,
    }
  );
  const q = handle ? theirs : mine;
  const put = handle ? putTheirs : putMine;
  const del = handle ? delTheirs : delMine;
  return {
    q,
    saving: put.isPending || del.isPending,
    error: put.error ?? del.error ?? undefined,
    save: (url: string, token: string, done: () => void) =>
      handle
        ? putTheirs.mutate(
            { ...path, body: { url, token } },
            { onSuccess: done }
          )
        : putMine.mutate({ body: { url, token } }, { onSuccess: done }),
    remove: () => (handle ? delTheirs.mutate(path) : delMine.mutate({})),
  };
}

// Where push notifications go: an ntfy topic, set up here with a long
// random topic proposed on ntfy.sh, and checked with a test push (for
// one's own target; the test needs the member's own session).
export function NtfySettings({ handle }: { handle?: string }) {
  const t = useTarget(handle);
  const [editing, setEditing] = useState(false);
  if (t.q.isPending) return <Loading rows={1} />;
  if (t.q.error) return <ErrorNote error={t.q.error} />;
  const target = t.q.data;
  if (editing || !target.url) {
    return (
      <Card className="p-4">
        <NtfyForm
          own={!handle}
          target={target}
          saving={t.saving}
          error={t.error}
          onSave={(url, token) => t.save(url, token, () => setEditing(false))}
          onCancel={target.url ? () => setEditing(false) : undefined}
        />
      </Card>
    );
  }
  const { server, topic } = splitTopicURL(target.url);
  return (
    <Card className="p-4">
      <p className="text-sm text-ink-3">Pushes go to the topic</p>
      <p className="mt-0.5 font-mono text-sm break-all">{topic}</p>
      <p className="mt-1 text-sm text-ink-3">
        on {server}
        {target.has_token && ' · with an access token'}
      </p>
      {!handle && <TestPush />}
      <div className="mt-3 flex flex-wrap gap-2">
        <Button onClick={() => setEditing(true)}>Change</Button>
        <Button tone="danger" disabled={t.saving} onClick={t.remove}>
          <IconTrash size={16} aria-hidden />
          Stop pushes
        </Button>
      </div>
      <ErrorLine error={t.error} />
    </Card>
  );
}

function TestPush() {
  const test = $api.useMutation('post', '/api/v1/me/ntfy/test');
  return (
    <div className="mt-3">
      <Button
        tone="primary"
        disabled={test.isPending}
        onClick={() => test.mutate({})}
      >
        <IconBell size={16} aria-hidden />
        {test.isPending ? 'Sending…' : 'Send a test push'}
      </Button>
      {test.data &&
        (test.data.delivered ? (
          <p className="mt-2 text-sm text-on-ok-soft">
            Sent. It should be on your phone now; if it is not, check the topic
            in the ntfy app.
          </p>
        ) : (
          <p role="alert" className="mt-2 text-sm text-err">
            Not delivered: {test.data.error}
          </p>
        ))}
      <ErrorLine error={test.error ?? undefined} />
    </div>
  );
}

function NtfyForm({
  own,
  target,
  saving,
  error,
  onSave,
  onCancel,
}: {
  own: boolean;
  target: Target;
  saving: boolean;
  error: unknown;
  onSave: (url: string, token: string) => void;
  onCancel?: () => void;
}) {
  const start = target.url ? splitTopicURL(target.url) : undefined;
  const [server, setServer] = useState(start?.server ?? NTFY_SH);
  const [topic, setTopic] = useState(() => start?.topic ?? randomTopic());
  const [token, setToken] = useState('');
  const topicId = useId();
  const onPublic = server.trim().replace(/\/+$/, '') === NTFY_SH;
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        onSave(topicURL(server, topic), token.trim());
      }}
      className="space-y-3"
    >
      <p className="text-sm text-ink-2">
        Koll pushes to {own ? 'your' : 'their'} phone through{' '}
        <a
          href="https://ntfy.sh"
          target="_blank"
          rel="noreferrer"
          className="text-primary underline"
        >
          ntfy
        </a>
        . Install the ntfy app, subscribe to the topic below (on the same
        server), then save and send a test.
      </p>
      <label className="block">
        <span className="mb-1 block text-sm font-medium">Server</span>
        <input
          value={server}
          onChange={(e) => setServer(e.target.value)}
          inputMode="url"
          autoComplete="off"
          spellCheck={false}
          className={inputCls}
        />
      </label>
      <div>
        <label htmlFor={topicId} className="mb-1 block text-sm font-medium">
          Topic
        </label>
        <div className="flex gap-2">
          <input
            id={topicId}
            value={topic}
            onChange={(e) => setTopic(e.target.value)}
            autoComplete="off"
            spellCheck={false}
            className={`${inputCls} min-w-0 flex-1 font-mono text-sm`}
          />
          <Button
            className="h-auto shrink-0"
            onClick={() => setTopic(randomTopic())}
            aria-label="Propose another random topic"
            title="Propose another random topic"
          >
            <IconRefresh size={16} aria-hidden />
          </Button>
        </div>
        {onPublic && (
          <span className="mt-1 block text-xs text-ink-3">
            On ntfy.sh anyone who knows a topic's name can read it, so keep the
            long random name: it works like a password.
          </span>
        )}
      </div>
      <label className="block">
        <span className="mb-1 block text-sm font-medium">
          Access token{' '}
          <span className="font-normal text-ink-3">
            (only for a protected topic
            {target.has_token ? '; leave empty to remove the one set' : ''})
          </span>
        </span>
        <input
          type="password"
          value={token}
          onChange={(e) => setToken(e.target.value)}
          autoComplete="off"
          className={inputCls}
        />
      </label>
      <div className="flex gap-2">
        <Button
          type="submit"
          tone="primary"
          disabled={saving || !server.trim() || !topic.trim()}
        >
          Save
        </Button>
        {onCancel && (
          <Button tone="ghost" onClick={onCancel}>
            Cancel
          </Button>
        )}
      </div>
      <ErrorLine error={error} />
    </form>
  );
}
