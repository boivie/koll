import { createFileRoute } from '@tanstack/react-router';
import { useState } from 'react';
import { IconPlus, IconSend } from '@tabler/icons-react';
import { $api, type schemas } from '../api/client';
import { useTimeZone } from '../api/me';
import { useAdminRefetch } from '../admin/refetch';
import { useNow } from '../now';
import { ago, moment } from '../time';
import {
  Button,
  Card,
  ConfirmButton,
  ErrorLine,
  ErrorNote,
  Heading,
  inputCls,
  Loading,
  Page,
  Pill,
  ShownOnce,
} from '../ui';

export const Route = createFileRoute('/admin/webhooks')({
  component: Delivery,
});

type Webhook = schemas['Webhook'];

const eventTypes = [
  'step.ready',
  'step.asked',
  'step.answered',
  'attention.added',
  'task.state_changed',
  'step.human_owned_changed',
];

// How Koll reaches the outside: webhook subscriptions (each with a test
// button) and what recently failed to arrive, webhooks and ntfy pushes
// alike.
function Delivery() {
  const q = $api.useQuery('get', '/api/v1/admin/webhooks');
  const hooks = q.data?.webhooks ?? [];
  return (
    <Page title="Delivery" sub="Webhooks, and deliveries that failed">
      <section className="mb-6">
        <Heading>Webhooks</Heading>
        {q.isPending ? (
          <Loading rows={1} />
        ) : q.error ? (
          <ErrorNote error={q.error} />
        ) : (
          <div className="space-y-3">
            {hooks.length === 0 && (
              <Card className="p-4 text-sm text-ink-3">
                No webhooks. A webhook wakes agents (through an agent runner,
                say) when it is their turn.
              </Card>
            )}
            {hooks.map((w) => (
              <WebhookCard key={w.id} w={w} />
            ))}
          </div>
        )}
      </section>
      <NewWebhook />
      <WebhookFailures />
      <PushFailures />
    </Page>
  );
}

function WebhookCard({ w }: { w: Webhook }) {
  const refetch = useAdminRefetch();
  const update = $api.useMutation('patch', '/api/v1/admin/webhooks/{id}', {
    onSuccess: () => void refetch(),
  });
  const test = $api.useMutation('post', '/api/v1/admin/webhooks/{id}/test');
  const params = { path: { id: w.id } };
  const boards = w.boards ?? [];
  const types = w.event_types ?? [];
  return (
    <Card className="p-4">
      <p className="font-mono text-sm break-all">{w.url}</p>
      <div className="mt-2 flex flex-wrap gap-1.5">
        {w.disabled_at && <Pill tone="err">disabled</Pill>}
        <Pill>
          {boards.length ? `boards: ${boards.join(', ')}` : 'every board'}
        </Pill>
        <Pill>{types.length ? types.join(', ') : 'every event'}</Pill>
      </div>
      <div className="mt-3 flex flex-wrap gap-2">
        <Button
          tone="primary"
          disabled={test.isPending}
          onClick={() => test.mutate({ params })}
        >
          <IconSend size={16} aria-hidden />
          {test.isPending ? 'Sending…' : 'Send a test'}
        </Button>
        {w.disabled_at ? (
          <Button
            disabled={update.isPending}
            onClick={() => update.mutate({ params, body: { disabled: false } })}
          >
            Enable
          </Button>
        ) : (
          <ConfirmButton
            confirm="Disable and drop pending"
            disabled={update.isPending}
            onConfirm={() =>
              update.mutate({ params, body: { disabled: true } })
            }
          >
            Disable
          </ConfirmButton>
        )}
      </div>
      {test.data &&
        (test.data.delivered ? (
          <p className="mt-2 text-sm text-on-ok-soft">
            Delivered a webhook.test event.
          </p>
        ) : (
          <p role="alert" className="mt-2 text-sm text-err">
            Not delivered: {test.data.error}
          </p>
        ))}
      <ErrorLine error={test.error ?? update.error ?? undefined} />
    </Card>
  );
}

