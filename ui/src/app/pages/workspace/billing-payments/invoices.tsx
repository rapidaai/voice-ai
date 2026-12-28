import { useEffect, useRef, useState } from 'react';
import { Download, Receipt } from '@carbon/icons-react';
import { Tag } from '@/app/components/ui/primitives/tag';
import {
  Dropdown,
  GhostButton,
  IconOnlyButton,
  Modal,
  ModalBody,
  ModalFooter,
  ModalHeader,
  Pagination,
  PrimaryButton,
  SecondaryButton,
  Text,
} from '@/app/components/ui/primitives';
import {
  Table,
  TableHead,
  TableRow,
  TableHeader,
  TableBody,
  TableCell,
  TableContainer,
  TableToolbar,
  TableToolbarContent,
  TableToolbarSearch,
} from '@/app/components/ui/primitives/carbon';
import { MetricCard } from '@/app/components/ui/composites/metric-card';
import { EmptyState, PageLoading } from '@/app/components/ui/feedback';
import {
  ActionNotification,
  Notification,
} from '@/app/components/ui/feedback/notification';
import {
  billingHttpsUrl,
  listBillingInvoices,
  type BillingAuth,
  type BillingInvoice,
  type BillingOverview,
} from '@/clients/billing.client';
import {
  billingStatusLabel,
  formatBillingAmount,
  formatBillingDate,
  formatBillingPeriod,
} from './billing';

const statuses = [
  '',
  'OPEN',
  'PAID',
  'PAYMENT_FAILED',
  'VOID',
  'UNCOLLECTIBLE',
  'EXPIRED',
];

