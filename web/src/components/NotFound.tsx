import { Link } from '@tanstack/react-router';
import { IconMapOff } from '@tabler/icons-react';
import { Empty, Page } from '../ui';

export function NotFound() {
  return (
    <Page title="Not found">
      <Empty icon={<IconMapOff size={32} />} title="There is nothing here">
        The link may be old, or the board is not one of yours.{' '}
        <Link to="/" className="text-primary underline">
          Go to Needs me
        </Link>
      </Empty>
    </Page>
  );
}
