import React from 'react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import '@testing-library/jest-dom';

import SingleAssistant from '@/app/pages/assistant/listing/single-assistant';
import { Permission, type PermissionKey } from '@/access';
import { AuthContext } from '@/context/auth-context';

const mockGoToAssistant = jest.fn();
const mockGoToManageAssistant = jest.fn();
const mockGoToCreateAssistantVersion = jest.fn();

jest.mock('@/hooks/use-global-navigator', () => ({
  useGlobalNavigation: () => ({
    goToAssistant: mockGoToAssistant,
    goToManageAssistant: mockGoToManageAssistant,
    goToCreateAssistantVersion: mockGoToCreateAssistantVersion,
  }),
}));

jest.mock('@carbon/react', () => ({
  Link: ({ children, href, className, ...props }: any) => (
    <a href={href} className={className} {...props}>
      {children}
    </a>
  ),
  TableRow: ({ children }: any) => <tr>{children}</tr>,
  TableCell: ({ children, className }: any) => (
    <td className={className}>{children}</td>
  ),
  Tag: ({ children, type, size }: any) => (
    <span data-size={size} data-type={type}>
      {children}
    </span>
  ),
}));

jest.mock('@/app/components/domain/indicators/source', () => ({
  __esModule: true,
  default: ({ source }: any) => <span>Deployment: {source}</span>,
}));

jest.mock('@/app/components/ui/feedback/record-status-indicator', () => ({
  RecordStatusIndicator: ({ state }: any) => <span>Status: {state}</span>,
}));

jest.mock('@/app/components/ui/primitives/buttons/copy-button', () => ({
  CopyButton: ({ children }: any) => <button>Copy {children}</button>,
}));

jest.mock('@/app/components/domain/indicators/version', () => ({
  VersionIndicator: ({ id }: any) => (
    <span>
      Version: vrsn_{id}
      <button>Copy version</button>
    </span>
  ),
}));

jest.mock('@/app/components/ui/primitives/button', () => ({
  IconOnlyButton: ({ iconDescription, onClick }: any) => (
    <button aria-label={iconDescription} onClick={onClick}>
      {iconDescription}
    </button>
  ),
}));

jest.mock('@/utils/date', () => ({
  toHumanReadableDateTime: (timestamp: any) => `date:${timestamp.getSeconds()}`,
}));

const makeTimestamp = (seconds: number) => ({
  getSeconds: () => seconds,
  getNanos: () => 0,
});

const makeAssistant = (overrides: Record<string, any> = {}) =>
  ({
    getId: () => 'assistant-1',
    getName: () => 'Support assistant',
    getStatus: () => 'ACTIVE',
    getAssistantprovider: () => 'agent_flow',
    getAssistantproviderid: () => 'provider-version-1',
    getAssistantprovidermodel: () => null,
    getAssistantprovideragentkit: () => null,
    getAssistantproviderwebsocket: () => null,
    getAssistantprovideragentflow: () => null,
    getAssistanttag: () => ({
      getTagList: () => ['support', 'production', 'billing'],
    }),
    getApideployment: () => ({}),
    getDebuggerdeployment: () => ({}),
    getWebplugindeployment: () => null,
    getPhonedeployment: () => null,
    getUpdateddate: () => makeTimestamp(400),
    getCreatedactor: () => ({
      getType: () => 'user',
      getId: () => '42',
      getDisplayname: () => 'Prashant',
    }),
    ...overrides,
  }) as any;

const renderAssistantRow = (
  assistant = makeAssistant(),
  permissions: PermissionKey[] = [
    Permission.ProjectResourcesRead,
    Permission.ProjectResourcesCreate,
    Permission.ProjectDeploymentsRead,
    Permission.ProjectDeploymentsManage,
  ],
) =>
  render(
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
      <table>
        <tbody>
          <SingleAssistant assistant={assistant} />
        </tbody>
      </table>
    </AuthContext.Provider>,
  );

