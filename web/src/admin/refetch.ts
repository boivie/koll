import { useQueryClient } from '@tanstack/react-query';
import { useCallback } from 'react';

// useAdminRefetch rereads what an admin change may touch: every admin
// list, and the admin's own view of members and boards (a board made or
// joined shows up in their navigation). Admin changes are not task
// history, so the live stream says nothing about them.
export function useAdminRefetch() {
  const qc = useQueryClient();
  return useCallback(
    () =>
      qc.invalidateQueries({
        predicate: (q) => {
          const p = q.queryKey[1];
          return (
            typeof p === 'string' &&
            (p.startsWith('/api/v1/admin/') ||
              p === '/api/v1/me' ||
              p.startsWith('/api/v1/boards'))
          );
        },
      }),
    [qc]
  );
}
