import {
  BillingPaymentsPage,
  OrganizationUserPage,
  OrganizationProjectPage,
  OrganizationRoleCatalogPage,
  OrganizationRoleDetailPage,
  OrganizationsPage,
} from '@/app/pages/workspace';
import type { RouteObject } from 'react-router-dom';
import { ConsoleAccess } from '@/access';
import { WorkspaceAccessBoundary } from '@/app/components/access';
import { breadcrumb } from './breadcrumb-handle';
import { WorkspaceRouteLayout } from './workspace-route-layout';

export const organizationRoute: RouteObject = {
  path: '/organization',
  element: <WorkspaceRouteLayout />,
  handle: breadcrumb('Organization'),
  children: [
    {
      index: true,
      element: <OrganizationsPage />,
    },
    {
      path: 'users',
      element: (
        <WorkspaceAccessBoundary
          requirements={[ConsoleAccess.organization.members.read]}
        >
          <OrganizationUserPage />
        </WorkspaceAccessBoundary>
      ),
      handle: breadcrumb('Users'),
    },
    {
      path: 'projects',
      element: (
        <WorkspaceAccessBoundary
          requirements={[ConsoleAccess.organization.projects.read]}
        >
          <OrganizationProjectPage />
        </WorkspaceAccessBoundary>
      ),
      handle: breadcrumb('Projects'),
    },
    {
      path: 'roles',
      element: (
        <WorkspaceAccessBoundary
          requirements={[ConsoleAccess.organization.roles.read]}
        >
          <OrganizationRoleCatalogPage />
        </WorkspaceAccessBoundary>
      ),
      handle: breadcrumb('Roles & Permissions'),
    },
    {
      path: 'roles/:roleDefinitionId',
      element: (
        <WorkspaceAccessBoundary
          requirements={[ConsoleAccess.organization.roles.read]}
        >
          <OrganizationRoleDetailPage />
        </WorkspaceAccessBoundary>
      ),
      handle: breadcrumb('Role detail'),
    },
    {
      path: 'billing',
      element: (
        <WorkspaceAccessBoundary
          requirements={[ConsoleAccess.organization.billing.read]}
        >
          <BillingPaymentsPage />
        </WorkspaceAccessBoundary>
      ),
      handle: breadcrumb('Billing and Payments'),
    },
  ],
};
