import {
  Dashboard,
  Chat,
  Settings,
  Deploy,
  ToolKit,
  Webhook,
  Activity,
  Debug,
  Phone,
  ChartLine,
  DigitalIdentity,
  ObjectStorage,
  SourceControl,
  CarbonIconType,
} from '@carbon/icons-react';
import { Assistant } from '@rapidaai/react';
import { ConsoleAccess, type AccessRequirements } from '@/access';

// ─── Types ───────────────────────────────────────────────────────────────────

export interface AssistantNavChild {
  key: string;
  label: string;
  path: string;
  action?: string;
  requirements?: AccessRequirements;
}

export interface AssistantNavItem {
  key: string;
  label: string;
  icon: CarbonIconType;
  path: string;
  exact?: boolean;
  action?: string;
  visible?: (assistant: Assistant) => boolean;
  requirements?: AccessRequirements;
  /** Sub-items — renders as SideNavMenu with children */
  children?: AssistantNavChild[];
}

export interface AssistantNavSection {
  label: string;
  items: AssistantNavItem[];
}

const hasModelProvider = (assistant: Assistant): boolean =>
  assistant.hasAssistantprovidermodel();

// ─── Config ──────────────────────────────────────────────────────────────────

export const assistantNavSections: AssistantNavSection[] = [
  {
    label: '',
    items: [
      {
        key: 'overview',
        label: 'Overview',
        icon: Dashboard,
        path: 'overview',
        exact: true,
        requirements: [ConsoleAccess.project.resources.read],
      },
      {
        key: 'sessions',
        label: 'Sessions',
        icon: Chat,
        path: 'sessions',
        requirements: [ConsoleAccess.project.conversations.read],
      },
      {
        key: 'versions',
        label: 'Versions',
        icon: SourceControl,
        path: 'version-history',
        requirements: [ConsoleAccess.project.resources.read],
        children: [
          {
            key: 'versions-list',
            label: 'View all',
            path: 'version-history',
            requirements: [ConsoleAccess.project.resources.read],
          },
          {
            key: 'versions-create',
            label: 'Add new version',
            path: 'create-new-version',
            requirements: [ConsoleAccess.project.resources.create],
          },
          {
            key: 'versions-agentkit',
            label: 'Add AgentKit',
            path: 'create-agentkit-version',
            requirements: [ConsoleAccess.project.resources.create],
          },
          {
            key: 'versions-agentflow',
            label: 'Add Agentflow',
            path: 'create-agentflow-version',
            requirements: [ConsoleAccess.project.resources.create],
          },
        ],
      },
    ],
  },
  {
    label: 'Settings',
    items: [
      {
        key: 'general',
        label: 'General',
        icon: Settings,
        path: 'edit-assistant',
        requirements: [ConsoleAccess.project.resources.read],
      },
      {
        key: 'authentication',
        label: 'Authentication',
        icon: DigitalIdentity,
        path: 'configure-authentication',
        requirements: [ConsoleAccess.project.resources.read],
        children: [
          {
            key: 'authentication-list',
            label: 'View all',
            path: 'configure-authentication',
            requirements: [ConsoleAccess.project.resources.read],
          },
          {
            key: 'authentication-create',
            label: 'Add authentication',
            path: 'configure-authentication/create',
            requirements: [ConsoleAccess.project.resources.create],
          },
        ],
      },
      {
        key: 'deployment',
        label: 'Deployment',
        icon: Deploy,
        path: 'deployment',
        requirements: [ConsoleAccess.project.deployments.read],
        children: [
          {
            key: 'deployment-list',
            label: 'View all',
            path: 'deployment',
            requirements: [ConsoleAccess.project.deployments.read],
          },
          {
            key: 'deployment-debugger',
            label: 'Add Debugger',
            path: 'deployment/debugger',
            requirements: [
              ConsoleAccess.project.deployments.read,
              ConsoleAccess.project.deployments.manage,
            ],
          },
          {
            key: 'deployment-web',
            label: 'Add Web Widget',
            path: 'deployment/web',
            requirements: [
              ConsoleAccess.project.deployments.read,
              ConsoleAccess.project.deployments.manage,
            ],
          },
          {
            key: 'deployment-api',
            label: 'Add SDK / API',
            path: 'deployment/api',
            requirements: [
              ConsoleAccess.project.deployments.read,
              ConsoleAccess.project.deployments.manage,
            ],
          },
          {
            key: 'deployment-call',
            label: 'Add Phone Call',
            path: 'deployment/call',
            requirements: [
              ConsoleAccess.project.deployments.read,
              ConsoleAccess.project.deployments.manage,
            ],
          },
        ],
      },
      {
        key: 'tools',
        label: 'Tools & MCP',
        icon: ToolKit,
        path: 'configure-tool',
        visible: hasModelProvider,
        requirements: [ConsoleAccess.project.resources.read],
        children: [
          {
            key: 'tools-list',
            label: 'View all',
            path: 'configure-tool',
            requirements: [ConsoleAccess.project.resources.read],
          },
          {
            key: 'tools-create',
            label: 'Add tool',
            path: 'configure-tool/create',
            requirements: [ConsoleAccess.project.resources.create],
          },
        ],
      },
      {
        key: 'webhooks',
        label: 'Webhooks',
        icon: Webhook,
        path: 'configure-webhook',
        requirements: [ConsoleAccess.project.resources.read],
        children: [
          {
            key: 'webhooks-list',
            label: 'View all',
            path: 'configure-webhook',
            requirements: [ConsoleAccess.project.resources.read],
          },
          {
            key: 'webhooks-create',
            label: 'Add webhook',
            path: 'configure-webhook/create',
            requirements: [ConsoleAccess.project.resources.create],
          },
        ],
      },
      {
        key: 'telemetry',
        label: 'Telemetry',
        icon: Activity,
        path: 'configure-telemetry',
        requirements: [ConsoleAccess.project.resources.read],
        children: [
          {
            key: 'telemetry-list',
            label: 'View all',
            path: 'configure-telemetry',
            requirements: [ConsoleAccess.project.resources.read],
          },
          {
            key: 'telemetry-create',
            label: 'Add provider',
            path: 'configure-telemetry/create',
            requirements: [ConsoleAccess.project.resources.create],
          },
        ],
      },
      {
        key: 'storage',
        label: 'Storage',
        icon: ObjectStorage,
        path: 'configure-storage',
        requirements: [ConsoleAccess.project.resources.read],
        children: [
          {
            key: 'storage-list',
            label: 'View all',
            path: 'configure-storage',
            requirements: [ConsoleAccess.project.resources.read],
          },
          {
            key: 'storage-create',
            label: 'Add storage',
            path: 'configure-storage/create',
            requirements: [ConsoleAccess.project.resources.create],
          },
        ],
      },
      {
        key: 'analysis',
        label: 'Analysis',
        icon: ChartLine,
        path: 'configure-analysis',
        requirements: [ConsoleAccess.project.resources.read],
        children: [
          {
            key: 'analysis-list',
            label: 'View all',
            path: 'configure-analysis',
            requirements: [ConsoleAccess.project.resources.read],
          },
          {
            key: 'analysis-create',
            label: 'Add analysis',
            path: 'configure-analysis/create',
            requirements: [ConsoleAccess.project.resources.create],
          },
        ],
      },
    ],
  },
  {
    label: 'Playground',
    items: [
      {
        key: 'debugging',
        label: 'Chat',
        icon: Debug,
        path: 'playground/chat',
        requirements: [ConsoleAccess.project.runtime.invoke],
      },
      {
        key: 'phone-preview',
        label: 'Phone call',
        icon: Phone,
        path: 'playground/phone',
        requirements: [ConsoleAccess.project.runtime.invoke],
        visible: (assistant: any) => !!assistant?.getPhonedeployment?.(),
      },
    ],
  },
];
