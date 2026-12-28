import '@/test-utils/carbon-layout';
import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { OrganizationAuditLog } from './organization-audit-log';
import { AuthContext } from '@/context/auth-context';
import { listWorkspaceOrganizationAuditEvents } from '@/clients';

jest.mock('@/clients', () => ({
  listWorkspaceOrganizationAuditEvents: jest.fn(),
}));
const context = {
  authentication: { user: { id: '11' } },
  token: { token: 'token' },
  getCurrentOrganization: () => ({ id: '1' }),
};
const event = {
  id: '100',
  createddate: { seconds: 1797638400, nanos: 0 },
  actortype: 'user',
  actorid: '11',
  actorname: '',
  actoremail: '',
  action: 'organization.updated',
  category: 'ORGANIZATION',
  outcome: 'SUCCEEDED',
  summary: 'Organization profile updated.',
};

beforeEach(() => {
  jest.clearAllMocks();
});

describe('Organization audit log', () => {
  it('uses server pagination and summaries without reconstructing redacted identities', async () => {
    (listWorkspaceOrganizationAuditEvents as jest.Mock).mockImplementation(
      ({ page }) =>
        Promise.resolve({
          getSuccess: () => true,
          getDataList: () => [
            {
              toObject: () =>
                page === 1
                  ? event
                  : {
                      ...event,
                      id: '99',
                      action: 'project.created',
                      summary: 'Project created.',
                      actorname: 'Visible actor',
                      actoremail: 'visible@example.com',
                    },
            },
          ],
          getPaginated: () => ({ getTotalitem: () => 11 }),
        }),
    );
    const user = userEvent.setup();
    render(
      <AuthContext.Provider value={context as never}>
        <OrganizationAuditLog organizationId="2" />
      </AuthContext.Provider>,
    );
    expect(await screen.findByText('organization.updated')).toBeInTheDocument();
    expect(screen.getByText('Member')).toBeInTheDocument();
    await user.click(
      screen.getByRole('button', {
        name: 'Expand organization.updated details',
      }),
    );
    const details = screen.getByRole('region', {
      name: 'organization.updated details',
    });
    expect(details).toHaveTextContent('Organization profile updated.');
    expect(details).toHaveTextContent('ORGANIZATION');
    expect(details).not.toHaveTextContent('Email');
    expect(details).not.toHaveTextContent('Resource');
    await user.click(screen.getByRole('button', { name: 'Next page' }));
    expect(await screen.findByText('project.created')).toBeInTheDocument();
    expect(
      screen.queryByRole('region', { name: 'organization.updated details' }),
    ).not.toBeInTheDocument();
    expect(listWorkspaceOrganizationAuditEvents).toHaveBeenLastCalledWith({
      page: 2,
      pageSize: 10,
      auth: { organizationId: '2', token: 'token', userId: '11' },
    });
    await user.click(
      screen.getByRole('button', { name: 'Expand project.created details' }),
    );
    expect(screen.getByText('visible@example.com')).toBeInTheDocument();
    await user.selectOptions(
      screen.getByRole('combobox', { name: 'Items per page:' }),
      '5',
    );
    await waitFor(() =>
      expect(listWorkspaceOrganizationAuditEvents).toHaveBeenLastCalledWith(
        expect.objectContaining({ page: 1, pageSize: 5 }),
      ),
    );
    expect(
      screen.queryByRole('region', { name: 'project.created details' }),
    ).not.toBeInTheDocument();
  });

  it('shows a failed read and allows retry without presenting invented events', async () => {
    (listWorkspaceOrganizationAuditEvents as jest.Mock)
      .mockRejectedValueOnce(new Error('unavailable'))
      .mockResolvedValue({
        getSuccess: () => true,
        getDataList: () => [],
        getPaginated: () => ({ getTotalitem: () => 0 }),
      });
    const user = userEvent.setup();
    render(
      <AuthContext.Provider value={context as never}>
        <OrganizationAuditLog organizationId="1" />
      </AuthContext.Provider>,
    );
    expect(
      await screen.findByText('Unable to load audit events. Try again.'),
    ).toBeInTheDocument();
    expect(
      screen.queryByText('No audit events in the last year.'),
    ).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Retry' }));
    expect(
      await screen.findByText('No audit events in the last year.'),
    ).toBeInTheDocument();
  });

  it('ignores late events after target and credential changes', async () => {
    let resolveFirst: (value: unknown) => void = () => undefined;
    (listWorkspaceOrganizationAuditEvents as jest.Mock)
      .mockImplementationOnce(
        () =>
          new Promise(resolve => {
            resolveFirst = resolve;
          }),
      )
      .mockResolvedValue({
        getSuccess: () => true,
        getDataList: () => [
          {
            toObject: () => ({
              ...event,
              id: '200',
              action: 'billing.updated',
              summary: 'Billing updated.',
            }),
          },
        ],
        getPaginated: () => ({ getTotalitem: () => 1 }),
      });
    const view = render(
      <AuthContext.Provider value={context as never}>
        <OrganizationAuditLog organizationId="1" />
      </AuthContext.Provider>,
    );
    view.rerender(
      <AuthContext.Provider
        value={{ ...context, token: { token: 'new-token' } } as never}
      >
        <OrganizationAuditLog organizationId="2" />
      </AuthContext.Provider>,
    );
    expect(await screen.findByText('billing.updated')).toBeInTheDocument();
    await act(async () => {
      resolveFirst({
        getSuccess: () => true,
        getDataList: () => [{ toObject: () => event }],
        getPaginated: () => ({ getTotalitem: () => 1 }),
      });
    });
    expect(screen.queryByText('organization.updated')).not.toBeInTheDocument();
    expect(screen.getByText('billing.updated')).toBeInTheDocument();
    expect(listWorkspaceOrganizationAuditEvents).toHaveBeenLastCalledWith(
      expect.objectContaining({
        auth: { organizationId: '2', token: 'new-token', userId: '11' },
      }),
    );
  });
});
