import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';

import { Permission, type PermissionKey } from '@/access';
import { AuthContext } from '@/context/auth-context';
import { OverviewPage } from './index';

const mockGetWorkspaceOrganization = jest.fn();
const mockUpdateWorkspaceOrganization = jest.fn();
const mockShowLoader = jest.fn();
const mockHideLoader = jest.fn();

jest.mock('@/hooks/use-credential', () => ({
  useCredential: () => ['user-1', 'token-1', 'project-1', 'organization-1'],
}));

jest.mock('@/stores/app', () => ({
  useRapidaStore: () => ({
    loading: false,
    showLoader: mockShowLoader,
    hideLoader: mockHideLoader,
    isBlocking: () => false,
  }),
}));

jest.mock('@/clients', () => ({
  getWorkspaceOrganization: (...args: unknown[]) =>
    mockGetWorkspaceOrganization(...args),
  updateWorkspaceOrganization: (...args: unknown[]) =>
    mockUpdateWorkspaceOrganization(...args),
}));

jest.mock('@/app/components/app-shell/helmet', () => ({ Helmet: () => null }));

function renderPage(organizationPermissions: PermissionKey[]) {
  mockGetWorkspaceOrganization.mockImplementation(({ callback }) =>
    callback(null, {
      getSuccess: () => true,
      getData: () => ({
        toObject: () => ({
          id: 'organization-1',
          name: 'Acme',
          industry: 'Software',
          contact: 'ops@example.test',
        }),
      }),
    }),
  );

  return render(
    <AuthContext.Provider
      value={
        {
          getCurrentOrganization: () => ({
            rolesList: [
              {
                permissionsList: organizationPermissions.map(key => ({ key })),
              },
            ],
          }),
          getCurrentProject: () => ({ rolesList: [] }),
        } as never
      }
    >
      <OverviewPage />
    </AuthContext.Provider>,
  );
}

describe('OverviewPage access', () => {
  beforeEach(() => jest.clearAllMocks());

  it('shows the update action with organization update access', async () => {
    const user = userEvent.setup();
    renderPage([Permission.OrganizationUpdate]);

    await user.click(
      await screen.findByRole('button', { name: 'Update details' }),
    );

    await waitFor(() =>
      expect(mockUpdateWorkspaceOrganization).toHaveBeenCalledWith(
        expect.objectContaining({ organizationId: 'organization-1' }),
      ),
    );
  });

  it('hides the update action without organization update access', async () => {
    const { container } = renderPage([]);

    expect(await screen.findByDisplayValue('Acme')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Update details' }),
    ).not.toBeInTheDocument();

    fireEvent.submit(container.querySelector('form')!);
    expect(mockUpdateWorkspaceOrganization).not.toHaveBeenCalled();
  });
});