export function Invoices({
  auth,
  overview,
  canUpdateMethod,
  onUpdateMethod,
}: {
  auth: BillingAuth;
  overview?: BillingOverview;
  canUpdateMethod: boolean;
  onUpdateMethod: () => void;
}) {
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [result, setResult] = useState<{
    key: string;
    invoices: BillingInvoice[];
    total: number;
  }>();
  const [error, setError] = useState('');
  const [reload, setReload] = useState(0);
  const [selected, setSelected] = useState<BillingInvoice>();
  const invoiceLauncher = useRef<HTMLButtonElement | null>(null);
  const requestKey = JSON.stringify([
    auth.organizationId,
    auth.userId,
    auth.token,
    page,
    pageSize,
    search,
    status,
    reload,
  ]);
  const visible = result?.key === requestKey ? result.invoices : [];
  const total = result?.key === requestKey ? result.total : undefined;
  const failed = overview?.outstandingList.reduce(
    (sum, item) => sum + item.paymentfailedcount,
    0,
  );
  useEffect(() => {
    let active = true;
    setError('');
    setSelected(undefined);
    if (!auth.organizationId || !auth.userId || !auth.token) {
      setError(
        'Select an organization with valid authentication to view invoices.',
      );
      return () => {
        active = false;
      };
    }
    listBillingInvoices({
      auth,
      page,
      pageSize,
      filters: { number: search, status },
    })
      .then(response => {
        if (!active) return;
        const paginated = response.getPaginated();
        if (!response.getSuccess() || !paginated) {
          setError(
            response.getError()?.getHumanmessage() ||
              'We couldn’t load your invoices. Please try again.',
          );
          return;
        }
        const total = paginated.getTotalitem();
        const lastPage = Math.max(1, Math.ceil(total / pageSize));
        if (page > lastPage) {
          setPage(lastPage);
          return;
        }
        setResult({
          key: requestKey,
          invoices: response.toObject().dataList,
          total,
        });
      })
      .catch(() => {
        if (active)
          setError('We couldn’t load your invoices. Please try again.');
      });
    return () => {
      active = false;
    };
  }, [requestKey]);
  const closeInvoice = () => {
    setSelected(undefined);
    requestAnimationFrame(() => {
      if (invoiceLauncher.current?.isConnected) invoiceLauncher.current.focus();
    });
  };
  const download = (invoice: BillingInvoice) => {
    const url = billingHttpsUrl(invoice.invoicepdfurl);
    if (url) window.open(url, '_blank', 'noopener,noreferrer');
  };
  const failureMessage = `${failed} ${failed === 1 ? 'invoice could' : 'invoices could'} not be charged. ${canUpdateMethod ? 'Review your payment method.' : 'Contact a billing administrator to resolve the payment.'}`;
  if (!result && !error) return <PageLoading />;
  if (!error && total === 0 && !search && !status)
    return (
      <EmptyState
        icon={Receipt}
        title="No Invoices Yet"
        subtitle="Your invoices will appear here once issued."
      />
    );

  return (
    <div className="flex w-full min-w-0 flex-1 flex-col">
      <div className="flex-1 space-y-6 pt-4 md:pt-8">
        {overview && (
          <div className="space-y-6">
            {!!failed &&
              (canUpdateMethod ? (
                <ActionNotification
                  kind="error"
                  title="Payment Failed"
                  subtitle={failureMessage}
                  actionButtonLabel="Update Payment Method"
                  onActionButtonClick={onUpdateMethod}
                  inline
                />
              ) : (
                <Notification
                  kind="error"
                  title="Payment Failed"
                  subtitle={failureMessage}
                />
              ))}
            <div className="grid min-w-0 grid-cols-[repeat(auto-fill,min(100%,16rem))] gap-4">
              <MetricCard
                label="Paid This Year"
                description="Paid invoice totals for the current calendar year, grouped by currency."
                value={
                  overview.paidthisyearList.length
                    ? overview.paidthisyearList
                        .map(formatBillingAmount)
                        .join(' / ')
                    : 'No paid invoices'
                }
              />
              <MetricCard
                label="Outstanding"
                description="Unpaid invoice balances, grouped by currency."
                value={
                  overview.outstandingList.length
                    ? overview.outstandingList
                        .map(item => formatBillingAmount(item.amountremaining))
                        .join(' / ')
                    : 'No outstanding invoices'
                }
              >
                {overview.outstandingList.length > 0 && (
                  <Text as="p" variant="label-01" className="mt-2 text-muted">
                    {overview.outstandingList.reduce(
                      (sum, item) => sum + item.invoicecount,
                      0,
                    )}{' '}
                    unpaid invoices
                  </Text>
                )}
              </MetricCard>
              <MetricCard
                label="Next Invoice"
                description="The next invoice date reported for this organization."
                value={
                  overview?.upcominginvoice?.expectedat
                    ? formatBillingDate(overview.upcominginvoice.expectedat)
                    : overview?.upcominginvoicestate === 'NONE'
                      ? 'Not scheduled'
                      : 'Unavailable'
                }
              />
            </div>
          </div>
        )}
        <section aria-label="Invoices" className="min-w-0 space-y-4">
          <Text as="h2" variant="heading-02">
            Invoices
          </Text>
          <div className="flex min-w-0 flex-1 flex-col">
            <TableContainer>
              <TableToolbar size="lg" aria-label="Invoice Toolbar">
                <TableToolbarContent>
                  <TableToolbarSearch
                    persistent
                    placeholder="Search invoice number"
                    labelText="Search Invoices"
                    value={search}
                    onChange={event => {
                      setSearch(event ? event.target.value : '');
                      setPage(1);
                    }}
                  />
                  <div className="w-48 shrink-0">
                    <Dropdown
                      id="invoice-status"
                      titleText="Invoice Status"
                      hideLabel
                      label="All Statuses"
                      items={statuses}
                      itemToString={item =>
                        item ? billingStatusLabel(item) : 'All Statuses'
                      }
                      selectedItem={status}
                      onChange={({ selectedItem }) => {
                        setStatus(selectedItem || '');
                        setPage(1);
                      }}
                    />
                  </div>
                </TableToolbarContent>
              </TableToolbar>
              {error ? (
                <EmptyState
                  title="Unable to Load Invoices"
                  subtitle={error}
                  action="Retry"
                  onAction={() => setReload(value => value + 1)}
                />
              ) : total === undefined ? (
                <PageLoading />
              ) : visible.length ? (
                <div
                  className="relative overflow-x-auto"
                  role="region"
                  aria-label="Invoice Table"
                  tabIndex={0}
                >
                  <div className="min-w-[56rem]">
                    <Table aria-label="Invoices" size="lg">
                      <TableHead>
                        <TableRow>
                          <TableHeader>Invoice</TableHeader>
                          <TableHeader>Billing Period</TableHeader>
                          <TableHeader>Issued</TableHeader>
                          <TableHeader>Plan</TableHeader>
                          <TableHeader>Amount</TableHeader>
                          <TableHeader>Status</TableHeader>
                          <TableHeader>
                            <span className="sr-only">Actions</span>
                          </TableHeader>
                        </TableRow>
                      </TableHead>
                      <TableBody>
                        {visible.map(item => (
                          <TableRow key={item.id}>
                            <TableCell>
                              <GhostButton
                                size="sm"
                                aria-label={`View Invoice ${item.number || item.id}`}
                                onClick={event => {
                                  invoiceLauncher.current = event.currentTarget;
                                  setSelected(item);
                                }}
                              >
                                {item.number || item.id}
                              </GhostButton>
                            </TableCell>
                            <TableCell>
                              {formatBillingPeriod(
                                item.periodstart,
                                item.periodend,
                              )}
                            </TableCell>
                            <TableCell>
                              {formatBillingDate(item.issuedat)}
                            </TableCell>
                            <TableCell>
                              {item.planname || 'Unavailable'}
                            </TableCell>
                            <TableCell>
                              <Text
                                variant="body-compact-01"
                                className="whitespace-nowrap tabular-nums"
                              >
                                {formatBillingAmount(item.total)}
                              </Text>
                            </TableCell>
                            <TableCell>
                              <Tag
                                type={
                                  item.status === 'PAID'
                                    ? 'green'
                                    : item.status === 'PAYMENT_FAILED'
                                      ? 'red'
                                      : item.status === 'OPEN'
                                        ? 'blue'
                                        : 'gray'
                                }
                              >
                                {billingStatusLabel(item.status)}
                              </Tag>
                            </TableCell>
                            <TableCell>
                              <IconOnlyButton
                                kind="ghost"
                                size="sm"
                                renderIcon={Download}
                                iconDescription={`Download Invoice ${item.number || item.id}`}
                                disabled={!billingHttpsUrl(item.invoicepdfurl)}
                                onClick={() => download(item)}
                              />
                            </TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  </div>
                </div>
              ) : (
                <EmptyState
                  icon={Receipt}
                  title={
                    search || status
                      ? 'No Matching Invoices'
                      : 'No Invoices Yet'
                  }
                  subtitle={
                    search || status
                      ? 'Try another invoice number or status.'
                      : 'Your invoices will appear here once issued.'
                  }
                />
              )}
            </TableContainer>
          </div>
        </section>
      </div>
      <nav aria-label="Invoice Pagination" className="shrink-0">
        {total !== undefined && !error && (
          <Pagination
            page={page}
            pageSize={pageSize}
            pageSizes={[10, 20, 50]}
            totalItems={total}
            onChange={({ page: nextPage, pageSize: nextSize }) => {
              setPage(nextSize === pageSize ? nextPage : 1);
              setPageSize(nextSize);
            }}
          />
        )}
      </nav>
      {selected && (
        <Modal
          open
          size="sm"
          onClose={closeInvoice}
          aria-label={`Invoice ${selected.number || selected.id}`}
          selectorPrimaryFocus={
            billingHttpsUrl(selected.invoicepdfurl)
              ? '#invoice-download'
              : '#invoice-close'
          }
        >
          <ModalHeader
            title={`Invoice ${selected.number || selected.id}`}
            onClose={closeInvoice}
          />
          <ModalBody>
            <dl className="space-y-4">
              {[
                [
                  'Billing Period',
                  formatBillingPeriod(selected.periodstart, selected.periodend),
                ],
                ['Issued', formatBillingDate(selected.issuedat)],
                ['Plan', selected.planname || 'Unavailable'],
                ['Subtotal', formatBillingAmount(selected.subtotal)],
                [
                  'Tax',
                  selected.taxstatus === 'CALCULATED'
                    ? formatBillingAmount(selected.tax)
                    : billingStatusLabel(selected.taxstatus),
                ],
                ['Total', formatBillingAmount(selected.total)],
                ['Status', billingStatusLabel(selected.status)],
              ].map(([label, value]) => (
                <div key={label} className="flex justify-between gap-4">
                  <Text as="dt" variant="body-01" className="text-muted">
                    {label}
                  </Text>
                  <Text as="dd" variant="body-01">
                    {value}
                  </Text>
                </div>
              ))}
            </dl>
          </ModalBody>
          <ModalFooter>
            <SecondaryButton
              id="invoice-close"
              size="lg"
              onClick={closeInvoice}
            >
              Close
            </SecondaryButton>
            <PrimaryButton
              id="invoice-download"
              size="lg"
              renderIcon={Download}
              disabled={!billingHttpsUrl(selected.invoicepdfurl)}
              onClick={() => download(selected)}
            >
              Download Invoice
            </PrimaryButton>
          </ModalFooter>
        </Modal>
      )}
    </div>
  );
}
