import '@/test-utils/carbon-layout';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { AuthContext } from '@/context/auth-context';
import { ProjectPage } from './index';
import { Permission, type PermissionKey } from '@/access';
import { FeatureFlags } from '@carbon/react';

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
    <FeatureFlags
      enableV12Overflowmenu
      enableV12Autoalign
      enableV12DynamicFloatingStyles
    >
      <AuthContext.Provider
        value={{
          getCurrentOrganization: () =>
            ({
              rolesList: [
                {
                  permissionsList: organizationPermissions.map(key => ({
                    key,
                  })),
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
      </AuthContext.Provider>
    </FeatureFlags>,
  );
}

describe('ProjectPage', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    mockListWorkspaceProjects.mockImplementation(({ callback }) =>
      callback(null, projectResponse),
    );
  });

  it('keeps direct project actions visible without row selection', async () => {
    const user = userEvent.setup();
    const { container } = renderPage();

    await screen.findByText('Customer support');
    expect(screen.getByText('Project Admin')).toBeInTheDocument();
    expect(screen.queryByRole('radio')).not.toBeInTheDocument();
    expect(container.querySelector('.cds--batch-actions')).toBeNull();
    expect(screen.getByRole('columnheader', { name: 'Actions' })).toHaveStyle({
      position: 'sticky',
      insetInlineEnd: 0,
    });
    const edit = screen.getByRole('button', { name: 'Edit Project' });
    expect(edit.closest('td')).toHaveClass('sticky', 'right-0');
    expect(screen.getByRole('button', { name: 'Actions' })).toBeInTheDocument();

    await user.click(edit);
    expect(screen.getByRole('dialog')).toHaveTextContent('Edit project');
  });

  it('asks for confirmation before deleting the project from its row menu', async () => {
    const user = userEvent.setup();
    renderPage();

    await user.click(
      await screen.findByRole('button', {
        name: 'Actions',
      }),
    );
    await user.click(screen.getByRole('menuitem', { name: 'Delete' }));

    expect(mockDeleteWorkspaceProject).not.toHaveBeenCalled();
    expect(screen.getByRole('dialog')).toHaveTextContent('Delete project');
    expect(screen.getByRole('dialog')).toHaveTextContent('Customer support');
  });

  it('removes a project after confirmed deletion', async () => {
    mockDeleteWorkspaceProject.mockImplementation(({ callback }) =>
      callback(null, { getSuccess: () => true }),
    );
    const user = userEvent.setup();
    renderPage();

    await user.click(
      await screen.findByRole('button', {
        name: 'Actions',
      }),
    );
    await user.click(screen.getByRole('menuitem', { name: 'Delete' }));
    await user.click(screen.getByRole('button', { name: 'Confirm' }));

    await waitFor(() =>
      expect(screen.queryByText('Customer support')).not.toBeInTheDocument(),
    );
  });

  it('reloads projects after completing an edit', async () => {
    const user = userEvent.setup();
    renderPage();

    await user.click(
      await screen.findByRole('button', { name: 'Edit Project' }),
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
    renderPage({ organizationPermissions: [], projectPermissions: [] });

    await screen.findByText('Customer support');
    expect(
      screen.queryByRole('button', { name: 'Create new project' }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Edit Project' }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Actions' }),
    ).not.toBeInTheDocument();
    expect(mockDeleteWorkspaceProject).not.toHaveBeenCalled();
  });

  it('shows only editing when the project cannot be deleted', async () => {
    renderPage({ projectPermissions: [Permission.ProjectUpdate] });

    expect(
      await screen.findByRole('button', { name: 'Edit Project' }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Actions' }),
    ).not.toBeInTheDocument();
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
      'overflow-auto',
    );
    expect(skeleton?.parentElement).not.toHaveClass(
      'items-center',
      'justify-center',
    );
  });

  it('pins pagination at the page bottom while keeping horizontal table overflow local', async () => {
    const { container } = renderPage();

    await screen.findByText('Customer support');
    const pagination = container.querySelector('.cds--pagination');
    expect(
      container.querySelector('[data-page-header-sticky-toolbar]'),
    ).not.toBeInTheDocument();
    expect(pagination).not.toHaveClass('sticky');
    expect(
      screen.getByRole('navigation', { name: 'Project Pagination' }),
    ).toHaveClass('sticky', 'bottom-0', 'mt-auto', 'shrink-0');
    const tableRegion = screen.getByRole('region', { name: 'Projects Table' });
    expect(tableRegion).toHaveClass('shrink-0', 'overflow-x-auto');
    expect(tableRegion).not.toHaveClass('flex-1');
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
