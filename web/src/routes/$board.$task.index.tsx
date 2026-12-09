import { createFileRoute } from '@tanstack/react-router';
import { $api, errCode } from '../api/client';
import { useHandle } from '../api/me';
import { useTask, type Task } from '../api/task';
import { NotFound } from '../components/NotFound';
import { AnswerCard } from '../components/step/AnswerCard';
import { Activity } from '../components/task/Activity';
import { CaseFile } from '../components/task/Artifacts';
import { AttentionCard, Brief, TaskHeader } from '../components/task/Brief';
import { CommentsCard } from '../components/task/Comments';
import { Plan } from '../components/task/Plan';
import { Sessions } from '../components/task/Sessions';
import { TimeStrip } from '../components/task/TimeStrip';
import { ErrorNote, Loading } from '../ui';

export const Route = createFileRoute('/$board/$task/')({ component: TaskPage });

function TaskPage() {
  const { board, task } = Route.useParams();
  const q = useTask(board, task);
  if (errCode(q.error) === 'not_found') return <NotFound />;
  return (
    <div className="mx-auto w-full max-w-2xl px-4 pt-4 pb-28 md:pb-12">
      {q.isPending ? (
        <Loading rows={4} />
      ) : q.error ? (
        <ErrorNote error={q.error} />
      ) : (
        <TaskView task={q.data} />
      )}
    </div>
  );
}

// The task view, in the order a person reads it: questions waiting on
// them, the brief, what they are asked to look at, the conversation, the
// agents' sessions on it, then the plan, where the time went, the case
// file and the activity log.
function TaskView({ task }: { task: Task }) {
  const me = useHandle();
  // The questions for the member are in Needs me already, prompts and all,
  // so they come from there rather than from one request per step.
  const needs = $api.useQuery('get', '/api/v1/me/needs');
  const asks = (needs.data?.items ?? []).filter(
    (i) => i.kind === 'ask' && i.task === task.path
  );
  const steps = task.sections.flatMap((s) => s.steps);
  const stepTitle = (path: string) => steps.find((s) => s.path === path)?.title;

  return (
    <>
      <TaskHeader task={task} />
      <div className="space-y-6">
        {asks.length > 0 && (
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
          </div>
        )}
        <Brief task={task} />
        <AttentionCard task={task} />
        <CommentsCard
          board={task.board}
          task={task.slug}
          comments={task.comments}
          stepTitle={stepTitle}
        />
        <Sessions board={task.board} task={task.slug} />
        <Plan task={task} />
        <TimeStrip task={task} />
        <CaseFile
          title="Case file"
          board={task.board}
          task={task.slug}
          artifacts={task.artifacts}
          stepTitle={stepTitle}
        />
        <Activity board={task.board} task={task.slug} />
      </div>
    </>
  );
}
