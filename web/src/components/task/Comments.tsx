import { Link, useLocation } from '@tanstack/react-router';
import { useEffect, useRef, useState } from 'react';
import { IconSend } from '@tabler/icons-react';
import { $api, splitPath, type schemas } from '../../api/client';
import { useHandle, useTimeZone } from '../../api/me';
import {
  useAfterWrite,
  useBoardMembers,
  useMember,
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
import { Button, ErrorLine, inputCls, Part } from '../../ui';
import { Avatar } from '../Avatar';
import { Fold } from '../Fold';
import { Markdown } from '../Markdown';
import { useComposer } from './hooks';

// The newest few comments are shown, each folded when long; older ones
// are a tap away.
const SHOWN = 3;

// The comments, as a conversation: each by its author's avatar (a person
// round and warm, an agent a cool square), with no rule between them.
export function CommentList({
  comments,
  stepTitle,
  shown = SHOWN,
}: {
  comments: Comment[];
  stepTitle?: (path: string) => string | undefined;
  shown?: number; // how many of the newest show before "Show earlier"
}) {
  const [all, setAll] = useState(false);
  // A link to a comment (#comment-<id>, as a turn line's) shows it even
  // when it is among the earlier ones.
  const hash = useLocation({ select: (l) => l.hash });
  const target = comments.findIndex((c) => hash === `comment-${c.id}`);
  const hidden = all || target >= 0 ? 0 : Math.max(0, comments.length - shown);
  if (comments.length === 0) return null;
  return (
    <ul className="space-y-5">
      {hidden > 0 && (
        <li>
          <button
            type="button"
            onClick={() => setAll(true)}
            className="-ml-2.5 inline-flex h-8 items-center rounded-full px-2.5 text-[13px] font-medium text-ink-2 transition-colors hover:bg-sunken hover:text-ink"
          >
            Show {hidden} earlier
          </button>
        </li>
      )}
      {comments.slice(hidden).map((c) => (
        <CommentRow
          key={c.id}
          c={c}
          stepTitle={stepTitle?.(c.step ?? '')}
          targeted={hash === `comment-${c.id}`}
        />
      ))}
    </ul>
  );
}

function CommentRow({
  c,
  stepTitle,
  targeted,
}: {
  c: Comment;
  stepTitle?: string;
  targeted?: boolean;
}) {
  const tz = useTimeZone();
  const now = useNow();
  const member = useMember(splitPath(c.task).board);
  const step = c.step ? splitPath(c.step) : undefined;
  const row = useRef<HTMLLIElement>(null);
  // The comments arrive after the page, so the browser's own jump to the
  // hash finds nothing; the comment brings itself into view when it comes.
  useEffect(() => {
    if (targeted) row.current?.scrollIntoView({ block: 'center' });
  }, [targeted]);
  return (
    <li
      ref={row}
      id={`comment-${c.id}`}
      className={`flex scroll-mt-20 gap-3 ${targeted ? '-mx-2 rounded-xl px-2 py-1.5 ring-2 ring-primary/40' : ''}`}
    >
      <Avatar
        who={c.author}
        member={member(c.author)}
        size={28}
        className="mt-px"
      />
      <div className="min-w-0 flex-1">
        <p className="flex min-w-0 items-baseline gap-1.5 text-[13px] leading-5 text-ink-3">
          <span className="font-semibold text-ink">{c.author}</span>
          {step && (
            <>
              on
              <Link
                to="/$board/$task/$step"
                params={{
                  board: step.board,
                  task: step.task,
                  step: step.step!,
                }}
                className="min-w-0 truncate font-medium text-ink-2 hover:text-ink hover:underline"
              >
                {stepTitle ?? step.step}
              </Link>
            </>
          )}
          <span aria-hidden>·</span>
          <span className="shrink-0 tabular-nums">
            {ago(new Date(c.created_at), now, tz)}
          </span>
        </p>
        <Fold height={140} fade="from-canvas">
          <Markdown className="mt-0.5 text-[15px] leading-relaxed text-ink">
            {c.body}
          </Markdown>
        </Fold>
      </div>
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
            className="absolute inset-x-0 bottom-full z-10 mb-1 overflow-hidden rounded-2xl bg-surface p-1 shadow-lift"
          >
            {matches.map((m, i) => (
              <li key={m.handle} role="option" aria-selected={i === 0}>
                <button
                  type="button"
                  // Keep the textarea's focus (and the phone's keyboard).
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => pick(m)}
                  className={`flex w-full items-baseline gap-2 rounded-xl px-3 py-2.5 text-left ${i === 0 ? 'bg-sunken' : ''} hover:bg-sunken`}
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
        <label className="mt-2.5 flex items-start gap-2.5 rounded-2xl bg-primary-soft p-3 text-sm text-on-primary-soft">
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

// A part of the page with comments: the newest few, and under them a box
// to write one, which opens into the composer when tapped.
export function CommentsCard({
  title = 'Comments',
  board,
  task,
  comments,
  step,
  stepTitle,
  shown,
}: {
  title?: string;
  board: string;
  task: string;
  comments: Comment[];
  step?: CommentStep; // new comments are about this step
  stepTitle?: (path: string) => string | undefined;
  shown?: number;
}) {
  const me = useHandle();
  const member = useMember(board);
  const c = useComposer({ board, task, step });
  return (
    <Part title={title} count={comments.length || undefined}>
      <CommentList comments={comments} stepTitle={stepTitle} shown={shown} />
      <div className={comments.length > 0 ? 'mt-5' : ''}>
        {c.open ? (
          <div className="rounded-[22px] bg-surface p-3 shadow-lift">
            {c.box}
          </div>
        ) : (
          <>
            {c.box && <div className="mb-3">{c.box}</div>}
            <button
              type="button"
              onClick={c.start}
              className="flex h-11 w-full items-center gap-3 rounded-full bg-sunken pr-4 pl-2 text-left text-[15px] text-ink-3 transition-colors hover:bg-sunken-2"
            >
              {me && <Avatar who={me} member={member(me)} size={28} />}
              Comment, or steer the work…
            </button>
          </>
        )}
      </div>
    </Part>
  );
}
