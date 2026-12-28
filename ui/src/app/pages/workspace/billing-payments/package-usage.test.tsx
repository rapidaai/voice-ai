import '@/test-utils/carbon-layout';
import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { GetOrganizationUsageSummaryResponse } from '@rapidaai/react';
import { CarbonFeatureFlags } from '@/app/components/app-shell/carbon-feature-flags';
import { getOrganizationUsageSummary } from '@/clients/product-usage.client';
import { PackageUsage } from './package-usage';

jest.mock('@/clients/product-usage.client', () => ({
  getOrganizationUsageSummary: jest.fn(),
}));
const summary = jest.mocked(getOrganizationUsageSummary);
const auth = { organizationId: '1', userId: '2', token: 'token' };
const onPeriodChange = jest.fn();
function response(total = 1500000000): GetOrganizationUsageSummaryResponse {
  return {
    getSuccess: () => true,
    toObject: () => ({
      dataList: total
        ? [
            {
              projectid: '1',
              usagetype: 'llm_duration',
              total,
              unit: 'nanosecond',
              eventcount: 1,
            },
            {
              projectid: '2',
              usagetype: 'llm_duration',
              total,
              unit: 'nanosecond',
              eventcount: 1,
            },
          ]
        : [],
    }),
  } as GetOrganizationUsageSummaryResponse;
}
beforeEach(() => {
  jest.clearAllMocks();
  jest.useFakeTimers({ now: new Date('2027-01-01T00:30:00Z') });
  summary.mockResolvedValue(response());
});
afterEach(() => {
  jest.restoreAllMocks();
  jest.useRealTimers();
});

it('loads the UTC month and combines measured totals across projects', async () => {
  jest.spyOn(Date.prototype, 'getFullYear').mockReturnValue(2026);
  jest.spyOn(Date.prototype, 'getMonth').mockReturnValue(11);
  render(
    <PackageUsage auth={auth} period={0} onPeriodChange={onPeriodChange} />,
    { wrapper: CarbonFeatureFlags },
  );
  expect(screen.getByRole('img', { name: 'Loading' })).toBeInTheDocument();
  const card = await screen.findByRole('article', { name: 'LLM Processing' });
  expect(card).toHaveTextContent('3seconds');
  expect(card).toHaveTextContent('2 recorded events');
  expect(
    screen.queryByRole('heading', { name: /Current .* Allowances/ }),
  ).not.toBeInTheDocument();
  expect(screen.queryByText('Log Retention')).not.toBeInTheDocument();
  expect(summary).toHaveBeenLastCalledWith({
    auth,
    fromDate: '2027-01-01T00:00:00.000Z',
    toDate: '2027-02-01T00:00:00.000Z',
  });
  expect(
    screen.getByRole('combobox', { name: 'Usage Period' }),
  ).toHaveTextContent('January 2027');
  expect(
    screen.queryByRole('article', { name: 'Connected Minutes' }),
  ).not.toBeInTheDocument();
});

it('refetches the selected month and ignores stale responses', async () => {
  let finish!: (value: GetOrganizationUsageSummaryResponse) => void;
  summary.mockReturnValueOnce(
    new Promise(resolve => {
      finish = resolve;
    }),
  );
  const view = render(
    <PackageUsage auth={auth} period={0} onPeriodChange={onPeriodChange} />,
    { wrapper: CarbonFeatureFlags },
  );
  const user = userEvent.setup({ advanceTimers: jest.advanceTimersByTime });
  await user.click(screen.getByRole('combobox', { name: 'Usage Period' }));
  await user.click(screen.getByRole('option', { name: 'December 2026' }));
  expect(onPeriodChange).toHaveBeenCalledWith(1);
  view.rerender(
    <PackageUsage auth={auth} period={1} onPeriodChange={onPeriodChange} />,
  );
  await screen.findByRole('article', { name: 'LLM Processing' });
  expect(summary).toHaveBeenLastCalledWith({
    auth,
    fromDate: '2026-12-01T00:00:00.000Z',
    toDate: '2027-01-01T00:00:00.000Z',
  });
  await act(async () => finish(response(999000000000)));
  expect(
    screen.getByRole('article', { name: 'LLM Processing' }),
  ).toHaveTextContent('3seconds');
  expect(screen.queryByText('1,998')).not.toBeInTheDocument();
});

it('distinguishes load failure from an empty month and allows retry', async () => {
  summary
    .mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValueOnce(response(0));
  const user = userEvent.setup({ advanceTimers: jest.advanceTimersByTime });
  render(
    <PackageUsage auth={auth} period={0} onPeriodChange={onPeriodChange} />,
    { wrapper: CarbonFeatureFlags },
  );
  await screen.findByText('Unable to Load Usage');
  expect(screen.queryByText('No Usage Recorded')).not.toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'Retry' }));
  await screen.findByText('No Usage Recorded');
  expect(screen.queryByRole('article')).not.toBeInTheDocument();
  await waitFor(() => expect(summary).toHaveBeenCalledTimes(2));
});
