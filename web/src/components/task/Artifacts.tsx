import { useId, useState, type ReactNode } from 'react';
import {
  IconAlertTriangle,
  IconChevronLeft,
  IconChevronRight,
  IconDownload,
  IconExternalLink,
  IconFile,
  IconFileText,
  IconHistory,
  IconLink,
  IconPaperclip,
  IconPencil,
  IconPhoto,
  IconPlus,
  IconTrash,
} from '@tabler/icons-react';
import { $api, errCode } from '../../api/client';
import { useTimeZone } from '../../api/me';
import { useAfterWrite, type Artifact } from '../../api/task';
import { useNow } from '../../now';
import { fileView } from '../../task/logic';
import { ago, moment } from '../../time';
import {
  Button,
  ErrorLine,
  ErrorNote,
  inputCls,
  Menu,
  Part,
  partActionCls,
} from '../../ui';
import { Markdown } from '../Markdown';
import { useAddToCaseFile } from './hooks';

// The case file of a task, or of a step on its own page: notes, links and
// files, each opening in place. Adding is an "Add" menu on the heading;
// a photo can be taken straight from a phone's camera.
export function CaseFile({
  title,
  board,
  task,
  step,
  artifacts,
  stepTitle,
}: {
  title: string;
  board: string;
  task: string;
  step?: string; // the step's slug, when this is a step's case file
  artifacts: Artifact[];
  stepTitle?: (path: string) => string | undefined;
}) {
  const add = useAddToCaseFile({ board, task, step });
  const empty = artifacts.length === 0 && !add.pending;
  return (
    <Part
      title={title}
      count={artifacts.length || undefined}
      action={
        <Menu
          label={`Add to ${title.toLowerCase()}`}
          items={add.items}
          className={partActionCls}
        >
          <IconPlus size={15} aria-hidden /> Add
        </Menu>
      }
    >
      {add.inputs}
      {empty ? (
        <p className="text-sm text-ink-3">Nothing here yet.</p>
      ) : (
        <>
          <ArtifactList
            board={board}
            task={task}
            artifacts={artifacts}
            stepTitle={stepTitle}
          />
          {add.pending && <Adding>{add.pending}</Adding>}
        </>
      )}
    </Part>
  );
}

// What is being added to a case file (an upload under way, the note or
// link form), lifted off the page as it is worked on.
export function Adding({ children }: { children: ReactNode }) {
  return (
    <div className="mt-2 overflow-hidden rounded-[22px] bg-surface shadow-lift">
      {children}
    </div>
  );
}

export function ArtifactList({
  board,
  task,
  artifacts,
  stepTitle,
}: {
  board: string;
  task: string;
  artifacts: Artifact[];
  stepTitle?: (path: string) => string | undefined;
}) {
  if (artifacts.length === 0) return null;
  return (
    <ul className="-mx-2.5 space-y-0.5">
      {artifacts.map((a) => (
        <ArtifactRow
          key={a.id}
          a={a}
          board={board}
          task={task}
          stepTitle={stepTitle?.(a.step ?? '')}
        />
      ))}
    </ul>
  );
}

export type Upload = {
  id: string;
  name: string;
  progress: number;
  error?: unknown;
};

export function UploadRow({
  u,
  onDismiss,
}: {
  u: Upload;
  onDismiss: () => void;
}) {
  return (
    <li className="px-4 py-3">
      <div className="flex items-center gap-3">
        <IconPaperclip size={20} className="shrink-0 text-ink-3" aria-hidden />
        <span className="min-w-0 flex-1 truncate font-medium">{u.name}</span>
        {u.error !== undefined ? (
          <Button tone="ghost" onClick={onDismiss}>
            Dismiss
          </Button>
        ) : (
          <span className="text-xs text-ink-3 tabular-nums">
            {Math.round(u.progress * 100)}%
          </span>
        )}
      </div>
      {u.error === undefined ? (
        <div
          className="mt-2 h-1.5 overflow-hidden rounded-full bg-sunken"
          role="progressbar"
          aria-valuenow={Math.round(u.progress * 100)}
          aria-label={`Uploading ${u.name}`}
        >
          <div
            className="h-full rounded-full bg-primary transition-[width]"
            style={{ width: `${Math.max(4, u.progress * 100)}%` }}
          />
        </div>
      ) : (
        <ErrorLine error={u.error} />
      )}
    </li>
  );
}

