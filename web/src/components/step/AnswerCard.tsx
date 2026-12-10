import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { IconSend } from '@tabler/icons-react';
import { $api, splitPath } from '../../api/client';
import { useTimeZone } from '../../api/me';
import { useAfterWrite, useMember } from '../../api/task';
import { ownerText } from '../../task/logic';
import { useNow } from '../../now';
import { ago } from '../../time';
import { Button, ErrorLine } from '../../ui';
import { Avatar } from '../Avatar';
import { Markdown } from '../Markdown';

// A question put to the member: who asked, the prompt, and a box to answer
// in. It is the most important thing on any page it is on, so it is drawn
// in the accent's container, the prompt as large as the page's lead, and
// the answer box is a white field with its button inside it.
export function AnswerCard({
  path,
  title,
  prompt,
  askedBy,
  since,
  to,
  me,
  showTitle,
}: {
  path: string; // the step's path
  title?: string;
  prompt?: string;
  askedBy: string;
  since: string;
  to?: string[];
  me?: string;
  showTitle?: boolean;
}) {
  const tz = useTimeZone();
  const now = useNow();
  const { board, task, step } = splitPath(path);
  const afterWrite = useAfterWrite(board, task);
  const member = useMember(board);
  const [answer, setAnswer] = useState('');
  const send = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/answer',
    { onSuccess: () => afterWrite() }
  );
  const forOthers =
    to && !to.includes(me ?? '') && !to.includes('human') && to.length > 0;

  return (
    <section
      aria-label="Question"
      className="rounded-[26px] bg-primary-soft p-4 sm:p-5"
    >
      <p className="flex items-center gap-2 text-[13px] font-medium text-on-primary-soft">
        <Avatar who={askedBy} member={member(askedBy)} size={22} />
        <span className="min-w-0 truncate">
          {ownerText(askedBy, me) === 'you'
            ? 'You asked'
            : `${askedBy} asks ${forOthers ? '' : 'you'}`}
          {forOthers && ` ${to.map((t) => ownerText(t, me)).join(', ')}`}
        </span>
        <span className="ml-auto shrink-0 font-normal tabular-nums opacity-80">
          {ago(new Date(since), now, tz)}
        </span>
      </p>
      {showTitle && title && step && (
        <Link
          to="/$board/$task/$step"
          params={{ board, task, step }}
          className="mt-3 block text-[13px] font-medium text-on-primary-soft/80 hover:text-on-primary-soft hover:underline"
        >
          {title}
        </Link>
      )}
      {prompt && (
        <Markdown
          className={`text-[17px] leading-[1.5] font-[450] text-ink ${showTitle && title ? 'mt-1' : 'mt-3'}`}
        >
          {prompt}
        </Markdown>
      )}
      <form
        className="mt-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (!answer.trim()) return;
          send.mutate(
            {
              params: { path: { board, task, step: step! } },
              body: { answer },
            },
            { onSuccess: () => setAnswer('') }
          );
        }}
      >
        <label className="sr-only" htmlFor={`answer-${path}`}>
          Your answer
        </label>
        <div className="relative">
          <textarea
            id={`answer-${path}`}
            value={answer}
            onChange={(e) => setAnswer(e.target.value)}
            rows={3}
            placeholder={forOthers ? 'Answer for them…' : 'Your answer…'}
            className="block min-h-28 w-full resize-y rounded-[20px] bg-surface px-4 pt-3 pb-14 text-base text-ink outline-none placeholder:text-ink-3 focus:ring-4 focus:ring-primary/15"
          />
          <Button
            type="submit"
            tone="primary"
            disabled={!answer.trim() || send.isPending}
            className="absolute right-2.5 bottom-2.5"
          >
            <IconSend size={16} aria-hidden />
            {send.isPending ? 'Sending…' : 'Send answer'}
          </Button>
        </div>
        <ErrorLine error={send.error ?? undefined} />
      </form>
    </section>
  );
}
