import React from 'react';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import '@testing-library/jest-dom';

import { EndpointOverviewPage } from '../overview-page';
import { Permission, type PermissionKey } from '@/access';
import { AuthContext } from '@/context/auth-context';

const mockNavigate = jest.fn();
const mockListEndpointLogs = jest.fn();
const mockOnShowInstruction = jest.fn();

jest.mock('react-router-dom', () => ({
  useNavigate: () => mockNavigate,
}));

jest.mock('@/hooks/use-credential', () => ({
  useCredential: () => ['user-1', 'token-1', 'project-1'],
}));

jest.mock('@/clients/endpoint.client', () => ({
  listEndpointLogs: (params: unknown) => mockListEndpointLogs(params),
}));

jest.mock('@/stores/endpoint', () => ({
  useEndpointPageStore: () => ({
    onShowInstruction: mockOnShowInstruction,
  }),
}));

jest.mock('recharts', () => {
  const Container = ({ children }: any) => <div>{children}</div>;
  const Null = () => null;
  return {
    Area: Null,
    AreaChart: () => <div />,
    CartesianGrid: Null,
    ResponsiveContainer: Container,
    Tooltip: Null,
    XAxis: Null,
    YAxis: Null,
  };
});

const endpointLog = (props: {
  id: string;
  source: string;
  status: string;
  latency: string;
  tokens: string;
}) => ({
  getId: () => props.id,
  getSource: () => props.source,
  getStatus: () => props.status,
  getTimetaken: () => props.latency,
  getMetricsList: () => [
    {
      getName: () => 'agent_total_token',
      getValue: () => props.tokens,
    },
  ],
  getCreateddate: () => ({
    getSeconds: () => Math.floor(Date.parse('2026-09-29T10:00:00.000Z') / 1000),
    getNanos: () => 0,
  }),
});

const recentLogs = [
  endpointLog({
    id: 'log-3',
    source: 'playground',
    status: 'SUCCESS',
    latency: '140000000',
    tokens: '21',
  }),
  endpointLog({
    id: 'log-2',
    source: 'api',
    status: 'FAILED',
    latency: '210000000',
    tokens: '18',
  }),
  endpointLog({
    id: 'log-1',
    source: 'assistant',
    status: 'SUCCESS',
    latency: '95000000',
    tokens: '35',
  }),
] as any[];

const successfulLogResponse = {
  getSuccess: () => true,
  getDataList: () => recentLogs,
  getPaginated: () => ({ getTotalitem: () => 128 }),
};

const currentEndpoint = {
  getId: () => 'endpoint-1',
  getName: () => 'Customer support analysis',
  getStatus: () => 'Active',
} as any;

const currentEndpointProviderModel = {
  getId: () => 'provider-model-1',
  getModelprovidermodelname: () => 'gpt-4o-mini',
  getModelprovidername: () => 'OpenAI',
} as any;

const renderOverview = (
  permissions: PermissionKey[] = [
    Permission.ProjectResourcesUpdate,
    Permission.ProjectObservabilityRead,
    Permission.ProjectRuntimeInvoke,
  ],
) =>
  render(
    <AuthContext.Provider
      value={
        {
          getCurrentOrganization: () => ({ rolesList: [] }),
          getCurrentProject: () => ({
            rolesList: [{ permissionsList: permissions.map(key => ({ key })) }],
          }),
        } as never
      }
    >
      <EndpointOverviewPage
        currentEndpoint={currentEndpoint}
        currentEndpointProviderModel={currentEndpointProviderModel}
      />
    </AuthContext.Provider>,
  );

