import React from 'react';
import { renderHook } from '@testing-library/react';

import { AuthContext } from '@/context/auth-context';
import {
  ConsoleAccess,
  Permission,
  type PermissionKey,
  useAccess,
} from '@/access';

type AuthValue = React.ContextType<typeof AuthContext>;

function authWrapper(value: AuthValue) {
  return function AccessTestProvider({
    children,
  }: {
    children: React.ReactNode;
  }) {
    return (
      <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
    );
  };
}

function permissionWrapper({
  organization = [],
  project = [],
}: {
  organization?: PermissionKey[];
  project?: PermissionKey[];
}) {
  return authWrapper({
    getCurrentOrganization: () =>
      ({
        rolesList: [
          {
            permissionsList: organization.map(key => ({ key })),
          },
        ],
      }) as never,
    getCurrentProject: () =>
      ({
        rolesList: [
          {
            permissionsList: project.map(key => ({ key })),
          },
        ],
      }) as never,
  });
}

describe('useAccess', () => {
  it('publishes every distinct permission from the access catalog', () => {
    const permissions = Object.values(Permission);

    expect(permissions).toHaveLength(64);
    expect(new Set(permissions).size).toBe(64);
  });

  it('allows an organization requirement when every permission is granted', () => {
    const wrapper = authWrapper({
      getCurrentOrganization: () =>
        ({
          rolesList: [
            {
              permissionsList: [
                { key: Permission.OrganizationMembersInvite },
                { key: Permission.OrganizationAccessManage },
              ],
            },
          ],
        }) as never,
      getCurrentProject: () => ({ rolesList: [] }) as never,
    });

    const { result } = renderHook(
      () => useAccess([ConsoleAccess.organization.members.invite]),
      { wrapper },
    );

    expect(result.current).toBe('allowed');
  });

  it('denies an all-of requirement when one permission is missing', () => {
    const wrapper = authWrapper({
      getCurrentOrganization: () =>
        ({
          rolesList: [
            {
              permissionsList: [{ key: Permission.OrganizationMembersInvite }],
            },
          ],
        }) as never,
      getCurrentProject: () => ({ rolesList: [] }) as never,
    });

    const { result } = renderHook(
      () => useAccess([ConsoleAccess.organization.members.invite]),
      { wrapper },
    );

    expect(result.current).toBe('denied');
  });

  it('evaluates project access against the current project permissions', () => {
    const wrapper = authWrapper({
      getCurrentOrganization: () => ({ rolesList: [] }) as never,
      getCurrentProject: () =>
        ({
          rolesList: [
            {
              permissionsList: [{ key: Permission.ProjectResourcesUpdate }],
            },
          ],
        }) as never,
    });

    const { result } = renderHook(
      () => useAccess([ConsoleAccess.project.resources.update]),
      { wrapper },
    );

    expect(result.current).toBe('allowed');
  });

  it('evaluates project access against an explicitly targeted project', () => {
    const wrapper = authWrapper({
      getCurrentOrganization: () => ({ rolesList: [] }) as never,
      getCurrentProject: () =>
        ({
          id: 'project-1',
          rolesList: [{ permissionsList: [] }],
        }) as never,
      getProjects: () =>
        [
          {
            id: 'project-1',
            rolesList: [{ permissionsList: [] }],
          },
          {
            id: 'project-2',
            rolesList: [
              {
                permissionsList: [{ key: Permission.ProjectResourcesUpdate }],
              },
            ],
          },
        ] as never,
    });

    const { result } = renderHook(
      () =>
        useAccess([ConsoleAccess.project.resources.update], 'all', 'project-2'),
      { wrapper },
    );

    expect(result.current).toBe('allowed');
  });

  it('allows an any-of requirement through either scope', () => {
    const wrapper = authWrapper({
      getCurrentOrganization: () =>
        ({
          rolesList: [
            {
              permissionsList: [
                { key: Permission.OrganizationProjectAccessTokensRevoke },
              ],
            },
          ],
        }) as never,
      getCurrentProject: () => ({ rolesList: [] }) as never,
    });

    const { result } = renderHook(
      () => useAccess([ConsoleAccess.projectAccessTokens.revoke]),
      { wrapper },
    );

    expect(result.current).toBe('allowed');
  });

  it('allows an any-of requirement through its project alternative', () => {
    const wrapper = authWrapper({
      getCurrentOrganization: () => ({ rolesList: [] }) as never,
      getCurrentProject: () =>
        ({
          rolesList: [
            {
              permissionsList: [{ key: Permission.ProjectAccessTokensRevoke }],
            },
          ],
        }) as never,
    });

    const { result } = renderHook(
      () => useAccess([ConsoleAccess.projectAccessTokens.revoke]),
      { wrapper },
    );

    expect(result.current).toBe('allowed');
  });

  it('uses organization access management for project credential creation', () => {
    const wrapper = permissionWrapper({
      organization: [Permission.OrganizationAccessManage],
    });

    const { result } = renderHook(
      () => useAccess([ConsoleAccess.projectAccessTokens.create]),
      { wrapper },
    );

    expect(result.current).toBe('allowed');
  });

  it('uses project access management for project credential listing', () => {
    const wrapper = permissionWrapper({
      project: [Permission.ProjectAccessManage],
    });

    const { result } = renderHook(
      () => useAccess([ConsoleAccess.projectAccessTokens.readMetadata]),
      { wrapper },
    );

    expect(result.current).toBe('allowed');
  });

  it('does not substitute an unused token permission for the credential route policy', () => {
    const wrapper = permissionWrapper({
      project: [Permission.ProjectAccessTokensCreate],
    });

    const { result } = renderHook(
      () => useAccess([ConsoleAccess.projectAccessTokens.create]),
      { wrapper },
    );

    expect(result.current).toBe('denied');
  });

  it('does not use token metadata permission for project credential listing', () => {
    const wrapper = permissionWrapper({
      organization: [Permission.OrganizationProjectAccessTokensReadMetadata],
    });

    const { result } = renderHook(
      () => useAccess([ConsoleAccess.projectAccessTokens.readMetadata]),
      { wrapper },
    );

    expect(result.current).toBe('denied');
  });

  it('fails closed when permissions for a required scope are unavailable', () => {
    const wrapper = authWrapper({
      getCurrentOrganization: () => ({}) as never,
      getCurrentProject: () => ({ rolesList: [] }) as never,
    });

    const { result } = renderHook(
      () => useAccess([ConsoleAccess.organization.roles.read]),
      { wrapper },
    );

    expect(result.current).toBe('denied');
  });

  it('denies access when the required scope is ready without the permission', () => {
    const wrapper = authWrapper({
      getCurrentOrganization: () => ({ rolesList: [] }) as never,
      getCurrentProject: () => ({ rolesList: [] }) as never,
    });

    const { result } = renderHook(
      () => useAccess([ConsoleAccess.organization.roles.create]),
      { wrapper },
    );

    expect(result.current).toBe('denied');
  });

  it('fails closed when a ready projection omits its required scope', () => {
    const wrapper = authWrapper({
      getCurrentOrganization: () => ({}) as never,
      getCurrentProject: () => ({ rolesList: [] }) as never,
    });

    const { result } = renderHook(
      () => useAccess([ConsoleAccess.organization.roles.read]),
      { wrapper },
    );

    expect(result.current).toBe('denied');
  });
});
