import { type ReactNode } from 'react';
import { Edit, Wallet } from '@carbon/icons-react';
import { Tag } from '@/app/components/ui/primitives/tag';
import {
  BaseCard,
  Divider,
  IconOnlyButton,
  Text,
  TertiaryButton,
} from '@/app/components/ui/primitives';
import type { BillingOverview } from '@/clients/billing.client';
import {
  billingPlanPrice,
  billingStatusLabel,
  formatBillingAmount,
  formatBillingDate,
  formatBillingPeriod,
} from './billing';

export function Payments({
  overview,
  canUpdateMethod,
  canManageBilling,
  onUpdateMethod,
  onManageBilling,
  children,
}: {
  overview?: BillingOverview;
  canUpdateMethod: boolean;
  canManageBilling: boolean;
  onUpdateMethod: () => void;
  onManageBilling: () => void;
  children: ReactNode;
}) {
  const subscription = overview?.subscription;
  const plan = subscription?.plan;
  const payment = overview?.defaultpaymentmethod;
  const contact = overview?.billingdetails;
  const upcoming = overview?.upcominginvoice;
  const paymentLabel =
    payment?.type === 'CARD'
      ? payment.brand && payment.last4
        ? `${payment.brand} ending in ${payment.last4}`
        : 'Card details unavailable'
      : payment?.displaylabel || 'Payment method unavailable';
  const planDetails = [
    [
      'Current Period',
      formatBillingPeriod(
        subscription?.currentperiodstart,
        subscription?.currentperiodend,
      ),
    ],
    ['Billing Interval', billingStatusLabel(subscription?.billinginterval)],
  ];
  return (
    <div className="min-w-0 space-y-6">
      {children}
      <Divider />
      <section
        aria-label="Payment Method"
        className="grid w-full max-w-[48rem] gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]"
      >
        <header>
          <Text as="h2" variant="heading-02">
            Payment Method
          </Text>
          <Text as="p" variant="body-01" className="mt-2 text-muted">
            Your saved payment method and organization billing contact.
          </Text>
        </header>
        <BaseCard className="min-w-0 self-start">
          <div className="flex items-center gap-4">
            <Wallet size={24} aria-hidden="true" />
            <div className="min-w-0 flex-1">
              <Text as="p" variant="body-02">
                {paymentLabel}
              </Text>
              {payment?.type === 'CARD' &&
                payment.expmonth >= 1 &&
                payment.expmonth <= 12 &&
                payment.expyear > 0 && (
                  <Text as="p" variant="body-01" className="mt-1 text-muted">
                    Expires {String(payment.expmonth).padStart(2, '0')}/
                    {payment.expyear}
                  </Text>
                )}
            </div>
            <IconOnlyButton
              kind="ghost"
              size="md"
              renderIcon={Edit}
              iconDescription="Update Payment Method"
              disabled={!canUpdateMethod}
              onClick={onUpdateMethod}
            />
          </div>
          <div className="mt-4 border-t border-border-subtle pt-4">
            <Text as="p" variant="label-01" className="text-muted">
              Organization Billing Contact
            </Text>
            <Text as="p" variant="body-01" className="mt-1">
              {[contact?.name, contact?.email, contact?.phone]
                .filter(Boolean)
                .join(' · ') || 'Unavailable'}
            </Text>
          </div>
        </BaseCard>
      </section>
      <Divider />
      <div className="grid w-full max-w-[56rem] min-w-0 grid-cols-[repeat(auto-fit,minmax(min(100%,20rem),1fr))] gap-4">
        <BaseCard className="min-w-0">
          <section aria-label="Current Plan" className="space-y-4">
            <Text as="h2" variant="heading-02">
              Current Plan
            </Text>
            <div className="space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex flex-wrap items-center gap-2">
                  <Text as="p" variant="heading-03">
                    {plan?.name || 'Unavailable'}
                  </Text>
                  <Tag
                    type={
                      subscription?.subscriptionstate === 'ACTIVE'
                        ? 'green'
                        : 'gray'
                    }
                  >
                    {subscription?.subscriptionstate === 'UNLINKED'
                      ? 'Current Package'
                      : billingStatusLabel(subscription?.subscriptionstate)}
                  </Tag>
                </div>
                <div className="flex flex-wrap items-baseline gap-2">
                  <Text as="p" variant="heading-04">
                    {billingPlanPrice(plan, subscription?.billinginterval)}
                  </Text>
                  {plan && (
                    <Text as="p" variant="label-01" className="text-muted">
                      {subscription?.billinginterval === 'yearly'
                        ? 'per year'
                        : subscription?.billinginterval === 'monthly'
                          ? 'per month'
                          : ''}
                    </Text>
                  )}
                </div>
              </div>
              <Text as="p" variant="body-01" className="text-muted">
                {subscription?.currentperiodend
                  ? `${subscription.cancelatperiodend ? 'Cancellation scheduled for' : 'Current period ends'} ${formatBillingDate(subscription.currentperiodend)}`
                  : 'Renewal date unavailable.'}
              </Text>
              <dl className="space-y-2">
                {planDetails.map(([label, value]) => (
                  <div
                    key={label}
                    className="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)] gap-3"
                  >
                    <Text as="dt" variant="body-01" className="text-muted">
                      {label}
                    </Text>
                    <Text as="dd" variant="body-01">
                      {value}
                    </Text>
                  </div>
                ))}
              </dl>
              <TertiaryButton
                size="sm"
                disabled={!canManageBilling}
                onClick={onManageBilling}
              >
                Manage Billing
              </TertiaryButton>
            </div>
          </section>
        </BaseCard>
        <BaseCard className="min-w-0">
          <section
            aria-label="Upcoming Invoice"
            className="flex h-full flex-col gap-4"
          >
            <header>
              <Text as="h2" variant="heading-02">
                Upcoming Invoice
              </Text>
              <Text as="p" variant="body-01" className="mt-1 text-muted">
                {upcoming?.expectedat
                  ? `Expected ${formatBillingDate(upcoming.expectedat)}`
                  : overview?.upcominginvoicestate === 'NONE'
                    ? 'No scheduled invoice'
                    : 'Upcoming invoice unavailable'}
              </Text>
            </header>
            {upcoming ? (
              <dl className="space-y-2">
                {[
                  ['Subtotal', formatBillingAmount(upcoming.subtotal)],
                  [
                    'Tax',
                    upcoming.taxstatus === 'CALCULATED'
                      ? formatBillingAmount(upcoming.tax)
                      : billingStatusLabel(upcoming.taxstatus),
                  ],
                  ['Total', formatBillingAmount(upcoming.total)],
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
            ) : (
              <Text as="p" variant="body-01" className="text-muted">
                An invoice estimate will appear when one is available.
              </Text>
            )}
          </section>
        </BaseCard>
      </div>
      <Divider />
    </div>
  );
}
