import React from 'react';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { PersonalCredentialPage, ProjectCredentialPage } from './index';
import { useCurrentCredential } from '@/hooks/use-credential';
import { AuthContext } from '@/context/auth-context';
import { listProjectCredentials, revokeProjectCredential } from '@/clients';
import toast from 'react-hot-toast/headless';
import { Permission, type PermissionKey } from '@/access';
import developmentConfig from '@/configs/config.development.json';
import { ThemeProvider } from '@/theme/theme-provider';
import type { ThemeManifest } from '@/theme/types';

const theme = developmentConfig.theme as unknown as ThemeManifest;

jest.mock('@/clients', () => ({
  listProjectCredentials: jest.fn(),
  revokeProjectCredential: jest.fn(),
}));

jest.mock('@/hooks/use-credential', () => ({
  useCredential: () => ['user-1', 'token-1', 'project-1', 'organization-1'],
  useCurrentCredential: jest.fn(),
}));

jest.mock(
  '@/app/components/domain/project-credentials/create-project-token',
  () => ({
    CreateProjectToken: ({ open, projectId, onClose, onCreated }: any) =>
      open ? (
        <div>
          <span>Role selector for {projectId}</span>
          <button type="button" onClick={onClose}>
            Close token dialog
          </button>
          <button type="button" onClick={onCreated}>
            Complete selected-role creation
          </button>
        </div>
      ) : null,
  }),
);

jest.mock('@/app/components/app-shell/helmet', () => ({ Helmet: () => null }));
jest.mock('@/utils/date', () => ({
  toHumanReadableDate: () => 'Nov 9, 2026',
  toHumanReadableDateTime: () => 'Nov 9, 2026',
}));
jest.mock('react-hot-toast/headless', () => ({
  error: jest.fn(),
  success: jest.fn(),
}));

const credential = (id = '31', name = 'Web widget') => ({
  getId: () => id,
  getName: () => name,
  getKey: () => 'rpx_secret-value',
  getRolename: () => 'Runtime',
  getRoledefinitionid: () => '117',
  getCreateddate: () => ({ getSeconds: () => 1, getNanos: () => 0 }),
});

const response = (
  credentials = [credential()],
  total = credentials.length,
) => ({
  getSuccess: () => true,
  getDataList: () => credentials,
  getPaginated: () => ({ getTotalitem: () => total }),
});

type PagePermissions = {
  organizationPermissions?: PermissionKey[];
  projectPermissions?: PermissionKey[];
};

function pageWithPermissions({
  organizationPermissions = [],
  projectPermissions = [
    Permission.ProjectAccessManage,
    Permission.ProjectAccessTokensRevoke,
  ],
}: PagePermissions = {}) {
  const currentOrganization = {
    rolesList: [
      {
        permissionsList: organizationPermissions.map(key => ({ key })),
      },
    ],
  };
  const currentProject = {
    id: 'project-1',
    rolesList: [
      {
        permissionsList: projectPermissions.map(key => ({ key })),
      },
    ],
  };
  return (
    <ThemeProvider theme={theme}>
      <AuthContext.Provider
        value={
          {
            getCurrentOrganization: () => currentOrganization,
            getCurrentProject: () => currentProject,
          } as any
        }
      >
        <ProjectCredentialPage />
      </AuthContext.Provider>
    </ThemeProvider>
  );
}

function renderPage(permissions: PagePermissions = {}) {
  const result = render(pageWithPermissions(permissions));
  return {
    ...result,
    updatePermissions: (nextPermissions: PagePermissions) =>
      result.rerender(pageWithPermissions(nextPermissions)),
  };
}

