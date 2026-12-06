import { useState, type ReactNode } from 'react';
import {
  IconArrowBackUp,
  IconCheck,
  IconClockPause,
  IconHandStop,
  IconPlayerPlay,
  IconTrash,
} from '@tabler/icons-react';
import { $api, errCode, splitPath, type ApiError } from '../../api/client';
import { useAfterWrite, type Step } from '../../api/task';
import { actions, type Action } from '../../task/logic';
import { Button, ErrorLine, inputCls } from '../../ui';
import type { Drafts } from './Fields';

type Form = 'wait' | 'drop' | 'reopen' | undefined;

// What a person can do to a step: finish it (sending the fields they
// filled in), take it or let it go, pause it on the outside world or the
// clock, resume it, drop it, or reopen it.
export function StepActions({
  step,
  drafts,
  onCompleted,
  onMissing,
}: {
  step: Step;
  drafts: Drafts;
  onCompleted: () => void;
  onMissing: (keys: string[]) => void;
}) {
  const { board, task, step: slug } = splitPath(step.path);
  const path = { board, task, step: slug! };
  const afterWrite = useAfterWrite(board, task);
  const [form, setForm] = useState<Form>();
  const [error, setError] = useState<unknown>();
  const opts = {
    onSuccess: () => {
      setError(undefined);
      setForm(undefined);
      void afterWrite();
    },
    onError: (err: ApiError) => {
      setError(err);
      void afterWrite();
    },
  };

  const complete = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/complete',
    opts
  );
  const claim = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/claim',
    opts
  );
  const release = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/release',
    opts
  );
  const resume = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/resume',
    opts
  );
  const busy =
    complete.isPending ||
    claim.isPending ||
    release.isPending ||
    resume.isPending;

  const can = actions(step);
  const has = (a: Action) => can.includes(a);

  const markDone = () => {
    // Only fields that are still empty are sent: a filled one keeps its
    // value, and is changed on its own.
    const fields: Record<string, string> = {};
    for (const f of step.fields) {
      const v = drafts[f.key]?.trim();
      if (f.value === undefined && v) fields[f.key] = v;
    }
    complete.mutate(
      { params: { path }, body: { fields } },
      {
        onSuccess: onCompleted,
        onError: (err) => {
          if (errCode(err) === 'missing_fields') {
            onMissing(err.details?.missing_fields ?? []);
          }
        },
      }
    );
  };

  const missingErr = errCode(error) === 'missing_fields';
  // With the answer box above it, finishing an asked step is not the main
  // thing to do; everywhere else it is.
  const doneIsPrimary = has('complete') && !has('answer');

  return (
    <div>
      {doneIsPrimary && (
        <Button
          tone="primary"
          big
          className="w-full"
          disabled={busy}
          onClick={markDone}
        >
          <IconCheck size={18} aria-hidden />
          {complete.isPending ? 'Saving…' : 'Mark done'}
        </Button>
      )}

      <div className="mt-2 flex flex-wrap gap-2">
        {has('complete') && !doneIsPrimary && (
          <Button disabled={busy} onClick={markDone}>
            <IconCheck size={16} aria-hidden /> Mark done
          </Button>
        )}
        {has('claim') && (
          <Button
            disabled={busy}
            onClick={() => claim.mutate({ params: { path } })}
          >
            <IconPlayerPlay size={16} aria-hidden /> Start
          </Button>
        )}
        {has('release') && (
          <Button
            disabled={busy}
            onClick={() => release.mutate({ params: { path } })}
          >
            <IconHandStop size={16} aria-hidden /> Release
          </Button>
        )}
        {has('resume') && (
          <Button
            disabled={busy}
            onClick={() => resume.mutate({ params: { path } })}
          >
            <IconPlayerPlay size={16} aria-hidden /> Resume
          </Button>
        )}
        {has('wait') && (
          <Toggle
            open={form === 'wait'}
            onClick={() => setForm(form === 'wait' ? undefined : 'wait')}
          >
            <IconClockPause size={16} aria-hidden /> Wait
          </Toggle>
        )}
        {has('reopen') && (
          <Toggle
            open={form === 'reopen'}
            onClick={() => setForm(form === 'reopen' ? undefined : 'reopen')}
          >
            <IconArrowBackUp size={16} aria-hidden /> Reopen
          </Toggle>
        )}
        {has('drop') && (
          <Toggle
            open={form === 'drop'}
            onClick={() => setForm(form === 'drop' ? undefined : 'drop')}
          >
            <IconTrash size={16} aria-hidden /> Drop
          </Toggle>
        )}
      </div>

      {missingErr ? (
        <p role="alert" className="mt-2 text-sm text-err">
          Fill in the fields marked above first.
        </p>
      ) : errCode(error) === 'conflict' &&
        step.fields.some((f) => drafts[f.key]) ? (
        <p role="alert" className="mt-2 text-sm text-err">
          Someone filled a field meanwhile; see above.
        </p>
      ) : (
        <ErrorLine error={error} />
      )}

      {form === 'wait' && <WaitForm path={path} onDone={opts.onSuccess} />}
      {form === 'drop' && <DropForm path={path} onDone={opts.onSuccess} />}
      {form === 'reopen' && <ReopenForm path={path} onDone={opts.onSuccess} />}
    </div>
  );
}

