import { Link } from '@tanstack/react-router';
import { useRef, useState } from 'react';
import { IconSend } from '@tabler/icons-react';
import { $api, splitPath, type schemas } from '../../api/client';
import { useHandle, useTimeZone } from '../../api/me';
import {
  useAfterWrite,
  useBoardMembers,
  type Comment,
  type MemberRef,
  type StepSummary,
} from '../../api/task';
import { useNow } from '../../now';
import {
  canPause,
  completeMention,
  matchMembers,
  mentionQuery,
} from '../../task/logic';
import { ago } from '../../time';
import { Button, Card, ErrorLine, inputCls } from '../../ui';
import { Markdown } from '../Markdown';

// The newest few comments are shown; older ones are a tap away.
const SHOWN = 3;

export function CommentList({
  comments,
  stepTitle,
}: {
  comments: Comment[];
  stepTitle?: (path: string) => string | undefined;
}) {
  const [all, setAll] = useState(false);
  const hidden = all ? 0 : Math.max(0, comments.length - SHOWN);
  if (comments.length === 0) return null;
  return (
    <ul className="divide-y divide-hairline">
      {hidden > 0 && (
        <li>
          <button
            type="button"
            onClick={() => setAll(true)}
            className="w-full px-4 py-2.5 text-left text-sm font-medium text-ink-3 hover:bg-sunken/60"
          >
            Show {hidden} earlier
          </button>
        </li>
      )}
      {comments.slice(hidden).map((c) => (
        <CommentRow key={c.id} c={c} stepTitle={stepTitle?.(c.step ?? '')} />
      ))}
    </ul>
  );
}

function CommentRow({ c, stepTitle }: { c: Comment; stepTitle?: string }) {
  const tz = useTimeZone();
  const now = useNow();
  const step = c.step ? splitPath(c.step) : undefined;
  return (
    <li className="px-4 py-3">
      <p className="flex items-baseline gap-1.5 text-xs text-ink-3">
        <span className="font-semibold text-ink-2">{c.author}</span>
        {step && (
          <>
            on
            <Link
              to="/$board/$task/$step"
              params={{ board: step.board, task: step.task, step: step.step! }}
              className="min-w-0 truncate text-primary hover:underline"
            >
              {stepTitle ?? step.step}
            </Link>
          </>
        )}
        <span className="ml-auto shrink-0 tabular-nums">
          {ago(new Date(c.created_at), now, tz)}
        </span>
      </p>
      <Markdown className="mt-1 text-[15px]">{c.body}</Markdown>
    </li>
  );
}

type Posted = schemas['Comment'];