describe('ProjectCredentialPage', () => {
  beforeAll(() => {
    HTMLElement.prototype.scrollIntoView = jest.fn();
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      value: jest.fn().mockReturnValue({
        matches: false,
        addEventListener: jest.fn(),
        removeEventListener: jest.fn(),
      }),
    });
  });

  beforeEach(() => {
    jest.clearAllMocks();
    (listProjectCredentials as jest.Mock).mockImplementation(({ callback }) =>
      callback(null, response()),
    );
    (revokeProjectCredential as jest.Mock).mockImplementation(({ callback }) =>
      callback(null, { getSuccess: () => true, getId: () => '31' }),
    );
  });

  it('renders a paginated enterprise inventory with role metadata', async () => {
    renderPage();

    expect(await screen.findByText('Web widget')).toBeInTheDocument();
    expect(
      screen.getByRole('heading', { level: 1, name: 'Project API keys' }),
    ).toBeInTheDocument();
    expect(
      screen.getAllByRole('columnheader').map(header => header.textContent),
    ).toEqual(['Name', 'API key', 'Access role', 'Created', 'Actions']);
    expect(screen.getByText('Runtime')).toBeInTheDocument();
    expect(screen.getByRole('main')).toHaveClass('overflow-auto');
    expect(screen.getByRole('separator')).toBeInTheDocument();
    expect(
      screen.getByRole('table', { name: 'Project API keys' }),
    ).toHaveAttribute('tabindex', '0');
    expect(
      screen.getByRole('navigation', { name: 'API Key Pagination' }),
    ).toHaveClass('sticky', 'bottom-0', 'mt-auto');
    expect(screen.getByText('1 of 1')).toBeInTheDocument();
    expect(
      screen.queryByText(/Use a separate API key for each application/),
    ).not.toBeInTheDocument();
    expect(listProjectCredentials).toHaveBeenLastCalledWith(
      expect.objectContaining({
        auth: {
          organizationId: 'organization-1',
          token: 'token-1',
          userId: 'user-1',
        },
        projectId: 'project-1',
        page: 1,
        pageSize: 25,
        criteria: [],
      }),
    );
  });

  it('keeps the inventory visible without offering an unauthorized revoke', async () => {
    renderPage({
      projectPermissions: [Permission.ProjectAccessManage],
    });

    expect(await screen.findByText('Web widget')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Revoke Web widget' }),
    ).not.toBeInTheDocument();
    expect(revokeProjectCredential).not.toHaveBeenCalled();
  });

  it('clears a pending revoke when its access is removed', async () => {
    const user = userEvent.setup();
    const page = renderPage();

    await screen.findByText('Web widget');
    await user.click(screen.getByRole('button', { name: 'Revoke Web widget' }));
    expect(
      screen.getByText(
        'Applications using "Web widget" will lose access immediately.',
      ),
    ).toBeInTheDocument();

    page.updatePermissions({
      projectPermissions: [Permission.ProjectAccessManage],
    });
    await waitFor(() =>
      expect(
        screen.queryByText(
          'Applications using "Web widget" will lose access immediately.',
        ),
      ).not.toBeInTheDocument(),
    );

    page.updatePermissions({
      projectPermissions: [
        Permission.ProjectAccessManage,
        Permission.ProjectAccessTokensRevoke,
      ],
    });
    expect(await screen.findByText('Web widget')).toBeInTheDocument();
    expect(
      screen.queryByText(
        'Applications using "Web widget" will lose access immediately.',
      ),
    ).not.toBeInTheDocument();
  });

  it('shows loading while the initial credential request is pending', async () => {
    let completeList:
      | ((error: null, result: ReturnType<typeof response>) => void)
      | undefined;
    (listProjectCredentials as jest.Mock).mockImplementation(({ callback }) => {
      completeList = callback;
    });
    renderPage();

    await waitFor(() =>
      expect(listProjectCredentials).toHaveBeenCalledTimes(1),
    );
    expect(screen.getByRole('table')).toHaveClass('cds--skeleton');
    expect(screen.queryByText('No project API keys')).not.toBeInTheDocument();

    act(() => completeList?.(null, response()));
    expect(await screen.findByText('Web widget')).toBeInTheDocument();
  });

  it('opens the shared role selector and refreshes after creation', async () => {
    const user = userEvent.setup();
    renderPage();

    await screen.findByText('Web widget');
    await user.click(screen.getByRole('button', { name: 'Create API key' }));
    expect(screen.getByText('Role selector for project-1')).toBeInTheDocument();
    await user.click(
      screen.getByRole('button', { name: 'Complete selected-role creation' }),
    );
    await waitFor(() =>
      expect(listProjectCredentials).toHaveBeenCalledTimes(2),
    );
    expect(screen.getByText('Role selector for project-1')).toBeInTheDocument();
  });

  it('closes the shared role selector', async () => {
    const user = userEvent.setup();
    renderPage();

    await screen.findByText('Web widget');
    await user.click(screen.getByRole('button', { name: 'Create API key' }));
    await user.click(
      screen.getByRole('button', { name: 'Close token dialog' }),
    );

    expect(
      screen.queryByText('Role selector for project-1'),
    ).not.toBeInTheDocument();
  });

  it('keeps the generated-key flow mounted after creating the first key', async () => {
    (listProjectCredentials as jest.Mock)
      .mockImplementationOnce(({ callback }) => callback(null, response([], 0)))
      .mockImplementationOnce(({ callback }) => callback(null, response()));
    const user = userEvent.setup();
    renderPage();

    await screen.findByText('No project API keys');
    await user.click(
      screen.getAllByRole('button', { name: 'Create API key' })[1],
    );
    expect(screen.getByText('Role selector for project-1')).toBeInTheDocument();

    await user.click(
      screen.getByRole('button', { name: 'Complete selected-role creation' }),
    );

    expect(await screen.findByText('Web widget')).toBeInTheDocument();
    expect(screen.getByText('Role selector for project-1')).toBeInTheDocument();
  });

  it('separates loading failure from an empty project', async () => {
    (listProjectCredentials as jest.Mock).mockImplementation(({ callback }) =>
      callback({ message: 'unavailable' }, null),
    );
    renderPage();

    expect(
      await screen.findByText('API keys could not be loaded'),
    ).toBeInTheDocument();
    expect(
      screen.getByText('Try again. No API keys were changed.'),
    ).toBeInTheDocument();
    expect(toast.error).toHaveBeenCalledWith(
      'API keys could not be refreshed. Try again.',
    );
    expect(screen.queryByText('No project API keys')).not.toBeInTheDocument();
  });

  it('reports a refresh failure globally while preserving the inventory', async () => {
    (listProjectCredentials as jest.Mock)
      .mockImplementationOnce(({ callback }) => callback(null, response()))
      .mockImplementationOnce(({ callback }) =>
        callback({ message: 'unavailable' }, null),
      );
    const user = userEvent.setup();
    renderPage();

    expect(await screen.findByText('Web widget')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Refresh API keys' }));

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith(
        'API keys could not be refreshed. Try again.',
      ),
    );
    expect(screen.getByText('Web widget')).toBeInTheDocument();
    expect(
      screen.queryByText('API keys could not be refreshed'),
    ).not.toBeInTheDocument();
  });

  it('renders the initial empty and search empty states separately', async () => {
    (listProjectCredentials as jest.Mock).mockImplementation(({ callback }) =>
      callback(null, response([], 0)),
    );
    const { unmount } = renderPage();

    expect(await screen.findByText('No project API keys')).toBeInTheDocument();
    expect(
      screen.getByText(
        'Create an API key for an application or tool that needs access to this project.',
      ),
    ).toBeInTheDocument();
    unmount();

    (listProjectCredentials as jest.Mock).mockImplementation(
      ({ criteria, callback }) =>
        callback(null, criteria.length > 0 ? response([], 0) : response()),
    );
    const user = userEvent.setup();
    renderPage();
    const search = await screen.findByPlaceholderText(
      'Search for name or role',
    );
    await user.click(search);
    await user.click(screen.getByRole('button', { name: 'name contains' }));
    await user.type(screen.getByRole('textbox'), 'missing{Enter}');

    expect(
      await screen.findByText('No API keys match your search.'),
    ).toBeInTheDocument();
    expect(listProjectCredentials).toHaveBeenLastCalledWith(
      expect.objectContaining({
        page: 1,
        criteria: [{ key: 'name', logic: 'contains', value: 'missing' }],
      }),
    );
  });

  it('reveals and copies only from the fixed-width API key column', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    const writeText = jest
      .spyOn(navigator.clipboard, 'writeText')
      .mockResolvedValue(undefined);
    renderPage();

    const name = await screen.findByText('Web widget');
    const row = name.closest('tr');
    expect(row).not.toBeNull();
    expect(
      screen.queryByRole('button', { name: 'Web widget' }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText('rpx_secret-value')).not.toBeInTheDocument();
    const showKey = screen.getByRole('button', {
      name: 'Show Web widget API key',
    });
    expect(showKey).toHaveAttribute('aria-expanded', 'false');
    await user.click(showKey);
    expect(showKey).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText('rpx_secret-value')).toBeInTheDocument();
    await user.click(
      screen.getByRole('button', { name: 'Copy Web widget API key' }),
    );

    expect(writeText).toHaveBeenCalledWith('rpx_secret-value');
    expect(toast.success).toHaveBeenCalledWith('API key copied.');
    const hideKey = screen.getByRole('button', {
      name: 'Hide Web widget API key',
    });
    await user.click(hideKey);
    expect(hideKey).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByText('rpx_secret-value')).not.toBeInTheDocument();

    const cells = within(row!).getAllByRole('cell');
    expect(
      within(cells[4]).queryByRole('button', {
        name: /^(show|hide|copy) web widget api key$/i,
      }),
    ).not.toBeInTheDocument();
    expect(
      within(cells[1]).getByRole('button', {
        name: 'Show Web widget API key',
      }),
    ).toBeInTheDocument();
    expect(
      within(cells[4]).getByRole('button', { name: 'Revoke Web widget' }),
    ).toBeInTheDocument();
  });

  it('requests the selected page size', async () => {
    const user = userEvent.setup();
    renderPage();

    await screen.findByText('Web widget');
    await user.selectOptions(
      screen.getByRole('combobox', { name: 'Items per page:' }),
      '50',
    );

    await waitFor(() =>
      expect(listProjectCredentials).toHaveBeenLastCalledWith(
        expect.objectContaining({ page: 1, pageSize: 50 }),
      ),
    );
  });

  it('shows an authorized revoke and confirms by name', async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(
      await screen.findByRole('button', { name: 'Revoke Web widget' }),
    );
    expect(
      screen.getByText(
        'Applications using "Web widget" will lose access immediately.',
      ),
    ).toBeInTheDocument();
    await user.type(
      screen.getByLabelText('Type "Web widget" to confirm'),
      'Web widget',
    );
    await user.click(screen.getByRole('button', { name: 'Revoke API key' }));

    expect(revokeProjectCredential).toHaveBeenCalledWith(
      expect.objectContaining({
        auth: {
          organizationId: 'organization-1',
          token: 'token-1',
          userId: 'user-1',
        },
        projectId: 'project-1',
        credentialId: '31',
      }),
    );
    await waitFor(() =>
      expect(listProjectCredentials).toHaveBeenCalledTimes(2),
    );
  });

  it('retains the row when a revoke transport failure cannot be confirmed', async () => {
    (revokeProjectCredential as jest.Mock).mockImplementation(({ callback }) =>
      callback({ message: 'connection lost' }, null),
    );
    const user = userEvent.setup();
    renderPage();

    await user.click(
      await screen.findByRole('button', { name: 'Revoke Web widget' }),
    );
    await user.type(
      screen.getByLabelText('Type "Web widget" to confirm'),
      'Web widget',
    );
    await user.click(screen.getByRole('button', { name: 'Revoke API key' }));

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith(
        'API key revocation could not be confirmed. Try again.',
      ),
    );
    expect(screen.getByText('Web widget')).toBeInTheDocument();
  });
});

