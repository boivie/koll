import { useId, useMemo, useState } from 'react';
import {
  IconAlertTriangle,
  IconCheck,
  IconPlus,
  IconX,
} from '@tabler/icons-react';
import { $api, errCode, splitPath } from '../../api/client';
import { useHandle, useTimeZone } from '../../api/me';
import {
  useAfterWrite,
  type Param,
  type Section,
  type Step,
} from '../../api/task';
import { laterSteps } from '../../task/logic';
import { paramEdits } from '../../task/params';
import type { StepKind } from '../../task/waits';
import { inputTime } from '../../time';
import { Button, ErrorLine, inputCls } from '../../ui';
import { DueInput, FormRow, OwnerSelect } from './inputs';

type Draft = {
  kind: StepKind;
  within: string;
  every: string;
  for: string;
  title: string;
  description: string;
  owner: string;
  due: string;
  after: string[]; // step paths
  section: string;
  rework: ReworkDraft[];
  params: Param[]; // in order; a row without a key is left out
};

type ReworkStep = NonNullable<Step['rework']>[number];

// A step of the prepared rework, as the form holds it: its title and
// owner, and the entry it began as, whose description, kind and fields
// stay with it.
type ReworkDraft = { title: string; owner: string; from?: ReworkStep };

// reworkOf is the prepared rework the drafts make. An entry keeps what the
// form does not show; retitled, it leaves its slug behind, so the steps it
// adds are named by the new title.
function reworkOf(drafts: ReworkDraft[]): ReworkStep[] {
  return drafts
    .filter((r) => r.title.trim())
    .map((r) => {
      const title = r.title.trim();
      const owner = r.owner || undefined;
      if (!r.from) return { title, owner };
      if (title === r.from.title) return { ...r.from, owner };
      return { ...r.from, slug: undefined, title, owner };
    });
}

const sameRework = (a: ReworkDraft[], b: ReworkDraft[]) =>
  JSON.stringify(reworkOf(a)) === JSON.stringify(reworkOf(b));

function draftOf(step: Step, tz: string): Draft {
  return {
    kind: step.kind,
    within: step.within ?? '',
    every: step.every ?? '',
    for: step.for ?? '',
    title: step.title,
    description: step.description,
    owner: step.owner ?? '',
    due: step.due ? inputTime(new Date(step.due), tz) : '',
    after: step.after.map((a) => a.path),
    section: step.section,
    rework: (step.rework ?? []).map((r) => ({
      title: r.title,
      owner: r.owner ?? '',
      from: r,
    })),
    params: step.params,
  };
}

const sameSet = (a: string[], b: string[]) =>
  a.length === b.length && a.every((x) => b.includes(x));

