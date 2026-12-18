import { useState } from 'react';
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
import { ModalPortal } from '@/app/components/ui/primitives/modal';
import {
  Button,
  TableBatchAction,
} from '@/app/components/ui/primitives/carbon';
import { deleteWorkspaceProject } from '@/clients';
import { useCredential } from '@/hooks/use-credential';

interface ProjectActionProps {
  project: Project;
  onActionStart: () => void;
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
        <Button
          className="w-full md:w-auto"
          size="md"
          renderIcon={Add}
          onClick={() => setIsOpen(true)}
        >
          Create new project
        </Button>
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
  onActionStart,
  onCompleted,
}: ProjectActionProps) {
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      <TableBatchAction
        renderIcon={Edit}
        iconDescription="Edit"
        onClick={() => setIsOpen(true)}
      >
        Edit
      </TableBatchAction>
      {isOpen ? (
        <ModalPortal>
          <UpdateProjectDialog
            existingProject={project.toObject()}
            modalOpen
            setModalOpen={open => {
              setIsOpen(open);
              if (!open) onActionStart();
            }}
            afterUpdateProject={() => {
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

export function ArchiveProjectAction({
  project,
  onActionStart,
  onCompleted,
}: ProjectActionProps) {
  const [isOpen, setIsOpen] = useState(false);
  const [userId, token, , organizationId] = useCredential();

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
        onActionStart();
        onCompleted();
      },
    });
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
            title="Delete project"
            content={`This will delete "${project.getName()}". Type the project name to confirm.`}
            objectName={project.getName()}
            confirmText="Delete project"
            onConfirm={archiveProject}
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