export function NewNote({
  board,
  task,
  step,
  onDone,
}: {
  board: string;
  task: string;
  step?: string;
  onDone: () => void;
}) {
  const uid = useId();
  const afterWrite = useAfterWrite(board, task);
  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const add = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/artifacts/notes',
    { onSuccess: onDone, onSettled: () => afterWrite('artifact.added') }
  );
  return (
    <form
      className="space-y-2.5 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        add.mutate({
          params: { path: { board, task } },
          body: { title: title.trim(), body, step },
        });
      }}
    >
      <input
        id={`${uid}-title`}
        aria-label="Title"
        value={title}
        onChange={(e) => setTitle(e.target.value)}
        placeholder="Title, such as Call script"
        className={inputCls}
        autoFocus
      />
      <MarkdownArea value={body} onChange={setBody} />
      <div className="flex gap-2">
        <Button
          type="submit"
          tone="primary"
          disabled={!title.trim() || add.isPending}
        >
          Add the note
        </Button>
        <Button tone="ghost" onClick={onDone}>
          Cancel
        </Button>
      </div>
      <ErrorLine error={add.error} />
    </form>
  );
}

export function NewLink({
  board,
  task,
  step,
  onDone,
}: {
  board: string;
  task: string;
  step?: string;
  onDone: () => void;
}) {
  const afterWrite = useAfterWrite(board, task);
  const [url, setUrl] = useState('');
  const [title, setTitle] = useState('');
  const [note, setNote] = useState('');
  const add = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/artifacts/links',
    { onSuccess: onDone, onSettled: () => afterWrite('artifact.added') }
  );
  return (
    <form
      className="space-y-2.5 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        add.mutate({
          params: { path: { board, task } },
          body: {
            url: url.trim(),
            title: title.trim() || undefined,
            note: note.trim() || undefined,
            step,
          },
        });
      }}
    >
      <input
        aria-label="URL"
        type="url"
        inputMode="url"
        value={url}
        onChange={(e) => setUrl(e.target.value)}
        placeholder="https://…"
        className={inputCls}
        autoFocus
      />
      <input
        aria-label="Title"
        value={title}
        onChange={(e) => setTitle(e.target.value)}
        placeholder="Title (optional)"
        className={inputCls}
      />
      <input
        aria-label="Note"
        value={note}
        onChange={(e) => setNote(e.target.value)}
        placeholder="Note (optional)"
        className={inputCls}
      />
      <div className="flex gap-2">
        <Button
          type="submit"
          tone="primary"
          disabled={!url.trim() || add.isPending}
        >
          Add the link
        </Button>
        <Button tone="ghost" onClick={onDone}>
          Cancel
        </Button>
      </div>
      <ErrorLine error={add.error} />
    </form>
  );
}

// A markdown text box with a preview, so a note can be checked before it
// is saved.
function MarkdownArea({
  value,
  onChange,
}: {
  value: string;
  onChange: (v: string) => void;
}) {
  const [preview, setPreview] = useState(false);
  const tab = (on: boolean) =>
    `rounded-full px-3 py-1 text-sm font-medium transition-colors ${on ? 'bg-surface text-ink shadow-[0_1px_2px_oklch(0.3_0.05_285/0.12)]' : 'text-ink-3 hover:text-ink'}`;
  return (
    <div>
      <div className="mb-1.5 inline-flex gap-1 rounded-full bg-sunken p-1">
        <button
          type="button"
          className={tab(!preview)}
          aria-pressed={!preview}
          onClick={() => setPreview(false)}
        >
          Write
        </button>
        <button
          type="button"
          className={tab(preview)}
          aria-pressed={preview}
          onClick={() => setPreview(true)}
        >
          Preview
        </button>
      </div>
      {preview ? (
        <div className="min-h-32 rounded-xl border border-hairline bg-surface p-3">
          {value.trim() ? (
            <Markdown className="text-[15px]">{value}</Markdown>
          ) : (
            <p className="text-sm text-ink-3">Nothing to preview.</p>
          )}
        </div>
      ) : (
        <textarea
          aria-label="Text"
          rows={8}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder="Markdown: lists, checklists (- [ ] item), links…"
          className={`${inputCls} resize-y font-mono text-[15px] leading-relaxed`}
        />
      )}
    </div>
  );
}

