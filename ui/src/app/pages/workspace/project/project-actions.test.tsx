import '@/test-utils/carbon-layout';
import { render, screen, waitFor } from '@testing-library/react';
import { FeatureFlags } from '@carbon/react';
import type { ReactNode } from 'react';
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

function renderAction(action: ReactNode) {
  return render(
    <FeatureFlags
      enableV12Overflowmenu
      enableV12Autoalign
      enableV12DynamicFloatingStyles
    >
      {action}
    </FeatureFlags>,
  );
}

describe('workspace project actions', () => {
  beforeEach(() => {
    jest.clearAllMocks();
  });

  it.each(['header', 'empty'] as const)(
    'completes the %s project creation',
    async variant => {
      const interaction = userEvent.setup();
      const onCreated = jest.fn();
      renderAction(
        <CreateProjectAction variant={variant} onCreated={onCreated} />,
      );

      await interaction.click(
        screen.getByRole('button', { name: 'Create new project' }),
      );
      await interaction.click(
        screen.getByRole('button', { name: 'Complete create' }),
      );

      expect(onCreated).toHaveBeenCalledTimes(1);
    },
  );

  it('completes a project update and closes its dialog', async () => {
    const interaction = userEvent.setup();
    const onCompleted = jest.fn();
    renderAction(
      <div data-testid="row-actions">
        <UpdateProjectAction project={project} onCompleted={onCompleted} />
      </div>,
    );

    await interaction.click(
      screen.getByRole('button', { name: 'Edit Project' }),
    );
    expect(
      screen.getByRole('dialog').closest('[data-testid="row-actions"]'),
    ).toBeNull();
    await interaction.click(
      screen.getByRole('button', { name: 'Complete update' }),
    );

    expect(onCompleted).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('closes a project update and closes its dialog', async () => {
    const interaction = userEvent.setup();
    renderAction(
      <UpdateProjectAction project={project} onCompleted={jest.fn()} />,
    );

    await interaction.click(
      screen.getByRole('button', { name: 'Edit Project' }),
    );
    await interaction.click(
      screen.getByRole('button', { name: 'Close update' }),
    );

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await waitFor(() =>
      expect(
        screen.getByRole('button', { name: 'Edit Project' }),
      ).toHaveFocus(),
    );
  });

  it('archives a project after confirmation', async () => {
    (deleteWorkspaceProject as jest.Mock).mockImplementation(({ callback }) =>
      callback(null, { getSuccess: () => true }),
    );
    const interaction = userEvent.setup();
    const onCompleted = jest.fn();
    renderAction(
      <div data-testid="row-actions">
        <ArchiveProjectAction project={project} onCompleted={onCompleted} />
      </div>,
    );

    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    await interaction.click(screen.getByRole('menuitem', { name: 'Delete' }));
    expect(
      screen.getByRole('dialog').closest('[data-testid="row-actions"]'),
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
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('keeps archive confirmation open after a service failure', async () => {
    (deleteWorkspaceProject as jest.Mock).mockImplementation(({ callback }) =>
      callback({ message: 'unavailable' }, null),
    );
    const interaction = userEvent.setup();
    const onCompleted = jest.fn();
    renderAction(
      <ArchiveProjectAction project={project} onCompleted={onCompleted} />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    await interaction.click(screen.getByRole('menuitem', { name: 'Delete' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Confirm archive' }),
    );

    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(onCompleted).not.toHaveBeenCalled();
  });

  it('cancels an archive and closes its dialog', async () => {
    const interaction = userEvent.setup();
    renderAction(
      <ArchiveProjectAction project={project} onCompleted={jest.fn()} />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    await interaction.click(screen.getByRole('menuitem', { name: 'Delete' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Cancel archive' }),
    );

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(deleteWorkspaceProject).not.toHaveBeenCalled();
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Actions' })).toHaveFocus(),
    );
  });

  it('closes an archive and closes its dialog', async () => {
    const interaction = userEvent.setup();
    renderAction(
      <ArchiveProjectAction project={project} onCompleted={jest.fn()} />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    await interaction.click(screen.getByRole('menuitem', { name: 'Delete' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Close archive' }),
    );

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
});
