import { useId, useRef, useState } from 'react';
import { IconPlus } from '@tabler/icons-react';
import { $api } from '../../api/client';
import { useHandle } from '../../api/me';
import { useAfterWrite } from '../../api/task';
import { Button, ErrorLine, inputCls } from '../../ui';
import { OwnerSelect } from './inputs';

// Adds steps one after another: type a title, press Enter, type the next.
// A step a person adds here is for them unless they choose someone else;
// the rest (description, due, after) is set by editing it.
export function AddStep({
  board,
  task,
  section,
  startOpen,
}: {
  board: string;
  task: string;
  section: string;
  startOpen?: boolean;
}) {
  const me = useHandle();
  const uid = useId();
  const afterWrite = useAfterWrite(board, task);
  const [open, setOpen] = useState(!!startOpen);
  const [title, setTitle] = useState('');
  const [owner, setOwner] = useState<string>();
  const input = useRef<HTMLInputElement>(null);
  const add = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps',
    {
      onSuccess: () => {
        setTitle('');
        input.current?.focus();
      },
      onSettled: () => afterWrite(),
    }
  );

  if (!open) {
    return (
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="flex h-10 w-full items-center gap-2.5 rounded-lg px-2.5 text-left text-sm font-medium text-primary hover:bg-primary-soft/60"
      >
        <span className="flex w-[18px] justify-center">
          <IconPlus size={16} stroke={2.25} aria-hidden />
        </span>
        Add a step
      </button>
    );
  }
  return (
    <form
      className="px-2.5 py-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (!title.trim() || add.isPending) return;
        add.mutate({
          params: { path: { board, task } },
          body: {
            title: title.trim(),
            section,
            owner: owner ?? me ?? '',
          },
        });
      }}
    >
      <label htmlFor={`${uid}-title`} className="sr-only">
        New step
      </label>
      <div className="flex gap-2">
        <input
          id={`${uid}-title`}
          ref={input}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Escape') setOpen(false);
          }}
          placeholder="What needs doing?"
          autoFocus={!startOpen}
          enterKeyHint="done"
          className={`${inputCls} min-w-0 flex-1`}
        />
        <Button
          type="submit"
          tone="primary"
          className="h-auto"
          disabled={!title.trim() || add.isPending}
        >
          Add
        </Button>
      </div>
      <div className="mt-2 flex items-center gap-2">
        <label htmlFor={`${uid}-owner`} className="text-sm text-ink-3">
          For
        </label>
        <div className="min-w-0 flex-1 sm:max-w-64">
          <OwnerSelect
            id={`${uid}-owner`}
            board={board}
            value={owner ?? me ?? ''}
            onChange={setOwner}
          />
        </div>
        {!startOpen && (
          <Button tone="ghost" onClick={() => setOpen(false)}>
            Close
          </Button>
        )}
      </div>
      <ErrorLine error={add.error} />
    </form>
  );
}
