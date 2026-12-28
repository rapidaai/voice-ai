import '@/test-utils/carbon-layout';
import { render, screen, waitFor } from '@testing-library/react';
import { FeatureFlags } from '@carbon/react';
import type { ReactNode } from 'react';
import { AuthContext } from '@/context/auth-context';
import { Permission } from '@/access';
import userEvent from '@testing-library/user-event';
import toast from 'react-hot-toast/headless';

import { InviteOrganizationUserAction, UserRowActions } from './user-actions';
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
  getOrganizationrolesList: () => [],
} as any;

function renderAction(action: ReactNode) {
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
                  permissionsList: [
                    { key: Permission.OrganizationAccessManage },
                    { key: Permission.OrganizationMembersRemove },
                  ],
                },
              ],
            }),
            getCurrentProject: () => ({ rolesList: [] }),
          } as never
        }
      >
        {action}
      </AuthContext.Provider>
    </FeatureFlags>,
  );
}

describe('workspace user actions', () => {
  beforeEach(() => {
    jest.clearAllMocks();
  });

  it.each(['header', 'empty'] as const)(
    'completes the %s organization invitation',
    async variant => {
      const interaction = userEvent.setup();
      const onCompleted = jest.fn();
      renderAction(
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

  it('completes a project invitation and reports completion', async () => {
    const interaction = userEvent.setup();
    const onCompleted = jest.fn();
    renderAction(
      <div data-testid="row-actions">
        <UserRowActions user={organizationUser} onCompleted={onCompleted} />
      </div>,
    );

    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    await interaction.click(
      screen.getByRole('menuitem', { name: 'Invite to project' }),
    );
    expect(
      screen.getByRole('dialog').closest('[data-testid="row-actions"]'),
    ).toBeNull();
    await interaction.click(
      screen.getByRole('button', { name: 'Complete project invite' }),
    );

    expect(onCompleted).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('closes a project invitation and restores menu focus', async () => {
    const interaction = userEvent.setup();
    renderAction(
      <UserRowActions user={organizationUser} onCompleted={jest.fn()} />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    await interaction.click(
      screen.getByRole('menuitem', { name: 'Invite to project' }),
    );
    await interaction.click(
      screen.getByRole('button', { name: 'Close project invite' }),
    );

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Actions' })).toHaveFocus(),
    );
    expect(deleteOrganizationUser).not.toHaveBeenCalled();
  });

  it('closes role management without reporting completion', async () => {
    const interaction = userEvent.setup();
    const onCompleted = jest.fn();
    renderAction(
      <div data-testid="row-actions">
        <UserRowActions user={organizationUser} onCompleted={onCompleted} />
      </div>,
    );

    await interaction.click(
      screen.getByRole('button', {
        name: 'Edit User',
      }),
    );
    expect(
      screen.getByRole('dialog').closest('[data-testid="row-actions"]'),
    ).toBeNull();
    await interaction.click(
      screen.getByRole('button', { name: 'Close roles' }),
    );

    expect(onCompleted).not.toHaveBeenCalled();
    await waitFor(() =>
      expect(
        screen.getByRole('button', {
          name: 'Edit User',
        }),
      ).toHaveFocus(),
    );
  });

  it('saves role management and reports completion', async () => {
    const interaction = userEvent.setup();
    const onCompleted = jest.fn();
    renderAction(
      <UserRowActions user={organizationUser} onCompleted={onCompleted} />,
    );

    await interaction.click(
      screen.getByRole('button', {
        name: 'Edit User',
      }),
    );
    await interaction.click(screen.getByRole('button', { name: 'Save roles' }));

    expect(onCompleted).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('removes a user and reports completion', async () => {
    (deleteOrganizationUser as jest.Mock).mockResolvedValue({
      getSuccess: () => true,
      getError: () => undefined,
    });
    const interaction = userEvent.setup();
    const onCompleted = jest.fn();
    renderAction(
      <div data-testid="row-actions">
        <UserRowActions user={organizationUser} onCompleted={onCompleted} />
      </div>,
    );

    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    await interaction.click(screen.getByRole('menuitem', { name: 'Remove' }));
    expect(
      screen.getByRole('dialog').closest('[data-testid="row-actions"]'),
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
    renderAction(
      <UserRowActions user={organizationUser} onCompleted={onCompleted} />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    await interaction.click(screen.getByRole('menuitem', { name: 'Remove' }));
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
    renderAction(
      <UserRowActions user={organizationUser} onCompleted={jest.fn()} />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    await interaction.click(screen.getByRole('menuitem', { name: 'Remove' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Confirm removal' }),
    );

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith('Connection lost.'),
    );
    expect(mockHideLoader).toHaveBeenCalledTimes(1);
  });

  it('cancels a removal and restores menu focus', async () => {
    const interaction = userEvent.setup();
    renderAction(
      <UserRowActions user={organizationUser} onCompleted={jest.fn()} />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    await interaction.click(screen.getByRole('menuitem', { name: 'Remove' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Cancel removal' }),
    );

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Actions' })).toHaveFocus(),
    );
    expect(deleteOrganizationUser).not.toHaveBeenCalled();
  });

  it('closes a removal without submitting it', async () => {
    const interaction = userEvent.setup();
    renderAction(
      <UserRowActions user={organizationUser} onCompleted={jest.fn()} />,
    );

    await interaction.click(screen.getByRole('button', { name: 'Actions' }));
    await interaction.click(screen.getByRole('menuitem', { name: 'Remove' }));
    await interaction.click(
      screen.getByRole('button', { name: 'Close removal' }),
    );

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
});
