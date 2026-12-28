import '@/test-utils/carbon-layout';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ListInvoicesResponse } from '@rapidaai/react';
import { CarbonFeatureFlags } from '@/app/components/app-shell/carbon-feature-flags';
import { listBillingInvoices } from '@/clients/billing.client';
import type { BillingInvoice } from '@/clients/billing.client';
import { Invoices } from './invoices';
import { billingInvoice, billingOverview } from './billing.test-fixtures';

jest.mock('@/configs', () => ({ connectionConfig: {} }));
jest.mock('@/clients/billing.client', () => ({
  ...jest.requireActual('@/clients/billing.client'),
  listBillingInvoices: jest.fn(),
}));
const list = jest.mocked(listBillingInvoices);
function invoiceResponse(
  invoices: BillingInvoice[],
  total: number,
): ListInvoicesResponse {
  return {
    getSuccess: () => true,
    getPaginated: () => ({ getTotalitem: () => total }),
    toObject: () => ({ dataList: invoices }),
  } as ListInvoicesResponse;
}
const defaults = {
  auth: { organizationId: '1', userId: '2', token: 'token' },
  overview: billingOverview,
  canUpdateMethod: false,
  onUpdateMethod: jest.fn(),
};

beforeEach(() => {
  jest.clearAllMocks();
  list.mockResolvedValue(invoiceResponse([billingInvoice], 21));
});

