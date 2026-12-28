import { Play } from '@carbon/icons-react';
import {
  Button,
  HeaderGlobalBar,
  Loading,
} from '@/app/components/ui/primitives/carbon';
import { FC } from 'react';
import { CompactPageHeader } from '@/app/components/layout/compact-page-header';

import { typographyClassNames } from '@/app/components/ui/primitives';

export const PlaygroundHeader: FC<{
  isValid: boolean;
  loading: boolean;
  disabled?: boolean;
}> = ({ loading, disabled = false }) => {
  return (
    <CompactPageHeader data-testid="endpoint-page-header">
      <div className="min-w-0 pl-4">
        <h1
          className={`${typographyClassNames['heading-01']} truncate text-foreground`}
        >
          Playground
        </h1>
      </div>

      <HeaderGlobalBar
        aria-label="Endpoint playground actions"
        className="h-full items-center"
      >
        <Button
          type="submit"
          kind="primary"
          size="lg"
          disabled={loading || disabled}
          renderIcon={!loading ? Play : undefined}
          className="h-full! min-h-full! items-center justify-center"
        >
          {loading ? 'Running' : 'Run'}
          {loading && (
            <Loading
              description="Executing endpoint"
              withOverlay={false}
              small
              className="ml-2"
            />
          )}
        </Button>
      </HeaderGlobalBar>
    </CompactPageHeader>
  );
};
