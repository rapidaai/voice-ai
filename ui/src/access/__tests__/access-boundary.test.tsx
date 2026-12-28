import React from 'react';
import { render, screen } from '@testing-library/react';

import { AuthContext } from '@/context/auth-context';
import {
  Access,
  ConsoleAccess,
  Permission,
  type PermissionKey,
} from '@/access';

function renderBoundary({
  permissions,
  match = 'all',
}: {
  permissions: PermissionKey[];
  match?: 'all' | 'any';
}) {
  const currentProject = {
    rolesList: [
      {
        permissionsList: permissions.map(key => ({ key })),
      },
    ],
  };

  return render(
    <AuthContext.Provider
      value={
        {
          getCurrentOrganization: () => ({ rolesList: [] }),
          getCurrentProject: () => currentProject,
        } as never
      }
    >
      <Access
        requirements={[
          ConsoleAccess.projectAccessTokens.readMetadata,
          ConsoleAccess.projectAccessTokens.revoke,
        ]}
        match={match}
        fallback={<div>Access fallback</div>}
      >
        <div>Protected content</div>
      </Access>
    </AuthContext.Provider>,
  );
}

describe('Access', () => {
  it('renders children when every requirement is allowed', () => {
    renderBoundary({
      permissions: [
        Permission.ProjectAccessManage,
        Permission.ProjectAccessTokensRevoke,
      ],
    });

    expect(screen.getByText('Protected content')).toBeInTheDocument();
    expect(screen.queryByText('Access fallback')).not.toBeInTheDocument();
  });

  it('fails closed when an all requirement is denied', () => {
    renderBoundary({ permissions: [Permission.ProjectAccessManage] });

    expect(screen.getByText('Access fallback')).toBeInTheDocument();
    expect(screen.queryByText('Protected content')).not.toBeInTheDocument();
  });

  it('renders children when any requirement is allowed', () => {
    renderBoundary({
      permissions: [Permission.ProjectAccessTokensRevoke],
      match: 'any',
    });

    expect(screen.getByText('Protected content')).toBeInTheDocument();
  });

  it('uses an empty fallback by default', () => {
    const { container } = render(
      <AuthContext.Provider
        value={
          {
            getCurrentOrganization: () => ({ rolesList: [] }),
            getCurrentProject: () => ({ rolesList: [] }),
          } as never
        }
      >
        <Access requirements={[ConsoleAccess.projectAccessTokens.revoke]}>
          <div>Protected content</div>
        </Access>
      </AuthContext.Provider>,
    );

    expect(screen.queryByText('Protected content')).not.toBeInTheDocument();
    expect(container).toBeEmptyDOMElement();
  });

  it('unmounts protected children when access is lost', () => {
    const onUnmount = jest.fn();
    const ProtectedContent = () => {
      React.useEffect(() => () => onUnmount(), []);
      return <div>Protected content</div>;
    };
    const boundary = (permissions: PermissionKey[]) => (
      <AuthContext.Provider
        value={
          {
            getCurrentOrganization: () => ({ rolesList: [] }),
            getCurrentProject: () => ({
              rolesList: [
                {
                  permissionsList: permissions.map(key => ({ key })),
                },
              ],
            }),
          } as never
        }
      >
        <Access
          requirements={[ConsoleAccess.projectAccessTokens.readMetadata]}
          fallback={<div>Access fallback</div>}
        >
          <ProtectedContent />
        </Access>
      </AuthContext.Provider>
    );
    const { rerender } = render(boundary([Permission.ProjectAccessManage]));

    rerender(boundary([]));

    expect(onUnmount).toHaveBeenCalledTimes(1);
    expect(screen.getByText('Access fallback')).toBeInTheDocument();
  });
});
