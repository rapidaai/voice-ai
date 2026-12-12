import { useEffect, useRef, useState } from 'react';
import type { RoleDefinition } from '@rapidaai/react';
import { Add, Edit, Security, TrashCan } from '@carbon/icons-react';

import { EmptyState } from '@/app/components/ui/feedback';
import { IconOnlyButton, PrimaryButton } from '@/app/components/ui/primitives';
import { CreateRoleModal } from './create';
import { DeleteRoleDialog, EditRoleModal } from './detail';

interface CreateRoleActionProps {
  createdRoleDefinitionId?: string;
  variant: 'header' | 'empty';
}

interface RoleActionProps {
  disabled?: boolean;
  role: RoleDefinition;
  onCompleted: () => void;
}

export function CreateRoleAction({
  createdRoleDefinitionId,
  variant,
}: CreateRoleActionProps) {
  const [isOpen, setIsOpen] = useState(false);
  const launcherButtonRef = useRef<HTMLButtonElement | null>(null);

  useEffect(() => {
    if (createdRoleDefinitionId) setIsOpen(false);
  }, [createdRoleDefinitionId]);

  return (
    <>
      {variant === 'header' ? (
        <PrimaryButton
          ref={launcherButtonRef}
          className="w-full md:w-auto"
          size="md"
          renderIcon={Add}
          onClick={() => setIsOpen(true)}
        >
          Create role
        </PrimaryButton>
      ) : (
        <EmptyState
          icon={Security}
          title="No roles found"
          subtitle="Change the filters or create a custom role."
          action="Create role"
          actionIcon={Add}
          onAction={() => setIsOpen(true)}
        />
      )}
      <CreateRoleModal
        launcherButtonRef={launcherButtonRef}
        open={isOpen}
        onClose={() => setIsOpen(false)}
      />
    </>
  );
}

export function EditRoleAction({
  disabled,
  role,
  onCompleted,
}: RoleActionProps) {
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      <IconOnlyButton
        size="md"
        kind="ghost"
        renderIcon={Edit}
        iconDescription={`Edit ${role.getName()}`}
        tooltipPosition="bottom"
        disabled={disabled}
        onClick={() => setIsOpen(true)}
      />
      {isOpen ? (
        <EditRoleModal
          open
          role={role}
          onClose={() => setIsOpen(false)}
          onUpdated={onCompleted}
        />
      ) : null}
    </>
  );
}

export function DeleteRoleAction({
  disabled,
  role,
  onCompleted,
}: RoleActionProps) {
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      <IconOnlyButton
        size="md"
        kind="ghost"
        renderIcon={TrashCan}
        iconDescription={`Delete ${role.getName()}`}
        tooltipPosition="bottom"
        disabled={disabled}
        onClick={() => setIsOpen(true)}
      />
      {isOpen ? (
        <DeleteRoleDialog
          open
          role={role}
          onClose={() => setIsOpen(false)}
          onDeleted={onCompleted}
        />
      ) : null}
    </>
  );
}
