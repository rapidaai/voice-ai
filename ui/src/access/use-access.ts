import { useContext } from 'react';

import { AuthContext } from '@/context/auth-context';

import type { AccessRequirement } from './console-access';

export type AccessDecision = 'allowed' | 'denied';
export type AccessMatch = 'all' | 'any';
export type AccessRequirements = readonly [
  AccessRequirement,
  ...AccessRequirement[],
];

export function useAccess(
  requirements: AccessRequirements,
  match: AccessMatch = 'all',
  projectId?: string,
): AccessDecision {
  const { getCurrentOrganization, getCurrentProject, getProjects } =
    useContext(AuthContext);
  const organizationRoles = getCurrentOrganization?.()?.rolesList;
  const projectRoles = projectId
    ? getProjects?.().find(project => project.id === projectId)?.rolesList
    : getCurrentProject?.()?.rolesList;
  const grantedPermissions = {
    organization: organizationRoles
      ? new Set(
          organizationRoles.flatMap(role =>
            role.permissionsList.map(permission => permission.key),
          ),
        )
      : undefined,
    project: projectRoles
      ? new Set(
          projectRoles.flatMap(role =>
            role.permissionsList.map(permission => permission.key),
          ),
        )
      : undefined,
  };
  const isRequirementAllowed = (requirement: AccessRequirement) =>
    requirement.anyOf.some(alternative => {
      const scopedPermissions = grantedPermissions[alternative.scope];
      return (
        scopedPermissions !== undefined &&
        alternative.permissions.every(permission =>
          scopedPermissions.has(permission),
        )
      );
    });
  const isAllowed =
    match === 'all'
      ? requirements.every(isRequirementAllowed)
      : requirements.some(isRequirementAllowed);

  return isAllowed ? 'allowed' : 'denied';
}
