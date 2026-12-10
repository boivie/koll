import {
  createRootRouteWithContext,
  Link,
  Outlet,
  useRouterState,
} from '@tanstack/react-router';
import type { QueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import {
  IconBook,
  IconClockPause,
  IconHistory,
  IconInbox,
  IconLayoutKanban,
  IconLogout,
  IconPlus,
  IconSettings,
  IconShieldLock,
  type Icon,
} from '@tabler/icons-react';
import { $api, errCode } from '../api/client';
import { useMe, type Me } from '../api/me';
import { useLiveUpdates, type LiveStatus } from '../api/live';
import { ErrorNote } from '../ui';

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()(
  { component: Root }
);

type NavItem = {
  to: string;
  label: string;
  icon: Icon;
  match: (p: string) => boolean;
};

// The four places a human goes: what needs them, what is in flight
// elsewhere, the boards, and what changed. A board's own pages (/house,
// /house/paint-the-house) answer to Boards; the member's settings and the
// admin views, reached from the member menu, answer to none.
const ownPages = ['/', '/waiting', '/since', '/new', '/needs'];
const outside = (p: string) =>
  ownPages.includes(p) ||
  ['/admin', '/settings'].some((x) => p === x || p.startsWith(`${x}/`));

const nav: NavItem[] = [
  { to: '/', label: 'Needs me', icon: IconInbox, match: (p) => p === '/' },
  {
    to: '/waiting',
    label: 'Waiting',
    icon: IconClockPause,
    match: (p) => p === '/waiting',
  },
  {
    to: '/boards',
    label: 'Boards',
    icon: IconLayoutKanban,
    match: (p) => p === '/boards' || !outside(p),
  },
  {
    to: '/since',
    label: 'Since',
    icon: IconHistory,
    match: (p) => p === '/since',
  },
];

function Root() {
  const me = useMe();
  const signedIn = !!me.data;
  const live = useLiveUpdates(signedIn);

  if (me.isPending) return <div className="min-h-dvh" />;
  if (me.error) {
    return errCode(me.error) === 'unauthenticated' ? (
      <SignedOut />
    ) : (
      <div className="mx-auto max-w-md p-6">
        <ErrorNote error={me.error} />
      </div>
    );
  }
  return <Shell me={me.data} live={live} />;
}

function Shell({ me, live }: { me: Me; live: LiveStatus }) {
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  // Shared with the Needs me page, so the badge and the list agree.
  const needs = $api.useQuery('get', '/api/v1/me/needs');
  const needsCount = needs.data?.items?.length ?? 0;

  return (
    <div className="min-h-dvh">
      <header className="sticky top-0 z-20 bg-canvas/60 pt-[env(safe-area-inset-top)] backdrop-blur-xl backdrop-saturate-150">
        <div className="mx-auto flex h-14 max-w-5xl items-center gap-3 px-4 sm:px-6">
          <Link
            to="/"
            className="flex items-center gap-2 font-semibold tracking-[-0.02em]"
          >
            <img src="/koll.svg" alt="" className="size-7" />
            <span className="text-[17px]">Koll</span>
          </Link>
          <LiveDot status={live} />
          <nav
            className="ml-5 hidden items-center gap-0.5 md:flex"
            aria-label="Main"
          >
            {nav.map((item) => (
              <TopLink
                key={item.to}
                item={item}
                active={item.match(pathname)}
                badge={item.to === '/' ? needsCount : 0}
              />
            ))}
          </nav>
          <div className="ml-auto flex items-center gap-2">
            <NewTaskButton pathname={pathname} />
            <MemberMenu me={me} />
          </div>
        </div>
      </header>

      <main>
        <Outlet />
      </main>

      <nav
        aria-label="Main"
        className="fixed inset-x-0 bottom-0 z-20 bg-sunken/90 pb-[env(safe-area-inset-bottom)] backdrop-blur-xl backdrop-saturate-150 md:hidden"
      >
        <div className="grid grid-cols-4">
          {nav.map((item) => (
            <TabLink
              key={item.to}
              item={item}
              active={item.match(pathname)}
              badge={item.to === '/' ? needsCount : 0}
            />
          ))}
        </div>
      </nav>
    </div>
  );
}

// New task, on the board being looked at when there is one. In ink, not
// iris: iris is kept for what is the member's own turn.
function NewTaskButton({ pathname }: { pathname: string }) {
  const first = pathname.split('/')[1] ?? '';
  const onBoard =
    first !== '' &&
    !['waiting', 'boards', 'since', 'new', 'admin', 'settings'].includes(first);
  if (pathname === '/new') return null;
  return (
    <Link
      to="/new"
      search={onBoard ? { board: first } : {}}
      aria-label="New task"
      title="New task"
      className="flex h-9 items-center gap-1.5 rounded-full bg-ink px-3 text-sm font-medium text-surface transition-opacity hover:opacity-90 active:opacity-80 sm:pr-4"
    >
      <IconPlus size={17} stroke={2.25} aria-hidden />
      <span className="hidden sm:inline">New task</span>
    </Link>
  );
}

function Badge({ n }: { n: number }) {
  if (n <= 0) return null;
  return (
    <span className="min-w-5 rounded-full bg-primary px-1.5 text-center text-[11px] leading-5 font-semibold text-white tabular-nums">
      {n > 99 ? '99+' : n}
    </span>
  );
}

function TabLink({
  item,
  active,
  badge,
}: {
  item: NavItem;
  active: boolean;
  badge: number;
}) {
  const Ico = item.icon;
  return (
    <Link
      to={item.to}
      aria-current={active ? 'page' : undefined}
      className={`relative flex flex-col items-center gap-1 pt-2.5 pb-2 text-xs font-medium ${active ? 'text-ink' : 'text-ink-2'}`}
    >
      <span
        className={`flex h-8 w-16 items-center justify-center rounded-full transition-colors ${active ? 'bg-primary-soft text-on-primary-soft' : ''}`}
      >
        <Ico size={22} stroke={active ? 2 : 1.6} aria-hidden />
      </span>
      {item.label}
      {badge > 0 && (
        <span className="absolute top-1.5 left-1/2 ml-2.5">
          <Badge n={badge} />
        </span>
      )}
    </Link>
  );
}

function TopLink({
  item,
  active,
  badge,
}: {
  item: NavItem;
  active: boolean;
  badge: number;
}) {
  const Ico = item.icon;
  return (
    <Link
      to={item.to}
      aria-current={active ? 'page' : undefined}
      className={`flex h-9 items-center gap-2 rounded-full px-3.5 text-sm font-medium transition-colors ${active ? 'bg-primary-soft text-on-primary-soft' : 'text-ink-2 hover:bg-sunken hover:text-ink'}`}
    >
      <Ico
        size={18}
        stroke={active ? 2 : 1.75}
        aria-hidden
        className={active ? '' : 'text-ink-3'}
      />
      {item.label}
      <Badge n={badge} />
    </Link>
  );
}

// Whether changes arrive by themselves: quiet when they do, amber while
// reconnecting, so a person knows when a pull to refresh is needed.
function LiveDot({ status }: { status: LiveStatus }) {
  const label = {
    live: 'Live',
    connecting: 'Connecting…',
    offline: 'Offline: reconnecting',
  }[status];
  const cls = { live: 'bg-ok', connecting: 'bg-amber-400', offline: 'bg-err' }[
    status
  ];
  return (
    <span
      className="flex items-center"
      title={label}
      aria-label={label}
      role="status"
    >
      <span
        className={`size-2 rounded-full ${cls} ${status === 'live' ? '' : 'animate-pulse'}`}
      />
    </span>
  );
}

function initials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  return (
    words.length > 1 ? words[0][0] + words[1][0] : (words[0] ?? '?').slice(0, 2)
  ).toUpperCase();
}