describe('Invoices', () => {
  it('shows the shared circular loader until invoices finish loading', async () => {
    let finish!: (response: ListInvoicesResponse) => void;
    list.mockReturnValueOnce(
      new Promise(resolve => {
        finish = resolve;
      }),
    );
    render(<Invoices {...defaults} />, { wrapper: CarbonFeatureFlags });
    expect(screen.getByRole('img', { name: 'Loading' })).toBeInTheDocument();
    expect(screen.queryByText('Loading invoices…')).not.toBeInTheDocument();
    expect(screen.queryByText('No Invoices Yet')).not.toBeInTheDocument();
    await act(async () => {
      finish(invoiceResponse([billingInvoice], 1));
    });
    expect(screen.getByRole('table', { name: 'Invoices' })).toBeInTheDocument();
    expect(
      screen.queryByRole('img', { name: 'Loading' }),
    ).not.toBeInTheDocument();
  });

  it('uses server pagination and currency-grouped overview totals independently of the page', async () => {
    const user = userEvent.setup();
    render(<Invoices {...defaults} />, { wrapper: CarbonFeatureFlags });
    await screen.findByRole('table', { name: 'Invoices' });
    const paid = screen.getByRole('article', { name: 'Paid This Year' });
    expect(paid).toHaveTextContent('USD 9,000.00');
    expect(paid).toHaveTextContent('EUR 200.00');
    expect(
      screen.getByRole('article', { name: 'Outstanding' }),
    ).toHaveTextContent('USD 123.00');
    expect(
      within(screen.getByRole('table', { name: 'Invoices' }))
        .getAllByRole('columnheader')
        .map(item => item.textContent),
    ).toEqual([
      'Invoice',
      'Billing Period',
      'Issued',
      'Plan',
      'Amount',
      'Status',
      'Actions',
    ]);
    list.mockResolvedValueOnce(
      invoiceResponse([{ ...billingInvoice, id: '2', number: 'INV-002' }], 21),
    );
    await user.click(
      within(
        screen.getByRole('navigation', { name: 'Invoice Pagination' }),
      ).getByRole('button', { name: 'Next page' }),
    );
    await screen.findByRole('button', { name: 'View Invoice INV-002' });
    expect(list).toHaveBeenLastCalledWith(
      expect.objectContaining({ page: 2, pageSize: 10, auth: defaults.auth }),
    );
    expect(paid).toHaveTextContent('USD 9,000.00');
    list.mockResolvedValue(invoiceResponse([], 0));
    await user.type(
      screen.getByRole('searchbox', { name: 'Search Invoices' }),
      'missing',
    );
    await waitFor(() =>
      expect(list).toHaveBeenLastCalledWith(
        expect.objectContaining({
          page: 1,
          filters: { number: 'missing', status: '' },
        }),
      ),
    );
    await screen.findByRole('heading', { name: 'No Matching Invoices' });
    expect(
      screen.getByRole('searchbox', { name: 'Search Invoices' }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('combobox', { name: 'Invoice Status' }),
    ).toBeInTheDocument();
  });

  it('uses the status criterion and preserves unknown tax and PDF availability', async () => {
    const user = userEvent.setup();
    list.mockResolvedValue(
      invoiceResponse(
        [
          {
            ...billingInvoice,
            invoicepdfurl: 'http://unsafe.example.com/file.pdf',
          },
        ],
        1,
      ),
    );
    render(<Invoices {...defaults} />, { wrapper: CarbonFeatureFlags });
    const launcher = await screen.findByRole('button', {
      name: 'View Invoice INV-001',
    });
    await user.click(launcher);
    const dialog = screen.getByRole('dialog', { name: 'Invoice INV-001' });
    expect(within(dialog).getByText('Tax').parentElement).toHaveTextContent(
      'Unavailable',
    );
    expect(
      within(dialog).getByRole('button', { name: 'Download Invoice' }),
    ).toBeDisabled();
    await waitFor(() =>
      expect(
        within(dialog).getAllByRole('button', { name: 'Close' })[1],
      ).toHaveFocus(),
    );
    await user.keyboard('{Escape}');
    await waitFor(() => expect(dialog).not.toBeInTheDocument());
    await waitFor(() => expect(launcher).toHaveFocus());
    await user.click(screen.getByRole('combobox', { name: 'Invoice Status' }));
    await user.click(screen.getByRole('option', { name: 'Paid' }));
    await waitFor(() =>
      expect(list).toHaveBeenLastCalledWith(
        expect.objectContaining({
          page: 1,
          filters: { number: '', status: 'PAID' },
        }),
      ),
    );
  });

  it('reports a failure without claiming an empty list and retries', async () => {
    list.mockRejectedValueOnce(new Error('unavailable'));
    const user = userEvent.setup();
    render(<Invoices {...defaults} />, { wrapper: CarbonFeatureFlags });
    await screen.findByText('Unable to Load Invoices');
    expect(screen.queryByText('No Invoices Yet')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Retry' }));
    await screen.findByRole('table', { name: 'Invoices' });
  });

  it('shows invoices without unavailable summary cards when billing overview is missing', async () => {
    render(<Invoices {...defaults} overview={undefined} />, {
      wrapper: CarbonFeatureFlags,
    });
    await screen.findByRole('button', { name: 'View Invoice INV-001' });
    expect(screen.queryByRole('article')).not.toBeInTheDocument();
    expect(
      within(screen.getByRole('table', { name: 'Invoices' })).getByRole(
        'cell',
        { name: 'Unavailable' },
      ),
    ).toBeInTheDocument();
  });

  it('shows the invoice empty state when billing overview and invoices are absent', async () => {
    list.mockResolvedValueOnce(invoiceResponse([], 0));
    render(<Invoices {...defaults} overview={undefined} />, {
      wrapper: CarbonFeatureFlags,
    });
    await screen.findByRole('heading', { name: 'No Invoices Yet' });
    expect(screen.queryByRole('article')).not.toBeInTheDocument();
    expect(screen.queryByText('Unavailable')).not.toBeInTheDocument();
    expect(screen.queryByRole('searchbox')).not.toBeInTheDocument();
    expect(
      screen.queryByRole('navigation', { name: 'Invoice Pagination' }),
    ).not.toBeInTheDocument();
  });

  it('replaces empty summary cards with a full-tab empty state when no invoices exist', async () => {
    list.mockResolvedValueOnce(invoiceResponse([], 0));
    render(
      <Invoices
        {...defaults}
        overview={{
          ...billingOverview,
          paidthisyearList: [],
          outstandingList: [],
          upcominginvoicestate: 'NONE',
        }}
      />,
      { wrapper: CarbonFeatureFlags },
    );
    await screen.findByRole('heading', { name: 'No Invoices Yet' });
    expect(screen.queryByRole('article')).not.toBeInTheDocument();
    expect(screen.queryByRole('searchbox')).not.toBeInTheDocument();
    expect(
      screen.queryByRole('navigation', { name: 'Invoice Pagination' }),
    ).not.toBeInTheDocument();
  });

  it('shows the backend invoice error instead of an empty success', async () => {
    list.mockResolvedValueOnce({
      getSuccess: () => false,
      getPaginated: () => undefined,
      getError: () => ({
        getHumanmessage: () => 'Invoice access is restricted.',
      }),
    } as ListInvoicesResponse);
    render(<Invoices {...defaults} />, { wrapper: CarbonFeatureFlags });
    expect(
      await screen.findByText('Invoice access is restricted.'),
    ).toBeInTheDocument();
    expect(screen.queryByText('No Invoices Yet')).not.toBeInTheDocument();
  });

  it('ignores an older organization response', async () => {
    let finish!: (
      value: Awaited<ReturnType<typeof listBillingInvoices>>,
    ) => void;
    list.mockReturnValueOnce(
      new Promise(resolve => {
        finish = resolve;
      }),
    );
    const view = render(<Invoices {...defaults} />, {
      wrapper: CarbonFeatureFlags,
    });
    list.mockResolvedValue(
      invoiceResponse([{ ...billingInvoice, id: '2', number: 'NEW-ORG' }], 1),
    );
    view.rerender(
      <Invoices
        {...defaults}
        auth={{ ...defaults.auth, organizationId: '3' }}
      />,
    );
    await screen.findByRole('button', { name: 'View Invoice NEW-ORG' });
    await act(async () => {
      finish(invoiceResponse([billingInvoice], 21));
    });
    expect(
      screen.queryByRole('button', { name: 'View Invoice INV-001' }),
    ).not.toBeInTheDocument();
  });
});