function size(n?: number): string {
  if (!n) return '';
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

// Only web and mail links are followed; anything else is shown, not linked.
function safeUrl(url?: string): string | undefined {
  if (!url) return undefined;
  try {
    const u = new URL(url);
    return ['http:', 'https:', 'mailto:'].includes(u.protocol)
      ? url
      : undefined;
  } catch {
    return undefined;
  }
}

const contentUrl = (id: number) => `/api/v1/artifacts/${id}/content`;

function ArtifactRow({
  a,
  board,
  task,
  stepTitle,
}: {
  a: Artifact;
  board: string;
  task: string;
  stepTitle?: string;
}) {
  const tz = useTimeZone();
  const now = useNow();
  const [open, setOpen] = useState(false);
  const view = a.kind === 'file' ? fileView(a.media_type) : undefined;

  const icon =
    view === 'image' ? (
      <Thumb id={a.id} />
    ) : (
      <span className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-sunken text-ink-2">
        {a.kind === 'note' ? (
          <IconFileText size={20} aria-hidden />
        ) : a.kind === 'link' ? (
          <IconLink size={20} aria-hidden />
        ) : (
          <IconFile size={20} aria-hidden />
        )}
      </span>
    );

  return (
    <li
      className={`rounded-[18px] transition-colors ${open ? 'bg-surface shadow-lift' : ''}`}
    >
      <button
        type="button"
        className={`flex w-full items-center gap-3 rounded-[18px] px-2.5 py-2 text-left transition-colors ${open ? '' : 'hover:bg-sunken'}`}
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {icon}
        <span className="min-w-0 flex-1">
          <span className="block truncate text-[15px] leading-5 font-[450] text-ink">
            {a.title || a.file_name}
          </span>
          <span className="block truncate text-[13px] leading-5 text-ink-3">
            {a.kind === 'file' && `${size(a.size)} · `}
            {a.kind === 'link' && a.url && `${a.url} · `}
            {stepTitle && `${stepTitle} · `}
            {a.created_by} · {ago(new Date(a.updated_at), now, tz)}
          </span>
        </span>
      </button>
      {open && (
        <div className="px-3 pb-3">
          {a.kind === 'note' ? (
            <NoteBody a={a} board={board} task={task} />
          ) : a.kind === 'link' ? (
            <LinkBody a={a} board={board} task={task} />
          ) : (
            <FileBody a={a} board={board} task={task} now={now} tz={tz} />
          )}
        </div>
      )}
    </li>
  );
}

// A small preview of an image; a format the browser cannot show (HEIC
// outside Safari) falls back to the photo icon.
function Thumb({ id }: { id: number }) {
  const [failed, setFailed] = useState(false);
  if (failed) {
    return (
      <span className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-sunken text-ink-2">
        <IconPhoto size={20} aria-hidden />
      </span>
    );
  }
  return (
    <img
      src={contentUrl(id)}
      alt=""
      loading="lazy"
      onError={() => setFailed(true)}
      className="size-9 shrink-0 rounded-xl bg-sunken object-cover"
    />
  );
}

function Actions({ children }: { children: ReactNode }) {
  return (
    <div className="mt-3 flex flex-wrap items-center gap-2">{children}</div>
  );
}

const linkBtn =
  'inline-flex h-9 items-center gap-1.5 rounded-full bg-sunken px-4 text-sm font-medium text-ink transition-colors hover:bg-sunken-2';

function FileBody({
  a,
  board,
  task,
  now,
  tz,
}: {
  a: Artifact;
  board: string;
  task: string;
  now: Date;
  tz: string;
}) {
  const view = fileView(a.media_type);
  const url = contentUrl(a.id);
  const [broken, setBroken] = useState(false);
  return (
    <>
      {view === 'image' && !broken && (
        <a href={url} target="_blank" rel="noopener noreferrer">
          <img
            src={url}
            alt={a.title}
            onError={() => setBroken(true)}
            className="max-h-[70vh] w-full rounded-xl bg-sunken object-contain"
          />
        </a>
      )}
      <p className="text-xs text-ink-3">
        {a.file_name}
        {a.media_type && ` · ${a.media_type}`} ·{' '}
        {moment(new Date(a.created_at), now, tz)}
      </p>
      <Actions>
        {view === 'download' ? (
          <a href={url} download={a.file_name || true} className={linkBtn}>
            <IconDownload size={16} aria-hidden /> Download
          </a>
        ) : (
          <a
            href={url}
            target="_blank"
            rel="noopener noreferrer"
            className={linkBtn}
          >
            <IconExternalLink size={16} aria-hidden />
            {view === 'pdf' ? 'Open the PDF' : 'Open full size'}
          </a>
        )}
        <DeleteButton a={a} board={board} task={task} />
      </Actions>
    </>
  );
}

function LinkBody({
  a,
  board,
  task,
}: {
  a: Artifact;
  board: string;
  task: string;
}) {
  const href = safeUrl(a.url);
  return (
    <>
      {a.note && <p className="text-[15px] text-ink-2">{a.note}</p>}
      <p className="mt-1 text-sm break-all text-ink-3">{a.url}</p>
      <Actions>
        {href && (
          <a
            href={href}
            target="_blank"
            rel="noopener noreferrer"
            className={linkBtn}
          >
            <IconExternalLink size={16} aria-hidden /> Open the link
          </a>
        )}
        <DeleteButton a={a} board={board} task={task} />
      </Actions>
    </>
  );
}

// Deleting asks once more in place; the server keeps a deleted file
// stored, and the task's history says who deleted what.
function DeleteButton({
  a,
  board,
  task,
}: {
  a: Artifact;
  board: string;
  task: string;
}) {
  const afterWrite = useAfterWrite(board, task);
  const [sure, setSure] = useState(false);
  const del = $api.useMutation('delete', '/api/v1/artifacts/{id}', {
    onSettled: () => afterWrite('artifact.deleted'),
  });
  if (!sure) {
    return (
      <Button tone="ghost" onClick={() => setSure(true)}>
        <IconTrash size={16} aria-hidden /> Delete
      </Button>
    );
  }
  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      <Button
        tone="danger"
        disabled={del.isPending}
        onClick={() => del.mutate({ params: { path: { id: a.id } } })}
      >
        <IconTrash size={16} aria-hidden /> Delete “{a.title || a.file_name}”
      </Button>
      <Button tone="ghost" onClick={() => setSure(false)}>
        Keep
      </Button>
      <ErrorLine error={del.error} />
    </span>
  );
}

