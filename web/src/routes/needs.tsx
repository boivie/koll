import { createFileRoute, redirect } from '@tanstack/react-router';

// Needs me lives at /; /needs is where push notifications that span tasks
// point, so it leads there.
export const Route = createFileRoute('/needs')({
  beforeLoad: () => {
    throw redirect({ to: '/' });
  },
});
