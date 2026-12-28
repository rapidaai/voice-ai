import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';

import {
  ArchiveProjectAction,
  CreateProjectAction,
  UpdateProjectAction,
} from './project-actions';
import { deleteWorkspaceProject } from '@/clients';

jest.mock('@/clients', () => ({
  deleteWorkspaceProject: jest.fn(),
}));

jest.mock('@/hooks/use-credential', () => ({
  useCredential: () => ['user-1', 'token-1', 'project-1', 'organization-1'],
}));

jest.mock('@/app/components/ui/primitives/carbon', () => ({
  Button: ({ children, onClick }: any) => (
    <button type="button" onClick={onClick}>
      {children}
    </button>
  ),
  TableBatchAction: ({ children, onClick }: any) => (
    <button type="button" onClick={onClick}>
      {children}
    </button>
  ),
}));

jest.mock('@/app/components/ui/feedback', () => ({
  EmptyState: ({ action, onAction, title }: any) => (
    <div>
      <span>{title}</span>
      <button type="button" onClick={onAction}>
        {action}
      </button>
    </div>
  ),
}));

jest.mock('@/app/components/dialogs/workspace', () => ({
  CreateProjectDialog: ({
    modalOpen,
    setModalOpen,
    afterCreateProject,
  }: any) =>
    modalOpen ? (
      <div role="dialog">
        <button type="button" onClick={() => setModalOpen(false)}>
          Close create
        </button>
        <button type="button" onClick={afterCreateProject}>
          Complete create
        </button>
      </div>
    ) : null,
  UpdateProjectDialog: ({
    modalOpen,
    setModalOpen,
    afterUpdateProject,
  }: any) =>
    modalOpen ? (
      <div role="dialog">
        <button type="button" onClick={() => setModalOpen(false)}>
          Close update
        </button>
        <button type="button" onClick={afterUpdateProject}>
          Complete update
        </button>
      </div>
    ) : null,
}));

jest.mock('@/app/components/dialogs/shared', () => ({
  ConfirmDeleteDialog: ({ onConfirm, onCancel, onClose }: any) => (
    <div role="dialog">
      <button type="button" onClick={onConfirm}>
        Confirm archive
      </button>
      <button type="button" onClick={onCancel}>
        Cancel archive
      </button>
      <button type="button" onClick={onClose}>
        Close archive
      </button>
    </div>
  ),
}));

const project = {
  getId: () => 'project-1',
  getName: () => 'Customer support',
  toObject: () => ({ id: 'project-1', name: 'Customer support' }),
} as any;

describe('workspace project actions', () => {
  beforeEach(() => {
    jest.clearAllMocks();
  });

  it.each(['header', 'empty'] as const)(
    'completes the %s project creation',
    async variant => {
      const interaction = userEvent.setup();
      const onCreated = jest.fn();
      render(<CreateProjectAction variant={variant} onCreated={onCreated} />);

      await interaction.click(
        screen.getByRole('button', { name: 'Create new project' }),
      );
      await interaction.click(
        screen.getByRole('button', { name: 'Complete create' }),
      );

      expect(onCreated).toHaveBeenCalledTimes(1);
    },
  );

  it('completes a project update and clears the batch action', async () => {
    const interaction = userEvent.setup();
    const onActionStart = jest.fn();
    const onCompleted = jest.fn();
    render(
      <div data-testid="batch-actions">
        <UpdateProjectAction
          project={project}
          onActionStart={onActionStart}
          onCompleted={onCompleted}
        />
      </div>,
    );

    await interaction.click(screen.getByRole('button', { name: 'Edit' }));
    expect(
      screen.getByRole('dialog').closest('[data-testid="batch-actions"]'),
    ).toBeNull();
    await interaction.click(
      screen.getByRole('button', { name: 'Complete update' }),
    );

    expect(onActionStart).toHaveBeenCalledTimes(1);
    expect(onCompleted).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('closes a project update and clears the batch action', async () => {
    const interaction = userEvent.setup();
    const onActionStart = jest.fn();
    render(
      <UpdateProjectAction
        project={project}
        onActionStart={onActionStart}
        onCompleted={jest.fn()}
      />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Edit' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Close update' }),
    );

    expect(onActionStart).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('archives a project after confirmation', async () => {
    (deleteWorkspaceProject as jest.Mock).mockImplementation(({ callback }) =>
      callback(null, { getSuccess: () => true }),
    );
    const interaction = userEvent.setup();
    const onActionStart = jest.fn();
    const onCompleted = jest.fn();
    render(
      <div data-testid="batch-actions">
        <ArchiveProjectAction
          project={project}
          onActionStart={onActionStart}
          onCompleted={onCompleted}
        />
      </div>,
    );

    await interaction.click(screen.getByRole('button', { name: 'Delete' }));
    expect(
      screen.getByRole('dialog').closest('[data-testid="batch-actions"]'),
    ).toBeNull();
    await interaction.click(
      screen.getByRole('button', { name: 'Confirm archive' }),
    );

    await waitFor(() => expect(onCompleted).toHaveBeenCalledTimes(1));
    expect(deleteWorkspaceProject).toHaveBeenCalledWith({
      projectId: 'project-1',
      auth: {
        organizationId: 'organization-1',
        token: 'token-1',
        userId: 'user-1',
      },
      callback: expect.any(Function),
    });
    expect(onActionStart).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('keeps archive confirmation open after a service failure', async () => {
    (deleteWorkspaceProject as jest.Mock).mockImplementation(({ callback }) =>
      callback({ message: 'unavailable' }, null),
    );
    const interaction = userEvent.setup();
    const onCompleted = jest.fn();
    render(
      <ArchiveProjectAction
        project={project}
        onActionStart={jest.fn()}
        onCompleted={onCompleted}
      />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Delete' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Confirm archive' }),
    );

    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(onCompleted).not.toHaveBeenCalled();
  });

  it('cancels an archive and clears the batch action', async () => {
    const interaction = userEvent.setup();
    const onActionStart = jest.fn();
    render(
      <ArchiveProjectAction
        project={project}
        onActionStart={onActionStart}
        onCompleted={jest.fn()}
      />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Delete' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Cancel archive' }),
    );

    expect(onActionStart).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('closes an archive and clears the batch action', async () => {
    const interaction = userEvent.setup();
    const onActionStart = jest.fn();
    render(
      <ArchiveProjectAction
        project={project}
        onActionStart={onActionStart}
        onCompleted={jest.fn()}
      />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Delete' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Close archive' }),
    );

    expect(onActionStart).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
});
