import { useState } from 'react';
import { IconAlertTriangle, IconPencil } from '@tabler/icons-react';
import { $api, errCode, splitPath } from '../../api/client';
import { useTimeZone } from '../../api/me';
import { useAfterWrite, type Field, type Step } from '../../api/task';
import { useNow } from '../../now';
import { moment } from '../../time';
import { Button, ErrorLine, inputCls } from '../../ui';
import { isLinkKey } from '../../links';
import { LinkedText } from '../LinkedText';

export type Drafts = Record<string, string>;

// A step's fields. While the step is unfinished, an empty field is an input
// whose text is sent with "Mark done"; a filled field shows its value and
// can be changed on its own (on a done step too: humans may correct one).
//
// A draft left over for a field that is now filled with something else is
// a conflict: someone filled or changed it meanwhile. The row shows the
// newer value beside the draft and lets the person reapply theirs.
export function Fields({
  step,
  drafts,
  setDraft,
  missing,
}: {
  step: Step;
  drafts: Drafts;
  setDraft: (key: string, value: string | undefined) => void;
  missing: string[];
}) {
  const unfinished = step.state !== 'done' && step.state !== 'dropped';
  if (step.fields.length === 0) return null;
  return (
    <div className="divide-y divide-hairline">
      {step.fields.map((f) =>
        f.value === undefined && unfinished ? (
          <EmptyField
            key={f.key}
            field={f}
            value={drafts[f.key] ?? ''}
            onChange={(v) => setDraft(f.key, v)}
            missing={missing.includes(f.key)}
          />
        ) : (
          <FilledField
            key={f.key}
            step={step}
            field={f}
            draft={drafts[f.key]}
            setDraft={(v) => setDraft(f.key, v)}
          />
        )
      )}
    </div>
  );
}

function Label({ field }: { field: Field }) {
  return (
    <span className="text-sm font-medium text-ink-2">
      {field.label || field.key}
      {!field.required && (
        <span className="ml-1.5 font-normal text-ink-3">optional</span>
      )}
    </span>
  );
}

// The input for a field's value: one line for a link (a key ending in
// _url), which the server takes only as a URL, and free text otherwise.
function ValueInput({
  fieldKey,
  rows,
  value,
  onChange,
  className,
  placeholder,
  ...rest
}: {
  fieldKey: string;
  rows: number;
  value: string;
  onChange: (v: string) => void;
  className: string;
  placeholder?: string;
  id?: string;
  autoFocus?: boolean;
  'aria-invalid'?: boolean;
}) {
  if (isLinkKey(fieldKey)) {
    return (
      <input
        type="url"
        inputMode="url"
        autoCapitalize="off"
        autoCorrect="off"
        spellCheck={false}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder="https://…"
        className={className}
        {...rest}
      />
    );
  }
  return (
    <textarea
      rows={rows}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      placeholder={placeholder}
      className={`${className} resize-y`}
      {...rest}
    />
  );
}

function EmptyField({
  field,
  value,
  onChange,
  missing,
}: {
  field: Field;
  value: string;
  onChange: (v: string) => void;
  missing: boolean;
}) {
  const id = `field-${field.key}`;
  return (
    <div className="py-3 first:pt-0 last:pb-0">
      <label htmlFor={id} className="block">
        <Label field={field} />
      </label>
      <ValueInput
        fieldKey={field.key}
        id={id}
        rows={2}
        value={value}
        onChange={onChange}
        placeholder={field.required ? 'Needed to finish the step' : ''}
        aria-invalid={missing || undefined}
        className={`${inputCls} mt-1.5 ${missing && !value.trim() ? 'border-err ring-2 ring-err/20' : ''}`}
      />
      {missing && !value.trim() && (
        <p className="mt-1 text-sm text-err">
          Fill this in to mark the step done.
        </p>
      )}
    </div>
  );
}

