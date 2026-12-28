import React from 'react';
import { render, screen } from '@testing-library/react';
import { MemoryRouter, useRoutes } from 'react-router-dom';

import { Permission, type PermissionKey } from '@/access';
import developmentConfig from '@/configs/config.development.json';
import { AuthContext } from '@/context/auth-context';
import { ThemeProvider } from '@/theme/theme-provider';
import type { ThemeManifest } from '@/theme/types';
import { deploymentRoute } from '../deployment';

const theme = developmentConfig.theme as unknown as ThemeManifest;

jest.mock('../workspace-route-layout', () => {
  const { Outlet } = jest.requireActual('react-router-dom');
  return { WorkspaceRouteLayout: () => <Outlet /> };
});

jest.mock('@/app/pages/assistant', () => {
  const page = (label: string) => () => <div>{label}</div>;
  return {
    DeploymentAssistantPage: page('Assistant listing'),
    DeploymentCreateAssistantPage: page('Create assistant'),
    DeploymentCreateAgentKitPage: page('Create AgentKit assistant'),
    DeploymentCreateWebsocketPage: page('Create WebSocket assistant'),
    DeploymentCreateAgentflowPage: page('Create Agentflow assistant'),
    DeploymentViewAssistantPage: page('Assistant view'),
    DeploymentCreateVersionAssistantPage: page('Create version'),
    DeploymentCreateWebsocketVersionAssistantPage: page(
      'Create WebSocket version',
    ),
    DeploymentCreateAgentKitVersionAssistantPage: page(
      'Create AgentKit version',
    ),
    DeploymentCreateAgentflowVersionAssistantPage: page(
      'Create Agentflow version',
    ),
    DeploymentEditAssistantPage: page('Edit assistant'),
    DeploymentConfigureAssistantAnalysisPage: page('Analysis list'),
    DeploymentCreateAssistantAnalysisPage: page('Create analysis'),
    DeploymentUpdateAssistantAnalysisPage: page('Edit analysis'),
    DeploymentConfigureAssistantToolPage: page('Tool list'),
    DeploymentCreateAssistantToolPage: page('Create tool'),
    DeploymentUpdateAssistantToolPage: page('Edit tool'),
    DeploymentConfigureAssistantWebhookPage: page('Webhook list'),
    DeploymentCreateAssistantWebhookPage: page('Create webhook'),
    DeploymentUpdateAssistantWebhookPage: page('Edit webhook'),
    DeploymentConfigureAssistantTelemetryPage: page('Telemetry list'),
    DeploymentCreateAssistantTelemetryPage: page('Create telemetry'),
    DeploymentUpdateAssistantTelemetryPage: page('Edit telemetry'),
    DeploymentConfigureAssistantStoragePage: page('Storage list'),
    DeploymentCreateAssistantStoragePage: page('Create storage'),
    DeploymentUpdateAssistantStoragePage: page('Edit storage'),
    DeploymentConfigureAssistantAuthenticationPage: page('Authentication list'),
    DeploymentCreateAssistantAuthenticationPage: page('Create authentication'),
    DeploymentUpdateAssistantAuthenticationPage: page('Edit authentication'),
    DeploymentConversationDetailPage: page('Session detail'),
    DeploymentConfigureAssistantDeploymentPage: page('Deployment list'),
    DeploymentConfigureAssistantWebDeploymentPage: page(
      'Create web deployment',
    ),
    DeploymentEditAssistantWebDeploymentPage: page('Edit web deployment'),
    DeploymentConfigureAssistantCallDeploymentPage: page(
      'Create call deployment',
    ),
    DeploymentEditAssistantCallDeploymentPage: page('Edit call deployment'),
    DeploymentConfigureAssistantApiDeploymentPage: page(
      'Create API deployment',
    ),
    DeploymentEditAssistantApiDeploymentPage: page('Edit API deployment'),
    DeploymentConfigureAssistantDebuggerDeploymentPage: page(
      'Create debugger deployment',
    ),
    DeploymentEditAssistantDebuggerDeploymentPage: page(
      'Edit debugger deployment',
    ),
  };
});

jest.mock('@/app/pages/assistant/view/assistant-view.layout', () => {
  const { Outlet } = jest.requireActual('react-router-dom');
  return { AssistantViewLayout: () => <Outlet /> };
});

jest.mock('@/app/pages/preview-agent', () => ({
  PreviewVoiceAgentV2Page: () => <div>Chat playground</div>,
  PreviewPhoneAgentPage: () => <div>Phone playground</div>,
}));

