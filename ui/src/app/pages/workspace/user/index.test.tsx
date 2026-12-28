import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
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
      <UserPage />
    </AuthContext.Provider>,
  );
}

describe('UserPage', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    mockStore.users = [user];
    mockGetAllUser.mockImplementation(
      (_token, _authId, _projectId, _onError, onSuccess) => onSuccess([user]),
    );
  });

  it('uses Carbon radio selection and batch actions for user actions', async () => {
    const interaction = userEvent.setup();
    const { container } = renderPage();

    await screen.findByText('Ada Lovelace');
    const selection = screen.getByRole('radio', { name: 'Select row' });
    expect(selection.closest('td')).toHaveClass('cds--table-column-radio');
    expect(container.querySelector('.cds--batch-actions')).toBeNull();

    await interaction.click(selection);

    const batchActions = container.querySelector('.cds--batch-actions');
    expect(batchActions).toHaveAttribute('aria-hidden', 'false');
    expect(batchActions).toHaveTextContent('1 item selected');
    expect(batchActions).not.toHaveTextContent('Make admin');
    expect(screen.getByText('Organization Member')).toBeInTheDocument();
    expect(screen.getByText('Organization Auditor')).toBeInTheDocument();

    await interaction.click(
      within(batchActions as HTMLElement).getByRole('button', {
        name: 'Invite to project',
      }),
    );
    expect(screen.getByRole('dialog')).toHaveTextContent(
      'Invite ada@example.test to project',
    );
  });

  it('asks for confirmation before deleting the selected user', async () => {
    const interaction = userEvent.setup();
    const { container } = renderPage();

    await interaction.click(
      await screen.findByRole('radio', { name: 'Select row' }),
    );
    await interaction.click(
      within(
        container.querySelector('.cds--batch-actions') as HTMLElement,
      ).getByRole('button', { name: 'Delete' }),
    );

    expect(mockDeleteOrganizationUser).not.toHaveBeenCalled();
    expect(screen.getByRole('dialog')).toHaveTextContent('Delete user');
    expect(screen.getByRole('dialog')).toHaveTextContent('ada@example.test');
  });

  it('opens multi-role management for a non-owner user', async () => {
    const interaction = userEvent.setup();
    const { container } = renderPage();

    await interaction.click(
      await screen.findByRole('radio', { name: 'Select row' }),
    );
    await interaction.click(
      within(
        container.querySelector('.cds--batch-actions') as HTMLElement,
      ).getByRole('button', { name: 'Manage roles' }),
    );

    expect(screen.getByRole('dialog')).toHaveTextContent(
      'Manage roles for ada@example.test',
    );
  });

  it('does not expose owner mutation actions', async () => {
    mockStore.users = [ownerUser];
    const interaction = userEvent.setup();
    const { container } = renderPage();

    await interaction.click(
      await screen.findByRole('radio', { name: 'Select row' }),
    );
    const batchActions = container.querySelector('.cds--batch-actions');
    expect(batchActions).not.toHaveTextContent('Manage roles');
    expect(batchActions).not.toHaveTextContent('Delete');
  });

  it('keeps access actions available with their required permissions', async () => {
    const interaction = userEvent.setup();
    const { container } = renderPage();

    expect(await screen.findByText('Organization Member')).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Invite user' }),
    ).toBeInTheDocument();

    await interaction.click(screen.getByRole('radio', { name: 'Select row' }));
    const batchActions = container.querySelector('.cds--batch-actions');
    expect(batchActions).toHaveTextContent('Invite to project');
    expect(batchActions).toHaveTextContent('Manage roles');
    expect(batchActions).toHaveTextContent('Delete');
  });

  it('hides access actions without their required permissions', async () => {
    const interaction = userEvent.setup();
    const { container } = renderPage([]);

    expect(await screen.findByText('Organization Member')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Invite user' }),
    ).not.toBeInTheDocument();
    await interaction.click(screen.getByRole('radio', { name: 'Select row' }));
    const batchActions = container.querySelector('.cds--batch-actions');
    expect(batchActions).not.toHaveTextContent('Invite to project');
    expect(batchActions).not.toHaveTextContent('Manage roles');
    expect(batchActions).not.toHaveTextContent('Delete');
    expect(mockDeleteOrganizationUser).not.toHaveBeenCalled();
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
      'overflow-y-auto',
      'overflow-x-hidden',
    );
    expect(skeleton?.parentElement).not.toHaveClass(
      'items-center',
      'justify-center',
    );
  });

  it('uses page scrolling while keeping horizontal table overflow local', async () => {
    const { container } = renderPage();

    await screen.findByText('Ada Lovelace');
    const pagination = container.querySelector('.cds--pagination');
    expect(
      container
        .querySelector('.cds--table-toolbar')
        ?.closest('[data-page-header-sticky-toolbar]'),
    ).toHaveClass('sticky', 'top-10', 'z-10');
    expect(pagination).toHaveClass(
      'sticky',
      'bottom-0',
      'z-10',
      'mt-auto!',
      'shrink-0',
    );
    expect(pagination?.previousElementSibling).toHaveClass(
      'shrink-0',
      'overflow-x-auto',
    );
    expect(pagination?.previousElementSibling).not.toHaveClass('flex-1');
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
