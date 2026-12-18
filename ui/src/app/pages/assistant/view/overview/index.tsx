import { Assistant } from '@rapidaai/react';
import { Checklist } from '@/app/components/ui/composites/carbon-checklist';
import type {
  Kind as ChecklistTaskKind,
  Theme as ChecklistTheme,
} from '@/app/components/ui/composites/carbon-checklist';
import { SectionLoader } from '@/app/components/ui/feedback';
import { AssistantAnalytics } from '@/app/pages/assistant/view/overview/assistant-analytics';
import { useRapidaStore } from '@/stores/app';
import { FC } from 'react';
import { useGlobalNavigation } from '@/hooks/use-global-navigator';
import { SourceControl } from '@carbon/icons-react';
import { ResourceDetailHeader } from '@/app/components/layout/resource-detail-header';
import { useTheme } from '@/theme/theme-provider';
import { Access, ConsoleAccess } from '@/access';

const uncheckedChecklistTask = 'unchecked' as ChecklistTaskKind;
const checkedChecklistTask = 'checked' as ChecklistTaskKind;
const indeterminateChecklistTask = 'indeterminate' as ChecklistTaskKind;

export const Overview: FC<{ currentAssistant: Assistant }> = ({
  currentAssistant,
}) => {
  const rapidaContext = useRapidaStore();
  const navigation = useGlobalNavigation();
  const { resolvedMode } = useTheme();
  const assistantId = currentAssistant.getId();
  const deployments = [
    currentAssistant.getApideployment(),
    currentAssistant.getDebuggerdeployment(),
    currentAssistant.getWebplugindeployment(),
    currentAssistant.getPhonedeployment(),
  ].filter(Boolean);
  const hasConfiguredDeployment = deployments.length > 0;
  const hasActiveDeployment = deployments.some(
    deployment => deployment?.getStatus().toUpperCase() === 'ACTIVE',
  );
  const deploymentProgress = hasConfiguredDeployment ? 75 : 25;

  if (rapidaContext.loading) {
    return (
      <div className="h-full flex flex-col items-center justify-center">
        <SectionLoader />
      </div>
    );
  }

  return (
    <div
      data-assistant-overview-surface
      className="flex flex-1 grow flex-col bg-layer"
    >
      <ResourceDetailHeader
        collectionHref="/deployment/assistant"
        collectionLabel="Assistants"
        resourceName={currentAssistant.getName()}
        actionsLabel="Assistant overview header actions"
        primaryAction={{
          label: 'Create new version',
          icon: SourceControl,
          onClick: () => navigation.goToCreateAssistantVersion(assistantId),
        }}
        primaryActionRequirements={[ConsoleAccess.project.resources.create]}
      />

      {!hasActiveDeployment && (
        <Access
          requirements={[
            ConsoleAccess.project.deployments.read,
            ConsoleAccess.project.deployments.manage,
          ]}
        >
          <Checklist
            chartLabel={`${deploymentProgress}% complete`}
            chartValue={deploymentProgress / 100}
            checklistAriaLabel="Assistant deployment checklist"
            checklistToggleAriaLabel="Toggle assistant deployment checklist"
            className="app-onboarding-checklist fixed bottom-4 right-4 z-30 max-h-[calc(100vh-2rem)] w-[calc(100%_-_5rem)] max-w-[400px] overflow-auto border border-border-strong shadow-xl"
            onClickViewAll={() =>
              navigation.goToDeploymentAssistant(assistantId)
            }
            taskLists={[
              {
                title: 'Deployment setup',
                tasks: [
                  {
                    kind: checkedChecklistTask,
                    label: 'Assistant created',
                  },
                  {
                    kind: hasConfiguredDeployment
                      ? checkedChecklistTask
                      : uncheckedChecklistTask,
                    label: 'Choose a deployment channel',
                    onClick: () =>
                      navigation.goToDeploymentAssistant(assistantId),
                  },
                  {
                    kind: hasConfiguredDeployment
                      ? checkedChecklistTask
                      : uncheckedChecklistTask,
                    label: 'Configure deployment settings',
                    onClick: () =>
                      navigation.goToDeploymentAssistant(assistantId),
                  },
                  {
                    kind: hasConfiguredDeployment
                      ? indeterminateChecklistTask
                      : uncheckedChecklistTask,
                    label: 'Enable your deployment',
                    onClick: () =>
                      navigation.goToDeploymentAssistant(assistantId),
                  },
                ],
              },
            ]}
            title="Deploy your assistant"
            theme={resolvedMode as ChecklistTheme}
            toggleLabel="Collapse or expand deployment setup"
            viewAllLabel="View deployment options"
          />
        </Access>
      )}

      <Access requirements={[ConsoleAccess.project.observability.read]}>
        <AssistantAnalytics assistant={currentAssistant} />
      </Access>
    </div>
  );
};
