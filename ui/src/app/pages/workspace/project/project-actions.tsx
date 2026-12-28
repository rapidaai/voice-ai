import { useRef, useState } from 'react';
import type {
  ArchiveProjectResponse,
  Project,
  ServiceError,
} from '@rapidaai/react';
import { Add, Edit, Folders, TrashCan } from '@carbon/icons-react';

import {
  CreateProjectDialog,
  UpdateProjectDialog,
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
import { deleteWorkspaceProject } from '@/clients';
import { useCredential } from '@/hooks/use-credential';

interface ProjectActionProps {
  project: Project;
  onCompleted: () => void;
}

interface CreateProjectActionProps {
  variant: 'header' | 'empty';
  onCreated: () => void;
}

export function CreateProjectAction({
  variant,
  onCreated,
}: CreateProjectActionProps) {
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      {variant === 'header' ? (
        <PrimaryButton
          size="md"
          renderIcon={Add}
          onClick={() => setIsOpen(true)}
        >
          Create new project
        </PrimaryButton>
      ) : (
        <EmptyState
          icon={Folders}
          title="No projects"
          subtitle="Create a project to organize assistants, endpoints, credentials, and collaborators."
          action="Create new project"
          actionIcon={Add}
          onAction={() => setIsOpen(true)}
        />
      )}
      <CreateProjectDialog
        modalOpen={isOpen}
        setModalOpen={setIsOpen}
        afterCreateProject={onCreated}
      />
    </>
  );
}

export function UpdateProjectAction({
  project,
  onCompleted,
}: ProjectActionProps) {
  const [isOpen, setIsOpen] = useState(false);
  const editActionRef = useRef<HTMLDivElement>(null);

  return (
    <>
      <div ref={editActionRef}>
        <IconOnlyButton
          size="md"
          kind="ghost"
          renderIcon={Edit}
          iconDescription="Edit Project"
          tooltipPosition="left"
          onClick={() => setIsOpen(true)}
        />
      </div>
      {isOpen ? (
        <ModalPortal>
          <UpdateProjectDialog
            existingProject={project.toObject()}
            modalOpen
            setModalOpen={open => {
              setIsOpen(open);
              if (!open) {
                requestAnimationFrame(() => {
                  editActionRef.current
                    ?.querySelector<HTMLButtonElement>('button')
                    ?.focus();
                });
              }
            }}
            afterUpdateProject={() => {
              setIsOpen(false);
              onCompleted();
            }}
          />
        </ModalPortal>
      ) : null}
    </>
  );
}

export function ArchiveProjectAction({
  project,
  onCompleted,
}: ProjectActionProps) {
  const [isOpen, setIsOpen] = useState(false);
  const actionsRef = useRef<HTMLDivElement>(null);
  const [userId, token, , organizationId] = useCredential();

  const closeDialog = () => {
    setIsOpen(false);
    requestAnimationFrame(() => {
      actionsRef.current?.querySelector<HTMLButtonElement>('button')?.focus();
    });
  };

  const archiveProject = () => {
    deleteWorkspaceProject({
      projectId: project.getId(),
      auth: { organizationId, token, userId },
      callback: (
        error: ServiceError | null,
        response: ArchiveProjectResponse | null,
      ) => {
        if (error || !response?.getSuccess()) return;
        setIsOpen(false);
        onCompleted();
      },
    });
  };

  return (
    <>
      <div ref={actionsRef}>
        <OverflowMenu size="md" flipped iconDescription="Actions">
          <OverflowMenuItem
            itemText="Delete"
            renderIcon={TrashCan}
            isDelete
            onClick={() => setIsOpen(true)}
          />
        </OverflowMenu>
      </div>
      {isOpen ? (
        <ModalPortal>
          <ConfirmDeleteDialog
            showing
            title="Delete project"
            content={`This will delete "${project.getName()}". Type the project name to confirm.`}
            objectName={project.getName()}
            confirmText="Delete project"
            onConfirm={archiveProject}
            onCancel={closeDialog}
            onClose={closeDialog}
          />
        </ModalPortal>
      ) : null}
    </>
  );
}
