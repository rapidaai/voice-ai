import type { ReactNode } from 'react';
import type { CarbonIconType } from '@carbon/icons-react';
import {
  Breadcrumb,
  BreadcrumbItem,
  Button,
  HeaderGlobalBar,
} from '@/app/components/ui/primitives/carbon';
import { Access, type AccessRequirements } from '@/access';

interface ResourceDetailHeaderProps {
  collectionHref: string;
  collectionLabel: string;
  resourceName: string;
  actionsLabel: string;
  primaryAction: {
    label: string;
    icon: CarbonIconType;
    onClick: () => void;
  };
  primaryActionRequirements?: AccessRequirements;
  resourceMetadata?: ReactNode;
  secondaryActions?: ReactNode;
  testId?: string;
}

export function ResourceDetailHeader({
  collectionHref,
  collectionLabel,
  resourceName,
  actionsLabel,
  primaryAction,
  primaryActionRequirements,
  resourceMetadata,
  secondaryActions,
  testId,
}: ResourceDetailHeaderProps) {
  const primaryActionButton = (
    <Button
      aria-label={primaryAction.label}
      kind="primary"
      size="lg"
      renderIcon={primaryAction.icon}
      className="h-full! min-h-full! items-center justify-center whitespace-nowrap"
      onClick={primaryAction.onClick}
    >
      {primaryAction.label}
    </Button>
  );

  return (
    <header
      data-resource-detail-header
      data-testid={testId}
      className="flex min-h-12 shrink-0 flex-wrap items-center justify-between border-b border-border-subtle bg-shell pl-4"
    >
      <div className="flex min-h-12 min-w-0 max-w-full flex-auto items-center gap-3">
        <Breadcrumb noTrailingSlash>
          <BreadcrumbItem href={collectionHref}>
            {collectionLabel}
          </BreadcrumbItem>
          <BreadcrumbItem isCurrentPage>
            <span className="block max-w-[42vw] truncate">{resourceName}</span>
          </BreadcrumbItem>
        </Breadcrumb>
        {resourceMetadata}
      </div>
      <HeaderGlobalBar
        role="toolbar"
        aria-label={actionsLabel}
        className="ml-auto h-12! flex-none items-center"
      >
        {secondaryActions}
        {primaryActionRequirements ? (
          <Access requirements={primaryActionRequirements}>
            {primaryActionButton}
          </Access>
        ) : (
          primaryActionButton
        )}
      </HeaderGlobalBar>
    </header>
  );
}
