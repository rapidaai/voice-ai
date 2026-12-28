import { Helmet } from '@/app/components/app-shell/helmet';
import { ProviderCard } from '@/app/components/domain/cards/provider-card';
import { PageHeader } from '@/app/components/layout/page-header';
import { pageContentBoundaryClassName } from '@/app/components/layout/page-content';
import { Divider, Text } from '@/app/components/ui/primitives';
import { INTEGRATION_PROVIDER } from '@/providers';
import { useState } from 'react';
import {
  TableToolbar,
  TableToolbarContent,
  TableToolbarSearch,
} from '@/app/components/ui/primitives/carbon';
export function ProviderModelPage() {
  const [searchTerm, setSearchTerm] = useState('');
  const filteredProviders = INTEGRATION_PROVIDER.filter(provider =>
    provider.name.toLowerCase().includes(searchTerm.toLowerCase()),
  );

  return (
    <main
      data-page-scroll
      className="min-h-0 flex-1 overflow-auto bg-surface text-foreground"
    >
      <div className="flex min-h-full flex-col">
        <Helmet title="Providers and Models" />
        <PageHeader
          className="border-b-0"
          contentClassName={pageContentBoundaryClassName}
          title="Providers and Models"
          description="Browse the model, voice, transcription, and platform providers available to your workspace."
          contextualActions={
            <Text variant="label-01" className="text-muted tabular-nums">
              {filteredProviders.length} of {INTEGRATION_PROVIDER.length}
            </Text>
          }
        />
        <div className={`${pageContentBoundaryClassName} px-4 md:px-8`}>
          <Divider />
        </div>
        <div
          className={`${pageContentBoundaryClassName} flex min-w-0 flex-1 flex-col gap-4 p-4 md:px-8 md:py-8`}
        >
          <TableToolbar aria-label="Provider Toolbar">
            <TableToolbarContent>
              <TableToolbarSearch
                persistent
                labelText="Search providers"
                placeholder="Search providers..."
                value={searchTerm}
                onChange={event => {
                  if (typeof event !== 'string') {
                    setSearchTerm(event.target.value);
                  }
                }}
              />
            </TableToolbarContent>
          </TableToolbar>
          <section
            aria-label="Providers"
            className="grid min-w-0 content-start grid-cols-[repeat(auto-fill,minmax(min(100%,14rem),1fr))] gap-4"
          >
            {filteredProviders.map(provider => (
              <ProviderCard key={provider.code} provider={provider} />
            ))}
          </section>
        </div>
      </div>
    </main>
  );
}
