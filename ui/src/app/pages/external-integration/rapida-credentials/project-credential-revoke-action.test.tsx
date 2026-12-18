import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import toast from 'react-hot-toast/headless';

import { listProjectCredentials, revokeProjectCredential } from '@/clients';
import { ProjectCredentialRevokeAction } from './project-credential-revoke-action';

jest.mock('@/clients', () => ({
  listProjectCredentials: jest.fn(),
  revokeProjectCredential: jest.fn(),
}));

jest.mock('react-hot-toast/headless', () => ({
  error: jest.fn(),
  success: jest.fn(),
}));

jest.mock('@/app/components/ui/primitives', () => ({
  IconOnlyButton: ({ iconDescription, onClick }: any) => (
    <button type="button" onClick={onClick}>
      {iconDescription}
    </button>
  ),
}));

jest.mock('@/app/components/dialogs/shared', () => ({
  ConfirmDeleteDialog: ({ onCancel, onClose, onConfirm }: any) => (
    <div role="dialog">
      <button type="button" onClick={onConfirm}>
        Confirm revoke
      </button>
      <button type="button" onClick={onCancel}>
        Cancel revoke
      </button>
      <button type="button" onClick={onClose}>
        Close revoke
      </button>
    </div>
  ),
}));

const credential = {
  getId: () => 'credential-1',
  getName: () => 'Production key',
} as any;

const replacementCredential = {
  getId: () => 'credential-2',
  getName: () => 'Replacement key',
} as any;

function renderAction() {
  const onRevoked = jest.fn();
  const onInventoryConfirmed = jest.fn();
  render(
    <ProjectCredentialRevokeAction
      credential={credential}
      projectId="project-1"
      auth={{
        organizationId: 'organization-1',
        token: 'token-1',
        userId: 'user-1',
      }}
      page={2}
      pageSize={20}
      criteria={[]}
      onRevoked={onRevoked}
      onInventoryConfirmed={onInventoryConfirmed}
    />,
  );
  return { onInventoryConfirmed, onRevoked };
}

async function confirmRevoke() {
  const interaction = userEvent.setup();
  await interaction.click(
    screen.getByRole('button', { name: 'Revoke Production key' }),
  );
  await interaction.click(
    screen.getByRole('button', { name: 'Confirm revoke' }),
  );
}

describe('ProjectCredentialRevokeAction', () => {
  beforeEach(() => {
    jest.clearAllMocks();
  });

  it('closes and refreshes after a successful revocation', async () => {
    (revokeProjectCredential as jest.Mock).mockImplementation(({ callback }) =>
      callback(null, { getSuccess: () => true }),
    );
    const { onRevoked } = renderAction();

    await confirmRevoke();

    expect(onRevoked).toHaveBeenCalledTimes(1);
    expect(toast.success).toHaveBeenCalledWith('API key was revoked.');
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('shows the service error when revocation is rejected', async () => {
    (revokeProjectCredential as jest.Mock).mockImplementation(({ callback }) =>
      callback(null, {
        getSuccess: () => false,
        getError: () => ({ getHumanmessage: () => 'Key is already inactive.' }),
      }),
    );
    renderAction();

    await confirmRevoke();

    expect(toast.error).toHaveBeenCalledWith('Key is already inactive.');
    expect(listProjectCredentials).not.toHaveBeenCalled();
  });

  it('confirms a transport-failed revocation from refreshed inventory', async () => {
    (revokeProjectCredential as jest.Mock).mockImplementation(({ callback }) =>
      callback(new Error('connection closed'), null),
    );
    (listProjectCredentials as jest.Mock).mockImplementation(({ callback }) =>
      callback(null, {
        getSuccess: () => true,
        getDataList: () => [replacementCredential],
        getPaginated: () => ({ getTotalitem: () => 1 }),
      }),
    );
    const { onInventoryConfirmed } = renderAction();

    await confirmRevoke();

    expect(onInventoryConfirmed).toHaveBeenCalledWith(
      [replacementCredential],
      1,
    );
    expect(toast.success).toHaveBeenCalledWith('API key was revoked.');
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('keeps the dialog open when refreshed inventory still contains the key', async () => {
    (revokeProjectCredential as jest.Mock).mockImplementation(({ callback }) =>
      callback(new Error('connection closed'), null),
    );
    (listProjectCredentials as jest.Mock).mockImplementation(({ callback }) =>
      callback(null, {
        getSuccess: () => true,
        getDataList: () => [credential],
        getPaginated: () => undefined,
      }),
    );
    renderAction();

    await confirmRevoke();

    expect(toast.error).toHaveBeenCalledWith(
      'API key revocation could not be confirmed. Try again.',
    );
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it.each(['Cancel revoke', 'Close revoke'])(
    'closes without revoking through %s',
    async action => {
      const interaction = userEvent.setup();
      renderAction();

      await interaction.click(
        screen.getByRole('button', { name: 'Revoke Production key' }),
      );
      await interaction.click(screen.getByRole('button', { name: action }));

      expect(screen.queryByRole('dialog')).toBeNull();
      expect(revokeProjectCredential).not.toHaveBeenCalled();
    },
  );
});
