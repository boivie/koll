import { useRef, useState, type ChangeEvent } from 'react';
import {
  IconCamera,
  IconFileText,
  IconLink,
  IconPaperclip,
} from '@tabler/icons-react';
import { useAfterWrite, type Artifact } from '../../api/task';
import type { MenuItem } from '../../ui';
import { NewLink, NewNote, UploadRow, type Upload } from './Artifacts';
import {
  CommentBox,
  PostedNote,
  type CommentStep,
  type Posted,
} from './Comments';

type Adding = 'note' | 'link' | undefined;

// useAddToCaseFile is the ways to add to a case file, as menu items, and
// what they open: the note or link form and the uploads under way. Photo
// opens the camera on a phone (capture), File any file from the device;
// both upload at once.
export function useAddToCaseFile({
  board,
  task,
  step,
}: {
  board: string;
  task: string;
  step?: string;
}) {
  const [adding, setAdding] = useState<Adding>();
  const [uploads, setUploads] = useState<Upload[]>([]);
  const afterWrite = useAfterWrite(board, task);
  const photo = useRef<HTMLInputElement>(null);
  const file = useRef<HTMLInputElement>(null);

  const send = async (files: File[]) => {
    for (const f of files) {
      const id = `${Date.now()}-${Math.random()}`;
      setUploads((u) => [...u, { id, name: f.name, progress: 0 }]);
      try {
        await uploadFile({ board, task, step, file: f }, (p) =>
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
  const picked = (e: ChangeEvent<HTMLInputElement>) => {
    const files = Array.from(e.target.files ?? []);
    e.target.value = '';
    if (files.length) void send(files);
  };

  const items: MenuItem[] = [
    {
      label: 'Take a photo',
      icon: <IconCamera size={18} />,
      onSelect: () => photo.current?.click(),
    },
    {
      label: 'Upload a file',
      icon: <IconPaperclip size={18} />,
      onSelect: () => file.current?.click(),
    },
    {
      label: 'Write a note',
      icon: <IconFileText size={18} />,
      onSelect: () => setAdding('note'),
    },
    {
      label: 'Add a link',
      icon: <IconLink size={18} />,
      onSelect: () => setAdding('link'),
    },
  ];

  // The hidden pickers Photo and File open: they must stay mounted.
  const inputs = (
    <>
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
    </>
  );
  // What is being added, if anything: uploads under way and the open form.
  const pending =
    uploads.length > 0 || adding ? (
      <div className="divide-y divide-hairline">
        {uploads.length > 0 && (
          <ul className="divide-y divide-hairline">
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
    ) : null;
  return { items, inputs, pending };
}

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

// useComposer is whether a comment is being written, and what the last
// one posted did; `box` is the box while it is open, else that note.
export function useComposer({
  board,
  task,
  step,
}: {
  board: string;
  task: string;
  step?: CommentStep;
}) {
  const [open, setOpen] = useState(false);
  const [posted, setPosted] = useState<Posted>();
  const box = open ? (
    <CommentBox
      board={board}
      task={task}
      step={step}
      onPosted={(c) => {
        setPosted(c);
        setOpen(false);
      }}
      onCancel={() => setOpen(false)}
    />
  ) : posted ? (
    <div className="px-4 py-3">
      <PostedNote c={posted} />
    </div>
  ) : null;
  return {
    open,
    start: () => {
      setPosted(undefined);
      setOpen(true);
    },
    box,
  };
}
