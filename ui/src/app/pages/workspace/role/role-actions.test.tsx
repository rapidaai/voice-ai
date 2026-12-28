import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';

import { CreateRoleAction, DeleteRoleAction } from './role-actions';

jest.mock('@/app/components/ui/primitives', () => {
  const React = require('react');
  return {
    IconOnlyButton: ({ iconDescription, onClick }: any) => (
      <button type="button" onClick={onClick}>
        {iconDescription}
      </button>
    ),
    PrimaryButton: React.forwardRef(({ children, onClick }: any, ref: any) => (
      <button ref={ref} type="button" onClick={onClick}>
        {children}
      </button>
    )),
  };
});

jest.mock('@/app/components/ui/feedback', () => ({
  EmptyState: ({ action, onAction }: any) => (
    <button type="button" onClick={onAction}>
      {action}
    </button>
  ),
}));

jest.mock('./create', () => ({
  CreateRoleModal: ({ onClose, open }: any) =>
    open ? (
      <div role="dialog">
        <button type="button" onClick={onClose}>
          Close create role
        </button>
      </div>
    ) : null,
}));

jest.mock('./detail', () => ({
  DeleteRoleDialog: ({ onClose, open }: any) =>
    open ? (
      <div role="dialog">
        <button type="button" onClick={onClose}>
          Close delete role
        </button>
      </div>
    ) : null,
  EditRoleModal: () => null,
}));

const role = {
  getName: () => 'Support manager',
} as any;

describe('role actions', () => {
  it.each(['header', 'empty'] as const)(
    'closes %s role creation from the modal',
    async variant => {
      const interaction = userEvent.setup();
      render(<CreateRoleAction variant={variant} />);

      await interaction.click(
        screen.getByRole('button', { name: 'Create role' }),
      );
      await interaction.click(
        screen.getByRole('button', { name: 'Close create role' }),
      );

      expect(screen.queryByRole('dialog')).toBeNull();
    },
  );

  it('closes role deletion from the dialog', async () => {
    const interaction = userEvent.setup();
    render(<DeleteRoleAction role={role} onCompleted={jest.fn()} />);

    await interaction.click(
      screen.getByRole('button', { name: 'Delete Support manager' }),
    );
    await interaction.click(
      screen.getByRole('button', { name: 'Close delete role' }),
    );

    expect(screen.queryByRole('dialog')).toBeNull();
  });
});
