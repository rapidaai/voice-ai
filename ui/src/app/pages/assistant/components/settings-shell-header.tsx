import { Add, Renew, type CarbonIconType } from '@carbon/icons-react';
import {
  Button,
  HeaderGlobalAction,
  HeaderGlobalBar,
  HeaderName,
} from '@/app/components/ui/primitives/carbon';
import { CompactPageHeader } from '@/app/components/layout/compact-page-header';
import { Text } from '@/app/components/ui/primitives';
import { Access, type AccessRequirements } from '@/access';

interface AssistantSettingsShellHeaderProps {
  title: string;
  href: string;
  onReload?: () => void;
  reloadLabel?: string;
  primaryAction?: {
    label: string;
    onClick: () => void;
    icon?: CarbonIconType;
  };
  primaryActionRequirements?: AccessRequirements;
}

export function AssistantSettingsShellHeader({
  title,
  href,
  onReload,
  reloadLabel = 'Reload',
  primaryAction,
  primaryActionRequirements,
}: AssistantSettingsShellHeaderProps) {
  const primaryActionButton = primaryAction ? (
    <Button
      kind="primary"
      size="lg"
      renderIcon={primaryAction.icon ?? Add}
      className="h-full! min-h-full! whitespace-nowrap"
      onClick={primaryAction.onClick}
    >
      {primaryAction.label}
    </Button>
  ) : null;

  return (
    <CompactPageHeader aria-label={`${title} page header`}>
      <HeaderName href={href} prefix="" className="h-full px-0!">
        <span role="heading" aria-level={1} className="block min-w-0 truncate">
          <Text as="span" variant="heading-compact-01">
            {title}
          </Text>
        </span>
      </HeaderName>
      {(onReload || primaryAction) && (
        <HeaderGlobalBar
          aria-label={`${title} header actions`}
          className="h-full items-center"
        >
          {onReload && (
            <HeaderGlobalAction
              aria-label={reloadLabel}
              tooltipAlignment="end"
              onClick={onReload}
            >
              <Renew size={16} />
            </HeaderGlobalAction>
          )}
          {primaryActionRequirements && primaryActionButton ? (
            <Access requirements={primaryActionRequirements}>
              {primaryActionButton}
            </Access>
          ) : (
            primaryActionButton
          )}
        </HeaderGlobalBar>
      )}
    </CompactPageHeader>
  );
}
