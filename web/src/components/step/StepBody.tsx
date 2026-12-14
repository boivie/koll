import { Link } from '@tanstack/react-router';
import { Fragment, useState, type ReactNode } from 'react';
import { IconDots, IconMessagePlus } from '@tabler/icons-react';
import { splitPath } from '../../api/client';
import { useHandle, useTimeZone } from '../../api/me';
import {
  useMember,
  useTask,
  type Param,
  type Step,
  type Wait,
} from '../../api/task';
import { isLinkKey } from '../../links';
import { kindOf, ownerText, status } from '../../task/logic';
import { useNow } from '../../now';
import { ago, moment } from '../../time';
import { Card, Heading, Line, lineCls, Menu, type MenuItem } from '../../ui';
import { Markdown } from '../Markdown';
import { Adding, ArtifactList, CaseFile } from '../task/Artifacts';
import { useAddToCaseFile, useComposer } from '../task/hooks';
import { AnswerCard } from './AnswerCard';
import { Fields, type Drafts } from './Fields';
import { StateIcon, StepMark } from './StepState';
import { StepActions } from './StepActions';
import { WaitCard } from './WaitCard';
import { watches } from '../../task/waits';
import { LinkedText } from '../LinkedText';
import { Who } from '../Avatar';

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
  // A wait step's own waits are its looks, shown with it: only its asks
  // are earlier questions.
  const earlier = watches(step)
    ? step.past_waits.filter((w) => w.flavor === 'ask')
    : step.past_waits;

  // On its own page the step's parts are parts of a page, parted by room
  // as the task page's are; opened in the plan they stay close.
  return (
    <div className={full ? 'space-y-10' : 'space-y-4'}>
      {step.round && step.pushed_back && <RoundNote step={step} />}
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
      {/* A held gate's wait is not under way, and will not be until the
          work put in front of it is done: what to do next is below. */}
      {watches(step) && !step.held && <WaitCard step={step} />}

      {step.params.length > 0 && (
        <div>
          {full && <Heading>Params</Heading>}
          <Params params={step.params} />
        </div>
      )}

      {step.description && (
        <Markdown className="text-[15px] text-ink">{step.description}</Markdown>
      )}

      {step.state === 'dropped' && step.drop_reason && (
        <p className="text-sm text-ink-2">
          <span className="font-medium">Dropped:</span> {step.drop_reason}
        </p>
      )}
      {step.state === 'dropped' && !!step.instead?.length && (
        <ReplacedBy step={step} />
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

      {full && step.group && <InGroup step={step} />}
      {full && <After step={step} />}
      {full && earlier.length > 0 && <PastWaits waits={earlier} />}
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

// Params are the step's inputs, set when it was planned and read by
// whoever works or watches it, such as the pull request a watcher follows:
// keys and values as written, quiet, on the canvas. A link opens.
function Params({ params }: { params: Param[] }) {
  return (
    <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 font-mono text-[13px]">
      {params.map((p) => (
        <Fragment key={p.key}>
          <dt className="text-ink-3">{p.key}</dt>
          <dd className="min-w-0 break-all text-ink-2">
            {isLinkKey(p.key) ? <LinkedText text={p.value} /> : p.value}
          </dd>
        </Fragment>
      ))}
    </dl>
  );
}

// RoundNote heads a step in a round: the no it is there for, which is what
// its work answers. It names the round and the gate (linked), who said no
// and when, then what came back, in full.
function RoundNote({ step }: { step: Step }) {
  const tz = useTimeZone();
  const now = useNow();
  const { board, task } = splitPath(step.path);
  const t = useTask(board, task).data;
  const member = useMember(board);
  const round = step.round!;
  const no = step.pushed_back!;
  const gate = t?.sections
    .flatMap((s) => s.steps)
    .find((s) => s.path === round.gate);
  const g = splitPath(round.gate);
  const shape =
    !gate || gate.kind !== 'work'
      ? 'wait'
      : kindOf(gate.owner ?? '', member(gate.owner ?? ''));
  return (
    <div className="flex gap-2.5">
      <span className="mt-0.5 flex">
        <StepMark state="no" kind={shape} size={16} />
      </span>
      <div className="min-w-0 flex-1">
        <p className="text-[13px] leading-5 text-ink-3">
          Round {round.number}:{' '}
          <Link
            to="/$board/$task/$step"
            params={{ board: g.board, task: g.task, step: g.step! }}
            hash={`comment-${no.comment_id}`}
            className="font-medium text-ink-2 hover:text-ink hover:underline"
          >
            {gate?.title ?? g.step}
          </Link>{' '}
          came back no from <Who who={no.by} board={board} /> ·{' '}
          {ago(new Date(no.at), now, tz)}
        </p>
        <p className="mt-0.5 text-[15px] break-words whitespace-pre-wrap text-ink">
          <LinkedText text={no.note} />
        </p>
      </div>
    </div>
  );
}

// ReplacedBy names, with links, the steps a step was dropped for: the way
// the plan went instead.
function ReplacedBy({ step }: { step: Step }) {
  const { board, task } = splitPath(step.path);
  const t = useTask(board, task).data;
  const title = (path: string) =>
    t?.sections.flatMap((s) => s.steps).find((s) => s.path === path)?.title ??
    splitPath(path).step;
  return (
    <p className="text-sm text-ink-2">
      <span className="font-medium">Replaced by</span>{' '}
      {(step.instead ?? []).map((p, i) => {
        const r = splitPath(p);
        return (
          <span key={p}>
            {i > 0 && ', '}
            <Link
              to="/$board/$task/$step"
              params={{ board: r.board, task: r.task, step: r.step! }}
              className="text-ink hover:underline"
            >
              {title(p)}
            </Link>
          </span>
        );
      })}
    </p>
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
          <ArtifactList board={board} task={task} artifacts={step.artifacts} />
          {add.pending && <Adding>{add.pending}</Adding>}
        </div>
      )}
      {comment.box}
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
  'inline-flex h-9 items-center gap-1.5 rounded-full px-3 text-sm font-medium text-ink-2 transition-colors hover:bg-sunken hover:text-ink';

// InGroup is the group a step is in, on the step's own page: the group's
// description, the spec of the whole thing the step is a part of, and what
// the group's other steps have filled in so far (a pull request's link, say),
// however their after runs. Opened in the plan the group's heading stands
// right above the step, so this is left out there.
function InGroup({ step }: { step: Step }) {
  const g = step.group!;
  const { board, task } = splitPath(g.path);
  return (
    <section>
      <Heading>Part of {g.title}</Heading>
      {g.description && (
        <Markdown className="text-[15px] text-ink-2">{g.description}</Markdown>
      )}
      {step.group_fields.length > 0 && (
        <dl className={`space-y-1.5 text-sm ${g.description ? 'mt-4' : ''}`}>
          {step.group_fields.map((f) => (
            <div key={`${f.step}/${f.key}`}>
              <dt className="text-[13px] text-ink-3">
                {f.label || f.key} ·{' '}
                <Link
                  to="/$board/$task/$step"
                  params={{ board, task, step: splitPath(f.step).step! }}
                  className="hover:text-ink-2 hover:underline"
                >
                  {splitPath(f.step).step}
                </Link>
              </dt>
              <dd className="break-words whitespace-pre-wrap text-ink">
                <LinkedText text={f.value} />
              </dd>
            </div>
          ))}
        </dl>
      )}
    </section>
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
      <div className="-mx-2.5">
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
                          {f.value && <LinkedText text={f.value} />}
                        </dd>
                      </div>
                    ))}
                  </dl>
                )}
              </li>
            );
          })}
        </ul>
      </div>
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
