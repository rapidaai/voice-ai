import React from 'react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import '@testing-library/jest-dom';

import { SingleEndpoint } from '@/app/pages/endpoint/listing/single-endpoint';
import { useEndpointPageStore } from '@/stores/endpoint/endpoint.store';
import { Permission, type PermissionKey } from '@/access';
import { AuthContext } from '@/context/auth-context';

const mockNavigate = jest.fn();
const mockWriteText = jest.fn();

jest.mock('react-router-dom', () => ({
  ...jest.requireActual('react-router-dom'),
  useNavigate: () => mockNavigate,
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

jest.mock('@/app/components/ui/feedback/record-status-indicator', () => ({
  RecordStatusIndicator: ({ state }: any) => <span>Status: {state}</span>,
}));

jest.mock('@/app/components/domain/provider-tag', () => ({
  ProviderTag: ({ provider }: any) => <span>Provider: {provider}</span>,
}));

jest.mock('@/app/components/domain/indicators/version', () => ({
  VersionIndicator: ({ id }: any) => <span>Version: vrsn_{id}</span>,
}));

jest.mock('@/app/components/ui/primitives/buttons/copy-button', () => ({
  CopyButton: ({ children }: any) => <button>Copy {children}</button>,
}));

jest.mock('@/app/components/ui/primitives/button', () => ({
  IconOnlyButton: ({ iconDescription, onClick }: any) => (
    <button aria-label={iconDescription} onClick={onClick}>
      {iconDescription}
    </button>
  ),
}));

const defaultColumns = useEndpointPageStore.getState().columns;

const makeTimestamp = (date: Date) => ({
  toDate: () => date,
  getSeconds: () => Math.floor(date.getTime() / 1000),
  getNanos: () => 0,
});

const makeEndpoint = ({
  errorCount = '0',
  totalCount = '100',
}: {
  errorCount?: string;
  totalCount?: string;
} = {}) =>
  ({
    getId: () => 'endpoint-1',
    getName: () => 'Production completion',
    getStatus: () => 'ACTIVE',
    getEndpointtag: () => ({
      getTagList: () => ['production', 'finance', 'chat', 'premium'],
    }),
    getEndpointprovidermodel: () => ({
      getId: () => 'model-1',
      getStatus: () => 'DEPLOYED',
      getModelprovidername: () => 'openai',
      getCreatedactor: () => ({
        getType: () => 'user',
        getId: () => '42',
        getDisplayname: () => 'Prashant',
      }),
    }),
    getEndpointanalytics: () => ({
      getCount: () => totalCount,
      getTotaltoken: () => '123456',
      getErrorcount: () => errorCount,
      getTotalinputcost: () => 1.25,
      getTotaloutputcost: () => 2.75,
      getP50latency: () => 120_000_000,
      getP99latency: () => 990_000_000,
      getLastactivity: () => makeTimestamp(new Date()),
    }),
  }) as any;

const endpointRow = (
  endpoint = makeEndpoint(),
  permissions: PermissionKey[] = [Permission.ProjectResourcesUpdate],
) => (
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
        <SingleEndpoint endpoint={endpoint} />
      </tbody>
    </table>
  </AuthContext.Provider>
);

const renderEndpointRow = (
  endpoint = makeEndpoint(),
  permissions?: PermissionKey[],
) => render(endpointRow(endpoint, permissions));

describe('endpoint listing table UX', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    Object.assign(navigator, {
      clipboard: {
        writeText: mockWriteText,
      },
    });
    useEndpointPageStore.setState({
      columns: defaultColumns,
    } as any);
  });

  it('defaults to platform resource-console columns', () => {
    expect(
      useEndpointPageStore
        .getState()
        .columns.filter(column => column.visible)
        .map(column => column.name),
    ).toEqual([
      'Endpoint',
      'Endpoint ID',
      'Status',
      'Provider',
      'Version',
      'Tags',
      'Runs (7D)',
      'Error rate (7D)',
      'P50 latency',
      'P99 latency',
      'Cost',
      'Last activity',
      'Owner',
      'Actions',
    ]);
  });

  it('renders restrained Carbon-style cells without grouping metrics into custom blocks', () => {
    renderEndpointRow();

    expect(
      screen.getByRole('link', { name: /Production completion/i }),
    ).toHaveAttribute('href', '/deployment/endpoint/endpoint-1');
    expect(screen.getByText('endpoint-1')).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Copy endpoint-1' }),
    ).toBeInTheDocument();
    expect(screen.getByText('production')).toBeInTheDocument();
    expect(screen.getByText('finance')).toBeInTheDocument();
    expect(screen.queryByText('chat')).not.toBeInTheDocument();
    expect(screen.getByText('+2')).toBeInTheDocument();
    expect(screen.getByText('Status: ACTIVE')).toBeInTheDocument();
    expect(screen.getByText('Provider: openai')).toBeInTheDocument();
    expect(screen.getByText('Version: vrsn_model-1')).toBeInTheDocument();
    expect(screen.getByText('100')).toBeInTheDocument();
    expect(screen.queryByText('runs')).not.toBeInTheDocument();
    expect(screen.queryByText('123,456 tokens')).not.toBeInTheDocument();
    expect(screen.getByText('0%')).toHaveClass('text-support-success');
    expect(screen.queryByText('P50')).not.toBeInTheDocument();
    expect(screen.getByText('120ms')).toBeInTheDocument();
    expect(screen.queryByText('P99')).not.toBeInTheDocument();
    expect(screen.getByText('990ms')).toBeInTheDocument();
    expect(screen.getByText('$4.0000')).toBeInTheDocument();
    expect(screen.getByText('Prashant')).toBeInTheDocument();
  });

  it('uses severity-aware reliability styling instead of making healthy endpoints red', () => {
    const { rerender } = renderEndpointRow(makeEndpoint({ errorCount: '0' }));

    expect(screen.getByText('0%')).toHaveClass('text-support-success');
    expect(screen.getByText('0%')).not.toHaveClass('text-support-error');

    rerender(
      endpointRow(makeEndpoint({ errorCount: '12', totalCount: '100' })),
    );

    expect(screen.getByText('12%')).toHaveClass('text-support-error');
  });

  it('uses flat icon actions like the activity tables', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    renderEndpointRow();

    await user.click(screen.getByRole('button', { name: 'View detail' }));
    expect(mockNavigate).toHaveBeenCalledWith(
      '/deployment/endpoint/endpoint-1',
    );

    await user.click(
      screen.getByRole('button', { name: 'Create new version' }),
    );
    expect(mockNavigate).toHaveBeenCalledWith(
      '/deployment/endpoint/endpoint-1/create-endpoint-version',
    );

    expect(
      screen.queryByLabelText('Actions for Production completion'),
    ).not.toBeInTheDocument();
    expect(screen.queryByText('View traces')).not.toBeInTheDocument();
    expect(screen.queryByText('Manage versions')).not.toBeInTheDocument();
  });

  it('hides version creation for a read-only project member', () => {
    renderEndpointRow(makeEndpoint(), [Permission.ProjectResourcesRead]);

    expect(
      screen.getByRole('button', { name: 'View detail' }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Create new version' }),
    ).not.toBeInTheDocument();
  });
});