function FilledField({
  step,
  field,
  draft,
  setDraft,
}: {
  step: Step;
  field: Field;
  draft: string | undefined;
  setDraft: (v: string | undefined) => void;
}) {
  const tz = useTimeZone();
  const now = useNow();
  const [editing, setEditing] = useState<string>();
  // The version the value being edited was read at: the step is reread as
  // others change it, and saving against the newer version would overwrite
  // their change unseen.
  const [base, setBase] = useState(step.version);
  const { board, task, step: slug } = splitPath(step.path);
  const afterWrite = useAfterWrite(board, task);
  const save = $api.useMutation(
    'put',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/fields/{key}',
    { onSettled: () => afterWrite() }
  );

  const put = (value: string, version: number) =>
    save.mutate(
      {
        params: { path: { board, task, step: slug!, key: field.key } },
        body: { value, version },
      },
      {
        onSuccess: () => {
          setEditing(undefined);
          setDraft(undefined);
        },
        onError: (err) => {
          // Keep what the person wrote; the row shows it against the
          // newer value once the step is read again.
          if (errCode(err) === 'conflict') {
            setEditing(undefined);
            setDraft(value);
          }
        },
      }
    );

  const conflict =
    draft !== undefined && draft.trim() !== '' && draft !== field.value;

  return (
    <div className="py-3 first:pt-0 last:pb-0">
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <Label field={field} />
        </div>
        {editing === undefined && (
          <button
            type="button"
            onClick={() => {
              setBase(step.version);
              setEditing(field.value ?? '');
            }}
            className="-my-1 flex size-8 items-center justify-center rounded-full text-ink-3 hover:bg-sunken"
            aria-label={`Edit ${field.label || field.key}`}
          >
            <IconPencil size={16} />
          </button>
        )}
      </div>
      {editing !== undefined ? (
        <form
          className="mt-1.5"
          onSubmit={(e) => {
            e.preventDefault();
            if (editing.trim()) put(editing, base);
          }}
        >
          <ValueInput
            fieldKey={field.key}
            rows={3}
            value={editing}
            onChange={setEditing}
            className={inputCls}
            autoFocus
          />
          <div className="mt-2 flex gap-2">
            <Button
              type="submit"
              tone="primary"
              disabled={!editing.trim() || save.isPending}
            >
              Save
            </Button>
            <Button tone="ghost" onClick={() => setEditing(undefined)}>
              Cancel
            </Button>
          </div>
          {errCode(save.error) !== 'conflict' && (
            <ErrorLine error={save.error} />
          )}
        </form>
      ) : field.value !== undefined ? (
        <>
          <p className="mt-1 text-[15px] break-words whitespace-pre-wrap text-ink">
            <LinkedText text={field.value} />
          </p>
          {field.filled_by && (
            <p className="mt-0.5 text-xs text-ink-3">
              {field.filled_by}
              {field.filled_at &&
                ` · ${moment(new Date(field.filled_at), now, tz)}`}
            </p>
          )}
        </>
      ) : (
        <p className="mt-1 text-sm text-ink-3">Not filled</p>
      )}

      {conflict && editing === undefined && (
        <div className="mt-2 rounded-2xl bg-warn-soft px-4 py-3 text-sm text-on-warn-soft">
          <p className="flex items-center gap-1.5 font-medium">
            <IconAlertTriangle size={16} aria-hidden />
            Changed while you were writing
          </p>
          <p className="mt-1">
            The value above is the newer one. Yours was not saved:
          </p>
          <p className="mt-1 rounded-xl bg-surface/70 px-2.5 py-1.5 whitespace-pre-wrap text-ink">
            {draft}
          </p>
          <div className="mt-2 flex gap-2">
            <Button
              tone="primary"
              disabled={save.isPending}
              onClick={() => put(draft, step.version)}
            >
              Use mine
            </Button>
            <Button tone="ghost" onClick={() => setDraft(undefined)}>
              Keep the newer one
            </Button>
          </div>
          {errCode(save.error) !== 'conflict' && (
            <ErrorLine error={save.error} />
          )}
        </div>
      )}
    </div>
  );
}
