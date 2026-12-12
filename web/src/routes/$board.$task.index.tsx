import { createFileRoute } from '@tanstack/react-router';
import { $api, errCode } from '../api/client';
import { useHandle } from '../api/me';
import { PresenceProvider } from '../components/PresenceProvider';
import { useTask, type Task } from '../api/task';
import { NotFound } from '../components/NotFound';
import { AnswerCard } from '../components/step/AnswerCard';
import { Activity } from '../components/task/Activity';
import { CaseFile } from '../components/task/Artifacts';
import {
  AskedToLook,
  AttentionCard,
  Decisions,
  Description,
  TaskHeader,
  TaskRail,
} from '../components/task/Brief';
import { CommentsCard } from '../components/task/Comments';
import { Plan } from '../components/task/Plan';
import { People } from '../components/task/People';
import { Sessions } from '../components/task/Sessions';
import { TimeStrip } from '../components/task/TimeStrip';
import { ErrorNote, Loading } from '../ui';
import { useWide } from '../wide';

export const Route = createFileRoute('/$board/$task/')({ component: TaskPage });

function TaskPage() {
  const { board, task } = Route.useParams();
  const q = useTask(board, task);
  if (errCode(q.error) === 'not_found') return <NotFound />;
  return (
    <div className="mx-auto w-full max-w-5xl px-4 pt-5 pb-28 sm:px-6 md:pb-16 lg:pt-8">
      {q.isPending ? (
        <Loading rows={4} />
      ) : q.error ? (
        <ErrorNote error={q.error} />
      ) : (
        <PresenceProvider board={board} task={task}>
          <TaskView task={q.data} />
        </PresenceProvider>
      )}
    </div>
  );
}

// The task view, in the order a person acts on it while its plan runs:
// where the task stands (the summary, under the title), questions waiting
// on them and why they are asked to look, then the plan. The conversation (its newest
// comment, older ones a tap away), the description, where the time went,
// the case file and the activity log follow: they are read now and then,
// not at every visit. On a wide screen the task's properties, its
// Decisions, case file and sessions move to a column beside it, as an
// issue tracker keeps them; on a phone they stay in the one column, after
// the plan.
function TaskView({ task }: { task: Task }) {
  const me = useHandle();
  const wide = useWide();
  // The questions for the member are in Needs me already, prompts and all,
  // so they come from there rather than from one request per step.
  const needs = $api.useQuery('get', '/api/v1/me/needs');
  const asks = (needs.data?.items ?? []).filter(
    (i) => i.kind === 'ask' && i.task === task.path
  );
  // What asks the member to act (a question, a reason to look) is one
  // stack, so it reads as one thing to do.
  const forMe = task.attention.some((a) => a.member === me);
  const steps = task.sections.flatMap((s) => s.steps);
  const stepTitle = (path: string) => steps.find((s) => s.path === path)?.title;
  const caseFile = (
    <CaseFile
      title="Case file"
      board={task.board}
      task={task.slug}
      artifacts={task.artifacts}
      stepTitle={stepTitle}
    />
  );
  const sessions = <Sessions board={task.board} task={task.slug} />;

  return (
    <div className="lg:grid lg:grid-cols-[minmax(0,1fr)_16.5rem] lg:gap-x-16">
      <div className="min-w-0">
        <TaskHeader task={task} properties={!wide} />
        <div className="mt-8 space-y-11">
          {(asks.length > 0 || forMe) && (
            <div className="space-y-3">
              {asks.map((a) => (
                <AnswerCard
                  key={a.wait_id}
                  path={a.path}
                  title={a.title}
                  prompt={a.prompt}
                  askedBy={a.asked_by ?? ''}
                  since={a.since}
                  me={me}
                  showTitle
                />
              ))}
              <AttentionCard task={task} />
            </div>
          )}
          <Plan task={task} />
          <CommentsCard
            board={task.board}
            task={task.slug}
            comments={task.comments}
            stepTitle={stepTitle}
            shown={1}
          />
          {!wide && <People board={task.board} task={task.slug} />}
          {!wide && <AskedToLook task={task} />}
          {!wide && <Decisions task={task} />}
          {task.description && <Description text={task.description} />}
          <TimeStrip task={task} />
          {!wide && caseFile}
          {!wide && sessions}
          <Activity board={task.board} task={task.slug} />
        </div>
      </div>
      {wide && (
        <TaskRail task={task}>
          {caseFile}
          {sessions}
        </TaskRail>
      )}
    </div>
  );
}