function MemberMenu({ me }: { me: Me }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('click', close);
    return () => document.removeEventListener('click', close);
  }, [open]);

  const m = me.member;
  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        aria-label={`Signed in as ${m.display_name}`}
        className="flex size-9 items-center justify-center rounded-full bg-human-soft text-[13px] font-semibold text-on-human-soft transition-shadow hover:ring-4 hover:ring-sunken-2"
      >
        {initials(m.display_name || m.handle)}
      </button>
      {open && (
        <div className="absolute right-0 mt-2 w-60 overflow-hidden rounded-[22px] bg-surface shadow-lift">
          <div className="px-4 py-3">
            <p className="truncate font-medium">{m.display_name}</p>
            <p className="truncate text-sm text-ink-3">
              @{m.handle}
              {m.is_admin && ' · admin'}
            </p>
            <p className="mt-1 truncate text-xs text-ink-3">
              {me.effective_time_zone}
            </p>
          </div>
          <div className="mx-1 border-t border-hairline py-1">
            <MenuLink
              to="/settings"
              icon={IconSettings}
              onClick={() => setOpen(false)}
            >
              Settings
            </MenuLink>
            {m.is_admin && (
              <MenuLink
                to="/admin"
                icon={IconShieldLock}
                onClick={() => setOpen(false)}
              >
                Admin
              </MenuLink>
            )}
            {/* The server serves the docs beside the app, so this is a
                page load, not a route; a new tab keeps the app where it was. */}
            <a
              href="/docs/"
              target="_blank"
              rel="noopener"
              onClick={() => setOpen(false)}
              className={menuItemCls}
            >
              <IconBook size={18} aria-hidden />
              Documentation
            </a>
          </div>
          {/* A plain form post: the server ends the session, clears the
              cookie and sends the browser back to /. */}
          <form
            method="post"
            action="/auth/sign-out"
            className="mx-1 border-t border-hairline pt-1"
          >
            <button
              type="submit"
              className="flex w-full items-center gap-2 px-4 py-3 text-left text-sm text-ink-2 hover:bg-sunken"
            >
              <IconLogout size={18} aria-hidden />
              Sign out
            </button>
          </form>
        </div>
      )}
    </div>
  );
}

const menuItemCls =
  'flex w-full items-center gap-2 px-4 py-2.5 text-sm text-ink-2 hover:bg-sunken';

function MenuLink({
  to,
  icon: Ico,
  onClick,
  children,
}: {
  to: '/settings' | '/admin';
  icon: Icon;
  onClick: () => void;
  children: string;
}) {
  return (
    <Link to={to} onClick={onClick} className={menuItemCls}>
      <Ico size={18} aria-hidden />
      {children}
    </Link>
  );
}

function SignedOut() {
  return (
    <div className="flex min-h-dvh items-center justify-center p-6">
      <div className="w-full max-w-sm rounded-[28px] bg-surface p-8 text-center shadow-lift">
        <img src="/koll.svg" alt="" className="mx-auto mb-4 size-12" />
        <h1 className="text-xl font-semibold tracking-[-0.02em]">
          You are signed out
        </h1>
        <p className="mt-2 text-sm text-ink-3">
          Koll signs you in with a link. Ask an admin for a new sign-in link and
          open it on this device.
        </p>
      </div>
    </div>
  );
}
