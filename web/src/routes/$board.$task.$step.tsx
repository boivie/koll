import { createFileRoute, Link } from '@tanstack/react-router';
import { useState } from 'react';
import { IconArrowLeft, IconPencil } from '@tabler/icons-react';
import { errCode } from '../api/client';
import { useHandle, useTimeZone } from '../api/me';
import { useStep, useTask, type Step } from '../api/task';
import { ownerText, status } from '../task/logic';
import { NotFound } from '../components/NotFound';
import { StepEditor } from '../components/plan/StepEditor';
import { StepBody } from '../components/step/StepBody';
import { StateIcon } from '../components/step/StepState';
import { CommentsCard } from '../components/task/Comments';
import { useNow } from '../now';
import { dueText } from '../time';
import { ErrorNote, Heading, Loading, Pill } from '../ui';

export const Route = createFileRoute('/$board/$task/$step')({
  component: StepPage,
});

function StepPage() {
  const { board, task, step } = Route.useParams();
  const q = useStep(board, task, step);
  if (errCode(q.error) === 'not_found') return <NotFound />;
  return (
    <div className="mx-auto w-full max-w-2xl px-4 pt-4 pb-28 md:pb-12">
      {q.isPending ? (
        <Loading rows={3} />
      ) : q.error ? (
        <ErrorNote error={q.error} />
      ) : (
        <StepView step={q.data} />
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
  const unfinished = step.state !== 'done' && step.state !== 'dropped';
  const overdue = !!step.due && unfinished && new Date(step.due) < now;
  const section = task.data?.sections.find((s) => s.slug === step.section);
  const summary = section?.steps.find((s) => s.slug === step.slug);
  const comments = (task.data?.comments ?? []).filter(
    (c) => c.step === step.path
  );
  const steps = task.data?.sections.flatMap((s) => s.steps) ?? [];
  const [editing, setEditing] = useState(false);

  return (
    <>
      <header className="mb-4">
        <Link
          to="/$board/$task"
          params={{ board, task: taskSlug }}
          className="mb-2 inline-flex max-w-full items-center gap-1 text-sm font-medium text-ink-3 hover:text-ink"
        >
          <IconArrowLeft size={16} className="shrink-0" aria-hidden />
          <span className="truncate">{step.task_title}</span>
        </Link>
        <div className="flex items-start gap-2.5">
          <span className="mt-1.5 shrink-0">
            <StateIcon step={step} />
          </span>
          <h1
            className={`min-w-0 flex-1 text-2xl leading-tight font-semibold tracking-tight ${step.state === 'dropped' ? 'text-ink-3 line-through' : ''}`}
          >
            {step.title}
          </h1>
          {task.data && !editing && (
            <button
              type="button"
              onClick={() => setEditing(true)}
              aria-label="Edit the step"
              className="-mr-2 flex size-10 shrink-0 items-center justify-center rounded-xl text-ink-3 hover:bg-sunken"
            >
              <IconPencil size={20} />
            </button>
          )}
        </div>
        <div className="mt-2 flex flex-wrap items-center gap-1.5">
          <Pill tone={st.tone}>{st.text}</Pill>
          {step.due && (
            <Pill tone={overdue ? 'err' : 'neutral'}>
              {dueText(new Date(step.due), overdue, now, tz)}
            </Pill>
          )}
          <span className="text-xs text-ink-3">
            for {ownerText(step.owner, me)}
            {section && section.title !== 'Steps' && ` · ${section.title}`}
          </span>
        </div>
        {step.task_state !== 'active' && (
          <p className="mt-2 rounded-xl bg-warn-soft px-3 py-2 text-sm text-on-warn-soft">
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

      <section className="mt-6">
        <Heading>Comments on this step</Heading>
        {summary && (
          <CommentsCard
            board={board}
            task={taskSlug}
            comments={comments}
            steps={steps}
            fixedStep={summary}
          />
        )}
      </section>
    </>
  );
}
