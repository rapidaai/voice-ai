import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { AuthContext } from '@/context/auth-context';
import { ProjectPage } from './index';
import { Permission, type PermissionKey } from '@/access';

const mockListWorkspaceProjects = jest.fn();
const mockDeleteWorkspaceProject = jest.fn();

const project = {
  getId: () => 'project-1',
  getName: () => 'Customer support',
  getCreateddate: () => undefined,
  getMembersList: () => [{ getName: () => 'Ada Lovelace' }],
  getStatus: () => 'ACTIVE',
  toObject: () => ({ id: 'project-1', name: 'Customer support' }),
};

const projectResponse = {
  getSuccess: () => true,
  getDataList: () => [project],
  getPaginated: () => ({ getTotalitem: () => 1 }),
};

jest.mock('@/hooks/use-credential', () => ({
  useCredential: () => ['user-1', 'token-1'],
}));

jest.mock('@/app/components/app-shell/helmet', () => ({
  Helmet: () => null,
}));

jest.mock('@/clients', () => ({
  listWorkspaceProjects: (...args: unknown[]) =>
    mockListWorkspaceProjects(...args),
  deleteWorkspaceProject: (...args: unknown[]) =>
    mockDeleteWorkspaceProject(...args),
}));

jest.mock('@/app/components/dialogs/workspace', () => ({
  CreateProjectDialog: ({ afterCreateProject, modalOpen }: any) =>
    modalOpen ? (
      <div role="dialog">
        <button onClick={afterCreateProject}>Complete project creation</button>
      </div>
    ) : null,
  UpdateProjectDialog: ({ afterUpdateProject, modalOpen }: any) =>
    modalOpen ? (
      <div role="dialog">
        Edit project
        <button onClick={afterUpdateProject}>Complete project update</button>
      </div>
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

jest.mock('@/app/components/domain/avatar/project-user-group-avatar', () => ({
  ProjectUserGroupAvatar: () => <span>Ada Lovelace</span>,
}));

jest.mock('@/app/components/domain/indicators/role', () => ({
  RoleIndicator: ({ role }: { role?: string }) => <span>{role}</span>,
}));

jest.mock('@/app/components/ui/feedback', () => ({
  CarbonIconIndicator: ({ state }: { state?: string }) => <span>{state}</span>,
  EmptyState: ({ action, onAction, title }: any) => (
    <div>
      {title}
      {action ? <button onClick={onAction}>{action}</button> : null}
    </div>
  ),
}));

function renderPage({
  organizationPermissions = [Permission.OrganizationProjectsCreate],
  projectPermissions = [Permission.ProjectUpdate, Permission.ProjectArchive],
}: {
  organizationPermissions?: PermissionKey[];
  projectPermissions?: PermissionKey[];
} = {}) {
  return render(
    <AuthContext.Provider
      value={{
        getCurrentOrganization: () =>
          ({
            rolesList: [
              {
                permissionsList: organizationPermissions.map(key => ({ key })),
              },
            ],
          }) as never,
        getCurrentProject: () =>
          ({
            id: 'project-1',
            rolesList: [
              {
                permissionsList: projectPermissions.map(key => ({ key })),
              },
            ],
          }) as never,
        getProjects: () =>
          [
            {
              id: 'project-1',
              name: 'Customer support',
              rolesList: [
                {
                  id: 'role-admin',
                  key: 'project_admin',
                  name: 'Project Admin',
                  description: '',
                  scope: 'PROJECT',
                  subject: 'USER',
                  definitiontype: 'CUSTOM',
                  permissionsList: projectPermissions.map(key => ({ key })),
                },
              ],
            },
          ] as never,
      }}
    >
      <ProjectPage />
    </AuthContext.Provider>,
  );
}

describe('ProjectPage', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    mockListWorkspaceProjects.mockImplementation(({ callback }) =>
      callback(null, projectResponse),
    );
  });

  it('uses Carbon radio selection and batch actions for project actions', async () => {
    const user = userEvent.setup();
    const { container } = renderPage();

    await screen.findByText('Customer support');
    expect(screen.getByText('Project Admin')).toBeInTheDocument();
    const selection = screen.getByRole('radio', { name: 'Select row' });
    expect(selection.closest('td')).toHaveClass('cds--table-column-radio');
    expect(container.querySelector('.cds--batch-actions')).toBeNull();

    await user.click(selection);

    const batchActions = container.querySelector('.cds--batch-actions');
    expect(batchActions).toHaveAttribute('aria-hidden', 'false');
    expect(batchActions).toHaveTextContent('1 item selected');

    await user.click(
      within(batchActions as HTMLElement).getByRole('button', { name: 'Edit' }),
    );
    expect(screen.getByRole('dialog')).toHaveTextContent('Edit project');
  });

  it('asks for confirmation before deleting the selected project', async () => {
    const user = userEvent.setup();
    const { container } = renderPage();

    await user.click(await screen.findByRole('radio', { name: 'Select row' }));
    await user.click(
      within(
        container.querySelector('.cds--batch-actions') as HTMLElement,
      ).getByRole('button', { name: 'Delete' }),
    );

    expect(mockDeleteWorkspaceProject).not.toHaveBeenCalled();
    expect(screen.getByRole('dialog')).toHaveTextContent('Delete project');
    expect(screen.getByRole('dialog')).toHaveTextContent('Customer support');
  });

  it('removes a project after confirmed deletion', async () => {
    mockDeleteWorkspaceProject.mockImplementation(({ callback }) =>
      callback(null, { getSuccess: () => true }),
    );
    const user = userEvent.setup();
    const { container } = renderPage();

    await user.click(await screen.findByRole('radio', { name: 'Select row' }));
    await user.click(
      within(
        container.querySelector('.cds--batch-actions') as HTMLElement,
      ).getByRole('button', { name: 'Delete' }),
    );
    await user.click(screen.getByRole('button', { name: 'Confirm' }));

    await waitFor(() =>
      expect(screen.queryByText('Customer support')).not.toBeInTheDocument(),
    );
  });

  it('reloads projects after completing an edit', async () => {
    const user = userEvent.setup();
    const { container } = renderPage();

    await user.click(await screen.findByRole('radio', { name: 'Select row' }));
    await user.click(
      within(
        container.querySelector('.cds--batch-actions') as HTMLElement,
      ).getByRole('button', { name: 'Edit' }),
    );
    await user.click(
      screen.getByRole('button', { name: 'Complete project update' }),
    );

    await waitFor(() =>
      expect(mockListWorkspaceProjects).toHaveBeenCalledTimes(2),
    );
  });

  it('reloads projects after creating from the page header', async () => {
    const user = userEvent.setup();
    renderPage();

    await user.click(
      await screen.findByRole('button', { name: 'Create new project' }),
    );
    await user.click(
      screen.getByRole('button', { name: 'Complete project creation' }),
    );

    await waitFor(() =>
      expect(mockListWorkspaceProjects).toHaveBeenCalledTimes(2),
    );
  });

  it('reloads an empty project list after creating its first project', async () => {
    mockListWorkspaceProjects.mockImplementation(({ callback }) =>
      callback(null, {
        getSuccess: () => true,
        getDataList: () => [],
        getPaginated: () => ({ getTotalitem: () => 0 }),
      }),
    );
    const user = userEvent.setup();
    renderPage();

    const createActions = await screen.findAllByRole('button', {
      name: 'Create new project',
    });
    await user.click(createActions[1]);
    await user.click(
      screen.getByRole('button', { name: 'Complete project creation' }),
    );

    await waitFor(() =>
      expect(mockListWorkspaceProjects).toHaveBeenCalledTimes(2),
    );
  });

  it('hides project mutations without their permissions', async () => {
    const user = userEvent.setup();
    const { container } = renderPage({
      organizationPermissions: [],
      projectPermissions: [],
    });

    expect(
      screen.queryByRole('button', { name: 'Create new project' }),
    ).not.toBeInTheDocument();
    await user.click(await screen.findByRole('radio', { name: 'Select row' }));
    const batchActions = container.querySelector('.cds--batch-actions');
    expect(batchActions).not.toHaveTextContent('Edit');
    expect(batchActions).not.toHaveTextContent('Delete');
    expect(mockDeleteWorkspaceProject).not.toHaveBeenCalled();
  });

  it('keeps an in-place Carbon table skeleton while projects load', async () => {
    mockListWorkspaceProjects.mockImplementation(() => undefined);

    const { container } = renderPage();

    await waitFor(() => expect(mockListWorkspaceProjects).toHaveBeenCalled());
    expect(
      screen.getByRole('heading', { level: 1, name: 'Projects' }),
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

    await screen.findByText('Customer support');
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

  it('uses field-aware search to filter loaded projects', async () => {
    const user = userEvent.setup();
    renderPage();

    const search = await screen.findByPlaceholderText(
      'Search for name, role, collaborator, status',
    );
    await user.click(search);
    await user.click(screen.getByRole('button', { name: 'name contains' }));
    await user.type(screen.getByRole('textbox'), 'Missing{Enter}');

    expect(screen.queryByText('Customer support')).not.toBeInTheDocument();
    expect(screen.getByText('No projects found')).toBeInTheDocument();

    await user.click(
      screen.getByRole('button', { name: 'Remove name filter' }),
    );
    expect(screen.getByText('Customer support')).toBeInTheDocument();
  });
});
