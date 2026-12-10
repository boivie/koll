import { createFileRoute } from '@tanstack/react-router';
import { IconDownload } from '@tabler/icons-react';
import { $api } from '../api/client';
import { useAdminRefetch } from '../admin/refetch';
import { TimeZoneField } from '../settings/TimeZoneField';
import { Card, ErrorNote, Heading, Loading, Page } from '../ui';

export const Route = createFileRoute('/admin/instance')({
  component: Instance,
});

// The instance as a whole: the time zone members without their own read
// times in, and a backup of everything.
function Instance() {
  const q = $api.useQuery('get', '/api/v1/admin/settings');
  const refetch = useAdminRefetch();
  const patch = $api.useMutation('patch', '/api/v1/admin/settings', {
    onSuccess: () => void refetch(),
  });
  return (
    <Page title="Instance">
      <section>
        <Heading>Default time zone</Heading>
        <Card className="p-5">
          {q.isPending ? (
            <Loading rows={1} />
          ) : q.error ? (
            <ErrorNote error={q.error} />
          ) : (
            <>
              <label
                htmlFor="default-tz"
                className="mb-2 block text-sm text-ink-2"
              >
                Members who have not set their own zone read and type times in
                this one.
              </label>
              <TimeZoneField
                id="default-tz"
                value={q.data.default_time_zone}
                saving={patch.isPending}
                error={patch.error}
                onSave={(zone) =>
                  patch.mutate({ body: { default_time_zone: zone } })
                }
              />
            </>
          )}
        </Card>
      </section>
      <section>
        <Heading>Backup</Heading>
        <Card className="p-5">
          <p className="mb-3 text-sm text-ink-2">
            One zip with the database and every uploaded file. To restore,
            unpack it into an empty data directory and start Koll on it.
          </p>
          {/* A plain download: the browser sends the session cookie, and the
              server names the file. */}
          <a
            href="/api/v1/admin/backup"
            download
            className="inline-flex h-9 items-center gap-1.5 rounded-full bg-primary px-4 text-sm font-medium text-white transition-colors hover:bg-primary/92 active:bg-primary/85"
          >
            <IconDownload size={16} aria-hidden />
            Download a backup
          </a>
        </Card>
      </section>
    </Page>
  );
}
