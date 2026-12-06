import { createFileRoute, Link, Outlet } from '@tanstack/react-router';
import { useMe } from '../api/me';
import { NotFound } from '../components/NotFound';

export const Route = createFileRoute('/admin')({ component: Admin });

const tabs = [
  { to: '/admin/members', label: 'Members' },
  { to: '/admin/boards', label: 'Boards' },
  { to: '/admin/webhooks', label: 'Delivery' },
  { to: '/admin/instance', label: 'Instance' },
] as const;

// The admin views, for admins only: the server refuses everyone else, and
// the views are not offered to them either.
function Admin() {
  const me = useMe().data;
  if (!me?.member.is_admin) return <NotFound />;
  return (
    <div>
      <nav
        aria-label="Admin"
        className="mx-auto flex max-w-2xl gap-1 overflow-x-auto px-4 pt-4"
      >
        {tabs.map((t) => (
          <Link
            key={t.to}
            to={t.to}
            className="shrink-0 rounded-lg px-3 py-1.5 text-sm font-medium text-ink-2 hover:bg-sunken"
            activeProps={{ className: 'bg-surface text-ink shadow-card' }}
          >
            {t.label}
          </Link>
        ))}
      </nav>
      <Outlet />
    </div>
  );
}
