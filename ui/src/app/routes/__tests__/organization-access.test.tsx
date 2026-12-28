import React from 'react';
import { render, screen } from '@testing-library/react';
import { MemoryRouter, useRoutes } from 'react-router-dom';

import { Permission, type PermissionKey } from '@/access';
import developmentConfig from '@/configs/config.development.json';
import { AuthContext } from '@/context/auth-context';
import { ThemeProvider } from '@/theme/theme-provider';
import type { ThemeManifest } from '@/theme/types';
import { organizationRoute } from '../organization';

const theme = developmentConfig.theme as unknown as ThemeManifest;

jest.mock('../workspace-route-layout', () => {
  const { Outlet } = jest.requireActual('react-router-dom');
  return { WorkspaceRouteLayout: () => <Outlet /> };
});

jest.mock('@/app/pages/workspace', () => ({
  OrganizationsPage: () => <div>Organizations</div>,
  BillingPaymentsPage: () => <div>Billing and Payments</div>,
  OrganizationUserPage: () => <div>Organization users</div>,
  OrganizationProjectPage: () => <div>Organization projects</div>,
  OrganizationRoleCatalogPage: () => <div>Organization roles</div>,
  OrganizationRoleDetailPage: () => <div>Organization role detail</div>,
}));

function OrganizationRoutes() {
  return useRoutes([organizationRoute]);
}

function renderRoute(path: string, permissions: PermissionKey[]) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <ThemeProvider theme={theme}>
        <AuthContext.Provider
          value={
            {
              getCurrentOrganization: () => ({
                rolesList: [
                  {
                    permissionsList: permissions.map(key => ({ key })),
                  },
                ],
              }),
              getCurrentProject: () => ({ rolesList: [] }),
            } as never
          }
        >
          <OrganizationRoutes />
        </AuthContext.Provider>
      </ThemeProvider>
    </MemoryRouter>,
  );
}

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

describe('organization route access', () => {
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
      '/organization/billing',
      Permission.OrganizationBillingRead,
      'Billing and Payments',
    ],
    [
      '/organization/users',
      Permission.OrganizationMembersRead,
      'Organization users',
    ],
    [
      '/organization/projects',
      Permission.OrganizationProjectsRead,
      'Organization projects',
    ],
    [
      '/organization/roles',
      Permission.OrganizationRolesRead,
      'Organization roles',
    ],
    [
      '/organization/roles/role-1',
      Permission.OrganizationRolesRead,
      'Organization role detail',
    ],
  ])('mounts %s with its read permission', (path, permission, content) => {
    renderRoute(path, [permission as PermissionKey]);

    expect(screen.getByText(content)).toBeInTheDocument();
  });

  it('does not mount an organization page without its read permission', () => {
    renderRoute('/organization/users', []);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Organization users')).not.toBeInTheDocument();
  });
  it('denies billing access without billing read permission', () => {
    renderRoute('/organization/billing', [Permission.OrganizationRead]);
    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Billing and Payments')).not.toBeInTheDocument();
  });
  it('lists memberships without selected organization permissions', () => {
    renderRoute('/organization', []);
    expect(screen.getByText('Organizations')).toBeInTheDocument();
  });
});