jest.mock('@/app/pages/endpoint', () => ({
  DeploymentEndpointPage: () => <div>Endpoint listing</div>,
  DeploymentCreateEndpointPage: () => <div>Create endpoint</div>,
  DeploymentViewEndpointPage: ({ tab }: { tab: string }) => (
    <div>Endpoint {tab}</div>
  ),
  DeploymentCreateVersionEndpointPage: () => <div>Create endpoint version</div>,
  DeploymentConfigureEndpointPage: () => <div>Configure endpoint</div>,
}));

jest.mock('@/app/pages/endpoint/view/endpoint-view.layout', () => {
  const { Outlet } = jest.requireActual('react-router-dom');
  return { EndpointViewLayout: () => <Outlet /> };
});

function DeploymentRoutes() {
  return useRoutes([deploymentRoute]);
}

function renderRoute(path: string, permissions: PermissionKey[]) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <ThemeProvider theme={theme}>
        <AuthContext.Provider
          value={
            {
              getCurrentOrganization: () => ({ rolesList: [] }),
              getCurrentProject: () => ({
                rolesList: [
                  {
                    permissionsList: permissions.map(key => ({ key })),
                  },
                ],
              }),
            } as never
          }
        >
          <DeploymentRoutes />
        </AuthContext.Provider>
      </ThemeProvider>
    </MemoryRouter>,
  );
}

describe('assistant route access', () => {
  beforeAll(() => {
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      value: jest.fn().mockReturnValue({
        matches: false,
        addEventListener: jest.fn(),
        removeEventListener: jest.fn(),
      }),
    });
  });

  it.each([
    [
      '/deployment/assistant',
      Permission.ProjectResourcesRead,
      'Assistant listing',
    ],
    [
      '/deployment/assistant/create-assistant',
      Permission.ProjectResourcesCreate,
      'Create assistant',
    ],
  ])('mounts %s with its resource permission', (path, permission, content) => {
    renderRoute(path, [permission as PermissionKey]);

    expect(screen.getByText(content)).toBeInTheDocument();
  });

  it('requires resource read access for assistant detail routes', () => {
    renderRoute('/deployment/assistant/assistant-1/overview', []);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Assistant view')).not.toBeInTheDocument();
  });

  it('requires resource create access for direct version creation', () => {
    renderRoute('/deployment/assistant/assistant-1/create-new-version', [
      Permission.ProjectResourcesRead,
    ]);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Create version')).not.toBeInTheDocument();
  });

  it('requires conversation read access for sessions', () => {
    renderRoute('/deployment/assistant/assistant-1/sessions', [
      Permission.ProjectResourcesRead,
    ]);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
  });

  it('requires runtime invoke access for playground routes', () => {
    renderRoute('/deployment/assistant/assistant-1/playground/chat', [
      Permission.ProjectResourcesRead,
    ]);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Chat playground')).not.toBeInTheDocument();
  });

  it('requires deployment read access for the deployment list', () => {
    renderRoute('/deployment/assistant/assistant-1/deployment', [
      Permission.ProjectResourcesRead,
    ]);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Deployment list')).not.toBeInTheDocument();
  });
});

describe('endpoint route access', () => {
  it.each([
    [
      '/deployment/endpoint',
      Permission.ProjectResourcesRead,
      'Endpoint listing',
    ],
    [
      '/deployment/endpoint/create-endpoint',
      Permission.ProjectResourcesCreate,
      'Create endpoint',
    ],
  ])('mounts %s with its resource permission', (path, permission, content) => {
    renderRoute(path, [permission as PermissionKey]);

    expect(screen.getByText(content)).toBeInTheDocument();
  });

  it('requires resource read access for endpoint detail routes', () => {
    renderRoute('/deployment/endpoint/endpoint-1/overview', []);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Endpoint overview')).not.toBeInTheDocument();
  });

  it('requires observability read access for endpoint logs', () => {
    renderRoute('/deployment/endpoint/endpoint-1/logs', [
      Permission.ProjectResourcesRead,
    ]);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Endpoint logs')).not.toBeInTheDocument();
  });

  it('requires runtime invoke access for the endpoint playground', () => {
    renderRoute('/deployment/endpoint/endpoint-1/playground', [
      Permission.ProjectResourcesRead,
    ]);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Endpoint playground')).not.toBeInTheDocument();
  });

  it('requires resource update access for endpoint version creation', () => {
    renderRoute('/deployment/endpoint/endpoint-1/create-endpoint-version', [
      Permission.ProjectResourcesRead,
    ]);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(
      screen.queryByText('Create endpoint version'),
    ).not.toBeInTheDocument();
  });
});
