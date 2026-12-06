import { createFileRoute } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { $api } from '../api/client';
import { useMe } from '../api/me';
import { NtfySettings } from '../settings/Ntfy';
import { TimeZoneField } from '../settings/TimeZoneField';
import { Card, Heading, Page } from '../ui';

export const Route = createFileRoute('/settings')({ component: Settings });

// The member's own settings: the time zone times are shown in, and where
// push notifications go.
function Settings() {
  const me = useMe().data;
  const qc = useQueryClient();
  const patch = $api.useMutation('patch', '/api/v1/me', {
    onSuccess: (data) => qc.setQueryData(['get', '/api/v1/me', {}], data),
  });
  if (!me) return null;
  return (
    <Page title="Settings" sub={`@${me.member.handle}`}>
      <section className="mb-6">
        <Heading>Time zone</Heading>
        <Card className="p-4">
          <label htmlFor="tz" className="mb-2 block text-sm text-ink-2">
            Times and due dates are shown, and typed times read, in{' '}
            <strong>{me.effective_time_zone}</strong>
            {me.member.time_zone ? '' : ' (the instance default)'}. Leave it
            empty to follow the instance default.
          </label>
          <TimeZoneField
            id="tz"
            value={me.member.time_zone ?? ''}
            placeholder={`Instance default (${me.effective_time_zone})`}
            allowEmpty
            saving={patch.isPending}
            error={patch.error}
            onSave={(zone) => patch.mutate({ body: { time_zone: zone } })}
          />
        </Card>
      </section>
      {me.member.kind === 'human' && (
        <section className="mb-6">
          <Heading>Push notifications</Heading>
          <NtfySettings />
        </section>
      )}
    </Page>
  );
}
