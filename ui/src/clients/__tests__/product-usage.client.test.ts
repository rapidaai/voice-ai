import {
  GetOrganizationUsages,
  GetOrganizationUsageSummary,
  GetOrganizationUsageSummaryRequest,
  GetOrganizationUsageSummaryResponse,
  GetOrganizationUsagesRequest,
  GetUsagesResponse,
} from '@rapidaai/react';
import {
  listProjectUsages,
  getOrganizationUsageSummary,
} from '../product-usage.client';

jest.mock('@/configs', () => ({
  connectionConfig: { endpoint: 'test-endpoint' },
}));
jest.mock('@rapidaai/react', () => ({
  ...jest.requireActual('@rapidaai/react'),
  GetOrganizationUsages: jest.fn(),
  GetOrganizationUsageSummary: jest.fn(),
}));

const params = {
  projectId: '303',
  page: 2,
  pageSize: 20,
  fromDate: '2026-12-01T00:00:00.000Z',
  toDate: '2027-01-01T00:00:00.000Z',
  auth: { userId: '101', token: 'token', organizationId: '202' },
};

beforeEach(() => jest.clearAllMocks());

it('requests all usage types for the selected project with organization-only metadata', async () => {
  const response = new GetUsagesResponse();
  (GetOrganizationUsages as jest.Mock).mockResolvedValue(response);
  expect(await listProjectUsages(params)).toBe(response);
  const [config, request, metadata] = (GetOrganizationUsages as jest.Mock).mock
    .calls[0];
  expect(config).toEqual({ endpoint: 'test-endpoint' });
  expect(request).toBeInstanceOf(GetOrganizationUsagesRequest);
  expect(request.getPaginate().getPage()).toBe(2);
  expect(request.getPaginate().getPagesize()).toBe(20);
  expect(
    request
      .getCriteriasList()
      .map((criterion: { toObject: () => unknown }) => criterion.toObject()),
  ).toEqual([
    expect.objectContaining({ key: 'projectId', logic: '=', value: '303' }),
    expect.objectContaining({
      key: 'occurredAt',
      logic: '>=',
      value: params.fromDate,
    }),
    expect.objectContaining({
      key: 'occurredAt',
      logic: '<',
      value: params.toDate,
    }),
  ]);
  expect(metadata).toEqual({
    authorization: 'token',
    'x-auth-id': '101',
    'x-organization-id': '202',
  });
  expect(metadata).not.toHaveProperty('x-project-id');
});

it('preserves transport errors for the page retry state', async () => {
  const failure = new Error('Usage unavailable');
  (GetOrganizationUsages as jest.Mock).mockRejectedValue(failure);
  await expect(listProjectUsages(params)).rejects.toBe(failure);
});

it.each([undefined, '303'])(
  'requests full-period totals with optional project %s and no raw pagination',
  async projectId => {
    const response = new GetOrganizationUsageSummaryResponse();
    (GetOrganizationUsageSummary as jest.Mock).mockResolvedValue(response);
    expect(await getOrganizationUsageSummary({ ...params, projectId })).toBe(
      response,
    );
    const [, request, metadata] = (GetOrganizationUsageSummary as jest.Mock)
      .mock.calls[0];
    expect(request).toBeInstanceOf(GetOrganizationUsageSummaryRequest);
    expect(request.toObject().criteriasList).toEqual([
      { key: 'occurredAt', logic: '>=', value: params.fromDate },
      { key: 'occurredAt', logic: '<', value: params.toDate },
      ...(projectId
        ? [{ key: 'projectId', logic: '=', value: projectId }]
        : []),
    ]);
    expect(metadata).toEqual({
      authorization: 'token',
      'x-auth-id': '101',
      'x-organization-id': '202',
    });
  },
);

it('preserves summary errors for the page retry state', async () => {
  const failure = new Error('offline');
  (GetOrganizationUsageSummary as jest.Mock).mockRejectedValue(failure);
  await expect(getOrganizationUsageSummary(params)).rejects.toBe(failure);
});
