import { useRef, useState } from 'react';
import type { User } from '@rapidaai/react';
import { Add, Edit, TrashCan, UserMultiple } from '@carbon/icons-react';
import toast from 'react-hot-toast/headless';

import {
  InviteOrganizationUserDialog,
  InviteProjectUserDialog,
  ManageOrganizationUserRolesDialog,
} from '@/app/components/dialogs/workspace';
import { ConfirmDeleteDialog } from '@/app/components/dialogs/shared';
import { EmptyState } from '@/app/components/ui/feedback';
import {
  IconOnlyButton,
  ModalPortal,
  OverflowMenu,
  OverflowMenuItem,
  PrimaryButton,
} from '@/app/components/ui/primitives';
import { ConsoleAccess, useAccess } from '@/access';
import { deleteOrganizationUser } from '@/clients';
import { useCurrentCredential } from '@/hooks/use-credential';
import { useRapidaStore } from '@/stores/app';

const fallbackErrorMessage =
  'Unable to process your request. please try again later.';

interface UserActionProps {
  user: User;
  onCompleted: () => void;
}

interface InviteOrganizationUserActionProps {
  variant: 'header' | 'empty';
  onCompleted: () => void;
}

export function InviteOrganizationUserAction({
  variant,
  onCompleted,
}: InviteOrganizationUserActionProps) {
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      {variant === 'header' ? (
        <PrimaryButton
          size="md"
          renderIcon={Add}
          onClick={() => setIsOpen(true)}
        >
          Invite user
        </PrimaryButton>
      ) : (
        <EmptyState
          icon={UserMultiple}
          title="No organization users"
          subtitle="Invite teammates to collaborate on projects and manage organization access."
          action="Invite user"
          actionIcon={Add}
          onAction={() => setIsOpen(true)}
        />
      )}
      <InviteOrganizationUserDialog
        modalOpen={isOpen}
        setModalOpen={setIsOpen}
        onSuccess={onCompleted}
      />
    </>
  );
}

export function UserRowActions({ user, onCompleted }: UserActionProps) {
  const [dialog, setDialog] = useState<'invite' | 'roles' | 'remove' | null>(
    null,
  );
  const rolesActionRef = useRef<HTMLDivElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const { organizationId, authId, token } = useCurrentCredential();
  const { showLoader, hideLoader } = useRapidaStore();
  const canManageAccess =
    useAccess([ConsoleAccess.organization.access.manage]) === 'allowed';
  const canRemoveMembers =
    useAccess([ConsoleAccess.organization.members.remove]) === 'allowed';
  const isOwner = user
    .getOrganizationrolesList()
    .some(role => role.getRoledefinitionid() === '101');
  const canManageRoles = canManageAccess && !isOwner;
  const canRemoveUser = canRemoveMembers && !isOwner;

  const closeDialog = () => {
    const launcher = dialog === 'roles' ? rolesActionRef : menuRef;
    setDialog(null);
    requestAnimationFrame(() =>
      launcher.current?.querySelector<HTMLButtonElement>('button')?.focus(),
    );
  };

  const completeAction = () => {
    setDialog(null);
    onCompleted();
  };

  const removeUser = async () => {
    showLoader('overlay');
    try {
      const response = await deleteOrganizationUser({
        userId: user.getId(),
        auth: { organizationId, token, userId: authId },
      });
      const message =
        response.getError()?.getHumanmessage() || fallbackErrorMessage;
      if (!response.getSuccess()) {
        toast.error(message);
        return;
      }
      setDialog(null);
      toast.success('The user was deleted from the organization.');
      onCompleted();
    } catch (error) {
      toast.error((error as Error).message || fallbackErrorMessage);
    } finally {
      hideLoader();
    }
  };

  return (
    <div className="flex items-center justify-end">
      {canManageRoles && (
        <div ref={rolesActionRef}>
          <IconOnlyButton
            size="md"
            kind="ghost"
            renderIcon={Edit}
            iconDescription="Edit User"
            tooltipPosition="left"
            onClick={() => setDialog('roles')}
          />
        </div>
      )}
      {(canManageAccess || canRemoveUser) && (
        <div ref={menuRef}>
          <OverflowMenu size="md" flipped iconDescription="Actions">
            {canManageAccess && (
              <OverflowMenuItem
                itemText="Invite to project"
                renderIcon={Add}
                onClick={() => setDialog('invite')}
              />
            )}
            {canRemoveUser && (
              <OverflowMenuItem
                itemText="Remove"
                renderIcon={TrashCan}
                isDelete
                hasDivider={canManageAccess}
                onClick={() => setDialog('remove')}
              />
            )}
          </OverflowMenu>
        </div>
      )}
      {dialog === 'invite' && canManageAccess && (
        <ModalPortal>
          <InviteProjectUserDialog
            modalOpen
            setModalOpen={open => {
              if (!open) closeDialog();
            }}
            user={user}
            onSuccess={completeAction}
          />
        </ModalPortal>
      )}
      {dialog === 'roles' && canManageRoles && (
        <ModalPortal>
          <ManageOrganizationUserRolesDialog
            modalOpen
            setModalOpen={open => {
              if (!open) closeDialog();
            }}
            user={user}
            onSuccess={completeAction}
          />
        </ModalPortal>
      )}
      {dialog === 'remove' && canRemoveUser && (
        <ModalPortal>
          <ConfirmDeleteDialog
            showing
            title="Remove user"
            content={`This will remove "${user.getEmail()}" from the organization. Type the email to confirm.`}
            objectName={user.getEmail()}
            confirmText="Remove user"
            onConfirm={removeUser}
            onCancel={closeDialog}
            onClose={closeDialog}
          />
        </ModalPortal>
      )}
    </div>
  );
}
