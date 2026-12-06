import {
  useId,
  useRef,
  useState,
  type ChangeEvent,
  type ReactNode,
} from 'react';
import {
  IconAlertTriangle,
  IconCamera,
  IconChevronDown,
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
  IconTrash,
} from '@tabler/icons-react';
import { $api, errCode } from '../../api/client';
import { useTimeZone } from '../../api/me';
import { useAfterWrite, type Artifact } from '../../api/task';
import { useNow } from '../../now';
import { fileView } from '../../task/logic';
import { ago, moment } from '../../time';
import { Button, Card, ErrorLine, ErrorNote, inputCls } from '../../ui';
import { Markdown } from '../Markdown';

// The case file of a task, or of one of its steps: notes, links and
// files, each opening in place, and the controls to add more. A photo can
// be taken straight from a phone's camera.
export function CaseFile({
  board,
  task,
  step,
  artifacts,
  stepTitle,
}: {
  board: string;
  task: string;
  step?: string; // the step's slug, when this is a step's case file
  artifacts: Artifact[];
  stepTitle?: (path: string) => string | undefined;
}) {
  const [uploads, setUploads] = useState<Upload[]>([]);
  const afterWrite = useAfterWrite(board, task);

  const send = async (files: File[]) => {
    for (const file of files) {
      const id = `${Date.now()}-${Math.random()}`;
      setUploads((u) => [...u, { id, name: file.name, progress: 0 }]);
      try {
        await uploadFile({ board, task, step, file }, (p) =>
          setUploads((u) =>
            u.map((x) => (x.id === id ? { ...x, progress: p } : x))
          )
        );
        await afterWrite('artifact.added');
        setUploads((u) => u.filter((x) => x.id !== id));
      } catch (err) {
        setUploads((u) =>
          u.map((x) => (x.id === id ? { ...x, error: err } : x))
        );
      }
    }
  };

  return (
    <Card>
      {(artifacts.length > 0 || uploads.length > 0) && (
        <ul className="divide-y divide-hairline border-b border-hairline">
          {artifacts.map((a) => (
            <ArtifactRow
              key={a.id}
              a={a}
              board={board}
              task={task}
              stepTitle={stepTitle?.(a.step ?? '')}
            />
          ))}
          {uploads.map((u) => (
            <UploadRow
              key={u.id}
              u={u}
              onDismiss={() =>
                setUploads((x) => x.filter((y) => y.id !== u.id))
              }
            />
          ))}
        </ul>
      )}
      <AddBar board={board} task={task} step={step} onFiles={send} />
    </Card>
  );
}

type Upload = { id: string; name: string; progress: number; error?: unknown };

// uploadFile sends one file as the server reads it: title and step first,
// then the file, which it stores as it streams in. XMLHttpRequest rather
// than fetch, for the progress a phone photo on a slow line needs.
function uploadFile(
  {
    board,
    task,
    step,
    file,
  }: { board: string; task: string; step?: string; file: File },
  onProgress: (fraction: number) => void
): Promise<Artifact> {
  const form = new FormData();
  form.append('title', file.name);
  if (step) form.append('step', step);
  form.append('file', file);
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open(
      'POST',
      `/api/v1/boards/${encodeURIComponent(board)}/tasks/${encodeURIComponent(task)}/artifacts/files`
    );
    xhr.responseType = 'json';
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress(e.loaded / e.total);
    };
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) resolve(xhr.response);
      else reject(xhr.response ?? { message: `Upload failed (${xhr.status})` });
    };
    xhr.onerror = () =>
      reject({ message: 'The upload did not reach the server. Try again.' });
    xhr.send(form);
  });
}