describe('PersonalCredentialPage', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    (useCurrentCredential as jest.Mock).mockReturnValue({
      token: 'personal-secret-token',
      authId: 'user-123',
      projectId: 'project-456',
    });
  });

  const renderPersonalPage = () =>
    render(
      <ThemeProvider theme={theme}>
        <PersonalCredentialPage />
      </ThemeProvider>,
    );

  it('separates the masked token from readable request identifiers', async () => {
    const user = userEvent.setup();
    renderPersonalPage();
    const token = screen.getByLabelText('Authorization');
    expect(token).toHaveAttribute('type', 'password');
    expect(token).toHaveAttribute('readonly');
    expect(
      screen.getByRole('region', { name: 'Access Token' }),
    ).toContainElement(token);
    expect(
      screen.getByRole('region', { name: 'Request Context' }),
    ).toContainElement(screen.getByLabelText('User ID'));
    expect(screen.getByLabelText('User ID')).toHaveValue('user-123');
    expect(screen.getByLabelText('Project ID')).toHaveValue('project-456');
    expect(
      screen.getByRole('link', { name: 'Read Documentation' }),
    ).toHaveAttribute(
      'href',
      expect.stringContaining('/integrations/rapida-credentials'),
    );

    await user.click(screen.getByRole('button', { name: 'Show Token' }));
    expect(token).toHaveAttribute('type', 'text');
    expect(token).toHaveValue('personal-secret-token');
    expect(screen.getByLabelText('User ID')).toHaveValue('user-123');
    await user.click(screen.getByRole('button', { name: 'Hide Token' }));
    expect(token).toHaveAttribute('type', 'password');
  });

  it('copies each value independently without revealing the token', async () => {
    const user = userEvent.setup();
    const writeText = jest
      .spyOn(navigator.clipboard, 'writeText')
      .mockResolvedValue(undefined);
    renderPersonalPage();
    for (const [label, value] of [
      ['Token', 'personal-secret-token'],
      ['User ID', 'user-123'],
      ['Project ID', 'project-456'],
    ]) {
      await user.click(screen.getByRole('button', { name: `Copy ${label}` }));
      expect(writeText).toHaveBeenLastCalledWith(value);
      expect(toast.success).toHaveBeenLastCalledWith(`${label} copied.`);
      expect(screen.getByLabelText('Authorization')).toHaveAttribute(
        'type',
        'password',
      );
    }
  });

  it('reports a clipboard failure without showing a success message', async () => {
    const user = userEvent.setup();
    jest
      .spyOn(navigator.clipboard, 'writeText')
      .mockRejectedValue(new Error('Clipboard unavailable'));
    renderPersonalPage();
    await user.click(screen.getByRole('button', { name: 'Copy Token' }));
    expect(toast.error).toHaveBeenCalledWith(
      'Token could not be copied. Select the value and copy it manually.',
    );
    expect(toast.success).not.toHaveBeenCalled();
    expect(screen.getByLabelText('Authorization')).toHaveAttribute(
      'type',
      'password',
    );
  });

  it('disables copying when a credential value is unavailable', () => {
    (useCurrentCredential as jest.Mock).mockReturnValue({
      token: '',
      authId: '',
      projectId: '',
    });
    renderPersonalPage();
    for (const label of ['Token', 'User ID', 'Project ID']) {
      expect(
        screen.getByRole('button', { name: `Copy ${label}` }),
      ).toBeDisabled();
    }
  });
});