type NoteMode = 'read' | 'edit' | 'history';

// A note: its text, and the ways to change it. Every save is a new
// version; older ones stay readable under History.
function NoteBody({
  a,
  board,
  task,
}: {
  a: Artifact;
  board: string;
  task: string;
}) {
  const [mode, setMode] = useState<NoteMode>('read');
  const q = $api.useQuery('get', '/api/v1/artifacts/{id}', {
    params: { path: { id: a.id } },
  });
  if (q.isPending) {
    return <div className="h-4 w-2/3 animate-pulse rounded bg-sunken" />;
  }
  if (q.error) return <ErrorNote error={q.error} />;
  const note = q.data as Artifact;

  if (mode === 'edit') {
    return (
      <NoteEditor
        note={note}
        board={board}
        task={task}
        onClose={() => setMode('read')}
      />
    );
  }
  if (mode === 'history') {
    return <NoteHistory note={note} onClose={() => setMode('read')} />;
  }
  return (
    <>
      {note.body?.trim() ? (
        <Markdown className="rounded-2xl bg-sunken/60 p-3 text-[15px]">
          {note.body}
        </Markdown>
      ) : (
        <p className="text-sm text-ink-3">The note is empty.</p>
      )}
      <Actions>
        <Button onClick={() => setMode('edit')}>
          <IconPencil size={16} aria-hidden /> Edit
        </Button>
        {note.version > 1 && (
          <Button tone="ghost" onClick={() => setMode('history')}>
            <IconHistory size={16} aria-hidden /> {note.version} versions
          </Button>
        )}
        <DeleteButton a={a} board={board} task={task} />
      </Actions>
    </>
  );
}