// Edits a step's title, description, owner, due, the steps it comes after
// and its section; before its first turn, its kind and, for a wait or a
// timer, how long after its turn it is due or lasts; how often a wait
// step's owner looks; its params, unless it is a timer; and its rework,
// what a push back adds in front of it, unless it is a timer or is itself
// in a round. Only what changed is sent, against the version read when
// editing began; if someone changed the step meanwhile the editor keeps
// what the person typed and offers to save it over the newer step.
export function StepEditor({
  step,
  sections,
  onClose,
}: {
  step: Step;
  sections: Section[];
  onClose: () => void;
}) {
  const tz = useTimeZone();
  const uid = useId();
  const { board, task, step: slug } = splitPath(step.path);
  const path = { board, task, step: slug! };
  const afterWrite = useAfterWrite(board, task);
  const [base, setBase] = useState(() => ({
    version: step.version,
    draft: draftOf(step, tz),
  }));
  const [d, setD] = useState<Draft>(base.draft);
  const [error, setError] = useState<unknown>();
  const [saving, setSaving] = useState(false);
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) =>
    setD((x) => ({ ...x, [k]: v }));

  const update = $api.useMutation(
    'patch',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}'
  );
  const move = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/move'
  );

  const conflict = errCode(error) === 'conflict';
  const changed =
    d.title !== base.draft.title ||
    d.description !== base.draft.description ||
    d.owner !== base.draft.owner ||
    d.due !== base.draft.due ||
    d.kind !== base.draft.kind ||
    d.within !== base.draft.within ||
    d.every !== base.draft.every ||
    d.for !== base.draft.for ||
    !sameSet(d.after, base.draft.after) ||
    d.section !== base.draft.section ||
    !sameRework(d.rework, base.draft.rework) ||
    paramEdits(base.draft.params, d.params).length > 0;

  // save sends what differs from b, the step as read at version.
  const save = async (version: number, b: Draft) => {
    setSaving(true);
    setError(undefined);
    try {
      const body: Record<string, unknown> = { version };
      if (d.title.trim() !== b.title) body.title = d.title.trim();
      if (d.description !== b.description) body.description = d.description;
      if (d.owner !== b.owner) body.owner = d.owner;
      if (d.kind !== b.kind) body.kind = d.kind;
      if (d.due.trim() !== b.due) body.due = d.due.trim();
      if (d.within.trim() !== b.within) body.within = d.within.trim();
      if (d.every.trim() !== b.every) body.every = d.every.trim();
      if (d.for.trim() !== b.for) body.for = d.for.trim();
      if (!sameSet(d.after, b.after)) {
        body.after = d.after.map((p) => splitPath(p).step!);
      }
      if (!sameRework(d.rework, b.rework)) body.rework = reworkOf(d.rework);
      const params = paramEdits(b.params, d.params);
      if (params.length > 0) body.params = params;
      if (Object.keys(body).length > 1) {
        await update.mutateAsync({ params: { path }, body });
      }
      if (d.section !== b.section) {
        await move.mutateAsync({
          params: { path },
          body: { section: d.section },
        });
      }
      onClose();
    } catch (err) {
      setError(err);
    } finally {
      setSaving(false);
      void afterWrite();
    }
  };

  return (
    <form
      className="space-y-3 rounded-[22px] bg-surface p-3.5 shadow-lift"
      onSubmit={(e) => {
        e.preventDefault();
        if (d.title.trim()) void save(base.version, base.draft);
      }}
    >
      <FormRow label="Title" htmlFor={`${uid}-title`}>
        <input
          id={`${uid}-title`}
          value={d.title}
          onChange={(e) => set('title', e.target.value)}
          className={inputCls}
        />
      </FormRow>
      <FormRow
        label="Description"
        htmlFor={`${uid}-desc`}
        hint="Markdown. Say what to do and when it is done."
      >
        <textarea
          id={`${uid}-desc`}
          rows={4}
          value={d.description}
          onChange={(e) => set('description', e.target.value)}
          className={`${inputCls} resize-y`}
        />
      </FormRow>
      {!step.started_at && (
        <FormRow label="Kind" htmlFor={`${uid}-kind`}>
          <select
            id={`${uid}-kind`}
            value={d.kind}
            onChange={(e) => set('kind', e.target.value as StepKind)}
            className={inputCls}
          >
            <option value="work">Step: something a member does</option>
            <option value="wait">Wait: something outside happens</option>
            <option value="timer">Timer: time passes</option>
          </select>
        </FormRow>
      )}
      <div className="grid gap-3 sm:grid-cols-2">
        {d.kind !== 'timer' && (
          <FormRow
            label={d.kind === 'wait' ? 'Who looks' : 'For'}
            htmlFor={`${uid}-owner`}
          >
            <OwnerSelect
              id={`${uid}-owner`}
              board={board}
              value={d.owner}
              onChange={(v) => set('owner', v)}
            />
          </FormRow>
        )}
        {sections.length > 1 && (
          <FormRow label="Section" htmlFor={`${uid}-section`}>
            <select
              id={`${uid}-section`}
              value={d.section}
              onChange={(e) => set('section', e.target.value)}
              className={inputCls}
            >
              {sections.map((s) => (
                <option key={s.slug} value={s.slug}>
                  {s.title}
                </option>
              ))}
            </select>
          </FormRow>
        )}
      </div>
      {d.kind !== 'work' && !step.started_at && (
        <div className="grid gap-3 sm:grid-cols-2">
          <FormRow
            label={d.kind === 'wait' ? 'Due after its turn' : 'Lasts'}
            htmlFor={`${uid}-span`}
            hint="Counted from when the steps before it are finished, such as 5d."
          >
            <input
              id={`${uid}-span`}
              value={d.kind === 'wait' ? d.within : d.for}
              onChange={(e) =>
                set(d.kind === 'wait' ? 'within' : 'for', e.target.value)
              }
              placeholder="5d"
              className={inputCls}
            />
          </FormRow>
        </div>
      )}
      {d.kind === 'wait' && (
        <FormRow
          label="Look every"
          htmlFor={`${uid}-every`}
          hint="Its owner is asked to look this often until its due."
        >
          <input
            id={`${uid}-every`}
            value={d.every}
            onChange={(e) => set('every', e.target.value)}
            placeholder="Optional, such as 2d"
            className={inputCls}
          />
        </FormRow>
      )}
      <FormRow
        label={d.kind === 'timer' ? 'Until' : 'Due'}
        htmlFor={`${uid}-due`}
      >
        <DueInput
          id={`${uid}-due`}
          value={d.due}
          onChange={(v) => set('due', v)}
        />
      </FormRow>
      <AfterPicker
        sections={sections}
        self={step.path}
        value={d.after}
        onChange={(v) => set('after', v)}
      />
      {d.kind !== 'timer' && (
        <ParamsEditor value={d.params} onChange={(v) => set('params', v)} />
      )}
      {d.kind !== 'timer' && !step.round && (
        <ReworkEditor
          board={board}
          value={d.rework}
          onChange={(v) => set('rework', v)}
        />
      )}

      {conflict ? (
        <div className="rounded-2xl bg-warn-soft px-4 py-3 text-sm text-on-warn-soft">
          <p className="flex items-center gap-1.5 font-medium">
            <IconAlertTriangle size={16} aria-hidden />
            Someone changed this step while you were editing
          </p>
          <p className="mt-1">
            Your changes were not saved. The step now reads “{step.title}”.
          </p>
          <div className="mt-2 flex flex-wrap gap-2">
            <Button
              tone="primary"
              disabled={saving}
              onClick={() => {
                // Save what the person typed over the newer step, sending
                // only what differs from it.
                const next = {
                  version: step.version,
                  draft: draftOf(step, tz),
                };
                setBase(next);
                void save(next.version, next.draft);
              }}
            >
              Save mine
            </Button>
            <Button
              tone="ghost"
              onClick={() => {
                const next = {
                  version: step.version,
                  draft: draftOf(step, tz),
                };
                setBase(next);
                setD(next.draft);
                setError(undefined);
              }}
            >
              Take the newer step
            </Button>
          </div>
        </div>
      ) : (
        error !== undefined && <ErrorLine error={error} />
      )}

      {!conflict && (
        <div className="flex gap-2">
          <Button
            type="submit"
            tone="primary"
            disabled={!changed || !d.title.trim() || saving}
          >
            <IconCheck size={16} aria-hidden />
            {saving ? 'Saving…' : 'Save'}
          </Button>
          <Button tone="ghost" onClick={onClose}>
            Cancel
          </Button>
        </div>
      )}
    </form>
  );
}

