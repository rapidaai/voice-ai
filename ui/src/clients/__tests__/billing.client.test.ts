import {
  CreateBillingManagementSession,
  CreateCheckoutSession,
  GetAllPlans,
  GetAllPlansResponse,
  GetBillingOverview,
  GetBillingOverviewResponse,
  ListInvoices,
  ListInvoicesResponse,
  CreateCheckoutSessionResponse,
  CreateBillingManagementSessionResponse,
} from '@rapidaai/react';
import {
  billingHttpsUrl,
  createBillingCheckoutSession,
  createBillingManagementSession,
  getBillingOverview,
  listBillingInvoices,
  listBillingPlans,
} from '../billing.client';

jest.mock('@/configs', () => ({
  connectionConfig: { endpoint: 'test-endpoint' },
}));
jest.mock('@rapidaai/react', () => ({
  ...jest.requireActual('@rapidaai/react'),
  GetAllPlans: jest.fn(),
  GetBillingOverview: jest.fn(),
  ListInvoices: jest.fn(),
  CreateCheckoutSession: jest.fn(),
  CreateBillingManagementSession: jest.fn(),
}));

const auth = {
  organizationId: '7',
  userId: '8',
  token: 'token',
  projectId: 'must-not-be-sent',
};
const metadata = {
  authorization: 'token',
  'x-auth-id': '8',
  'x-organization-id': '7',
};
const key = 'b2a57278-c748-49b2-9ce6-aa029e1a2188';

beforeEach(() => {
  jest.resetAllMocks();
});

describe('billing client', () => {
  it('uses the shared connection and forwards the plans callback unchanged', () => {
    const response = new GetAllPlansResponse();
    response.setSuccess(true);
    jest.mocked(GetAllPlans).mockImplementation((_config, _auth, callback) => {
      callback(null, response);
      return undefined;
    });
    const callback = jest.fn();
    listBillingPlans({ auth, callback });
    expect(GetAllPlans).toHaveBeenCalledWith(
      { endpoint: 'test-endpoint' },
      metadata,
      callback,
    );
    expect(callback).toHaveBeenCalledWith(null, response);
  });

  it('returns the raw overview response with organization-only metadata', async () => {
    const response = new GetBillingOverviewResponse();
    response.setSuccess(true);
    jest.mocked(GetBillingOverview).mockResolvedValue(response);
    await expect(getBillingOverview(auth)).resolves.toBe(response);
    expect(GetBillingOverview).toHaveBeenCalledWith(
      { endpoint: 'test-endpoint' },
      expect.anything(),
      metadata,
    );
  });

  it('builds invoice pagination and criteria without changing the response', async () => {
    const response = new ListInvoicesResponse();
    response.setSuccess(true);
    jest.mocked(ListInvoices).mockResolvedValue(response);
    await expect(
      listBillingInvoices({
        auth,
        page: 3,
        pageSize: 20,
        filters: {
          number: ' INV ',
          planName: 'Scale',
          status: 'PAID',
          issuedFrom: '2026-01-01T00:00:00Z',
          issuedBefore: '2027-01-01T00:00:00Z',
        },
      }),
    ).resolves.toBe(response);
    const [connection, request, headers] =
      jest.mocked(ListInvoices).mock.calls[0];
    expect(connection).toEqual({ endpoint: 'test-endpoint' });
    expect(headers).toEqual(metadata);
    expect(request.getPaginate()?.toObject()).toEqual({
      page: 3,
      pagesize: 20,
    });
    expect(
      request.getCriteriasList().map(item => ({
        key: item.getKey(),
        value: item.getValue(),
        logic: item.getLogic(),
      })),
    ).toEqual([
      { key: 'number', value: 'INV', logic: 'contains' },
      { key: 'planName', value: 'Scale', logic: 'contains' },
      { key: 'status', value: 'PAID', logic: '=' },
      { key: 'issuedAt', value: '2026-01-01T00:00:00Z', logic: '>=' },
      { key: 'issuedAt', value: '2027-01-01T00:00:00Z', logic: '<' },
    ]);
  });

  it('preserves missing billing and transport failures for the page to handle', async () => {
    const response = new GetBillingOverviewResponse();
    response.setCode(404);
    response.setSuccess(false);
    jest.mocked(GetBillingOverview).mockResolvedValueOnce(response);
    await expect(getBillingOverview(auth)).resolves.toBe(response);
    const failure = { code: 7, message: 'Access denied' };
    jest.mocked(GetBillingOverview).mockRejectedValueOnce(failure);
    await expect(getBillingOverview(auth)).rejects.toBe(failure);
    jest.mocked(GetAllPlans).mockImplementation((_config, _auth, callback) => {
      callback(failure as never, null);
      return undefined;
    });
    const callback = jest.fn();
    listBillingPlans({ auth, callback });
    expect(callback).toHaveBeenCalledWith(failure, null);
    const invoiceResponse = new ListInvoicesResponse();
    invoiceResponse.setCode(500);
    jest.mocked(ListInvoices).mockResolvedValueOnce(invoiceResponse);
    await expect(
      listBillingInvoices({ auth, page: 1, pageSize: 10 }),
    ).resolves.toBe(invoiceResponse);
  });

  it('passes hosted intent and retry keys and forwards disabled responses', async () => {
    const checkoutResponse = new CreateCheckoutSessionResponse();
    const managementResponse = new CreateBillingManagementSessionResponse();
    managementResponse.setSuccess(false);
    managementResponse.setCode(412);
    jest.mocked(CreateCheckoutSession).mockResolvedValue(checkoutResponse);
    jest
      .mocked(CreateBillingManagementSession)
      .mockResolvedValue(managementResponse);
    const request = {
      auth,
      planSlug: 'scale',
      billingInterval: 'monthly' as const,
      idempotencyKey: key,
    };
    await expect(createBillingCheckoutSession(request)).resolves.toBe(
      checkoutResponse,
    );
    await createBillingCheckoutSession(request);
    await expect(
      createBillingManagementSession({
        auth,
        action: 'PAYMENT_METHOD_UPDATE',
        idempotencyKey: key,
      }),
    ).resolves.toBe(managementResponse);
    for (const [, sent, headers] of jest.mocked(CreateCheckoutSession).mock
      .calls) {
      expect(sent.toObject()).toEqual({
        planslug: 'scale',
        billinginterval: 'monthly',
        idempotencykey: key,
      });
      expect(headers).toEqual(metadata);
    }
    const [, sent, headers] = jest.mocked(CreateBillingManagementSession).mock
      .calls[0];
    expect(sent.toObject()).toEqual({
      action: 'PAYMENT_METHOD_UPDATE',
      idempotencykey: key,
    });
    expect(headers).toEqual(metadata);
  });

  it.each([
    '',
    'http://billing.example.com',
    'javascript:alert(1)',
    '//billing.example.com',
    'https://user:secret@billing.example.com',
  ])('does not offer an unsafe hosted URL %s', url => {
    expect(billingHttpsUrl(url)).toBeUndefined();
  });
});
