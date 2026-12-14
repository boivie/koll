import { useQueryClient } from '@tanstack/react-query';
import { useCallback } from 'react';
import { $api, type schemas } from './client';
import { touches } from './invalidate';

// The generated schema lets every list be null, as a Go slice may be; the
// task and step answers always send lists (empty ones as []), so the types
// the views use say so.
type NonNull<T> = T extends readonly (infer U)[]
  ? NonNull<U>[]
  : T extends object
    ? { [K in keyof T]: NonNull<Exclude<T[K], null>> }
    : T;

export type Task = NonNull<schemas['Task']>;
export type Step = NonNull<schemas['Step']>;
export type StepSummary = NonNull<schemas['StepSummary']>;
export type Section = NonNull<schemas['Section']>;
export type Field = NonNull<schemas['Field']>;
export type Param = NonNull<schemas['Param']>;
export type Wait = NonNull<schemas['Wait']>;
export type Comment = NonNull<schemas['Comment']>;
export type Artifact = NonNull<schemas['Artifact']>;
export type MemberRef = schemas['MemberRef'];
export type TaskTime = NonNull<schemas['TaskTime']>;

export function useTask(board: string, task: string) {
  return $api.useQuery(
    'get',
    '/api/v1/boards/{board}/tasks/{task}',
    { params: { path: { board, task } } },
    { select: (d) => d as Task }
  );
}

// useTaskTime is where a task's time went, read from its history: the
// strip on the task page, and since when each ready step has been queued.
export function useTaskTime(board: string, task: string) {
  return $api.useQuery(
    'get',
    '/api/v1/boards/{board}/tasks/{task}/time',
    { params: { path: { board, task } } },
    { select: (d) => d as TaskTime }
  );
}

export function useStep(
  board: string,
  task: string,
  step: string,
  enabled = true
) {
  return $api.useQuery(
    'get',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}',
    { params: { path: { board, task, step } } },
    { enabled, select: (d) => d as Step }
  );
}

// The board's members: whom a comment can @mention.
export function useBoardMembers(board: string): MemberRef[] {
  const q = $api.useQuery('get', '/api/v1/boards/{board}', {
    params: { path: { board } },
  });
  return q.data?.members ?? [];
}

// useMember finds a board's member by handle: their name and whether they
// are a human or an agent. Undefined for a handle no longer on the board.
export function useMember(board: string) {
  const members = useBoardMembers(board);
  return (handle: string | undefined) =>
    members.find((m) => m.handle === handle);
}

// useAfterWrite marks stale what a write on the task changes, as a live
// message about it would: the task and its steps, the board, and the
// member's own views. The stream does this too, but the person who acted
// should not wait for it. A write on an artifact passes kind "artifact." so
// the artifact read by id is reread as well.
export function useAfterWrite(board: string, task: string) {
  const qc = useQueryClient();
  return useCallback(
    (kind = '') => {
      const entries = [{ id: 0, board, task: `${board}/${task}`, kind }];
      return qc.invalidateQueries({
        predicate: (q) => touches(q.queryKey, entries),
      });
    },
    [qc, board, task]
  );
}
