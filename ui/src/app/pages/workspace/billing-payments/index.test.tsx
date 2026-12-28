import '@/test-utils/carbon-layout';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { GetBillingOverviewResponse } from '@rapidaai/react';
import type {
  GetAllPlansResponse,
  CreateCheckoutSessionResponse,
  CreateBillingManagementSessionResponse,
} from '@rapidaai/react';
import { CarbonFeatureFlags } from '@/app/components/app-shell/carbon-feature-flags';
import { AuthContext } from '@/context/auth-context';
import { Permission } from '@/access';
import {
  createBillingCheckoutSession,
  createBillingManagementSession,
  getBillingOverview,
  listBillingPlans,
  type BillingOverview,
  type BillingPlan,
} from '@/clients/billing.client';
import { BillingPaymentsPage } from './index';
import {
  billingOverview,
  launchPlan,
  scalePlan,
} from './billing.test-fixtures';

jest.mock('@/configs', () => ({ connectionConfig: {} }));
jest.mock('@/app/components/app-shell/helmet', () => ({ Helmet: () => null }));
jest.mock('@/clients/billing.client', () => ({
  ...jest.requireActual('@/clients/billing.client'),
  getBillingOverview: jest.fn(),
  listBillingPlans: jest.fn(),
  createBillingCheckoutSession: jest.fn(),
  createBillingManagementSession: jest.fn(),
}));
jest.mock('./utilization', () => ({
  Utilization: ({ projects, period }) => (
    <section aria-label="Project Utilization">
      {projects.map(project => (
        <span key={project.id}>{project.name}</span>
      ))}
      <span>Period {period}</span>
    </section>
  ),
}));
jest.mock('@/clients/product-usage.client', () => ({
  getOrganizationUsageSummary: jest.fn().mockResolvedValue({
    getSuccess: () => true,
    toObject: () => ({
      dataList: [
        {
          projectid: '1',
          usagetype: 'llm_duration',
          total: 3000000000,
          unit: 'nanosecond',
          eventcount: 2,
        },
      ],
    }),
  }),
}));
jest.mock('./invoices', () => ({
  Invoices: () => <section aria-label="Invoices">Server invoice list</section>,
}));
const overview = jest.mocked(getBillingOverview);
const plans = jest.mocked(listBillingPlans);
const checkout = jest.mocked(createBillingCheckoutSession);
const management = jest.mocked(createBillingManagementSession);
const uuid = jest.fn();

function overviewResponse(data: BillingOverview): GetBillingOverviewResponse {
  return {
    getSuccess: () => true,
    getData: () => ({
      getSubscription: () =>
        data.subscription
          ? { getPlan: () => data.subscription?.plan }
          : undefined,
      toObject: () => data,
    }),
  } as GetBillingOverviewResponse;
}

function plansResponse(dataList: BillingPlan[]): GetAllPlansResponse {
  return {
    getSuccess: () => true,
    toObject: () => ({ dataList }),
  } as GetAllPlansResponse;
}

function checkoutResponse(url: string): CreateCheckoutSessionResponse {
  return {
    getSuccess: () => true,
    getData: () => ({ getUrl: () => url }),
  } as CreateCheckoutSessionResponse;
}

function managementResponse(
  url: string,
): CreateBillingManagementSessionResponse {
  return {
    getSuccess: () => true,
    getUrl: () => url,
  } as CreateBillingManagementSessionResponse;
}

function Context({
  children,
  organizationId = '1',
  userId = '2',
  token = 'token',
  canManage = true,
}: {
  children: React.ReactNode;
  organizationId?: string;
  userId?: string;
  token?: string;
  canManage?: boolean;
}) {
  return (
    <CarbonFeatureFlags>
      <AuthContext.Provider
        value={
          {
            authentication: { user: { id: userId } },
            token: { token },
            getCurrentOrganization: () => ({
              id: organizationId,
              name: `Organization ${organizationId}`,
              projectsList: [
                {
                  id: `${organizationId}-project`,
                  name: `Project ${organizationId}`,
                },
              ],
              rolesList: [
                {
                  permissionsList: [
                    Permission.OrganizationBillingRead,
                    ...(canManage
                      ? [Permission.OrganizationBillingManage]
                      : []),
                  ].map(key => ({ key })),
                },
              ],
            }),
          } as never
        }
      >
        {children}
      </AuthContext.Provider>
    </CarbonFeatureFlags>
  );
}

