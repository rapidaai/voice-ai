import React, { FC } from 'react';
import { Assistant } from '@rapidaai/react';
import { toHumanReadableDateTime } from '@/utils/date';
import SourceIndicator from '@/app/components/domain/indicators/source';
import { useGlobalNavigation } from '@/hooks/use-global-navigator';
import { Launch, Rocket, SourceControl, View } from '@carbon/icons-react';
import {
  Link,
  TableRow,
  TableCell,
  Tag,
} from '@/app/components/ui/primitives/carbon';
import { RecordStatusIndicator } from '@/app/components/ui/feedback';
import {
  IconOnlyButton,
  typographyClassNames,
} from '@/app/components/ui/primitives';
import { CopyButton } from '@/app/components/ui/primitives';
import { VersionIndicator } from '@/app/components/domain/indicators/version';
import { Access, ConsoleAccess } from '@/access';

const SingleAssistant: FC<{ assistant: Assistant }> = ({ assistant }) => {
  const gn = useGlobalNavigation();
  const assistantId = assistant.getId();
  const status = assistant.getStatus();
  const tags = assistant.getAssistanttag()?.getTagList() ?? [];
  const visibleTags = tags.slice(0, 2);
  const overflowTagCount = Math.max(tags.length - visibleTags.length, 0);
  const hasDeployment = hasAssistantDeployment(assistant);

  return (
    <TableRow>
      <TableCell className={`${typographyClassNames['body-01']}`}>
        <Link
          href={`/deployment/assistant/${assistantId}`}
          className={`${typographyClassNames['body-01']} !inline-flex !min-w-0 !items-center !gap-1`}
        >
          <span className="truncate">{assistant.getName()}</span>
          <Launch size={12} className="shrink-0" />
        </Link>
      </TableCell>

      <TableCell className="max-w-[260px]">
        <div className="flex min-w-0 items-center gap-1">
          <span className={`${typographyClassNames['code-02']} truncate`}>
            {assistantId || '-'}
          </span>
          {assistantId && (
            <CopyButton className="h-6 w-6 shrink-0">{assistantId}</CopyButton>
          )}
        </div>
      </TableCell>

      <TableCell className={`${typographyClassNames['body-01']}`}>
        <span className="capitalize">{formatProvider(assistant)}</span>
      </TableCell>

      <TableCell className={`${typographyClassNames['body-01']}`}>
        {assistant.getAssistantproviderid() ? (
          <VersionIndicator id={assistant.getAssistantproviderid()} />
        ) : (
          <span className={`${typographyClassNames['body-01']} text-muted`}>
            -
          </span>
        )}
      </TableCell>

      <TableCell className={`${typographyClassNames['body-01']}`}>
        {status ? (
          <RecordStatusIndicator state={status} />
        ) : (
          <span className={`${typographyClassNames['body-01']} text-muted`}>
            -
          </span>
        )}
      </TableCell>

      <TableCell className={`${typographyClassNames['body-01']}`}>
        {hasDeployment ? (
          <div className="flex flex-wrap gap-1">
            {assistant.getApideployment() && (
              <SourceIndicator source="react-sdk" withLabel={false} />
            )}
            {assistant.getDebuggerdeployment() && (
              <SourceIndicator source="debugger" withLabel={false} />
            )}
            {assistant.getWebplugindeployment() && (
              <SourceIndicator source="web-plugin" withLabel={false} />
            )}
            {assistant.getPhonedeployment() && (
              <SourceIndicator source="twilio-call" withLabel={false} />
            )}
          </div>
        ) : (
          <span className={`${typographyClassNames['body-01']} text-muted`}>
            Not configured
          </span>
        )}
      </TableCell>

      <TableCell>
        <div className="app-button-group flex items-center gap-0">
          <IconOnlyButton
            kind="ghost"
            size="md"
            renderIcon={View}
            iconDescription="View detail"
            onClick={() => gn.goToAssistant(assistantId)}
          />
          {hasDeployment ? (
            <Access requirements={[ConsoleAccess.project.deployments.read]}>
              <IconOnlyButton
                kind="ghost"
                size="md"
                renderIcon={Rocket}
                iconDescription="Manage deployments"
                onClick={() => gn.goToManageAssistant(assistantId)}
              />
            </Access>
          ) : (
            <Access
              requirements={[
                ConsoleAccess.project.deployments.read,
                ConsoleAccess.project.deployments.manage,
              ]}
            >
              <IconOnlyButton
                kind="ghost"
                size="md"
                renderIcon={Rocket}
                iconDescription="Set up deployment"
                onClick={() => gn.goToManageAssistant(assistantId)}
              />
            </Access>
          )}
          <Access requirements={[ConsoleAccess.project.resources.create]}>
            <IconOnlyButton
              kind="ghost"
              size="md"
              renderIcon={SourceControl}
              iconDescription="Create new version"
              onClick={() => gn.goToCreateAssistantVersion(assistantId)}
            />
          </Access>
        </div>
      </TableCell>

      <TableCell className={`${typographyClassNames['body-01']}`}>
        {tags.length > 0 ? (
          <div className="flex flex-wrap gap-1">
            {visibleTags.map(tag => (
              <Tag key={tag} type="cool-gray" size="sm">
                {tag}
              </Tag>
            ))}
            {overflowTagCount > 0 && (
              <Tag type="gray" size="sm">
                +{overflowTagCount}
              </Tag>
            )}
          </div>
        ) : (
          <span className={`${typographyClassNames['body-01']} text-muted`}>
            -
          </span>
        )}
      </TableCell>

      <TableCell
        className={`${typographyClassNames['body-01']} min-w-36 whitespace-nowrap`}
      >
        {assistant.getUpdateddate()
          ? toHumanReadableDateTime(assistant.getUpdateddate()!)
          : '-'}
      </TableCell>
    </TableRow>
  );
};

const hasAssistantDeployment = (assistant: Assistant): boolean =>
  Boolean(
    assistant.getApideployment() ||
      assistant.getDebuggerdeployment() ||
      assistant.getWebplugindeployment() ||
      assistant.getPhonedeployment(),
  );

const formatProvider = (assistant: Assistant): string => {
  const provider = assistant.getAssistantprovider();
  if (provider) return provider.replace(/[-_]/g, ' ').toLowerCase();
  if (assistant.getAssistantprovidermodel()) return 'prompt';
  if (assistant.getAssistantprovideragentkit()) return 'agentkit';
  if (assistant.getAssistantproviderwebsocket()) return 'websocket';
  if (assistant.getAssistantprovideragentflow()) return 'agentflow';
  return '-';
};

export default React.memo(SingleAssistant);