describe('EndpointOverviewPage', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    mockListEndpointLogs.mockImplementation(({ callback }) =>
      callback(null, successfulLogResponse),
    );
  });

  it('builds an activity dashboard from endpoint logs', async () => {
    const { container } = renderOverview();

    expect(screen.getByTestId('endpoint-page-header')).toHaveTextContent(
      'Customer support analysis',
    );
    expect(screen.getByTestId('endpoint-page-header')).toHaveAttribute(
      'data-resource-detail-header',
    );
    expect(screen.getByTestId('endpoint-page-header')).toHaveClass(
      'min-h-12',
      'bg-shell',
    );
    expect(screen.getByText('Endpoints')).toHaveAttribute(
      'href',
      '/deployment/endpoint',
    );
    expect(
      container.querySelector('[data-endpoint-overview-surface]'),
    ).toHaveClass('w-full', 'bg-surface');
    expect(
      container.querySelector('[data-endpoint-overview-surface]'),
    ).not.toHaveClass('max-w-[1200px]');
    expect(screen.getByTestId('endpoint-overview-content')).toHaveClass(
      'mx-auto',
      'w-full',
      'max-w-[1200px]',
      'p-4',
      'md:px-8',
      'md:py-8',
    );
    expect(
      await screen.findByRole('heading', { name: 'Endpoint Activity' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Endpoint activity')).not.toBeInTheDocument();
    for (const heading of ['Requests', 'Request details', 'Request latency']) {
      const card = screen.getByRole('heading', { name: heading }).parentElement
        ?.parentElement;
      expect(card).toHaveClass(
        'overflow-hidden',
        'app-page-card',
        'border',
        'border-border-subtle',
        'bg-layer',
      );
      expect(card).not.toHaveClass('!rounded-none', '!bg-surface');
    }
    expect(screen.getByRole('article', { name: 'Requests' })).toHaveTextContent(
      'Selected date range',
    );
    expect(
      screen.getByRole('article', { name: 'Reliability' }),
    ).toHaveTextContent('Latest 3 requests');
    expect(screen.getAllByText('128')).toHaveLength(2);
    expect(screen.getByText('67')).toBeInTheDocument();
    expect(screen.getByText('140')).toBeInTheDocument();
    expect(screen.getByText('74')).toBeInTheDocument();
    expect(screen.getByText('Request details')).toBeInTheDocument();
    expect(screen.getByText('148')).toBeInTheDocument();
    expect(screen.getByText('Last 30 days')).toBeInTheDocument();
    expect(screen.getByText('Off')).toBeInTheDocument();
    expect(
      screen.getByRole('img', {
        name: 'Latency for 3 recent endpoint requests',
      }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('table', { name: 'Recent endpoint requests' }),
    ).not.toBeInTheDocument();
    expect(mockListEndpointLogs).toHaveBeenCalledWith(
      expect.objectContaining({
        endpointId: 'endpoint-1',
        page: 1,
        pageSize: 20,
        criteria: expect.arrayContaining([
          expect.objectContaining({ key: 'created_date', logic: '<=' }),
          expect.objectContaining({ key: 'created_date', logic: '>=' }),
        ]),
        auth: {
          userId: 'user-1',
          token: 'token-1',
          projectId: 'project-1',
        },
      }),
    );
  });

  it('keeps the failure visible and retries the log request', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    mockListEndpointLogs
      .mockImplementationOnce(({ callback }) =>
        callback(new Error('Log service unavailable'), null),
      )
      .mockImplementationOnce(({ callback }) =>
        callback(null, successfulLogResponse),
      );

    renderOverview();

    expect(
      await screen.findByText('Endpoint activity is unavailable'),
    ).toBeInTheDocument();
    for (const name of ['Requests', 'Reliability', 'Latency', 'Usage']) {
      expect(screen.getByRole('article', { name })).toHaveTextContent('--');
    }
    await user.click(screen.getByRole('button', { name: 'Retry' }));

    await waitFor(() => expect(mockListEndpointLogs).toHaveBeenCalledTimes(2));
    expect(await screen.findAllByText('128')).toHaveLength(2);
  });

  it('shows zero when recent requests report no token usage', async () => {
    mockListEndpointLogs.mockImplementation(({ callback }) =>
      callback(null, {
        getSuccess: () => true,
        getDataList: () => [
          endpointLog({
            id: 'log-1',
            source: 'api',
            status: 'SUCCESS',
            latency: '95000000',
            tokens: '0',
          }),
        ],
        getPaginated: () => ({ getTotalitem: () => 1 }),
      }),
    );

    renderOverview();

    const usageTile = (await screen.findByRole('heading', { name: 'Usage' }))
      .parentElement?.parentElement;
    expect(usageTile).not.toBeNull();
    expect(within(usageTile!).getByText('0')).toBeInTheDocument();
  });

  it('opens integration instructions and the create version flow from adjacent header actions', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    renderOverview();

    const toolbar = screen.getByLabelText('Endpoint overview header actions');
    const actions = within(toolbar).getAllByRole('button');
    expect(actions).toHaveLength(2);
    expect(actions[0]).toHaveAccessibleName('View integration');
    expect(actions[0]).toHaveClass('cds--header__action');
    expect(actions[0]).not.toHaveTextContent('View integration');
    expect(actions[0].querySelector('svg')).toHaveAttribute('width', '20');
    expect(actions[0].querySelector('svg')).toHaveAttribute('height', '20');
    expect(actions[1]).toHaveAccessibleName('Create new version');
    expect(actions[1]).toHaveClass('cds--btn--primary');

    await user.click(actions[0]);
    expect(mockOnShowInstruction).toHaveBeenCalledTimes(1);

    await user.click(actions[1]);
    expect(mockNavigate).toHaveBeenCalledWith(
      '/deployment/endpoint/endpoint-1/create-endpoint-version',
    );
  });

  it('opens endpoint logs and the playground from activity actions', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    const firstRender = renderOverview();

    await user.click(
      await screen.findByRole('button', { name: 'View all logs' }),
    );
    expect(mockNavigate).toHaveBeenCalledWith(
      '/deployment/endpoint/endpoint-1/logs',
    );

    firstRender.unmount();
    mockListEndpointLogs.mockImplementation(({ callback }) =>
      callback(null, {
        getSuccess: () => true,
        getDataList: () => [],
        getPaginated: () => ({ getTotalitem: () => 0 }),
      }),
    );
    renderOverview();
    await user.click(
      await screen.findByRole('button', { name: 'Open playground' }),
    );
    expect(mockNavigate).toHaveBeenCalledWith(
      '/deployment/endpoint/endpoint-1/playground',
    );
  });

  it('keeps read-only overview actions and data behind their permissions', () => {
    renderOverview([Permission.ProjectResourcesRead]);

    expect(
      screen.getByRole('button', { name: 'View integration' }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Create new version' }),
    ).not.toBeInTheDocument();
    expect(mockListEndpointLogs).not.toHaveBeenCalled();
  });
});
