import '@/test-utils/carbon-layout';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { GetOrganizationUsageSummaryResponse } from '@rapidaai/react';
import { CarbonFeatureFlags } from '@/app/components/app-shell/carbon-feature-flags';
import { useAccess } from '@/access';
import { useCurrentCredential } from '@/hooks/use-credential';
import { getOrganizationUsageSummary } from '@/clients/product-usage.client';
import { Utilization } from './utilization';

jest.mock('@/clients/product-usage.client', () => ({
  getOrganizationUsageSummary: jest.fn(),
}));
jest.mock('@/hooks/use-credential', () => ({
  useCurrentCredential: jest.fn(),
}));
jest.mock('@/access', () => ({
  ...jest.requireActual('@/access'),
  useAccess: jest.fn(),
}));
jest.mock('@/app/components/ui/composites', () => ({
  DateFilter: ({
    onApply,
    onReset,
  }: {
    onApply: (from: Date, to: Date) => void;
    onReset: () => void;
  }) => (
    <>
      <button
        onClick={() => onApply(new Date(2026, 10, 1), new Date(2026, 10, 30))}
      >
        Apply Date Range
      </button>
      <button onClick={onReset}>Reset Date Range</button>
      <button
        onClick={() => {
          const from = new Date(2024, 2, 10);
          const to = new Date(2025, 2, 11);
          // Keep civil dates local while modeling elapsed time across New York daylight saving.
          jest
            .spyOn(from, 'getTime')
            .mockReturnValue(Date.parse('2024-03-10T00:00:00-05:00'));
          jest
            .spyOn(to, 'getTime')
            .mockReturnValue(Date.parse('2025-03-11T00:00:00-04:00'));
          onApply(from, to);
        }}
      >
        Apply Long Date Range
      </button>
    </>
  ),
}));

const projects = [
  { id: '303', name: 'Support' },
  { id: '304', name: 'Sales' },
];
function usageResponse(usageType = 'llm_duration', total = 1) {
  return {
    getSuccess: () => true,
    toObject: () => ({
      dataList: total
        ? [
            {
              projectid: '303',
              usagetype: usageType,
              total: 3500000000,
              unit: 'nanosecond',
              eventcount: 21,
            },
          ]
        : [],
    }),
  } as GetOrganizationUsageSummaryResponse;
}

function page() {
  return (
    <CarbonFeatureFlags>
      <Utilization projects={projects} period={0} />
    </CarbonFeatureFlags>
  );
}

beforeEach(() => {
  jest.clearAllMocks();
  (useCurrentCredential as jest.Mock).mockReturnValue({
    authId: '101',
    token: 'token',
    organizationId: '202',
  });
  (useAccess as jest.Mock).mockReturnValue('allowed');
  (getOrganizationUsageSummary as jest.Mock).mockResolvedValue(usageResponse());
});

it('loads aggregated usage only on expansion and shows readable duration with event count', async () => {
  const user = userEvent.setup();
  render(page());
  expect(getOrganizationUsageSummary).not.toHaveBeenCalled();
  expect(
    screen.queryByRole('columnheader', { name: 'Sessions' }),
  ).not.toBeInTheDocument();
  await user.click(
    screen.getByRole('button', { name: 'Expand Support usage' }),
  );
  const table = await screen.findByRole('table', {
    name: 'Support service usage',
  });
  expect(
    within(table)
      .getAllByRole('columnheader')
      .map(cell => cell.textContent),
  ).toEqual(['Usage Type', 'Total Usage', 'Unit', 'Events']);
  expect(within(table).getByText('LLM Processing')).toBeInTheDocument();
  expect(within(table).getByText('3.5')).toBeInTheDocument();
  expect(within(table).getByText('21')).toBeInTheDocument();
  expect(getOrganizationUsageSummary).toHaveBeenCalledWith(
    expect.objectContaining({
      projectId: '303',
      auth: { userId: '101', token: 'token', organizationId: '202' },
    }),
  );
});