describe('assistant listing table UX', () => {
  beforeEach(() => {
    jest.clearAllMocks();
  });

  it('renders assistant resource-console cells with compact Carbon metadata', () => {
    renderAssistantRow();

    expect(
      screen.getByRole('link', { name: /Support assistant/i }),
    ).toHaveAttribute('href', '/deployment/assistant/assistant-1');
    expect(screen.getByText('assistant-1')).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Copy assistant-1' }),
    ).toBeInTheDocument();
    expect(screen.getByText('agent flow')).toBeInTheDocument();
    expect(
      screen.getByText(/Version: vrsn_provider-version-1/),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Copy version' }),
    ).toBeInTheDocument();
    expect(screen.getByText('Status: ACTIVE')).toBeInTheDocument();
    expect(screen.getByText('Deployment: react-sdk')).toBeInTheDocument();
    expect(screen.getByText('Deployment: debugger')).toBeInTheDocument();
    expect(screen.getByText('support')).toBeInTheDocument();
    expect(screen.getByText('production')).toBeInTheDocument();
    expect(screen.queryByText('billing')).not.toBeInTheDocument();
    expect(screen.getByText('+1')).toBeInTheDocument();
    expect(screen.getByText('date:400')).toBeInTheDocument();
    expect(screen.queryByText('Prashant')).not.toBeInTheDocument();
    expect(screen.getAllByRole('cell')).toHaveLength(9);
  });

  it('keeps assistants without deployments actionable from the table row', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    renderAssistantRow(
      makeAssistant({
        getApideployment: () => null,
        getDebuggerdeployment: () => null,
        getWebplugindeployment: () => null,
        getPhonedeployment: () => null,
        getAssistanttag: () => null,
        getStatus: () => '',
        getAssistantprovider: () => '',
        getAssistantprovidermodel: () => ({}),
        getUpdateddate: () => undefined,
        getCreatedactor: () => undefined,
      }),
    );

    expect(screen.getByText('Not configured')).toBeInTheDocument();
    expect(screen.getByText('prompt')).toBeInTheDocument();
    expect(screen.getAllByText('-')).toHaveLength(3);

    await user.click(screen.getByRole('button', { name: 'Set up deployment' }));
    expect(mockGoToManageAssistant).toHaveBeenCalledWith('assistant-1');
  });

  it('uses flat icon actions for common assistant workflows', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    renderAssistantRow();

    await user.click(screen.getByRole('button', { name: 'View detail' }));
    expect(mockGoToAssistant).toHaveBeenCalledWith('assistant-1');

    await user.click(
      screen.getByRole('button', { name: 'Manage deployments' }),
    );
    expect(mockGoToManageAssistant).toHaveBeenCalledWith('assistant-1');

    await user.click(
      screen.getByRole('button', { name: 'Create new version' }),
    );
    expect(mockGoToCreateAssistantVersion).toHaveBeenCalledWith('assistant-1');
  });

  it('hides create and deployment setup actions from resource-read-only users', () => {
    renderAssistantRow(
      makeAssistant({
        getApideployment: () => null,
        getDebuggerdeployment: () => null,
      }),
      [Permission.ProjectResourcesRead],
    );

    expect(screen.getByRole('button', { name: 'View detail' })).toBeVisible();
    expect(
      screen.queryByRole('button', { name: 'Set up deployment' }),
    ).toBeNull();
    expect(
      screen.queryByRole('button', { name: 'Create new version' }),
    ).toBeNull();
  });

  it('hides existing deployment navigation without deployment read access', () => {
    renderAssistantRow(makeAssistant(), [Permission.ProjectResourcesRead]);

    expect(screen.getByRole('button', { name: 'View detail' })).toBeVisible();
    expect(
      screen.queryByRole('button', { name: 'Manage deployments' }),
    ).toBeNull();
  });
});
