import type { ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';

import { Access, type AccessMatch, type AccessRequirements } from '@/access';
import { ErrorContainer } from '@/app/components/ui/feedback/error-container';

interface WorkspaceAccessBoundaryProps {
  requirements: AccessRequirements;
  match?: AccessMatch;
  children: ReactNode;
}

export function WorkspaceAccessBoundary({
  requirements,
  match = 'all',
  children,
}: WorkspaceAccessBoundaryProps) {
  const navigate = useNavigate();

  return (
    <Access
      requirements={requirements}
      match={match}
      fallback={
        <ErrorContainer
          code="403"
          title="Access denied"
          description="You do not have permission to access this page. Contact your administrator for access."
          actionLabel="Back to dashboard"
          onAction={() => navigate('/dashboard')}
        />
      }
    >
      {children}
    </Access>
  );
}