beforeAll(() => {
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    value: jest.fn().mockReturnValue({
      matches: false,
      addEventListener: jest.fn(),
      removeEventListener: jest.fn(),
    }),
  });
  Object.defineProperty(globalThis.crypto, 'randomUUID', {
    configurable: true,
    value: uuid,
  });
});
beforeEach(() => {
  jest.clearAllMocks();
  uuid.mockReturnValue('b2a57278-c748-49b2-9ce6-aa029e1a2188');
  overview.mockResolvedValue(overviewResponse(billingOverview));
  plans.mockImplementation(({ callback }) =>
    callback(null, plansResponse([launchPlan, scalePlan])),
  );
});
afterEach(() => {
  jest.restoreAllMocks();
});

describe('Billing and Payments', () => {
  it('keeps the tabs, cards and organization scope while rendering server data', async () => {
    const user = userEvent.setup();
    render(
      <Context>
        <BillingPaymentsPage />
      </Context>,
    );
    await waitFor(() =>
      expect(
        screen.getByRole('region', { name: 'Current Plan' }),
      ).toHaveTextContent('Launch'),
    );
    expect(overview).toHaveBeenCalledWith({
      organizationId: '1',
      userId: '2',
      token: 'token',
    });
    expect(
      within(screen.getByRole('tablist', { name: 'Tabs' }))
        .getAllByRole('tab')
        .map(tab => tab.textContent),
    ).toEqual(['Billing', 'Invoices', 'Packages', 'Utilization']);
    expect(
      await screen.findByRole('article', { name: 'LLM Processing' }),
    ).toHaveTextContent('3seconds');
    expect(
      screen.queryByRole('heading', { name: /Current .* Allowances/ }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole('group', { name: 'Recorded Usage' })).toHaveClass(
      'grid-cols-[repeat(auto-fill,min(100%,16rem))]',
    );
    expect(
      screen.getByRole('button', { name: 'Update Payment Method' }),
    ).toBeDisabled();
    await user.click(screen.getByRole('tab', { name: 'Invoices' }));
    expect(
      screen.getByRole('region', { name: 'Invoices' }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Packages' }));
    const scale = screen.getByRole('region', { name: 'Scale Package' });
    expect(scale).toHaveTextContent('USD 500.00');
    expect(scale.parentElement).toHaveClass(
      'grid-cols-[repeat(auto-fill,min(100%,16rem))]',
    );
    expect(
      screen.getByRole('button', { name: 'Upgrade to Scale' }),
    ).toBeDisabled();
    expect(checkout).not.toHaveBeenCalled();
    expect(management).not.toHaveBeenCalled();
    await user.click(screen.getByRole('tab', { name: 'Utilization' }));
    expect(
      screen.getByRole('region', { name: 'Project Utilization' }),
    ).toHaveTextContent('Project 1');
  });

  it('surfaces read errors and retries without inventing billing values', async () => {
    overview.mockRejectedValueOnce(new Error('unavailable'));
    const user = userEvent.setup();
    render(
      <Context>
        <BillingPaymentsPage />
      </Context>,
    );
    await screen.findByRole('heading', { name: 'Unable to Load Billing' });
    expect(
      screen.queryByRole('region', { name: 'Current Plan' }),
    ).not.toBeInTheDocument();
    expect(screen.getAllByRole('tab')).toHaveLength(4);
    expect(screen.queryByText('Unavailable')).not.toBeInTheDocument();
    expect(screen.queryByText('Billing Not Set Up')).not.toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Packages' }));
    expect(
      screen.getByRole('region', { name: 'Scale Package' }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Upgrade to Scale' }),
    ).toBeDisabled();
    await user.click(screen.getByRole('tab', { name: 'Billing' }));
    await user.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() =>
      expect(
        screen.getByRole('region', { name: 'Current Plan' }),
      ).toHaveTextContent('Launch'),
    );
  });

  it('keeps every tab accessible when the organization has no billing record', async () => {
    const response = new GetBillingOverviewResponse();
    response.setCode(404);
    overview.mockResolvedValueOnce(response);
    const user = userEvent.setup();
    render(
      <Context>
        <BillingPaymentsPage />
      </Context>,
    );
    const heading = await screen.findByRole('heading', {
      name: 'Billing Not Set Up',
    });
    expect(heading.parentElement).toHaveClass(
      'flex-1',
      'items-center',
      'justify-center',
    );
    expect(
      screen.getByText('Billing hasn’t been set up for this organization yet.'),
    ).toBeInTheDocument();
    expect(screen.getAllByRole('tab')).toHaveLength(4);
    expect(screen.queryByRole('article')).not.toBeInTheDocument();
    expect(
      screen.queryByRole('region', { name: 'Invoices' }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText('Unavailable')).not.toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Invoices' }));
    expect(
      screen.getByRole('region', { name: 'Invoices' }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Packages' }));
    expect(
      screen.getByRole('region', { name: 'Scale Package' }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Upgrade to Scale' }),
    ).toBeDisabled();
    await user.click(screen.getByRole('tab', { name: 'Utilization' }));
    expect(
      screen.getByRole('region', { name: 'Project Utilization' }),
    ).toHaveTextContent('Project 1');
    await user.click(screen.getByRole('tab', { name: 'Billing' }));
    expect(
      screen.getByRole('heading', { name: 'Billing Not Set Up' }),
    ).toBeInTheDocument();
    expect(checkout).not.toHaveBeenCalled();
    expect(management).not.toHaveBeenCalled();
  });

  it('keeps tabs usable without billing placeholders while the overview is loading', async () => {
    overview.mockReturnValueOnce(new Promise(() => {}));
    const user = userEvent.setup();
    render(
      <Context>
        <BillingPaymentsPage />
      </Context>,
    );
    expect(screen.getAllByRole('tab')).toHaveLength(4);
    expect(screen.queryByRole('article')).not.toBeInTheDocument();
    expect(screen.queryByText('Unavailable')).not.toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Packages' }));
    expect(
      screen.getByRole('region', { name: 'Scale Package' }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Upgrade to Scale' }),
    ).toBeDisabled();
    await user.click(screen.getByRole('tab', { name: 'Utilization' }));
    expect(
      screen.getByRole('region', { name: 'Project Utilization' }),
    ).toBeInTheDocument();
  });

  it('keeps permission failures distinct from missing setup', async () => {
    overview.mockRejectedValueOnce({ code: 7, message: 'Permission denied' });
    render(
      <Context>
        <BillingPaymentsPage />
      </Context>,
    );
    await screen.findByRole('heading', { name: 'Unable to Load Billing' });
    expect(
      screen.getByText(
        'You don’t have permission to view billing for this organization.',
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText('Billing Not Set Up')).not.toBeInTheDocument();
  });

  it('treats an incomplete success response as a load error', async () => {
    const response = new GetBillingOverviewResponse();
    response.setSuccess(true);
    overview.mockResolvedValueOnce(response);
    render(
      <Context>
        <BillingPaymentsPage />
      </Context>,
    );
    await screen.findByRole('heading', { name: 'Unable to Load Billing' });
    expect(screen.queryByText('Billing Not Set Up')).not.toBeInTheDocument();
    expect(screen.queryByRole('article')).not.toBeInTheDocument();
  });

  it('retries catalog failures and excludes retired plans without inferring checkout eligibility', async () => {
    plans.mockImplementationOnce(({ callback }) =>
      callback({ code: 14, message: 'offline' } as never, null),
    );
    plans.mockImplementationOnce(({ callback }) =>
      callback(
        null,
        plansResponse([
          launchPlan,
          scalePlan,
          {
            ...scalePlan,
            id: '900',
            name: 'Legacy Plan',
            slug: 'legacy',
            pricemonthly: 12345,
          },
        ]),
      ),
    );
    overview.mockResolvedValue(
      overviewResponse({
        ...billingOverview,
        supportedactionsList: ['CHECKOUT'],
      }),
    );
    const user = userEvent.setup();
    render(
      <Context>
        <BillingPaymentsPage />
      </Context>,
    );
    await user.click(await screen.findByRole('tab', { name: 'Packages' }));
    await screen.findByText('Unable to Load Packages');
    expect(screen.queryByText('No Packages Available')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Retry' }));
    await screen.findByRole('region', { name: 'Scale Package' });
    expect(
      screen.queryByRole('region', { name: 'Legacy Plan Package' }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Upgrade to Scale' }),
    ).toBeEnabled();
    expect(checkout).not.toHaveBeenCalled();
  });

  it.each(['organization', 'user', 'credential'])(
    'ignores stale responses when the %s changes',
    async scope => {
      let finish!: (value: GetBillingOverviewResponse) => void;
      overview.mockReturnValueOnce(
        new Promise(resolve => {
          finish = resolve;
        }),
      );
      const view = render(
        <Context>
          <BillingPaymentsPage />
        </Context>,
      );
      overview.mockResolvedValue(
        overviewResponse({
          ...billingOverview,
          subscription: {
            ...billingOverview.subscription!,
            plan: { ...launchPlan, name: 'New Scope Plan' },
          },
        }),
      );
      view.rerender(
        <Context
          organizationId={scope === 'organization' ? '3' : '1'}
          userId={scope === 'user' ? '4' : '2'}
          token={scope === 'credential' ? 'new-token' : 'token'}
        >
          <BillingPaymentsPage />
        </Context>,
      );
      await waitFor(() =>
        expect(
          screen.getByRole('region', { name: 'Current Plan' }),
        ).toHaveTextContent('New Scope Plan'),
      );
      await act(async () => {
        finish(
          overviewResponse({
            ...billingOverview,
            subscription: {
              ...billingOverview.subscription!,
              plan: { ...launchPlan, name: 'Old Scope Plan' },
            },
          }),
        );
      });
      expect(
        screen.getByRole('region', { name: 'Current Plan' }),
      ).not.toHaveTextContent('Old Scope Plan');
      expect(screen.getByRole('tab', { name: 'Billing' })).toHaveAttribute(
        'aria-selected',
        'true',
      );
    },
  );

  it('requires both permission and advertised capability for hosted actions', async () => {
    overview.mockResolvedValue(
      overviewResponse({
        ...billingOverview,
        supportedactionsList: ['CHECKOUT', 'PAYMENT_METHOD_UPDATE'],
      }),
    );
    const user = userEvent.setup();
    render(
      <Context canManage={false}>
        <BillingPaymentsPage />
      </Context>,
    );
    await waitFor(() =>
      expect(
        screen.getByRole('region', { name: 'Current Plan' }),
      ).toHaveTextContent('Launch'),
    );
    expect(
      screen.getByRole('button', { name: 'Update Payment Method' }),
    ).toBeDisabled();
    await user.click(screen.getByRole('tab', { name: 'Packages' }));
    expect(
      screen.getByRole('button', { name: 'Upgrade to Scale' }),
    ).toBeDisabled();
    expect(checkout).not.toHaveBeenCalled();
  });

  it('keeps one idempotency key across a failed checkout retry and does not switch the local plan', async () => {
    overview.mockResolvedValue(
      overviewResponse({
        ...billingOverview,
        supportedactionsList: ['CHECKOUT'],
      }),
    );
    checkout
      .mockRejectedValueOnce(new Error('provider unavailable'))
      .mockResolvedValueOnce(
        checkoutResponse('https://billing.example.com/session'),
      );
    const user = userEvent.setup();
    render(
      <Context>
        <BillingPaymentsPage />
      </Context>,
    );
    await waitFor(() =>
      expect(
        screen.getByRole('region', { name: 'Current Plan' }),
      ).toHaveTextContent('Launch'),
    );
    await user.click(screen.getByRole('tab', { name: 'Packages' }));
    await user.click(screen.getByRole('button', { name: 'Upgrade to Scale' }));
    await user.click(screen.getByRole('button', { name: 'Continue' }));
    await screen.findByText('Unable to Open Billing');
    await user.click(screen.getByRole('button', { name: 'Try Again' }));
    expect(
      await screen.findByRole('link', { name: 'Open Billing Page' }),
    ).toHaveAttribute('href', 'https://billing.example.com/session');
    expect(
      checkout.mock.calls.map(([request]) => request.idempotencyKey),
    ).toEqual([
      'b2a57278-c748-49b2-9ce6-aa029e1a2188',
      'b2a57278-c748-49b2-9ce6-aa029e1a2188',
    ]);
    expect(checkout).toHaveBeenCalledWith({
      auth: { organizationId: '1', userId: '2', token: 'token' },
      planSlug: 'scale',
      billingInterval: 'monthly',
      idempotencyKey: 'b2a57278-c748-49b2-9ce6-aa029e1a2188',
    });
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    await user.click(screen.getByRole('tab', { name: 'Billing' }));
    expect(
      screen.getByRole('region', { name: 'Current Plan' }),
    ).toHaveTextContent('Launch');
  });

  it.each(['unsafe destination', 'failed response'])(
    'uses subscription management and rejects a %s',
    async failure => {
      overview.mockResolvedValue(
        overviewResponse({
          ...billingOverview,
          subscription: {
            ...billingOverview.subscription!,
            subscriptionstate: 'ACTIVE',
          },
          supportedactionsList: ['CHECKOUT', 'SUBSCRIPTION_UPDATE'],
        }),
      );
      management.mockResolvedValueOnce(
        failure === 'unsafe destination'
          ? managementResponse('http://unsafe.example.com')
          : ({
              getSuccess: () => false,
              getUrl: () => 'https://billing.example.com/manage',
              getError: () => ({
                getHumanmessage: () =>
                  'Payment operations are not enabled for this deployment.',
              }),
            } as CreateBillingManagementSessionResponse),
      );
      const user = userEvent.setup();
      render(
        <Context>
          <BillingPaymentsPage />
        </Context>,
      );
      await waitFor(() =>
        expect(
          screen.getByRole('region', { name: 'Current Plan' }),
        ).toHaveTextContent('Launch'),
      );
      await user.click(screen.getByRole('tab', { name: 'Packages' }));
      await user.click(
        screen.getByRole('button', { name: 'Manage Subscription' }),
      );
      await user.click(screen.getByRole('button', { name: 'Continue' }));
      await screen.findByText('Unable to Open Billing');
      if (failure === 'failed response')
        expect(
          screen.getByText(
            'Payment operations are not enabled for this deployment.',
          ),
        ).toBeInTheDocument();
      expect(management).toHaveBeenCalledWith(
        expect.objectContaining({ action: 'SUBSCRIPTION_UPDATE' }),
      );
      expect(checkout).not.toHaveBeenCalled();
      expect(
        screen.queryByRole('link', { name: 'Open Billing Page' }),
      ).not.toBeInTheDocument();
    },
  );

  it('ignores an in-flight hosted response after an organization switch and resets the attempt', async () => {
    overview.mockResolvedValue(
      overviewResponse({
        ...billingOverview,
        supportedactionsList: ['PAYMENT_METHOD_UPDATE'],
      }),
    );
    let finish!: (response: CreateBillingManagementSessionResponse) => void;
    management
      .mockReturnValueOnce(
        new Promise(resolve => {
          finish = resolve;
        }),
      )
      .mockResolvedValueOnce(
        managementResponse('https://billing.example.com/new-session'),
      );
    uuid
      .mockReturnValueOnce('b2a57278-c748-49b2-9ce6-aa029e1a2188')
      .mockReturnValueOnce('f0f4375f-3e7b-4302-9287-820b3c2b5b28');
    const user = userEvent.setup();
    const view = render(
      <Context>
        <BillingPaymentsPage />
      </Context>,
    );
    await waitFor(() =>
      expect(
        screen.getByRole('button', { name: 'Update Payment Method' }),
      ).toBeEnabled(),
    );
    await user.click(
      screen.getByRole('button', { name: 'Update Payment Method' }),
    );
    await user.click(screen.getByRole('button', { name: 'Continue' }));
    view.rerender(
      <Context organizationId="3">
        <BillingPaymentsPage />
      </Context>,
    );
    await waitFor(() =>
      expect(
        screen.getByRole('button', { name: 'Update Payment Method' }),
      ).toBeEnabled(),
    );
    await act(async () => {
      finish(managementResponse('https://billing.example.com/old-session'));
    });
    expect(
      screen.queryByRole('link', { name: 'Open Billing Page' }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await user.click(
      screen.getByRole('button', { name: 'Update Payment Method' }),
    );
    await user.click(screen.getByRole('button', { name: 'Continue' }));
    expect(
      await screen.findByRole('link', { name: 'Open Billing Page' }),
    ).toHaveAttribute('href', 'https://billing.example.com/new-session');
    expect(management.mock.calls[0][0].idempotencyKey).not.toBe(
      management.mock.calls[1][0].idempotencyKey,
    );
    expect(management.mock.calls[1][0].auth.organizationId).toBe('3');
  });
});
