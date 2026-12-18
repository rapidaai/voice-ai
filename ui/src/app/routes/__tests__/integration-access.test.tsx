import React from 'react';
import { render, screen } from '@testing-library/react';
import { MemoryRouter, useRoutes } from 'react-router-dom';

import { Permission, type PermissionKey } from '@/access';
import developmentConfig from '@/configs/config.development.json';
import { AuthContext } from '@/context/auth-context';
import { ThemeProvider } from '@/theme/theme-provider';
import type { ThemeManifest } from '@/theme/types';
import { integrationRoute } from '../integration';

const theme = developmentConfig.theme as unknown as ThemeManifest;

jest.mock('../workspace-route-layout', () => {
  const { Outlet } = jest.requireActual('react-router-dom');
  return { WorkspaceRouteLayout: () => <Outlet /> };
});

jest.mock('@/app/pages/external-integration', () => ({
  IntegrationModelPage: () => null,
  IntegrationModelInformationPage: () => null,
  IntegrationProjectCredentialPage: () => <div>Project credential page</div>,
  IntegrationPersonalCredentialPage: () => null,
}));

function IntegrationRoutes() {
  return useRoutes([integrationRoute]);
}

function renderRoute(projectPermissions: PermissionKey[]) {
  return render(
    <MemoryRouter initialEntries={['/integration/project-credential']}>
      <ThemeProvider theme={theme}>
        <AuthContext.Provider
          value={
            {
              getCurrentOrganization: () => ({ rolesList: [] }),
              getCurrentProject: () => ({
                rolesList: [
                  {
                    permissionsList: projectPermissions.map(key => ({ key })),
                  },
                ],
              }),
            } as never
          }
        >
          <IntegrationRoutes />
        </AuthContext.Provider>
      </ThemeProvider>
    </MemoryRouter>,
  );
}

describe('integration route access', () => {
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

  it('mounts the project credential page with management access', () => {
    renderRoute([Permission.ProjectAccessManage]);

    expect(screen.getByText('Project credential page')).toBeInTheDocument();
  });

  it('does not mount the project credential page without management access', () => {
    renderRoute([]);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(
      screen.queryByText('Project credential page'),
    ).not.toBeInTheDocument();
  });
});
