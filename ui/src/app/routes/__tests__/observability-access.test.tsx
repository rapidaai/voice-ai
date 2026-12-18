import React from 'react';
import { render, screen } from '@testing-library/react';
import { MemoryRouter, useRoutes } from 'react-router-dom';

import { Permission, type PermissionKey } from '@/access';
import developmentConfig from '@/configs/config.development.json';
import { AuthContext } from '@/context/auth-context';
import { ThemeProvider } from '@/theme/theme-provider';
import type { ThemeManifest } from '@/theme/types';
import { observabilityRoute } from '../observability';

const theme = developmentConfig.theme as unknown as ThemeManifest;

jest.mock('../workspace-route-layout', () => {
  const { Outlet } = jest.requireActual('react-router-dom');
  return { WorkspaceRouteLayout: () => <Outlet /> };
});

jest.mock('@/app/pages/activities', () => {
  const page = (label: string) => () => <div>{label}</div>;
  return {
    LLMActivityListingPage: page('LLM logs'),
    RequestActivityListingPage: page('Request logs'),
    KnowledgeActivityListingPage: page('Knowledge logs'),
    ToolActivityListingPage: page('Tool logs'),
    ConversationActivityListingPage: page('Conversation logs'),
    TraceExplorerPage: page('Traces'),
  };
});

function ObservabilityRoutes() {
  return useRoutes([observabilityRoute]);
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
          <ObservabilityRoutes />
        </AuthContext.Provider>
      </ThemeProvider>
    </MemoryRouter>,
  );
}

describe('observability route access', () => {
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
    ['/logs', 'LLM logs'],
    ['/logs/request', 'Request logs'],
    ['/logs/tool', 'Tool logs'],
    ['/logs/traces', 'Traces'],
  ])('mounts %s with observability read access', (path, content) => {
    renderRoute(path, [Permission.ProjectObservabilityRead]);

    expect(screen.getByText(content)).toBeInTheDocument();
  });

  it('mounts conversation logs with conversation read access', () => {
    renderRoute('/logs/conversation', [Permission.ProjectConversationsRead]);

    expect(screen.getByText('Conversation logs')).toBeInTheDocument();
  });

  it('denies conversation logs with observability read access alone', () => {
    renderRoute('/logs/conversation', [Permission.ProjectObservabilityRead]);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Conversation logs')).not.toBeInTheDocument();
  });

  it('denies direct observability access without read permission', () => {
    renderRoute('/logs/traces', []);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Traces')).not.toBeInTheDocument();
  });
});
