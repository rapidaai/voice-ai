import { useState } from 'react';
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
import { ModalPortal } from '@/app/components/ui/primitives/modal';
import {
  Button,
  TableBatchAction,
} from '@/app/components/ui/primitives/carbon';
import { deleteOrganizationUser } from '@/clients';
import { useCurrentCredential } from '@/hooks/use-credential';
import { useRapidaStore } from '@/stores/app';

const fallbackErrorMessage =
  'Unable to process your request. please try again later.';

interface UserActionProps {
  user: User;
  onActionStart: () => void;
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
        <Button
          className="w-full md:w-auto"
          size="md"
          renderIcon={Add}
          onClick={() => setIsOpen(true)}
        >
          Invite user
        </Button>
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

export function InviteProjectUserAction({
  user,
  onActionStart,
  onCompleted,
}: UserActionProps) {
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      <TableBatchAction
        renderIcon={Add}
        iconDescription="Invite to project"
        onClick={() => setIsOpen(true)}
      >
        Invite to project
      </TableBatchAction>
      {isOpen ? (
        <ModalPortal>
          <InviteProjectUserDialog
            modalOpen
            setModalOpen={open => {
              setIsOpen(open);
              if (!open) onActionStart();
            }}
            user={user}
            onSuccess={() => {
              setIsOpen(false);
              onActionStart();
              onCompleted();
            }}
          />
        </ModalPortal>
      ) : null}
    </>
  );
}

export function ManageOrganizationUserRolesAction({
  user,
  onActionStart,
  onCompleted,
}: UserActionProps) {
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      <TableBatchAction
        renderIcon={Edit}
        iconDescription="Manage roles"
        onClick={() => setIsOpen(true)}
      >
        Manage roles
      </TableBatchAction>
      {isOpen ? (
        <ModalPortal>
          <ManageOrganizationUserRolesDialog
            modalOpen
            setModalOpen={open => {
              setIsOpen(open);
              if (!open) onActionStart();
            }}
            user={user}
            onSuccess={() => {
              setIsOpen(false);
              onActionStart();
              onCompleted();
            }}
          />
        </ModalPortal>
      ) : null}
    </>
  );
}

export function RemoveOrganizationUserAction({
  user,
  onActionStart,
  onCompleted,
}: UserActionProps) {
  const [isOpen, setIsOpen] = useState(false);
  const { organizationId, authId, token } = useCurrentCredential();
  const { showLoader, hideLoader } = useRapidaStore();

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
      setIsOpen(false);
      onActionStart();
      toast.success('The user was deleted from the organization.');
      onCompleted();
    } catch (error) {
      toast.error((error as Error).message || fallbackErrorMessage);
    } finally {
      hideLoader();
    }
  };

  return (
    <>
      <TableBatchAction
        renderIcon={TrashCan}
        iconDescription="Delete"
        onClick={() => setIsOpen(true)}
      >
        Delete
      </TableBatchAction>
      {isOpen ? (
        <ModalPortal>
          <ConfirmDeleteDialog
            showing
            title="Delete user"
            content={`This will delete "${user.getEmail()}" from the organization. Type the email to confirm.`}
            objectName={user.getEmail()}
            confirmText="Delete user"
            onConfirm={removeUser}
            onCancel={() => {
              setIsOpen(false);
              onActionStart();
            }}
            onClose={() => {
              setIsOpen(false);
              onActionStart();
            }}
          />
        </ModalPortal>
      ) : null}
    </>
  );
}
