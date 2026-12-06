import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { IconMessageQuestion, IconSend } from '@tabler/icons-react';
import { $api, splitPath } from '../../api/client';
import { useTimeZone } from '../../api/me';
import { useAfterWrite } from '../../api/task';
import { ownerText } from '../../task/logic';
import { useNow } from '../../now';
import { ago } from '../../time';
import { Button, ErrorLine, inputCls } from '../../ui';
import { Markdown } from '../Markdown';

// A question put to the member: who asked, the prompt, and a box to answer
// in. It is the most important thing on any page it is on, so it is drawn
// in the accent colour and its button is the tallest.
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
      className="rounded-2xl bg-primary-soft p-4 ring-1 ring-primary/15"
    >
      <p className="flex items-center gap-1.5 text-xs font-semibold tracking-wide text-on-primary-soft uppercase">
        <IconMessageQuestion size={16} aria-hidden />
        {ownerText(askedBy, me) === 'you' ? 'You asked' : `${askedBy} asks`}
        {forOthers && ` ${to.map((t) => ownerText(t, me)).join(', ')}`}
        <span className="ml-auto font-normal tracking-normal normal-case tabular-nums">
          {ago(new Date(since), now, tz)}
        </span>
      </p>
      {showTitle && title && step && (
        <Link
          to="/$board/$task/$step"
          params={{ board, task, step }}
          className="mt-1.5 block font-medium text-ink hover:underline"
        >
          {title}
        </Link>
      )}
      {prompt && (
        <Markdown className="mt-2 text-[15px] text-ink">{prompt}</Markdown>
      )}
      <form
        className="mt-3"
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
        <textarea
          id={`answer-${path}`}
          value={answer}
          onChange={(e) => setAnswer(e.target.value)}
          rows={3}
          placeholder={forOthers ? 'Answer for them…' : 'Your answer…'}
          className={`${inputCls} min-h-24 resize-y`}
        />
        <Button
          type="submit"
          tone="primary"
          big
          disabled={!answer.trim() || send.isPending}
          className="mt-2 w-full"
        >
          <IconSend size={18} aria-hidden />
          {send.isPending ? 'Sending…' : 'Send answer'}
        </Button>
        <ErrorLine error={send.error ?? undefined} />
      </form>
    </section>
  );
}