// Which steps this one comes after: a checklist of the task's other steps,
// grouped by section, leaving out the steps that come after it (choosing
// one would make a loop). Chosen steps are listed first as removable chips.
export function AfterPicker({
  sections,
  self,
  value,
  onChange,
}: {
  sections: Section[];
  self?: string;
  value: string[];
  onChange: (v: string[]) => void;
}) {
  const [open, setOpen] = useState(false);
  const all = useMemo(() => sections.flatMap((s) => s.steps), [sections]);
  const later = useMemo(
    () => (self ? laterSteps(all, self) : new Set<string>()),
    [all, self]
  );
  const title = (p: string) => all.find((s) => s.path === p)?.title ?? p;
  const choosable = (p: string) => p !== self && !later.has(p);
  const toggle = (p: string) =>
    onChange(value.includes(p) ? value.filter((x) => x !== p) : [...value, p]);
  const grouped = sections.length > 1;

  return (
    <div>
      <p className="mb-1 text-sm font-medium text-ink-2">Comes after</p>
      <div className="flex flex-wrap items-center gap-1.5">
        {value.length === 0 && (
          <span className="text-sm text-ink-3">
            Nothing: it can start any time.
          </span>
        )}
        {value.map((p) => (
          <span
            key={p}
            className="inline-flex max-w-full items-center gap-1 rounded-full bg-primary-soft py-0.5 pr-1 pl-2.5 text-sm text-on-primary-soft"
          >
            <span className="truncate">{title(p)}</span>
            <button
              type="button"
              aria-label={`No longer after ${title(p)}`}
              onClick={() => toggle(p)}
              className="flex size-6 items-center justify-center rounded-full hover:bg-white/60"
            >
              <IconX size={14} aria-hidden />
            </button>
          </span>
        ))}
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="rounded-full px-2.5 py-1 text-sm font-medium text-primary hover:bg-primary-soft"
        >
          {open ? 'Done choosing' : 'Choose steps'}
        </button>
      </div>
      {open && (
        <div className="mt-2 max-h-72 overflow-y-auto rounded-2xl bg-sunken/60 p-1">
          {sections.map((s) => {
            const steps = s.steps.filter((x) => x.path !== self);
            if (steps.length === 0) return null;
            return (
              <div key={s.slug}>
                {grouped && (
                  <p className="sticky top-0 bg-sunken px-3 py-1.5 text-[13px] font-semibold text-ink-2">
                    {s.title}
                  </p>
                )}
                {steps.map((x) => {
                  const ok = choosable(x.path);
                  return (
                    <label
                      key={x.path}
                      className={`flex items-center gap-2.5 px-3 py-2.5 text-[15px] ${ok ? 'cursor-pointer hover:bg-sunken/60' : 'text-ink-3'}`}
                    >
                      <input
                        type="checkbox"
                        className="size-4 accent-primary"
                        checked={value.includes(x.path)}
                        disabled={!ok}
                        onChange={() => toggle(x.path)}
                      />
                      <span className="min-w-0 flex-1 truncate">{x.title}</span>
                      {!ok && (
                        <span className="shrink-0 text-xs">
                          comes after this
                        </span>
                      )}
                    </label>
                  );
                })}
              </div>
            );
          })}
          {all.length <= 1 && (
            <p className="px-3 py-2.5 text-sm text-ink-3">
              There are no other steps yet.
            </p>
          )}
        </div>
      )}
    </div>
  );
}

