import '@/test-utils/carbon-layout';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { FeatureFlags } from '@carbon/react';
import { UserPage } from './index';
import { AuthContext } from '@/context/auth-context';
import { Permission, type PermissionKey } from '@/access';

const mockGetAllUser = jest.fn();
const mockDeleteOrganizationUser = jest.fn();
const mockShowLoader = jest.fn();
const mockHideLoader = jest.fn();

const user = {
  getId: () => 'user-1',
  getName: () => 'Ada Lovelace',
  getEmail: () => 'ada@example.test',
  getOrganizationrolesList: () => [
    {
      getRoledefinitionid: () => 'role-member',
      getName: () => 'Organization Member',
    },
    {
      getRoledefinitionid: () => 'role-auditor',
      getName: () => 'Organization Auditor',
    },
  ],
  getCreateddate: () => undefined,
  getStatus: () => 'ACTIVE',
};

const ownerUser = {
  ...user,
  getOrganizationrolesList: () => [
    {
      getRoledefinitionid: () => '101',
      getName: () => 'Organization Owner',
    },
  ],
};

const mockStore = {
  users: [user],
  totalCount: 1,
  page: 1,
  pageSize: 10,
  criteria: [],
  getAllUser: mockGetAllUser,
  setPage: jest.fn(),
  setPageSize: jest.fn(),
};

jest.mock('@/app/components/app-shell/helmet', () => ({
  Helmet: () => null,
}));

jest.mock('@/hooks/use-credential', () => ({
  useCurrentCredential: () => ({
    projectId: 'project-1',
    authId: 'auth-1',
    token: 'token-1',
  }),
}));

jest.mock('@/stores/app', () => ({
  useRapidaStore: () => ({
    loading: false,
    showLoader: mockShowLoader,
    hideLoader: mockHideLoader,
  }),
}));

jest.mock('@/stores/user', () => ({
  useUserPageStore: () => mockStore,
}));

jest.mock('@/clients', () => ({
  deleteOrganizationUser: (...args: unknown[]) =>
    mockDeleteOrganizationUser(...args),
}));

jest.mock('@/app/components/dialogs/workspace', () => ({
  InviteOrganizationUserDialog: ({ modalOpen }: { modalOpen: boolean }) =>
    modalOpen ? <div role="dialog">Invite user</div> : null,
  InviteProjectUserDialog: ({
    modalOpen,
    user,
  }: {
    modalOpen: boolean;
    user: { getEmail: () => string } | null;
  }) =>
    modalOpen ? (
      <div role="dialog">Invite {user?.getEmail()} to project</div>
    ) : null,
  ManageOrganizationUserRolesDialog: ({
    modalOpen,
    user,
  }: {
    modalOpen: boolean;
    user: { getEmail: () => string } | null;
  }) =>
    modalOpen ? (
      <div role="dialog">Manage roles for {user?.getEmail()}</div>
    ) : null,
}));

jest.mock('@/app/components/dialogs/shared', () => ({
  ConfirmDeleteDialog: ({
    showing,
    title,
    content,
    onConfirm,
  }: {
    showing: boolean;
    title: string;
    content: string;
    onConfirm: () => void;
  }) =>
    showing ? (
      <div role="dialog">
        <h2>{title}</h2>
        <p>{content}</p>
        <button onClick={onConfirm}>Confirm</button>
      </div>
    ) : null,
}));

jest.mock('@/app/components/ui/feedback', () => ({
  CarbonIconIndicator: ({ state }: { state?: string }) => <span>{state}</span>,
  EmptyState: ({ title }: { title: string }) => <div>{title}</div>,
}));

jest.mock('react-hot-toast/headless', () => ({
  success: jest.fn(),
  error: jest.fn(),
}));

function renderPage(
  organizationPermissions: PermissionKey[] = [
    Permission.OrganizationMembersInvite,
    Permission.OrganizationAccessManage,
    Permission.OrganizationMembersRemove,
  ],
) {
  return render(
    <FeatureFlags
      enableV12Overflowmenu
      enableV12Autoalign
      enableV12DynamicFloatingStyles
    >
      <AuthContext.Provider
        value={
          {
            getCurrentOrganization: () => ({
              rolesList: [
                {
                  permissionsList: organizationPermissions.map(key => ({
                    key,
                  })),
                },
              ],
            }),
            getCurrentProject: () => ({ rolesList: [] }),
          } as never
        }
      >
        <UserPage />
      </AuthContext.Provider>
    </FeatureFlags>,
  );
}

