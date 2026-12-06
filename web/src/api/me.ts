import { $api, errCode, type schemas } from './client';

export type Me = schemas['Me'];

// Who the browser is signed in as. "Not signed in" is an answer, not a
// transient failure, so it is not retried.
export function useMe() {
  return $api.useQuery(
    'get',
    '/api/v1/me',
    {},
    {
      retry: (n, err) => errCode(err) !== 'unauthenticated' && n < 3,
      staleTime: 60_000,
    }
  );
}

// The time zone the member reads times in.
export function useTimeZone(): string {
  const { data } = useMe();
  return (
    data?.effective_time_zone ||
    Intl.DateTimeFormat().resolvedOptions().timeZone
  );
}

// The member's handle, for telling "you" apart in whose-turn summaries.
export function useHandle(): string | undefined {
  return useMe().data?.member.handle;
}
