import React from 'react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, useLocation } from 'react-router-dom';

import { ConsoleAccess, Permission } from '@/access';
import developmentConfig from '@/configs/config.development.json';
import { AuthContext } from '@/context/auth-context';
import { ThemeProvider } from '@/theme/theme-provider';
import type { ThemeManifest } from '@/theme/types';
import { WorkspaceAccessBoundary } from '../workspace-access-boundary';

const theme = developmentConfig.theme as unknown as ThemeManifest;

function CurrentPath() {
  return <span data-testid="current-path">{useLocation().pathname}</span>;
}

function renderBoundary(projectPermissions: string[]) {
  return render(
    <MemoryRouter>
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
          <WorkspaceAccessBoundary
            requirements={[ConsoleAccess.projectAccessTokens.readMetadata]}
          >
            <div>Credential page</div>
          </WorkspaceAccessBoundary>
          <CurrentPath />
        </AuthContext.Provider>
      </ThemeProvider>
    </MemoryRouter>,
  );
}

describe('WorkspaceAccessBoundary', () => {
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

  it('renders the workspace page when access is allowed', () => {
    renderBoundary([Permission.ProjectAccessManage]);

    expect(screen.getByText('Credential page')).toBeInTheDocument();
    expect(
      screen.queryByRole('heading', { name: 'Access denied' }),
    ).not.toBeInTheDocument();
  });

  it('renders the shared access-denied state when access is denied', () => {
    renderBoundary([]);

    expect(
      screen.getByRole('heading', { name: 'Access denied' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Credential page')).not.toBeInTheDocument();
  });

  it('returns denied users to the dashboard', async () => {
    const user = userEvent.setup();
    renderBoundary([]);

    await user.click(screen.getByRole('button', { name: 'Back to dashboard' }));

    expect(screen.getByTestId('current-path')).toHaveTextContent('/dashboard');
  });
});
