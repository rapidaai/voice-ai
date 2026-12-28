import { useState } from 'react';
import { Unlink } from '@carbon/icons-react';
import type { ProjectCredential } from '@rapidaai/react';
import toast from 'react-hot-toast/headless';

import {
  listProjectCredentials,
  revokeProjectCredential,
  type RevokeProjectCredentialParams,
} from '@/clients';
import { ConfirmDeleteDialog } from '@/app/components/dialogs/shared';
import { IconOnlyButton } from '@/app/components/ui/primitives';
import type { ProjectAPIKeySearchCriteria } from './project-api-key-query-search';

interface ProjectCredentialRevokeActionProps {
  credential: ProjectCredential;
  projectId: string;
  auth: RevokeProjectCredentialParams['auth'];
  page: number;
  pageSize: number;
  criteria: ProjectAPIKeySearchCriteria[];
  onRevoked: () => void;
  onInventoryConfirmed: (
    credentials: ProjectCredential[],
    totalItems: number,
  ) => void;
}

export function ProjectCredentialRevokeAction({
  credential,
  projectId,
  auth,
  page,
  pageSize,
  criteria,
  onRevoked,
  onInventoryConfirmed,
}: ProjectCredentialRevokeActionProps) {
  const [isOpen, setIsOpen] = useState(false);

  const confirmRevoke = () => {
    revokeProjectCredential({
      projectId,
      credentialId: credential.getId(),
      auth,
      callback: (revokeError, response) => {
        if (response?.getSuccess()) {
          setIsOpen(false);
          toast.success('API key was revoked.');
          onRevoked();
          return;
        }
        if (!revokeError) {
          toast.error(
            response?.getError()?.getHumanmessage() ||
              'API key could not be revoked. Try again.',
          );
          return;
        }
        listProjectCredentials({
          projectId,
          page,
          pageSize,
          criteria,
          auth,
          callback: (_, listResponse) => {
            if (listResponse?.getSuccess()) {
              const nextCredentials = listResponse.getDataList();
              onInventoryConfirmed(
                nextCredentials,
                listResponse.getPaginated()?.getTotalitem() || 0,
              );
              if (
                !nextCredentials.some(
                  current => current.getId() === credential.getId(),
                )
              ) {
                setIsOpen(false);
                toast.success('API key was revoked.');
                return;
              }
            }
            toast.error(
              'API key revocation could not be confirmed. Try again.',
            );
          },
        });
      },
    });
  };

  return (
    <>
      <div className="app-button-group flex items-center gap-0">
        <IconOnlyButton
          size="md"
          kind="ghost"
          renderIcon={Unlink}
          iconDescription={`Revoke ${credential.getName()}`}
          tooltipPosition="bottom"
          onClick={() => setIsOpen(true)}
        />
      </div>
      {isOpen ? (
        <ConfirmDeleteDialog
          showing
          title="Revoke API key"
          content={`Applications using "${credential.getName()}" will lose access immediately.`}
          confirmText="Revoke API key"
          objectName={credential.getName()}
          onClose={() => setIsOpen(false)}
          onCancel={() => setIsOpen(false)}
          onConfirm={confirmRevoke}
        />
      ) : null}
    </>
  );
}