// Writing a comment: @ opens a list of the board's members to mention.
// About a step that is open or running, a comment that mentions someone
// can also pause the step as a question to them.
export function CommentBox({
  board,
  task,
  steps,
  fixedStep,
}: {
  board: string;
  task: string;
  steps: StepSummary[]; // steps the comment may be about
  fixedStep?: StepSummary; // on a step's page: the comment is about it
}) {
  const me = useHandle();
  const members = useBoardMembers(board);
  const afterWrite = useAfterWrite(board, task);
  const ref = useRef<HTMLTextAreaElement>(null);
  const [body, setBody] = useState('');
  const [caret, setCaret] = useState(0);
  const [stepSlug, setStepSlug] = useState(fixedStep?.slug ?? '');
  const [pause, setPause] = useState(false);
  const [posted, setPosted] = useState<Posted>();
  const post = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/comments',
    {
      onSuccess: (c) => {
        setPosted(c);
        setBody('');
        setPause(false);
        void afterWrite();
      },
    }
  );

  const step = fixedStep ?? steps.find((s) => s.slug === stepSlug);
  const others = members.filter((m) => m.handle !== me);
  const pausable = canPause(
    step?.state,
    body,
    others.map((m) => m.handle)
  );
  const q = mentionQuery(body, caret);
  const matches = q ? matchMembers(others, q.query) : [];

  const pick = (m: MemberRef) => {
    if (!q) return;
    const r = completeMention(body, q.start, caret, m.handle);
    setBody(r.text);
    setCaret(r.caret);
    requestAnimationFrame(() => {
      ref.current?.focus();
      ref.current?.setSelectionRange(r.caret, r.caret);
    });
  };

  return (
    <form
      className="p-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (!body.trim()) return;
        post.mutate({
          params: { path: { board, task } },
          body: {
            body,
            step: step?.slug,
            pause_as_ask: pausable && pause ? true : undefined,
          },
        });
      }}
    >
      <div className="relative">
        <label htmlFor={`comment-${task}`} className="sr-only">
          Comment
        </label>
        <textarea
          id={`comment-${task}`}
          ref={ref}
          rows={2}
          value={body}
          onChange={(e) => {
            setBody(e.target.value);
            setCaret(e.target.selectionStart);
            setPosted(undefined);
          }}
          onSelect={(e) => setCaret(e.currentTarget.selectionStart)}
          onKeyDown={(e) => {
            if (matches.length > 0 && (e.key === 'Enter' || e.key === 'Tab')) {
              e.preventDefault();
              pick(matches[0]);
            }
          }}
          placeholder="Comment, or steer the work. @ to mention someone."
          className={`${inputCls} resize-y`}
        />
        {matches.length > 0 && (
          <ul
            role="listbox"
            aria-label="Members to mention"
            className="absolute inset-x-0 bottom-full z-10 mb-1 overflow-hidden rounded-xl bg-surface shadow-lg ring-1 ring-hairline"
          >
            {matches.map((m, i) => (
              <li key={m.handle} role="option" aria-selected={i === 0}>
                <button
                  type="button"
                  // Keep the textarea's focus (and the phone's keyboard).
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => pick(m)}
                  className={`flex w-full items-baseline gap-2 px-3 py-2.5 text-left ${i === 0 ? 'bg-sunken/70' : ''} hover:bg-sunken`}
                >
                  <span className="font-medium">@{m.handle}</span>
                  <span className="truncate text-sm text-ink-3">
                    {m.display_name}
                    {m.kind === 'agent' && ' · agent'}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>

      <div className="mt-2 flex flex-wrap items-center gap-2">
        {!fixedStep && steps.length > 0 && (
          <select
            value={stepSlug}
            onChange={(e) => setStepSlug(e.target.value)}
            aria-label="About"
            className="h-9 max-w-[60%] min-w-0 truncate rounded-xl border border-hairline bg-surface px-2 text-sm text-ink-2"
          >
            <option value="">About the whole task</option>
            {steps.map((s) => (
              <option key={s.slug} value={s.slug}>
                {s.title}
              </option>
            ))}
          </select>
        )}
        <Button
          type="submit"
          tone="primary"
          className="ml-auto"
          disabled={!body.trim() || post.isPending}
        >
          <IconSend size={16} aria-hidden />
          {pausable && pause ? 'Post and ask' : 'Post'}
        </Button>
      </div>

      {pausable && (
        <label className="mt-2.5 flex items-start gap-2.5 rounded-xl bg-primary-soft/60 p-2.5 text-sm text-on-primary-soft">
          <input
            type="checkbox"
            checked={pause}
            onChange={(e) => setPause(e.target.checked)}
            className="mt-0.5 size-4 accent-primary"
          />
          <span>
            Also pause this step as waiting on them, until they answer.
          </span>
        </label>
      )}

      <ErrorLine error={post.error} />
      {posted && <PostedNote c={posted} />}
    </form>
  );
}

// What posting did: who was told, and which @handles reached nobody.
function PostedNote({ c }: { c: Posted }) {
  const told = [...(c.mentioned ?? []), ...(c.steered ?? [])];
  return (
    <div className="mt-2 space-y-0.5 text-sm" role="status">
      <p className="text-ink-3">
        Posted
        {told.length > 0 &&
          `; ${told.map((h) => `@${h}`).join(', ')} will see it`}
        {c.asked && ', and the step waits on their answer'}.
      </p>
      {c.ignored && c.ignored.length > 0 && (
        <p className="text-on-warn-soft">
          {c.ignored.map((h) => `@${h}`).join(', ')}{' '}
          {c.ignored.length === 1 ? 'is' : 'are'} not on this board, so nobody
          was told.
        </p>
      )}
    </div>
  );
}

export function CommentsCard({
  board,
  task,
  comments,
  steps,
  fixedStep,
  stepTitle,
}: {
  board: string;
  task: string;
  comments: Comment[];
  steps: StepSummary[];
  fixedStep?: StepSummary;
  stepTitle?: (path: string) => string | undefined;
}) {
  return (
    <Card className="overflow-visible">
      <CommentList comments={comments} stepTitle={stepTitle} />
      <div className={comments.length > 0 ? 'border-t border-hairline' : ''}>
        <CommentBox
          board={board}
          task={task}
          steps={steps}
          fixedStep={fixedStep}
        />
      </div>
    </Card>
  );
}
