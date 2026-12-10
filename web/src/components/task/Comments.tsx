import { Link } from '@tanstack/react-router';
import { useRef, useState } from 'react';
import { IconMessagePlus, IconSend } from '@tabler/icons-react';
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
import {
  Button,
  Card,
  ErrorLine,
  Heading,
  HeadingAction,
  inputCls,
} from '../../ui';
import { Fold } from '../Fold';
import { Markdown } from '../Markdown';
import { useComposer } from './hooks';

// The newest few comments are shown, each folded when long; older ones
// are a tap away.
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
      <Fold height={120}>
        <Markdown className="mt-1 text-[15px]">{c.body}</Markdown>
      </Fold>
    </li>
  );
}

export type Posted = schemas['Comment'];

// The step a comment is about, as much of it as writing one needs.
export type CommentStep = Pick<StepSummary, 'slug' | 'state'>;

// Writing a comment: @ opens a list of the board's members to mention.
// About a step that is open or running, a comment that mentions someone
// can also pause the step as a question to them. It opens when asked for
// and closes once posted, handing back what posting did.
export function CommentBox({
  board,
  task,
  step,
  onPosted,
  onCancel,
}: {
  board: string;
  task: string;
  step?: CommentStep; // the comment is about this step, not the whole task
  onPosted: (c: Posted) => void;
  onCancel: () => void;
}) {
  const me = useHandle();
  const members = useBoardMembers(board);
  const afterWrite = useAfterWrite(board, task);
  const ref = useRef<HTMLTextAreaElement>(null);
  const [body, setBody] = useState('');
  const [caret, setCaret] = useState(0);
  const [pause, setPause] = useState(false);
  const post = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/comments',
    {
      onSuccess: (c) => {
        onPosted(c);
        void afterWrite();
      },
    }
  );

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
        <label
          htmlFor={`comment-${task}-${step?.slug ?? ''}`}
          className="sr-only"
        >
          Comment
        </label>
        <textarea
          id={`comment-${task}-${step?.slug ?? ''}`}
          ref={ref}
          rows={3}
          value={body}
          autoFocus
          onChange={(e) => {
            setBody(e.target.value);
            setCaret(e.target.selectionStart);
          }}
          onSelect={(e) => setCaret(e.currentTarget.selectionStart)}
          onKeyDown={(e) => {
            if (matches.length > 0 && (e.key === 'Enter' || e.key === 'Tab')) {
              e.preventDefault();
              pick(matches[0]);
            } else if (e.key === 'Escape' && !body.trim()) {
              onCancel();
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

      <div className="mt-2 flex items-center justify-end gap-2">
        <Button tone="ghost" onClick={onCancel}>
          Cancel
        </Button>
        <Button
          type="submit"
          tone="primary"
          disabled={!body.trim() || post.isPending}
        >
          <IconSend size={16} aria-hidden />
          {pausable && pause ? 'Post and ask' : 'Post'}
        </Button>
      </div>

      <ErrorLine error={post.error} />
    </form>
  );
}

// What posting did: who was told, and which @handles reached nobody.
export function PostedNote({ c }: { c: Posted }) {
  const told = [...(c.mentioned ?? []), ...(c.steered ?? [])];
  return (
    <div className="space-y-0.5 text-sm" role="status">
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

// A part of the page with comments: the newest few, and "Comment" on the
// heading to write one.
export function CommentsCard({
  title = 'Comments',
  board,
  task,
  comments,
  step,
  stepTitle,
}: {
  title?: string;
  board: string;
  task: string;
  comments: Comment[];
  step?: CommentStep; // new comments are about this step
  stepTitle?: (path: string) => string | undefined;
}) {
  const c = useComposer({ board, task, step });
  return (
    <section>
      <Heading
        right={
          !c.open && (
            <HeadingAction onClick={c.start}>
              <IconMessagePlus size={16} aria-hidden /> Comment
            </HeadingAction>
          )
        }
      >
        {title}
      </Heading>
      {comments.length === 0 && !c.box ? (
        <p className="px-1 text-sm text-ink-3">No comments yet.</p>
      ) : (
        <Card className="divide-y divide-hairline overflow-visible">
          <CommentList comments={comments} stepTitle={stepTitle} />
          {c.box}
        </Card>
      )}
    </section>
  );
}
