import { SkeletonText } from '@carbon/react';
import type { ReactNode } from 'react';
import { Navigate, type RouteObject } from 'react-router-dom';
import {
  DeploymentEndpointPage,
  DeploymentCreateEndpointPage,
  DeploymentViewEndpointPage,
  DeploymentCreateVersionEndpointPage,
  DeploymentConfigureEndpointPage,
} from '@/app/pages/endpoint';
import {
  DeploymentCreateAssistantPage,
  DeploymentAssistantPage,
  DeploymentViewAssistantPage,
  DeploymentCreateVersionAssistantPage,
  DeploymentConfigureAssistantWebDeploymentPage,
  DeploymentEditAssistantWebDeploymentPage,
  DeploymentConfigureAssistantCallDeploymentPage,
  DeploymentEditAssistantCallDeploymentPage,
  DeploymentConfigureAssistantToolPage,
  DeploymentConfigureAssistantAnalysisPage,
  DeploymentConfigureAssistantApiDeploymentPage,
  DeploymentEditAssistantApiDeploymentPage,
  DeploymentConfigureAssistantDebuggerDeploymentPage,
  DeploymentEditAssistantDebuggerDeploymentPage,
  DeploymentEditAssistantPage,
  DeploymentConfigureAssistantWebhookPage,
  DeploymentCreateAssistantWebhookPage,
  DeploymentUpdateAssistantWebhookPage,
  DeploymentConfigureAssistantTelemetryPage,
  DeploymentCreateAssistantTelemetryPage,
  DeploymentUpdateAssistantTelemetryPage,
  DeploymentConfigureAssistantStoragePage,
  DeploymentCreateAssistantStoragePage,
  DeploymentUpdateAssistantStoragePage,
  DeploymentConfigureAssistantAuthenticationPage,
  DeploymentCreateAssistantAuthenticationPage,
  DeploymentUpdateAssistantAuthenticationPage,
  DeploymentConversationDetailPage,
  DeploymentCreateAssistantAnalysisPage,
  DeploymentUpdateAssistantAnalysisPage,
  DeploymentUpdateAssistantToolPage,
  DeploymentCreateAssistantToolPage,
  DeploymentConfigureAssistantDeploymentPage,
  DeploymentCreateWebsocketVersionAssistantPage,
  DeploymentCreateAgentKitVersionAssistantPage,
  DeploymentCreateAgentflowVersionAssistantPage,
  DeploymentCreateAgentKitPage,
  DeploymentCreateWebsocketPage,
  DeploymentCreateAgentflowPage,
} from '@/app/pages/assistant';
import { AssistantViewLayout } from '@/app/pages/assistant/view/assistant-view.layout';
import { EndpointViewLayout } from '@/app/pages/endpoint/view/endpoint-view.layout';
import {
  PreviewPhoneAgentPage,
  PreviewVoiceAgentV2Page,
} from '@/app/pages/preview-agent';
import { useAssistantPageStore } from '@/stores/assistant/assistant.store';
import { useEndpointPageStore } from '@/stores/endpoint';
import { breadcrumb, type BreadcrumbLabelProps } from './breadcrumb-handle';
import { WorkspaceRouteLayout } from './workspace-route-layout';
import { ConsoleAccess, type AccessRequirements } from '@/access';
import { WorkspaceAccessBoundary } from '@/app/components/access';

const requireWorkspaceAccess = (
  element: ReactNode,
  requirements: AccessRequirements,
) => (
  <WorkspaceAccessBoundary requirements={requirements}>
    {element}
  </WorkspaceAccessBoundary>
);

function AssistantBreadcrumbLabel({ params }: BreadcrumbLabelProps) {
  const assistant = useAssistantPageStore(state => state.currentAssistant);
  const status = useAssistantPageStore(state => state.currentAssistantStatus);
  if (status === 'error') return <>Assistant unavailable</>;
  if (!assistant || assistant.getId() !== params.assistantId) {
    return <SkeletonText className="mb-0!" width="8rem" />;
  }

  return assistant.getName();
}