function UploadRow({ u, onDismiss }: { u: Upload; onDismiss: () => void }) {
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

type Adding = 'note' | 'link' | undefined;

// The ways to add to the case file. Photo opens the camera on a phone
// (capture), File any file from the device; both upload at once.
function AddBar({
  board,
  task,
  step,
  onFiles,
}: {
  board: string;
  task: string;
  step?: string;
  onFiles: (files: File[]) => void;
}) {
  const [adding, setAdding] = useState<Adding>();
  const photo = useRef<HTMLInputElement>(null);
  const file = useRef<HTMLInputElement>(null);
  const picked = (e: ChangeEvent<HTMLInputElement>) => {
    const files = Array.from(e.target.files ?? []);
    e.target.value = '';
    if (files.length) onFiles(files);
  };
  const chip =
    'inline-flex h-9 items-center gap-1.5 rounded-xl px-3 text-sm font-medium text-ink-2 bg-sunken active:bg-hairline';
  return (
    <div className="p-3">
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className={chip}
          onClick={() => photo.current?.click()}
        >
          <IconCamera size={17} aria-hidden /> Photo
        </button>
        <button
          type="button"
          className={chip}
          onClick={() => file.current?.click()}
        >
          <IconPaperclip size={17} aria-hidden /> File
        </button>
        <button
          type="button"
          aria-expanded={adding === 'note'}
          className={`${chip} ${adding === 'note' ? 'ring-2 ring-primary/30' : ''}`}
          onClick={() => setAdding(adding === 'note' ? undefined : 'note')}
        >
          <IconFileText size={17} aria-hidden /> Note
        </button>
        <button
          type="button"
          aria-expanded={adding === 'link'}
          className={`${chip} ${adding === 'link' ? 'ring-2 ring-primary/30' : ''}`}
          onClick={() => setAdding(adding === 'link' ? undefined : 'link')}
        >
          <IconLink size={17} aria-hidden /> Link
        </button>
      </div>
      <input
        ref={photo}
        type="file"
        accept="image/*"
        capture="environment"
        className="hidden"
        aria-label="Take a photo"
        onChange={picked}
      />
      <input
        ref={file}
        type="file"
        multiple
        className="hidden"
        aria-label="Choose files"
        onChange={picked}
      />
      {adding === 'note' && (
        <NewNote
          board={board}
          task={task}
          step={step}
          onDone={() => setAdding(undefined)}
        />
      )}
      {adding === 'link' && (
        <NewLink
          board={board}
          task={task}
          step={step}
          onDone={() => setAdding(undefined)}
        />
      )}
    </div>
  );
}

function NewNote({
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
      className="mt-3 space-y-2.5"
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

function NewLink({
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
      className="mt-3 space-y-2.5"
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
    `rounded-lg px-2.5 py-1 text-sm font-medium ${on ? 'bg-surface text-ink shadow-card' : 'text-ink-3'}`;
  return (
    <div>
      <div className="mb-1.5 inline-flex gap-1 rounded-xl bg-sunken p-1">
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
      <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-sunken text-ink-3">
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
    <li>
      <button
        type="button"
        className="flex w-full items-center gap-3 px-4 py-2.5 text-left hover:bg-sunken/60"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {icon}
        <span className="min-w-0 flex-1">
          <span className="block truncate font-medium">
            {a.title || a.file_name}
          </span>
          <span className="block truncate text-xs text-ink-3">
            {a.kind === 'file' && `${size(a.size)} · `}
            {a.kind === 'link' && a.url && `${a.url} · `}
            {stepTitle && `${stepTitle} · `}
            {a.created_by} · {ago(new Date(a.updated_at), now, tz)}
          </span>
        </span>
        <IconChevronDown
          size={18}
          className={`shrink-0 text-ink-3 transition-transform ${open ? 'rotate-180' : ''}`}
          aria-hidden
        />
      </button>
      {open && (
        <div className="px-4 pb-4">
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
      <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-sunken text-ink-3">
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
      className="size-10 shrink-0 rounded-lg bg-sunken object-cover"
    />
  );
}

function Actions({ children }: { children: ReactNode }) {
  return (
    <div className="mt-3 flex flex-wrap items-center gap-2">{children}</div>
  );
}

const linkBtn =
  'inline-flex h-9 items-center gap-1.5 rounded-xl bg-sunken px-3.5 text-sm font-medium text-ink-2 active:bg-hairline';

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
        <Markdown className="rounded-xl bg-canvas p-3 text-[15px]">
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
          <div className="mt-2 max-h-60 overflow-y-auto rounded-lg bg-surface/70 p-2">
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
          className="flex size-9 items-center justify-center rounded-lg text-ink-2 hover:bg-surface disabled:opacity-30"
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
          className="flex size-9 items-center justify-center rounded-lg text-ink-2 hover:bg-surface disabled:opacity-30"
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
          <Markdown className="rounded-xl bg-canvas p-3 text-[15px]">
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