// A step's params: its inputs, each a key and one line of text, such as
// the pull request a watcher follows (pr_url). Rows keep their order; a
// new one goes last.
function ParamsEditor({
  value,
  onChange,
}: {
  value: Param[];
  onChange: (v: Param[]) => void;
}) {
  const set = (i: number, p: Partial<Param>) =>
    onChange(value.map((x, j) => (j === i ? { ...x, ...p } : x)));
  return (
    <fieldset>
      <legend className="text-sm font-medium text-ink-2">Params</legend>
      <p className="text-xs text-ink-3">
        What whoever works or watches this step reads, such as the pull request
        a watcher follows. Koll keeps them; it never reads them.
      </p>
      {value.length > 0 && (
        <ul className="mt-1.5 space-y-2">
          {value.map((p, i) => (
            <li
              key={i}
              className="grid grid-cols-[7rem_minmax(0,1fr)_auto] gap-1.5 sm:grid-cols-[11rem_minmax(0,1fr)_auto]"
            >
              <input
                value={p.key}
                onChange={(e) => set(i, { key: e.target.value })}
                aria-label={`Param ${i + 1} key`}
                placeholder={i === 0 ? 'pr_url' : 'key'}
                spellCheck={false}
                autoCapitalize="none"
                className={`${inputCls} font-mono text-sm`}
              />
              <input
                value={p.value}
                onChange={(e) => set(i, { value: e.target.value })}
                aria-label={`Param ${i + 1} value`}
                placeholder={
                  i === 0 ? 'https://github.com/acme/app/pull/212' : 'value'
                }
                spellCheck={false}
                autoCapitalize="none"
                className={`${inputCls} font-mono text-sm`}
              />
              <button
                type="button"
                aria-label={`Remove param ${i + 1}`}
                title="Remove"
                onClick={() => onChange(value.filter((_, j) => j !== i))}
                className="flex size-10 items-center justify-center rounded-full text-ink-3 transition-colors hover:bg-sunken hover:text-ink"
              >
                <IconX size={17} aria-hidden />
              </button>
            </li>
          ))}
        </ul>
      )}
      <Button
        tone="ghost"
        className="mt-1 -ml-2"
        onClick={() => onChange([...value, { key: '', value: '' }])}
      >
        <IconPlus size={16} aria-hidden /> Add a param
      </Button>
    </fieldset>
  );
}

