import {
  ConversationActivityListingPage,
  KnowledgeActivityListingPage,
  LLMActivityListingPage,
  RequestActivityListingPage,
  TraceExplorerPage,
  ToolActivityListingPage,
} from '@/app/pages/activities';
import type { RouteObject } from 'react-router-dom';
import type { ReactNode } from 'react';
import { CONFIG } from '@/configs';
import { breadcrumb } from './breadcrumb-handle';
import { WorkspaceRouteLayout } from './workspace-route-layout';
import { ConsoleAccess } from '@/access';
import { WorkspaceAccessBoundary } from '@/app/components/access';

const requireObservabilityRead = (element: ReactNode) => (
  <WorkspaceAccessBoundary
    requirements={[ConsoleAccess.project.observability.read]}
  >
    {element}
  </WorkspaceAccessBoundary>
);

const requireConversationRead = (element: ReactNode) => (
  <WorkspaceAccessBoundary
    requirements={[ConsoleAccess.project.conversations.read]}
  >
    {element}
  </WorkspaceAccessBoundary>
);

export const observabilityRoute: RouteObject = {
  path: '/logs',
  element: <WorkspaceRouteLayout />,
  handle: breadcrumb('Logs'),
  children: [
    {
      index: true,
      element: requireObservabilityRead(<LLMActivityListingPage />),
    },
    {
      path: 'request',
      element: requireObservabilityRead(<RequestActivityListingPage />),
      handle: breadcrumb('Requests'),
    },
    ...(CONFIG.workspace.features?.knowledge !== false
      ? [
          {
            path: 'knowledge',
            element: requireObservabilityRead(<KnowledgeActivityListingPage />),
            handle: breadcrumb('Knowledge'),
          },
        ]
      : []),
    {
      path: 'tool',
      element: requireObservabilityRead(<ToolActivityListingPage />),
      handle: breadcrumb('Tools'),
    },
    {
      path: 'conversation',
      element: requireConversationRead(<ConversationActivityListingPage />),
      handle: breadcrumb('Conversations'),
    },
    ...(CONFIG.workspace.features?.telemetry !== false
      ? [
          {
            path: 'traces',
            element: requireObservabilityRead(<TraceExplorerPage />),
            handle: breadcrumb('Traces'),
          },
        ]
      : []),
  ],
};
