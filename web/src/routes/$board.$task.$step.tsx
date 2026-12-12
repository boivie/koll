import { createFileRoute, Link } from '@tanstack/react-router';
import { useState } from 'react';
import { IconArrowLeft, IconPencil } from '@tabler/icons-react';
import { errCode } from '../api/client';
import { useHandle, useTimeZone } from '../api/me';
import { PresenceProvider } from '../components/PresenceProvider';
import { useMember, useStep, useTask, type Step } from '../api/task';
import { doer, ownerText, status } from '../task/logic';
import { NotFound } from '../components/NotFound';
import { StepEditor } from '../components/plan/StepEditor';
import { StepBody } from '../components/step/StepBody';
import { StateIcon } from '../components/step/StepState';
import { Avatar, Name } from '../components/Avatar';
import { BoardMark, BoardWash } from '../components/BoardMark';
import { boardHue } from '../boards';
import { CommentsCard } from '../components/task/Comments';
import { useNow } from '../now';
import { dueText, moment } from '../time';
import { ErrorNote, Loading, Pill } from '../ui';

export const Route = createFileRoute('/$board/$task/$step')({
  component: StepPage,
});

function StepPage() {
  const { board, task, step } = Route.useParams();
  const q = useStep(board, task, step);
  if (errCode(q.error) === 'not_found') return <NotFound />;
  return (
    <div className="mx-auto w-full max-w-2xl px-4 pt-5 pb-28 sm:px-6 md:pb-16 lg:pt-8">
      {q.isPending ? (
        <Loading rows={3} />
      ) : q.error ? (
        <ErrorNote error={q.error} />
      ) : (
        <PresenceProvider board={board} task={task}>
          <StepView step={q.data} />
        </PresenceProvider>
      )}
    </div>
  );
}

// A step on its own page: where Needs me and Waiting lead. The question to
// answer comes first; then what to do, its fields and actions; then what
// came before it, its history of waits, its files, and the comments
// about it.
function StepView({ step }: { step: Step }) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const [board, taskSlug] = step.task.split('/');
  const task = useTask(board, taskSlug);
  const st = status(step, me, now, tz);
  const member = useMember(board);
  const who = doer(step);
  const unfinished = step.state !== 'done' && step.state !== 'dropped';
  const overdue = !!step.due && unfinished && new Date(step.due) < now;
  const section = task.data?.sections.find((s) => s.slug === step.section);
  const comments = (task.data?.comments ?? []).filter(
    (c) => c.step === step.path
  );
  const [editing, setEditing] = useState(false);

  return (
    <>
      <header className="mb-8">
        <BoardWash hue={boardHue(board)} />
        <Link
          to="/$board/$task"
          params={{ board, task: taskSlug }}
          className="-ml-1.5 inline-flex h-8 max-w-full items-center gap-2 rounded-full pr-3 pl-1.5 text-[13px] font-medium text-ink-2 transition-colors hover:bg-sunken hover:text-ink"
        >
          <IconArrowLeft size={16} className="shrink-0" aria-hidden />
          <BoardMark slug={board} size={20} />
          <span className="truncate">{step.task_title}</span>
        </Link>
        <div className="mt-3 flex items-start gap-3">
          <span className="mt-2 shrink-0">
            <StateIcon step={step} />
          </span>
          <h1
            className={`min-w-0 flex-1 text-[28px] leading-[1.15] font-semibold tracking-[-0.025em] text-balance ${step.state === 'dropped' ? 'text-ink-3 line-through' : 'text-ink'}`}
          >
            {step.title}
          </h1>
          {task.data && !editing && (
            <button
              type="button"
              onClick={() => setEditing(true)}
              aria-label="Edit the step"
              className="-mr-2 flex size-10 shrink-0 items-center justify-center rounded-full text-ink-3 transition-colors hover:bg-sunken hover:text-ink"
            >
              <IconPencil size={20} />
            </button>
          )}
        </div>
        <div className="mt-3 flex flex-wrap items-center gap-1.5">
          <Pill tone={st.tone}>{st.text}</Pill>
          {step.due && (
            <Pill tone={overdue ? 'err' : 'neutral'}>
              {dueText(new Date(step.due), overdue, now, tz)}
            </Pill>
          )}
          <span className="inline-flex min-w-0 items-center gap-1.5 text-xs text-ink-3">
            {who && <Avatar who={who} member={member(who)} size={18} />}
            <span className="min-w-0">
              {step.finished_by ? (
                <>
                  by <Name who={who} member={member(who)} me={me} />
                  {step.finished_at &&
                    ` · ${moment(new Date(step.finished_at), now, tz)}`}
                </>
              ) : (
                `for ${ownerText(step.owner, me)}`
              )}
              {section && section.title !== 'Steps' && ` · ${section.title}`}
            </span>
          </span>
        </div>
        {step.task_state !== 'active' && (
          <p className="mt-4 rounded-2xl bg-warn-soft px-4 py-3 text-sm text-on-warn-soft">
            The task is {step.task_state.replace('_', ' ')}, so this step is in
            nobody’s queue.
          </p>
        )}
      </header>

      {editing && task.data ? (
        <StepEditor
          step={step}
          sections={task.data.sections}
          onClose={() => setEditing(false)}
        />
      ) : (
        <StepBody step={step} full />
      )}

      <div className="mt-11">
        <CommentsCard
          title="Comments on this step"
          board={board}
          task={taskSlug}
          comments={comments}
          step={step}
        />
      </div>
    </>
  );
}