// The prepared rework: the steps every push back of this step puts in
// front of it, one after another, so the plan says what follows a no
// before one comes. Each is a title and whose step it is.
function ReworkEditor({
  board,
  value,
  onChange,
}: {
  board: string;
  value: ReworkDraft[];
  onChange: (v: ReworkDraft[]) => void;
}) {
  const me = useHandle();
  const set = (i: number, r: Partial<ReworkDraft>) =>
    onChange(value.map((x, j) => (j === i ? { ...x, ...r } : x)));
  return (
    <fieldset>
      <legend className="text-sm font-medium text-ink-2">Rework</legend>
      <p className="text-xs text-ink-3">
        {value.length > 0
          ? 'When this step comes back no, these go in front of it, one after another, and its turn comes again when they are done.'
          : 'What goes in front of this step when it comes back no. With none, it is held and the driver says what follows.'}
      </p>
      {value.length > 0 && (
        <ul className="mt-1.5 space-y-2">
          {value.map((r, i) => (
            <li
              key={i}
              className="grid grid-cols-[minmax(0,1fr)_auto] gap-1.5 sm:grid-cols-[minmax(0,1fr)_11rem_auto]"
            >
              <input
                value={r.title}
                onChange={(e) => set(i, { title: e.target.value })}
                aria-label={`Rework step ${i + 1}`}
                placeholder="Address the review"
                className={`${inputCls} max-sm:col-span-2`}
              />
              <OwnerSelect
                board={board}
                value={r.owner}
                onChange={(owner) => set(i, { owner })}
              />
              <button
                type="button"
                aria-label={`Remove rework step ${i + 1}`}
                title="Remove"
                onClick={() => onChange(value.filter((_, j) => j !== i))}
                className="flex size-10 items-center justify-center rounded-full text-ink-3 transition-colors hover:bg-sunken hover:text-ink"
              >
                <IconX size={17} aria-hidden />
              </button>
            </li>
          ))}
        </ul>
      )}
      <Button
        tone="ghost"
        className="mt-1 -ml-2"
        onClick={() => onChange([...value, { title: '', owner: me ?? '' }])}
      >
        <IconPlus size={16} aria-hidden /> Add a rework step
      </Button>
    </fieldset>
  );
}
