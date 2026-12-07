import { Link } from '@tanstack/react-router';
import { useState, type ReactNode } from 'react';
import { IconClockPause, IconDots, IconMessagePlus } from '@tabler/icons-react';
import { splitPath } from '../../api/client';
import { useHandle, useTimeZone } from '../../api/me';
import type { Step, Wait } from '../../api/task';
import { ownerText, status } from '../../task/logic';
import { useNow } from '../../now';
import { moment } from '../../time';
import { Card, Heading, Line, lineCls, Menu, type MenuItem } from '../../ui';
import { Markdown } from '../Markdown';
import { ArtifactList, CaseFile } from '../task/Artifacts';
import { useAddToCaseFile, useComposer } from '../task/hooks';
import { AnswerCard } from './AnswerCard';
import { Fields, type Drafts } from './Fields';
import { StateIcon } from './StepState';
import { StepActions } from './StepActions';

// A step's working surface: the question it waits on (to answer), what to
// do, its fields and the actions. In full (the step's own page) it also
// shows what the steps before it produced, its past waits and its files.
// Opened in the plan it shows its files only if it has some, and keeps
// what is done now and then (commenting, adding files, `more`) behind a
// Comment button and a menu at its foot.
export function StepBody({
  step,
  full,
  more = [],
  note,
}: {
  step: Step;
  full?: boolean;
  more?: MenuItem[]; // the menu's last items, after the ways to add files
  note?: ReactNode; // a passing word under the foot, such as "Link copied"
}) {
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

      {step.description && (
        <Markdown className="text-[15px] text-ink">{step.description}</Markdown>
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
      {full ? (
        <CaseFile
          title="Files and notes"
          board={board}
          task={task}
          step={slug}
          artifacts={step.artifacts}
        />
      ) : (
        <StepFoot step={step} more={more} note={note} />
      )}
    </div>
  );
}

// The foot of a step opened in the plan: its files, if any, then Comment
// and a menu holding the rest.
function StepFoot({
  step,
  more,
  note,
}: {
  step: Step;
  more: MenuItem[];
  note?: ReactNode;
}) {
  const { board, task, step: slug } = splitPath(step.path);
  const add = useAddToCaseFile({ board, task, step: slug });
  const comment = useComposer({ board, task, step });
  const items: MenuItem[] = [
    ...add.items,
    ...(more.length ? ['divider' as const, ...more] : []),
  ];
  return (
    <>
      {add.inputs}
      {(step.artifacts.length > 0 || add.pending) && (
        <div>
          <Heading>Files and notes</Heading>
          <Card className="divide-y divide-hairline overflow-hidden">
            <ArtifactList
              board={board}
              task={task}
              artifacts={step.artifacts}
            />
            {add.pending}
          </Card>
        </div>
      )}
      {comment.box && <Card className="overflow-visible">{comment.box}</Card>}
      <div className="-mx-2.5 -mt-1 flex items-center gap-1">
        {!comment.open && (
          <button type="button" onClick={comment.start} className={footBtn}>
            <IconMessagePlus size={17} aria-hidden /> Comment
          </button>
        )}
        <span
          className="min-w-0 flex-1 truncate px-1 text-sm text-ink-3"
          role="status"
        >
          {note}
        </span>
        <Menu
          label="More for this step"
          items={items}
          className={`${footBtn} px-2`}
        >
          <IconDots size={18} aria-hidden />
        </Menu>
      </div>
    </>
  );
}

const footBtn =
  'inline-flex h-9 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-ink-3 hover:bg-sunken hover:text-ink';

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
      <Card className="p-1.5">
        <ul>
          {step.after.map((a) => {
            const { board, task, step: s } = splitPath(a.path);
            const st = status(a, me, now, tz);
            const filled = a.fields.filter((f) => f.value !== undefined);
            return (
              <li key={a.path}>
                <Link
                  to="/$board/$task/$step"
                  params={{ board, task, step: s! }}
                  className={lineCls}
                >
                  <Line
                    mark={<StateIcon step={a} />}
                    title={a.title}
                    meta={st.text}
                  />
                </Link>
                {filled.length > 0 && (
                  <dl className="space-y-1.5 pr-2.5 pb-2.5 pl-[38px] text-sm">
                    {filled.map((f) => (
                      <div key={f.key}>
                        <dt className="text-[13px] text-ink-3">
                          {f.label || f.key}
                        </dt>
                        <dd className="break-words whitespace-pre-wrap text-ink">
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
      <Card className="p-1.5">
        <ul>
          {[...waits].reverse().map((w) => (
            <li key={w.id} className="px-2.5 py-2 text-sm">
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