function Toggle({
  open,
  onClick,
  children,
}: {
  open: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <Button
      aria-expanded={open}
      onClick={onClick}
      className={open ? 'ring-2 ring-primary/30' : ''}
    >
      {children}
    </Button>
  );
}

type StepPath = { board: string; task: string; step: string };

function Panel({ children }: { children: ReactNode }) {
  return <div className="mt-3 rounded-xl bg-sunken/70 p-3">{children}</div>;
}

// Times the server reads in the member's own zone; the common ones are a
// tap away.
const untilChips = ['+1h', 'tomorrow 09:00', 'mon 09:00', '+1w'];

function WaitForm({ path, onDone }: { path: StepPath; onDone: () => void }) {
  const afterWrite = useAfterWrite(path.board, path.task);
  const [on, setOn] = useState('');
  const [until, setUntil] = useState('');
  const [note, setNote] = useState('');
  const wait = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/wait',
    { onSuccess: onDone, onSettled: () => afterWrite() }
  );
  return (
    <Panel>
      <form
        className="space-y-2.5"
        onSubmit={(e) => {
          e.preventDefault();
          wait.mutate({
            params: { path },
            body: {
              waiting_on: on.trim(),
              until: until.trim(),
              note: note.trim(),
            },
          });
        }}
      >
        <label className="block">
          <span className="text-sm font-medium text-ink-2">Waiting on</span>
          <input
            value={on}
            onChange={(e) => setOn(e.target.value)}
            placeholder="3 painters for quotes"
            className={`${inputCls} mt-1`}
          />
        </label>
        <div>
          <label className="block">
            <span className="text-sm font-medium text-ink-2">Until</span>
            <input
              value={until}
              onChange={(e) => setUntil(e.target.value)}
              placeholder="fri 09:00, +3d or 2027-03-01"
              className={`${inputCls} mt-1`}
            />
          </label>
          <div className="mt-1.5 flex flex-wrap gap-1.5">
            {untilChips.map((c) => (
              <button
                key={c}
                type="button"
                onClick={() => setUntil(c)}
                className={`rounded-full px-2.5 py-1 text-xs font-medium ${until === c ? 'bg-primary text-white' : 'bg-surface text-ink-2 ring-1 ring-hairline'}`}
              >
                {c}
              </button>
            ))}
          </div>
          <p className="mt-1 text-xs text-ink-3">
            The step opens again by itself then. Leave it empty to wait until
            someone resumes it.
          </p>
        </div>
        <label className="block">
          <span className="text-sm font-medium text-ink-2">Note</span>
          <input
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder="Optional"
            className={`${inputCls} mt-1`}
          />
        </label>
        <Button
          type="submit"
          tone="primary"
          disabled={(!on.trim() && !until.trim()) || wait.isPending}
        >
          <IconClockPause size={16} aria-hidden /> Pause the step
        </Button>
        <ErrorLine error={wait.error} />
      </form>
    </Panel>
  );
}

function DropForm({ path, onDone }: { path: StepPath; onDone: () => void }) {
  const afterWrite = useAfterWrite(path.board, path.task);
  const [reason, setReason] = useState('');
  const drop = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/drop',
    { onSuccess: onDone, onSettled: () => afterWrite() }
  );
  return (
    <Panel>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          drop.mutate({ params: { path }, body: { reason: reason.trim() } });
        }}
      >
        <label className="block">
          <span className="text-sm font-medium text-ink-2">
            Why is it no longer needed?
          </span>
          <input
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            className={`${inputCls} mt-1`}
            autoFocus
          />
        </label>
        <Button
          type="submit"
          tone="danger"
          className="mt-2.5"
          disabled={!reason.trim() || drop.isPending}
        >
          <IconTrash size={16} aria-hidden /> Drop the step
        </Button>
        <ErrorLine error={drop.error} />
      </form>
    </Panel>
  );
}

function ReopenForm({ path, onDone }: { path: StepPath; onDone: () => void }) {
  const afterWrite = useAfterWrite(path.board, path.task);
  const [reason, setReason] = useState('');
  const reopen = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/reopen',
    { onSuccess: onDone, onSettled: () => afterWrite() }
  );
  return (
    <Panel>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          reopen.mutate({ params: { path }, body: { reason: reason.trim() } });
        }}
      >
        <p className="text-sm text-ink-2">
          The step goes back to open, keeping its field values.
        </p>
        <input
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          placeholder="Why (optional)"
          className={`${inputCls} mt-2`}
        />
        <Button
          type="submit"
          tone="primary"
          className="mt-2.5"
          disabled={reopen.isPending}
        >
          <IconArrowBackUp size={16} aria-hidden /> Reopen
        </Button>
        <ErrorLine error={reopen.error} />
      </form>
    </Panel>
  );
}
