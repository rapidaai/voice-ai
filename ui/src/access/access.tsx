import type { ReactNode } from 'react';

import { useAccess } from './use-access';
import type { AccessMatch, AccessRequirements } from './use-access';

interface AccessProps {
  requirements: AccessRequirements;
  match?: AccessMatch;
  projectId?: string;
  children: ReactNode;
  fallback?: ReactNode;
}

export function Access({
  requirements,
  match = 'all',
  projectId,
  children,
  fallback = null,
}: AccessProps) {
  const decision = useAccess(requirements, match, projectId);

  return <>{decision === 'allowed' ? children : fallback}</>;
}
