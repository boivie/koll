import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { IconArrowRight, IconClockPause } from '@tabler/icons-react';
import { splitPath } from '../../api/client';
import { useHandle, useTimeZone } from '../../api/me';
import type { Step, Wait } from '../../api/task';
import { ownerText, status } from '../../task/logic';
import { useNow } from '../../now';
import { moment } from '../../time';
import { Card, Heading } from '../../ui';
import { Markdown } from '../Markdown';
import { CaseFile } from '../task/Artifacts';
import { AnswerCard } from './AnswerCard';
import { Fields, type Drafts } from './Fields';
import { StateIcon } from './StepState';
import { StepActions } from './StepActions';

// A step's working surface: the question it waits on (to answer), what to
// do, its fields and the actions. In full (the step's own page) it also
// shows what the steps before it produced, its past waits and its files.
export function StepBody({ step, full }: { step: Step; full?: boolean }) {
  const me = useHandle();
  const { board, task, step: slug } = splitPath(step.path);
  const [drafts, setDrafts] = useState<Drafts>({});
  const [missing, setMissing] = useState<string[]>([]);
  const setDraft = (key: string, value: string | undefined) =>
    setDrafts((d) => {
      const next = { ...d };
      if (value === undefined) delete next[key];
      else next[key] = value;
      return next;
    });
  const wait = step.wait;

  return (
    <div className="space-y-4">
      {wait?.flavor === 'ask' && (
        <AnswerCard
          path={step.path}
          prompt={wait.prompt}
          askedBy={wait.created_by}
          since={wait.created_at}
          to={wait.to}
          me={me}
        />
      )}
      {wait?.flavor === 'wait' && <CurrentWait wait={wait} />}

      {step.description ? (
        <Markdown className="text-[15px] text-ink">{step.description}</Markdown>
      ) : (
        !full && <p className="text-sm text-ink-3">No description.</p>
      )}

      {step.state === 'dropped' && step.drop_reason && (
        <p className="text-sm text-ink-2">
          <span className="font-medium">Dropped:</span> {step.drop_reason}
        </p>
      )}

      {step.fields.length > 0 && (
        <div>
          {full && <Heading>Fields</Heading>}
          <Card className="p-4">
            <Fields
              step={step}
              drafts={drafts}
              setDraft={setDraft}
              missing={missing}
            />
          </Card>
        </div>
      )}

      <StepActions
        step={step}
        drafts={drafts}
        onCompleted={() => {
          setDrafts({});
          setMissing([]);
        }}
        onMissing={setMissing}
      />

      {full && <After step={step} />}
      {full && step.past_waits.length > 0 && (
        <PastWaits waits={step.past_waits} />
      )}
      <section>
        <Heading>Files and notes</Heading>
        <CaseFile
          board={board}
          task={task}
          step={slug}
          artifacts={step.artifacts}
        />
      </section>
    </div>
  );
}

function CurrentWait({ wait }: { wait: Wait }) {
  const tz = useTimeZone();
  const now = useNow();
  return (
    <div className="flex items-start gap-3 rounded-2xl bg-sunken p-4">
      <IconClockPause
        size={20}
        className="mt-0.5 shrink-0 text-ink-2"
        aria-hidden
      />
      <div className="min-w-0 text-[15px]">
        <p className="font-medium">
          {wait.waiting_on ? `Waiting on ${wait.waiting_on}` : 'Waiting'}
        </p>
        {wait.until && (
          <p className="text-sm text-ink-2">
            Opens again {moment(new Date(wait.until), now, tz)}
          </p>
        )}
        {wait.note && <p className="mt-1 text-sm text-ink-2">{wait.note}</p>}
        <p className="mt-1 text-xs text-ink-3">
          {wait.created_by} · {moment(new Date(wait.created_at), now, tz)}
        </p>
      </div>
    </div>
  );
}

