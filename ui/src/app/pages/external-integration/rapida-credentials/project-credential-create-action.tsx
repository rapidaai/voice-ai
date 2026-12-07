import { useState } from 'react';
import { Add, ApiKey } from '@carbon/icons-react';

import { CreateProjectToken } from '@/app/components/domain/project-credentials/create-project-token';
import { EmptyState } from '@/app/components/ui/feedback';
import { PrimaryButton } from '@/app/components/ui/primitives';

type CredentialAuth = {
  organizationId: string;
  token: string;
  userId: string;
};

interface ProjectCredentialCreateActionProps {
  projectId: string;
  auth: CredentialAuth;
  variant: 'header' | 'empty';
  onCreated: () => void;
  showTrigger?: boolean;
}

export function ProjectCredentialCreateAction({
  projectId,
  auth,
  variant,
  onCreated,
  showTrigger = true,
}: ProjectCredentialCreateActionProps) {
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      {showTrigger &&
        (variant === 'header' ? (
          <PrimaryButton
            className="w-full md:w-auto"
            size="md"
            renderIcon={Add}
            onClick={() => setIsOpen(true)}
          >
            Create API key
          </PrimaryButton>
        ) : (
          <EmptyState
            icon={ApiKey}
            title="No project API keys"
            subtitle="Create an API key for an application or tool that needs access to this project."
            action="Create API key"
            actionIcon={Add}
            onAction={() => setIsOpen(true)}
          />
        ))}
      <CreateProjectToken
        open={isOpen}
        projectId={projectId}
        auth={auth}
        onClose={() => setIsOpen(false)}
        onCreated={onCreated}
      />
    </>
  );
}
