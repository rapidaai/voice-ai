import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import toast from 'react-hot-toast/headless';

import {
  InviteOrganizationUserAction,
  InviteProjectUserAction,
  ManageOrganizationUserRolesAction,
  RemoveOrganizationUserAction,
} from './user-actions';
import { deleteOrganizationUser } from '@/clients';

const mockShowLoader = jest.fn();
const mockHideLoader = jest.fn();

jest.mock('@/clients', () => ({
  deleteOrganizationUser: jest.fn(),
}));

jest.mock('@/hooks/use-credential', () => ({
  useCurrentCredential: () => ({
    organizationId: 'organization-1',
    authId: 'user-1',
    token: 'token-1',
  }),
}));

jest.mock('@/stores/app', () => ({
  useRapidaStore: () => ({
    showLoader: mockShowLoader,
    hideLoader: mockHideLoader,
  }),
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
  InviteOrganizationUserDialog: ({
    modalOpen,
    setModalOpen,
    onSuccess,
  }: any) =>
    modalOpen ? (
      <div role="dialog">
        <button type="button" onClick={() => setModalOpen(false)}>
          Close invite
        </button>
        <button type="button" onClick={onSuccess}>
          Complete invite
        </button>
      </div>
    ) : null,
  InviteProjectUserDialog: ({ modalOpen, setModalOpen, onSuccess }: any) =>
    modalOpen ? (
      <div role="dialog">
        <button type="button" onClick={() => setModalOpen(false)}>
          Close project invite
        </button>
        <button type="button" onClick={onSuccess}>
          Complete project invite
        </button>
      </div>
    ) : null,
  ManageOrganizationUserRolesDialog: ({
    modalOpen,
    setModalOpen,
    onSuccess,
  }: any) =>
    modalOpen ? (
      <div role="dialog">
        <button type="button" onClick={() => setModalOpen(false)}>
          Close roles
        </button>
        <button type="button" onClick={onSuccess}>
          Save roles
        </button>
      </div>
    ) : null,
}));

jest.mock('@/app/components/dialogs/shared', () => ({
  ConfirmDeleteDialog: ({ onConfirm, onCancel, onClose }: any) => (
    <div role="dialog">
      <button type="button" onClick={onConfirm}>
        Confirm removal
      </button>
      <button type="button" onClick={onCancel}>
        Cancel removal
      </button>
      <button type="button" onClick={onClose}>
        Close removal
      </button>
    </div>
  ),
}));

jest.mock('react-hot-toast/headless', () => ({
  success: jest.fn(),
  error: jest.fn(),
}));

const organizationUser = {
  getId: () => 'member-1',
  getEmail: () => 'member@example.test',
} as any;