// Edits a note against the version it was read at. When someone saved
// meanwhile, what the person wrote stays in the box, the newer text is
// shown beside it, and they choose which to keep.
function NoteEditor({
  note,
  board,
  task,
  onClose,
}: {
  note: Artifact;
  board: string;
  task: string;
  onClose: () => void;
}) {
  const afterWrite = useAfterWrite(board, task);
  const [base, setBase] = useState(note.version);
  const [baseTitle, setBaseTitle] = useState(note.title);
  const [baseBody, setBaseBody] = useState(note.body ?? '');
  const [title, setTitle] = useState(note.title);
  const [body, setBody] = useState(note.body ?? '');
  const save = $api.useMutation('patch', '/api/v1/artifacts/{id}', {
    onSuccess: onClose,
    onSettled: () => afterWrite('artifact.edited'),
  });
  const conflict = errCode(save.error) === 'conflict';
  const changed = title.trim() !== baseTitle || body !== baseBody;

  const send = (version: number, bt: string, bb: string) =>
    save.mutate({
      params: { path: { id: note.id } },
      body: {
        version,
        title: title.trim() !== bt ? title.trim() : undefined,
        body: body !== bb ? body : undefined,
      },
    });

  return (
    <form
      className="space-y-2.5"
      onSubmit={(e) => {
        e.preventDefault();
        if (!changed) return onClose();
        send(base, baseTitle, baseBody);
      }}
    >
      <input
        aria-label="Title"
        value={title}
        onChange={(e) => setTitle(e.target.value)}
        className={inputCls}
      />
      <MarkdownArea value={body} onChange={setBody} />
      {conflict ? (
        <div className="rounded-xl bg-warn-soft p-3 text-sm text-on-warn-soft">
          <p className="flex items-center gap-1.5 font-medium">
            <IconAlertTriangle size={16} aria-hidden />
            Someone saved this note while you were writing
          </p>
          <p className="mt-1">
            Yours is still in the box above and was not saved. The newer version{' '}
            {note.version} reads:
          </p>
          <div className="mt-2 max-h-60 overflow-y-auto rounded-xl bg-surface/70 p-2">
            <Markdown className="text-sm text-ink">{note.body ?? ''}</Markdown>
          </div>
          <div className="mt-2 flex flex-wrap gap-2">
            <Button
              tone="primary"
              disabled={save.isPending}
              onClick={() => {
                // Save over the version now shown, sending what differs
                // from it.
                setBase(note.version);
                setBaseTitle(note.title);
                setBaseBody(note.body ?? '');
                send(note.version, note.title, note.body ?? '');
              }}
            >
              Use mine
            </Button>
            <Button
              tone="ghost"
              onClick={() => {
                save.reset();
                onClose();
              }}
            >
              Keep the newer one
            </Button>
          </div>
        </div>
      ) : (
        <>
          <div className="flex gap-2">
            <Button
              type="submit"
              tone="primary"
              disabled={!title.trim() || save.isPending}
            >
              {save.isPending ? 'Saving…' : 'Save'}
            </Button>
            <Button tone="ghost" onClick={onClose}>
              Cancel
            </Button>
          </div>
          <ErrorLine error={save.error} />
        </>
      )}
    </form>
  );
}

// Every saved version of a note, one at a time, newest first.
function NoteHistory({
  note,
  onClose,
}: {
  note: Artifact;
  onClose: () => void;
}) {
  const tz = useTimeZone();
  const now = useNow();
  const [v, setV] = useState(note.version);
  const q = $api.useQuery('get', '/api/v1/artifacts/{id}/versions/{version}', {
    params: { path: { id: note.id, version: v } },
  });
  return (
    <div>
      <div className="flex items-center gap-1 rounded-xl bg-sunken p-1">
        <button
          type="button"
          aria-label="Older version"
          disabled={v <= 1}
          onClick={() => setV(v - 1)}
          className="flex size-9 items-center justify-center rounded-full text-ink-2 hover:bg-surface disabled:opacity-30"
        >
          <IconChevronLeft size={18} />
        </button>
        <p className="min-w-0 flex-1 truncate text-center text-sm">
          <span className="font-medium">
            Version {v} of {note.version}
          </span>
          {q.data && (
            <span className="text-ink-3">
              {' '}
              · {q.data.created_by} ·{' '}
              {moment(new Date(q.data.created_at), now, tz)}
            </span>
          )}
        </p>
        <button
          type="button"
          aria-label="Newer version"
          disabled={v >= note.version}
          onClick={() => setV(v + 1)}
          className="flex size-9 items-center justify-center rounded-full text-ink-2 hover:bg-surface disabled:opacity-30"
        >
          <IconChevronRight size={18} />
        </button>
      </div>
      <div className="mt-2">
        {q.isPending ? (
          <div className="h-16 animate-pulse rounded-xl bg-sunken" />
        ) : q.error ? (
          <ErrorNote error={q.error} />
        ) : q.data.body.trim() ? (
          <Markdown className="rounded-2xl bg-sunken/60 p-3 text-[15px]">
            {q.data.body}
          </Markdown>
        ) : (
          <p className="text-sm text-ink-3">Empty in this version.</p>
        )}
      </div>
      <Actions>
        <Button tone="ghost" onClick={onClose}>
          Close the history
        </Button>
      </Actions>
    </div>
  );
}