// The steps this one comes after, with what they produced: their state
// and their field values, which are often what this step needs.
function After({ step }: { step: Step }) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  if (step.after.length === 0) return null;
  return (
    <section>
      <Heading>Comes after</Heading>
      <Card>
        <ul className="divide-y divide-hairline">
          {step.after.map((a) => {
            const { board, task, step: s } = splitPath(a.path);
            const st = status(a, me, now, tz);
            const filled = a.fields.filter((f) => f.value !== undefined);
            return (
              <li key={a.path} className="px-4 py-3">
                <Link
                  to="/$board/$task/$step"
                  params={{ board, task, step: s! }}
                  className="flex items-center gap-2.5"
                >
                  <StateIcon step={a} />
                  <span className="min-w-0 flex-1 font-medium">{a.title}</span>
                  <span className="shrink-0 text-xs text-ink-3">{st.text}</span>
                </Link>
                {filled.length > 0 && (
                  <dl className="mt-2 ml-7.5 space-y-1.5 text-sm">
                    {filled.map((f) => (
                      <div key={f.key}>
                        <dt className="text-xs text-ink-3">
                          {f.label || f.key}
                        </dt>
                        <dd className="whitespace-pre-wrap text-ink">
                          {f.value}
                        </dd>
                      </div>
                    ))}
                  </dl>
                )}
              </li>
            );
          })}
        </ul>
      </Card>
    </section>
  );
}

function PastWaits({ waits }: { waits: Wait[] }) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  return (
    <section>
      <Heading>Earlier questions and waits</Heading>
      <Card>
        <ul className="divide-y divide-hairline">
          {[...waits].reverse().map((w) => (
            <li key={w.id} className="px-4 py-3 text-sm">
              {w.flavor === 'ask' ? (
                <>
                  <p className="text-xs text-ink-3">
                    {w.created_by} asked{' '}
                    {(w.to ?? []).map((t) => ownerText(t, me)).join(', ')} ·{' '}
                    {moment(new Date(w.created_at), now, tz)}
                  </p>
                  {w.prompt && (
                    <Markdown className="mt-1 text-ink-2">{w.prompt}</Markdown>
                  )}
                  {w.answer !== undefined ? (
                    <div className="mt-2 border-l-2 border-ok/50 pl-2.5">
                      <p className="text-xs text-ink-3">
                        {w.resolved_by} answered
                        {w.resolved_at &&
                          ` · ${moment(new Date(w.resolved_at), now, tz)}`}
                      </p>
                      <p className="whitespace-pre-wrap text-ink">{w.answer}</p>
                    </div>
                  ) : (
                    <p className="mt-1 text-xs text-ink-3">
                      Ended without an answer
                      {w.resolved_by ? ` by ${w.resolved_by}` : ''}
                    </p>
                  )}
                </>
              ) : (
                <>
                  <p className="text-ink-2">
                    {w.waiting_on ? `Waited on ${w.waiting_on}` : 'Waited'}
                    {w.until && ` until ${moment(new Date(w.until), now, tz)}`}
                  </p>
                  {w.note && <p className="text-ink-3">{w.note}</p>}
                  <p className="mt-0.5 text-xs text-ink-3">
                    {w.created_by} · {moment(new Date(w.created_at), now, tz)}
                    {w.resolved_at &&
                      ` → ${w.resolved_by ? `resumed by ${w.resolved_by}` : 'time came'} ${moment(new Date(w.resolved_at), now, tz)}`}
                  </p>
                </>
              )}
            </li>
          ))}
        </ul>
      </Card>
    </section>
  );
}

// A link from a compact step to its own page.
export function OpenStepLink({ path }: { path: string }) {
  const { board, task, step } = splitPath(path);
  return (
    <Link
      to="/$board/$task/$step"
      params={{ board, task, step: step! }}
      className="inline-flex items-center gap-1 text-sm font-medium text-primary"
    >
      Open the step <IconArrowRight size={15} aria-hidden />
    </Link>
  );
}