function NewWebhook() {
  const [open, setOpen] = useState(false);
  const [url, setUrl] = useState('');
  const [boards, setBoards] = useState<string[]>([]);
  const [types, setTypes] = useState<string[]>([]);
  const [secret, setSecret] = useState<string>();
  const all = $api.useQuery(
    'get',
    '/api/v1/admin/boards',
    {},
    { enabled: open }
  );
  const refetch = useAdminRefetch();
  const create = $api.useMutation('post', '/api/v1/admin/webhooks', {
    onSuccess: (w) => {
      setSecret(w.secret);
      setOpen(false);
      setUrl('');
      setBoards([]);
      setTypes([]);
      void refetch();
    },
  });
  const toggle = (list: string[], v: string) =>
    list.includes(v) ? list.filter((x) => x !== v) : [...list, v];

  return (
    <section className="mb-6">
      {secret && (
        <div className="mb-3">
          <ShownOnce
            title="Signing secret"
            value={secret}
            onDone={() => setSecret(undefined)}
          >
            The receiver checks X-Koll-Signature with it.
          </ShownOnce>
        </div>
      )}
      {!open ? (
        <Button tone="primary" onClick={() => setOpen(true)}>
          <IconPlus size={16} aria-hidden />
          Add a webhook
        </Button>
      ) : (
        <>
          <Heading>New webhook</Heading>
          <Card className="p-4">
            <form
              className="space-y-4"
              onSubmit={(e) => {
                e.preventDefault();
                create.mutate({
                  body: {
                    url: url.trim(),
                    boards: boards.length ? boards : undefined,
                    event_types: types.length ? types : undefined,
                  },
                });
              }}
            >
              <input
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder="https://…"
                aria-label="Webhook URL"
                inputMode="url"
                autoCapitalize="none"
                spellCheck={false}
                className={inputCls}
              />
              <fieldset>
                <legend className="mb-1 text-sm font-medium">
                  Boards{' '}
                  <span className="font-normal text-ink-3">
                    (none ticked: every board, new ones too)
                  </span>
                </legend>
                {(all.data?.boards ?? []).map((b) => (
                  <label
                    key={b.slug}
                    className="flex items-center gap-2 py-1 text-sm"
                  >
                    <input
                      type="checkbox"
                      checked={boards.includes(b.slug)}
                      onChange={() => setBoards(toggle(boards, b.slug))}
                      className="size-4"
                    />
                    {b.name} <span className="text-ink-3">/{b.slug}</span>
                  </label>
                ))}
              </fieldset>
              <fieldset>
                <legend className="mb-1 text-sm font-medium">
                  Events{' '}
                  <span className="font-normal text-ink-3">
                    (none ticked: every event)
                  </span>
                </legend>
                {eventTypes.map((t) => (
                  <label
                    key={t}
                    className="flex items-center gap-2 py-1 font-mono text-sm"
                  >
                    <input
                      type="checkbox"
                      checked={types.includes(t)}
                      onChange={() => setTypes(toggle(types, t))}
                      className="size-4"
                    />
                    {t}
                  </label>
                ))}
              </fieldset>
              <div className="flex gap-2">
                <Button
                  type="submit"
                  tone="primary"
                  disabled={create.isPending || !url.trim()}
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
        </>
      )}
    </section>
  );
}

// A failed delivery: what it carried, how often it was tried, the last
// error, and whether it is still being retried or was given up on.
function Failure({
  title,
  f,
}: {
  title: string;
  f: {
    delivery_id: number;
    event_types: string[] | null;
    attempts: number;
    last_error: string;
    created_at: string;
    next_attempt_at?: string;
    failed_at?: string;
  };
}) {
  const tz = useTimeZone();
  const now = useNow();
  return (
    <li className="px-4 py-3">
      <div className="flex items-start gap-2">
        <p className="min-w-0 flex-1 truncate text-sm font-medium">{title}</p>
        {f.failed_at ? (
          <Pill tone="err">given up</Pill>
        ) : f.next_attempt_at ? (
          <Pill tone="warn">
            retry {moment(new Date(f.next_attempt_at), now, tz)}
          </Pill>
        ) : (
          <Pill tone="ok">delivered later</Pill>
        )}
      </div>
      <p className="mt-1 text-sm break-words text-err">{f.last_error}</p>
      <p className="mt-1 text-xs text-ink-3">
        {(f.event_types ?? []).join(', ') || 'no events'} · {f.attempts}{' '}
        {f.attempts === 1 ? 'attempt' : 'attempts'} · made{' '}
        {ago(new Date(f.created_at), now, tz)}
      </p>
    </li>
  );
}

function WebhookFailures() {
  const q = $api.useQuery('get', '/api/v1/admin/webhooks/failures', {
    params: { query: { limit: 20 } },
  });
  const fs = q.data?.failures ?? [];
  return (
    <section className="mb-6">
      <Heading>Recent webhook failures</Heading>
      {q.error ? (
        <ErrorNote error={q.error} />
      ) : fs.length === 0 ? (
        <Card className="p-4 text-sm text-ink-3">
          {q.isPending ? 'Loading…' : 'None.'}
        </Card>
      ) : (
        <ul className="divide-y divide-hairline overflow-hidden rounded-2xl bg-surface shadow-card">
          {fs.map((f) => (
            <Failure key={f.delivery_id} title={f.url} f={f} />
          ))}
        </ul>
      )}
    </section>
  );
}

function PushFailures() {
  const q = $api.useQuery('get', '/api/v1/admin/ntfy/failures', {
    params: { query: { limit: 20 } },
  });
  const fs = q.data?.failures ?? [];
  return (
    <section className="mb-6">
      <Heading>Recent push failures</Heading>
      {q.error ? (
        <ErrorNote error={q.error} />
      ) : fs.length === 0 ? (
        <Card className="p-4 text-sm text-ink-3">
          {q.isPending ? 'Loading…' : 'None.'}
        </Card>
      ) : (
        <ul className="divide-y divide-hairline overflow-hidden rounded-2xl bg-surface shadow-card">
          {fs.map((f) => (
            <Failure
              key={f.delivery_id}
              title={`ntfy push to @${f.member}`}
              f={f}
            />
          ))}
        </ul>
      )}
    </section>
  );
}