describe('UserPage', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    mockStore.users = [user];
    mockGetAllUser.mockImplementation(
      (_token, _authId, _organizationId, _projectId, _onError, onSuccess) =>
        onSuccess([user]),
    );
  });

  it('keeps direct role management and a row menu visible without selection', async () => {
    const interaction = userEvent.setup();
    const { container } = renderPage();

    await screen.findByText('Ada Lovelace');
    expect(screen.queryByRole('radio')).not.toBeInTheDocument();
    expect(container.querySelector('.cds--batch-actions')).toBeNull();
    expect(screen.getByText('Organization Member')).toBeInTheDocument();
    expect(screen.getByText('Organization Auditor')).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: 'Actions' })).toHaveStyle({
      position: 'sticky',
      insetInlineEnd: 0,
    });
    expect(
      screen.getByRole('button', { name: 'Edit User' }).closest('td'),
    ).toHaveClass('sticky', 'right-0');
    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    await interaction.click(
      screen.getByRole('menuitem', { name: 'Invite to project' }),
    );
    expect(screen.getByRole('dialog')).toHaveTextContent(
      'Invite ada@example.test to project',
    );
  });

  it('asks for confirmation before removing a user from its row menu', async () => {
    const interaction = userEvent.setup();
    renderPage();

    await interaction.click(
      await screen.findByRole('button', {
        name: 'Actions',
      }),
    );
    await interaction.click(screen.getByRole('menuitem', { name: 'Remove' }));
    expect(mockDeleteOrganizationUser).not.toHaveBeenCalled();
    expect(screen.getByRole('dialog')).toHaveTextContent('Remove user');
    expect(screen.getByRole('dialog')).toHaveTextContent('ada@example.test');
  });

  it('opens multi-role management directly for a non-owner user', async () => {
    const interaction = userEvent.setup();
    renderPage();

    await interaction.click(
      await screen.findByRole('button', {
        name: 'Edit User',
      }),
    );
    expect(screen.getByRole('dialog')).toHaveTextContent(
      'Manage roles for ada@example.test',
    );
  });

  it('allows project invitations for an owner but hides role changes and removal', async () => {
    mockStore.users = [ownerUser];
    const interaction = userEvent.setup();
    renderPage();

    await screen.findByText('Ada Lovelace');
    expect(
      screen.queryByRole('button', {
        name: 'Edit User',
      }),
    ).not.toBeInTheDocument();
    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    expect(
      screen.getByRole('menuitem', { name: 'Invite to project' }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('menuitem', { name: 'Remove' }),
    ).not.toBeInTheDocument();
  });

  it('keeps access actions available with their required permissions', async () => {
    const interaction = userEvent.setup();
    renderPage();

    expect(await screen.findByText('Organization Member')).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Invite user' }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Edit User' }),
    ).toBeInTheDocument();
    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    expect(
      screen.getByRole('menuitem', { name: 'Invite to project' }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('menuitem', { name: 'Remove' }),
    ).toBeInTheDocument();
  });

  it('hides access actions and the menu without their required permissions', async () => {
    renderPage([]);

    expect(await screen.findByText('Organization Member')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Invite user' }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', {
        name: 'Edit User',
      }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Actions' }),
    ).not.toBeInTheDocument();
    expect(mockDeleteOrganizationUser).not.toHaveBeenCalled();
  });

  it('shows only removal when that is the only allowed row action', async () => {
    const interaction = userEvent.setup();
    renderPage([Permission.OrganizationMembersRemove]);

    await interaction.click(
      await screen.findByRole('button', {
        name: 'Actions',
      }),
    );
    expect(
      screen.queryByRole('button', {
        name: 'Edit User',
      }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('menuitem', { name: 'Invite to project' }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole('menuitem', { name: 'Remove' }),
    ).toBeInTheDocument();
  });

  it('hides removal when only access management is allowed', async () => {
    const interaction = userEvent.setup();
    renderPage([Permission.OrganizationAccessManage]);

    expect(
      await screen.findByRole('button', {
        name: 'Edit User',
      }),
    ).toBeInTheDocument();
    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    expect(
      screen.getByRole('menuitem', { name: 'Invite to project' }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('menuitem', { name: 'Remove' }),
    ).not.toBeInTheDocument();
  });

  it('hides an owner menu when removal is the only granted permission', async () => {
    mockStore.users = [ownerUser];
    renderPage([Permission.OrganizationMembersRemove]);

    await screen.findByText('Ada Lovelace');
    expect(
      screen.queryByRole('button', { name: 'Actions' }),
    ).not.toBeInTheDocument();
  });

  it('keeps an in-place Carbon table skeleton while users load', async () => {
    mockGetAllUser.mockImplementation(() => undefined);

    const { container } = renderPage();

    await waitFor(() => expect(mockGetAllUser).toHaveBeenCalled());
    expect(
      screen.getByRole('heading', { level: 1, name: 'Users' }),
    ).toBeInTheDocument();

    const skeleton = container.querySelector(
      '.cds--data-table-container.cds--skeleton',
    );
    expect(skeleton).toBeInTheDocument();
    expect(container.querySelector('[data-page-scroll]')).toHaveClass(
      'overflow-auto',
    );
    expect(skeleton?.parentElement).not.toHaveClass(
      'items-center',
      'justify-center',
    );
  });

  it('pins pagination at the page bottom while keeping horizontal table overflow local', async () => {
    const { container } = renderPage();

    await screen.findByText('Ada Lovelace');
    const pagination = container.querySelector('.cds--pagination');
    expect(
      container.querySelector('[data-page-header-sticky-toolbar]'),
    ).not.toBeInTheDocument();
    expect(pagination).not.toHaveClass('sticky');
    expect(
      screen.getByRole('navigation', { name: 'User Pagination' }),
    ).toHaveClass('sticky', 'bottom-0', 'mt-auto', 'shrink-0');
    const tableRegion = screen.getByRole('region', { name: 'Users Table' });
    expect(tableRegion).toHaveClass('shrink-0', 'overflow-x-auto');
    expect(tableRegion).not.toHaveClass('flex-1');
  });

  it('uses field-aware search to filter loaded users', async () => {
    const interaction = userEvent.setup();
    renderPage();

    const search = await screen.findByPlaceholderText(
      'Search for name, email, role, status',
    );
    await interaction.click(search);
    await interaction.click(
      screen.getByRole('button', { name: 'email contains' }),
    );
    await interaction.type(
      screen.getByRole('textbox'),
      'missing@example.test{Enter}',
    );

    expect(screen.queryByText('Ada Lovelace')).not.toBeInTheDocument();
    expect(screen.getByText('No users found')).toBeInTheDocument();

    await interaction.click(
      screen.getByRole('button', { name: 'Remove email filter' }),
    );
    expect(screen.getByText('Ada Lovelace')).toBeInTheDocument();
  });
});