it('distinguishes transport failure from empty usage and retries', async () => {
  const user = userEvent.setup();
  (getOrganizationUsageSummary as jest.Mock)
    .mockRejectedValueOnce(new Error('unavailable'))
    .mockResolvedValueOnce(usageResponse('', 0));
  render(page());
  await user.click(
    screen.getByRole('button', { name: 'Expand Support usage' }),
  );
  expect(await screen.findByText('Unable to Load Usage')).toBeInTheDocument();
  expect(screen.queryByText(/No usage recorded/)).not.toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'Retry' }));
  expect(await screen.findByText(/No usage recorded/)).toBeInTheDocument();
  expect(getOrganizationUsageSummary).toHaveBeenCalledTimes(2);
});

it('requests the entire selected date range without nested event pagination', async () => {
  const user = userEvent.setup();
  render(page());
  await user.click(
    screen.getByRole('button', { name: 'Expand Support usage' }),
  );
  await screen.findByRole('table', { name: 'Support service usage' });
  expect(screen.getAllByRole('button', { name: 'Next page' })).toHaveLength(1);
  await user.click(screen.getByRole('button', { name: 'Apply Date Range' }));
  await waitFor(() =>
    expect(getOrganizationUsageSummary).toHaveBeenLastCalledWith(
      expect.objectContaining({
        fromDate: '2026-11-01T00:00:00.000Z',
        toDate: '2026-12-01T00:00:00.000Z',
      }),
    ),
  );
  await user.click(screen.getByRole('button', { name: 'Reset Date Range' }));
  await waitFor(() =>
    expect(getOrganizationUsageSummary).toHaveBeenCalledTimes(3),
  );
});

it('ignores an old organization response after switching organizations', async () => {
  const user = userEvent.setup();
  let resolveOld!: (response: GetOrganizationUsageSummaryResponse) => void;
  (getOrganizationUsageSummary as jest.Mock).mockImplementationOnce(
    () =>
      new Promise(resolve => {
        resolveOld = resolve;
      }),
  );
  const { rerender } = render(page());
  await user.click(
    screen.getByRole('button', { name: 'Expand Support usage' }),
  );
  (useCurrentCredential as jest.Mock).mockReturnValue({
    authId: '101',
    token: 'new-token',
    organizationId: '999',
  });
  rerender(page());
  await act(async () =>
    resolveOld(usageResponse('previous_organization_usage')),
  );
  expect(
    screen.queryByText('previous_organization_usage'),
  ).not.toBeInTheDocument();
  await user.click(
    screen.getByRole('button', { name: 'Expand Support usage' }),
  );
  await screen.findByRole('table', { name: 'Support service usage' });
  expect(getOrganizationUsageSummary).toHaveBeenLastCalledWith(
    expect.objectContaining({
      auth: { userId: '101', token: 'new-token', organizationId: '999' },
    }),
  );
});

it('checks the inclusive UTC date range before requesting usage across daylight saving changes', async () => {
  const user = userEvent.setup();
  render(page());
  await user.click(
    screen.getByRole('button', { name: 'Expand Support usage' }),
  );
  await screen.findByRole('table', { name: 'Support service usage' });
  await user.click(
    screen.getByRole('button', { name: 'Apply Long Date Range' }),
  );
  expect(
    screen.getByText('Choose a date range of up to 366 days.'),
  ).toBeInTheDocument();
  expect(getOrganizationUsageSummary).toHaveBeenCalledTimes(1);
});

it('does not load or retain usage when read permission is revoked', async () => {
  const user = userEvent.setup();
  const { rerender } = render(page());
  await user.click(
    screen.getByRole('button', { name: 'Expand Support usage' }),
  );
  await screen.findByText('LLM Processing');
  (useAccess as jest.Mock).mockReturnValue('denied');
  rerender(page());
  expect(screen.getByText('Usage Access Required')).toBeInTheDocument();
  expect(screen.queryByText('LLM Processing')).not.toBeInTheDocument();
  expect(getOrganizationUsageSummary).toHaveBeenCalledTimes(1);
});