function EndpointBreadcrumbLabel({ params }: BreadcrumbLabelProps) {
  const endpoint = useEndpointPageStore(state => state.currentEndpoint);
  if (!endpoint || endpoint.getId() !== params.endpointId) {
    return <SkeletonText className="mb-0!" width="8rem" />;
  }

  return endpoint.getName();
}

export const deploymentRoute: RouteObject = {
  path: '/deployment',
  element: <WorkspaceRouteLayout />,
  handle: breadcrumb('Deployment'),
  children: [
    { index: true, element: <Navigate to="assistant" replace /> },
    {
      path: 'endpoint',
      handle: breadcrumb('Endpoints'),
      children: [
        {
          index: true,
          element: requireWorkspaceAccess(<DeploymentEndpointPage />, [
            ConsoleAccess.project.resources.read,
          ]),
        },
        {
          path: 'create-endpoint',
          element: requireWorkspaceAccess(<DeploymentCreateEndpointPage />, [
            ConsoleAccess.project.resources.create,
          ]),
          handle: breadcrumb('Create endpoint'),
        },
        {
          path: 'configure-endpoint',
          handle: breadcrumb('Configure endpoint'),
          children: [
            {
              index: true,
              element: requireWorkspaceAccess(
                <DeploymentCreateEndpointPage />,
                [ConsoleAccess.project.resources.create],
              ),
            },
            {
              path: ':endpointId',
              element: requireWorkspaceAccess(
                <DeploymentConfigureEndpointPage />,
                [ConsoleAccess.project.resources.update],
              ),
              handle: breadcrumb('Edit endpoint'),
            },
          ],
        },
        {
          path: ':endpointId',
          element: requireWorkspaceAccess(<EndpointViewLayout />, [
            ConsoleAccess.project.resources.read,
          ]),
          handle: {
            breadcrumb: {
              render: EndpointBreadcrumbLabel,
              overflowLabel: 'Endpoint',
            },
          },
          children: [
            { index: true, element: <Navigate to="overview" replace /> },
            {
              path: 'overview',
              element: <DeploymentViewEndpointPage tab="overview" />,
              handle: breadcrumb('Overview'),
            },
            {
              path: 'logs',
              element: requireWorkspaceAccess(
                <DeploymentViewEndpointPage tab="logs" />,
                [ConsoleAccess.project.observability.read],
              ),
              handle: breadcrumb('Logs'),
            },
            {
              path: 'versions',
              element: <DeploymentViewEndpointPage tab="versions" />,
              handle: breadcrumb('Versions'),
            },
            {
              path: 'settings',
              element: <DeploymentViewEndpointPage tab="settings" />,
              handle: breadcrumb('Settings'),
            },
            {
              path: 'playground',
              element: requireWorkspaceAccess(
                <DeploymentViewEndpointPage tab="playground" />,
                [ConsoleAccess.project.runtime.invoke],
              ),
              handle: breadcrumb('Playground'),
            },
            {
              path: 'create-endpoint-version',
              element: requireWorkspaceAccess(
                <DeploymentCreateVersionEndpointPage />,
                [ConsoleAccess.project.resources.update],
              ),
              handle: breadcrumb('Create version'),
            },
          ],
        },
      ],
    },
    {
      path: 'assistant',
      handle: breadcrumb('Assistants'),
      children: [
        {
          index: true,
          element: requireWorkspaceAccess(<DeploymentAssistantPage />, [
            ConsoleAccess.project.resources.read,
          ]),
        },
        {
          path: 'create-assistant',
          element: requireWorkspaceAccess(<DeploymentCreateAssistantPage />, [
            ConsoleAccess.project.resources.create,
          ]),
          handle: breadcrumb('Create Assistant'),
        },
        {
          path: 'connect-websocket',
          element: requireWorkspaceAccess(<DeploymentCreateWebsocketPage />, [
            ConsoleAccess.project.resources.create,
          ]),
          handle: breadcrumb('Connect WebSocket'),
        },
        {
          path: 'connect-agentkit',
          element: requireWorkspaceAccess(<DeploymentCreateAgentKitPage />, [
            ConsoleAccess.project.resources.create,
          ]),
          handle: breadcrumb('Connect AgentKit'),
        },
        {
          path: 'create-agentflow',
          element: requireWorkspaceAccess(<DeploymentCreateAgentflowPage />, [
            ConsoleAccess.project.resources.create,
          ]),
          handle: breadcrumb('Create agentflow'),
        },
        {
          path: ':assistantId',
          element: requireWorkspaceAccess(<AssistantViewLayout />, [
            ConsoleAccess.project.resources.read,
          ]),
          handle: {
            breadcrumb: {
              render: AssistantBreadcrumbLabel,
              overflowLabel: 'Assistant',
            },
          },
          children: [
            { index: true, element: <Navigate to="overview" replace /> },
            {
              path: 'overview',
              element: <DeploymentViewAssistantPage tab="overview" />,
              handle: breadcrumb('Overview'),
            },
            {
              path: 'version-history',
              element: <DeploymentViewAssistantPage tab="version-history" />,
              handle: breadcrumb('Version history'),
            },
            {
              path: 'sessions',
              handle: breadcrumb('Sessions'),
              children: [
                {
                  index: true,
                  element: requireWorkspaceAccess(
                    <DeploymentViewAssistantPage tab="sessions" />,
                    [ConsoleAccess.project.conversations.read],
                  ),
                },
                {
                  path: ':sessionId',
                  element: requireWorkspaceAccess(
                    <DeploymentConversationDetailPage />,
                    [ConsoleAccess.project.conversations.read],
                  ),
                  handle: breadcrumb('Session details'),
                },
              ],
            },
            {
              path: 'playground',
              handle: breadcrumb('Playground'),
              children: [
                { index: true, element: <Navigate to="chat" replace /> },
                {
                  path: 'chat',
                  element: requireWorkspaceAccess(
                    <PreviewVoiceAgentV2Page embedded />,
                    [ConsoleAccess.project.runtime.invoke],
                  ),
                  handle: breadcrumb('Chat'),
                },
                {
                  path: 'phone',
                  element: requireWorkspaceAccess(
                    <PreviewPhoneAgentPage embedded />,
                    [ConsoleAccess.project.runtime.invoke],
                  ),
                  handle: breadcrumb('Phone'),
                },
              ],
            },
            {
              path: 'create-new-version',
              element: requireWorkspaceAccess(
                <DeploymentCreateVersionAssistantPage />,
                [ConsoleAccess.project.resources.create],
              ),
              handle: breadcrumb('Create version'),
            },
            {
              path: 'create-websocket-version',
              element: requireWorkspaceAccess(
                <DeploymentCreateWebsocketVersionAssistantPage />,
                [ConsoleAccess.project.resources.create],
              ),
              handle: breadcrumb('Create WebSocket version'),
            },
            {
              path: 'create-agentkit-version',
              element: requireWorkspaceAccess(
                <DeploymentCreateAgentKitVersionAssistantPage />,
                [ConsoleAccess.project.resources.create],
              ),
              handle: breadcrumb('Create AgentKit Version'),
            },
            {
              path: 'create-agentflow-version',
              element: requireWorkspaceAccess(
                <DeploymentCreateAgentflowVersionAssistantPage />,
                [ConsoleAccess.project.resources.create],
              ),
              handle: breadcrumb('Create agentflow version'),
            },
            {
              path: 'edit-assistant',
              element: <DeploymentEditAssistantPage />,
              handle: breadcrumb('Edit assistant'),
            },
            {
              path: 'edit-agentflow',
              element: requireWorkspaceAccess(
                <DeploymentCreateAgentflowVersionAssistantPage />,
                [ConsoleAccess.project.resources.create],
              ),
              handle: breadcrumb('Edit agentflow'),
            },
            {
              path: 'configure-analysis',
              handle: breadcrumb('Analysis'),
              children: [
                {
                  index: true,
                  element: <DeploymentConfigureAssistantAnalysisPage />,
                },
                {
                  path: 'create',
                  element: requireWorkspaceAccess(
                    <DeploymentCreateAssistantAnalysisPage />,
                    [ConsoleAccess.project.resources.create],
                  ),
                  handle: breadcrumb('Create'),
                },
                {
                  path: ':analysisId',
                  element: requireWorkspaceAccess(
                    <DeploymentUpdateAssistantAnalysisPage />,
                    [ConsoleAccess.project.resources.update],
                  ),
                  handle: breadcrumb('Edit'),
                },
              ],
            },
            {
              path: 'configure-tool',
              handle: breadcrumb('Tools'),
              children: [
                {
                  index: true,
                  element: <DeploymentConfigureAssistantToolPage />,
                },
                {
                  path: 'create',
                  element: requireWorkspaceAccess(
                    <DeploymentCreateAssistantToolPage />,
                    [ConsoleAccess.project.resources.create],
                  ),
                  handle: breadcrumb('Create'),
                },
                {
                  path: ':assistantToolId',
                  element: requireWorkspaceAccess(
                    <DeploymentUpdateAssistantToolPage />,
                    [ConsoleAccess.project.resources.update],
                  ),
                  handle: breadcrumb('Edit'),
                },
              ],
            },
            {
              path: 'configure-webhook',
              handle: breadcrumb('Webhooks'),
              children: [
                {
                  index: true,
                  element: <DeploymentConfigureAssistantWebhookPage />,
                },
                {
                  path: 'create',
                  element: requireWorkspaceAccess(
                    <DeploymentCreateAssistantWebhookPage />,
                    [ConsoleAccess.project.resources.create],
                  ),
                  handle: breadcrumb('Create'),
                },
                {
                  path: ':webhookId',
                  element: requireWorkspaceAccess(
                    <DeploymentUpdateAssistantWebhookPage />,
                    [ConsoleAccess.project.resources.update],
                  ),
                  handle: breadcrumb('Edit'),
                },
              ],
            },
            {
              path: 'configure-authentication',
              handle: breadcrumb('Authentication'),
              children: [
                {
                  index: true,
                  element: <DeploymentConfigureAssistantAuthenticationPage />,
                },
                {
                  path: 'create',
                  element: requireWorkspaceAccess(
                    <DeploymentCreateAssistantAuthenticationPage />,
                    [ConsoleAccess.project.resources.create],
                  ),
                  handle: breadcrumb('Create'),
                },
                {
                  path: 'edit',
                  element: requireWorkspaceAccess(
                    <DeploymentUpdateAssistantAuthenticationPage />,
                    [ConsoleAccess.project.resources.update],
                  ),
                  handle: breadcrumb('Edit'),
                },
              ],
            },
            {
              path: 'configure-telemetry',
              handle: breadcrumb('Telemetry'),
              children: [
                {
                  index: true,
                  element: <DeploymentConfigureAssistantTelemetryPage />,
                },
                {
                  path: 'create',
                  element: requireWorkspaceAccess(
                    <DeploymentCreateAssistantTelemetryPage />,
                    [ConsoleAccess.project.resources.create],
                  ),
                  handle: breadcrumb('Create'),
                },
                {
                  path: ':telemetryId',
                  element: requireWorkspaceAccess(
                    <DeploymentUpdateAssistantTelemetryPage />,
                    [ConsoleAccess.project.resources.update],
                  ),
                  handle: breadcrumb('Edit'),
                },
              ],
            },
            {
              path: 'configure-storage',
              handle: breadcrumb('Storage'),
              children: [
                {
                  index: true,
                  element: <DeploymentConfigureAssistantStoragePage />,
                },
                {
                  path: 'create',
                  element: requireWorkspaceAccess(
                    <DeploymentCreateAssistantStoragePage />,
                    [ConsoleAccess.project.resources.create],
                  ),
                  handle: breadcrumb('Create'),
                },
                {
                  path: ':storageId',
                  element: requireWorkspaceAccess(
                    <DeploymentUpdateAssistantStoragePage />,
                    [ConsoleAccess.project.resources.update],
                  ),
                  handle: breadcrumb('Edit'),
                },
              ],
            },
            {
              path: 'deployment',
              handle: breadcrumb('Deployments'),
              children: [
                {
                  index: true,
                  element: requireWorkspaceAccess(
                    <DeploymentConfigureAssistantDeploymentPage />,
                    [ConsoleAccess.project.deployments.read],
                  ),
                },
                {
                  path: 'web',
                  handle: breadcrumb('Web'),
                  children: [
                    {
                      index: true,
                      element: requireWorkspaceAccess(
                        <DeploymentConfigureAssistantWebDeploymentPage />,
                        [
                          ConsoleAccess.project.deployments.read,
                          ConsoleAccess.project.deployments.manage,
                        ],
                      ),
                    },
                    {
                      path: ':deploymentId',
                      element: requireWorkspaceAccess(
                        <DeploymentEditAssistantWebDeploymentPage />,
                        [
                          ConsoleAccess.project.deployments.read,
                          ConsoleAccess.project.deployments.manage,
                        ],
                      ),
                      handle: breadcrumb('Edit'),
                    },
                  ],
                },
                {
                  path: 'call',
                  handle: breadcrumb('Call'),
                  children: [
                    {
                      index: true,
                      element: requireWorkspaceAccess(
                        <DeploymentConfigureAssistantCallDeploymentPage />,
                        [
                          ConsoleAccess.project.deployments.read,
                          ConsoleAccess.project.deployments.manage,
                        ],
                      ),
                    },
                    {
                      path: ':deploymentId',
                      element: requireWorkspaceAccess(
                        <DeploymentEditAssistantCallDeploymentPage />,
                        [
                          ConsoleAccess.project.deployments.read,
                          ConsoleAccess.project.deployments.manage,
                        ],
                      ),
                      handle: breadcrumb('Edit'),
                    },
                  ],
                },
                {
                  path: 'api',
                  handle: breadcrumb('API'),
                  children: [
                    {
                      index: true,
                      element: requireWorkspaceAccess(
                        <DeploymentConfigureAssistantApiDeploymentPage />,
                        [
                          ConsoleAccess.project.deployments.read,
                          ConsoleAccess.project.deployments.manage,
                        ],
                      ),
                    },
                    {
                      path: ':deploymentId',
                      element: requireWorkspaceAccess(
                        <DeploymentEditAssistantApiDeploymentPage />,
                        [
                          ConsoleAccess.project.deployments.read,
                          ConsoleAccess.project.deployments.manage,
                        ],
                      ),
                      handle: breadcrumb('Edit'),
                    },
                  ],
                },
                {
                  path: 'debugger',
                  handle: breadcrumb('Debugger'),
                  children: [
                    {
                      index: true,
                      element: requireWorkspaceAccess(
                        <DeploymentConfigureAssistantDebuggerDeploymentPage />,
                        [
                          ConsoleAccess.project.deployments.read,
                          ConsoleAccess.project.deployments.manage,
                        ],
                      ),
                    },
                    {
                      path: ':deploymentId',
                      element: requireWorkspaceAccess(
                        <DeploymentEditAssistantDebuggerDeploymentPage />,
                        [
                          ConsoleAccess.project.deployments.read,
                          ConsoleAccess.project.deployments.manage,
                        ],
                      ),
                      handle: breadcrumb('Edit'),
                    },
                  ],
                },
              ],
            },
          ],
        },
      ],
    },
  ],
};