describe('workspace user actions', () => {
  beforeEach(() => {
    jest.clearAllMocks();
  });

  it.each(['header', 'empty'] as const)(
    'completes the %s organization invitation',
    async variant => {
      const interaction = userEvent.setup();
      const onCompleted = jest.fn();
      render(
        <InviteOrganizationUserAction
          variant={variant}
          onCompleted={onCompleted}
        />,
      );

      await interaction.click(
        screen.getByRole('button', { name: 'Invite user' }),
      );
      await interaction.click(
        screen.getByRole('button', { name: 'Complete invite' }),
      );

      expect(onCompleted).toHaveBeenCalledTimes(1);
    },
  );

  it('completes a project invitation and clears the batch action', async () => {
    const interaction = userEvent.setup();
    const onActionStart = jest.fn();
    const onCompleted = jest.fn();
    render(
      <div data-testid="batch-actions">
        <InviteProjectUserAction
          user={organizationUser}
          onActionStart={onActionStart}
          onCompleted={onCompleted}
        />
      </div>,
    );

    await interaction.click(
      screen.getByRole('button', { name: 'Invite to project' }),
    );
    expect(
      screen.getByRole('dialog').closest('[data-testid="batch-actions"]'),
    ).toBeNull();
    await interaction.click(
      screen.getByRole('button', { name: 'Complete project invite' }),
    );

    expect(onActionStart).toHaveBeenCalledTimes(1);
    expect(onCompleted).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('closes a project invitation and clears the batch action', async () => {
    const interaction = userEvent.setup();
    const onActionStart = jest.fn();
    render(
      <InviteProjectUserAction
        user={organizationUser}
        onActionStart={onActionStart}
        onCompleted={jest.fn()}
      />,
    );

    await interaction.click(
      screen.getByRole('button', { name: 'Invite to project' }),
    );
    await interaction.click(
      screen.getByRole('button', { name: 'Close project invite' }),
    );

    expect(onActionStart).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('closes role management without reporting completion', async () => {
    const interaction = userEvent.setup();
    const onActionStart = jest.fn();
    const onCompleted = jest.fn();
    render(
      <div data-testid="batch-actions">
        <ManageOrganizationUserRolesAction
          user={organizationUser}
          onActionStart={onActionStart}
          onCompleted={onCompleted}
        />
      </div>,
    );

    await interaction.click(
      screen.getByRole('button', { name: 'Manage roles' }),
    );
    expect(
      screen.getByRole('dialog').closest('[data-testid="batch-actions"]'),
    ).toBeNull();
    await interaction.click(
      screen.getByRole('button', { name: 'Close roles' }),
    );

    expect(onActionStart).toHaveBeenCalledTimes(1);
    expect(onCompleted).not.toHaveBeenCalled();
  });

  it('saves role management and reports completion', async () => {
    const interaction = userEvent.setup();
    const onActionStart = jest.fn();
    const onCompleted = jest.fn();
    render(
      <ManageOrganizationUserRolesAction
        user={organizationUser}
        onActionStart={onActionStart}
        onCompleted={onCompleted}
      />,
    );

    await interaction.click(
      screen.getByRole('button', { name: 'Manage roles' }),
    );
    await interaction.click(screen.getByRole('button', { name: 'Save roles' }));

    expect(onActionStart).toHaveBeenCalledTimes(1);
    expect(onCompleted).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('removes a user and reports completion', async () => {
    (deleteOrganizationUser as jest.Mock).mockResolvedValue({
      getSuccess: () => true,
      getError: () => undefined,
    });
    const interaction = userEvent.setup();
    const onActionStart = jest.fn();
    const onCompleted = jest.fn();
    render(
      <div data-testid="batch-actions">
        <RemoveOrganizationUserAction
          user={organizationUser}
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
      screen.getByRole('button', { name: 'Confirm removal' }),
    );

    await waitFor(() => expect(onCompleted).toHaveBeenCalledTimes(1));
    expect(deleteOrganizationUser).toHaveBeenCalledWith({
      userId: 'member-1',
      auth: {
        organizationId: 'organization-1',
        token: 'token-1',
        userId: 'user-1',
      },
    });
    expect(onActionStart).toHaveBeenCalledTimes(1);
    expect(mockShowLoader).toHaveBeenCalledWith('overlay');
    expect(mockHideLoader).toHaveBeenCalledTimes(1);
    expect(toast.success).toHaveBeenCalledWith(
      'The user was deleted from the organization.',
    );
  });

  it('keeps the removal open and reports a service error', async () => {
    (deleteOrganizationUser as jest.Mock).mockResolvedValue({
      getSuccess: () => false,
      getError: () => ({ getHumanmessage: () => 'User is protected.' }),
    });
    const interaction = userEvent.setup();
    const onCompleted = jest.fn();
    render(
      <RemoveOrganizationUserAction
        user={organizationUser}
        onActionStart={jest.fn()}
        onCompleted={onCompleted}
      />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Delete' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Confirm removal' }),
    );

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith('User is protected.'),
    );
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(onCompleted).not.toHaveBeenCalled();
    expect(mockHideLoader).toHaveBeenCalledTimes(1);
  });

  it('reports a transport error while removing a user', async () => {
    (deleteOrganizationUser as jest.Mock).mockRejectedValue(
      new Error('Connection lost.'),
    );
    const interaction = userEvent.setup();
    render(
      <RemoveOrganizationUserAction
        user={organizationUser}
        onActionStart={jest.fn()}
        onCompleted={jest.fn()}
      />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Delete' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Confirm removal' }),
    );

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith('Connection lost.'),
    );
    expect(mockHideLoader).toHaveBeenCalledTimes(1);
  });

  it('cancels a removal and clears the batch action', async () => {
    const interaction = userEvent.setup();
    const onActionStart = jest.fn();
    render(
      <RemoveOrganizationUserAction
        user={organizationUser}
        onActionStart={onActionStart}
        onCompleted={jest.fn()}
      />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Delete' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Cancel removal' }),
    );

    expect(onActionStart).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('closes a removal and clears the batch action', async () => {
    const interaction = userEvent.setup();
    const onActionStart = jest.fn();
    render(
      <RemoveOrganizationUserAction
        user={organizationUser}
        onActionStart={onActionStart}
        onCompleted={jest.fn()}
      />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Delete' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Close removal' }),
    );

    expect(onActionStart).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
});
