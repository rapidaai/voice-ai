import { useEffect, useId, useState } from 'react';
import { Text } from '@/app/components/ui/primitives';
import { MetricCard } from '@/app/components/ui/composites/metric-card';
import {
  ActionNotification,
  EmptyState,
  PageLoading,
} from '@/app/components/ui/feedback';
import type { BillingAuth } from '@/clients/billing.client';
import {
  getOrganizationUsageSummary,
  type UsageTotal,
} from '@/clients/product-usage.client';
import { formatUsageTotal, usageTypeLabels } from './billing';
import { UsagePeriodSelect } from './usage-period-select';

export function PackageUsage({
  auth,
  period,
  onPeriodChange,
}: {
  auth: BillingAuth;
  period: number;
  onPeriodChange: (period: number) => void;
}) {
  const id = useId();
  const [today] = useState(() => new Date());
  const [retry, setRetry] = useState(0);
  const [result, setResult] = useState<{
    key: string;
    rows: UsageTotal[];
    error?: string;
  }>();
  const month = new Date(
    Date.UTC(today.getUTCFullYear(), today.getUTCMonth() - period, 1),
  );
  const monthLabel = month.toLocaleDateString('en-US', {
    month: 'long',
    year: 'numeric',
    timeZone: 'UTC',
  });
  const fromDate = month.toISOString();
  const toDate = new Date(
    Date.UTC(today.getUTCFullYear(), today.getUTCMonth() - period + 1, 1),
  ).toISOString();
  const { organizationId, userId, token } = auth;
  const key = JSON.stringify([
    organizationId,
    userId,
    token,
    fromDate,
    toDate,
    retry,
  ]);
  const current = result?.key === key ? result : undefined;
  useEffect(() => {
    let active = true;
    getOrganizationUsageSummary({
      auth: { organizationId, userId, token },
      fromDate,
      toDate,
    })
      .then(response => {
        if (!active) return;
        if (!response.getSuccess()) {
          setResult({
            key,
            rows: [],
            error:
              response.getError()?.getHumanmessage() ||
              'Unable to load usage. Please try again.',
          });
          return;
        }
        const totals = new Map<string, UsageTotal>();
        for (const row of response.toObject().dataList) {
          const group = JSON.stringify([row.usagetype, row.unit]);
          const total = totals.get(group);
          if (total) {
            total.total += row.total;
            total.eventcount += row.eventcount;
          } else totals.set(group, { ...row });
        }
        setResult({ key, rows: Array.from(totals.values()) });
      })
      .catch(() => {
        if (active)
          setResult({
            key,
            rows: [],
            error: 'Unable to load usage. Please try again.',
          });
      });
    return () => {
      active = false;
    };
  }, [key, organizationId, userId, token, fromDate, toDate]);

  return (
    <section aria-labelledby={`${id}-usage`} className="min-w-0 space-y-4">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <Text as="h2" id={`${id}-usage`} variant="heading-02">
            Usage This Period
          </Text>
          <Text as="p" variant="body-01" className="mt-2 text-muted">
            {monthLabel}. Processing time by service, separate from connected
            call minutes.
          </Text>
        </div>
        <div className="w-full sm:w-52">
          <UsagePeriodSelect value={period} onChange={onPeriodChange} />
        </div>
      </div>
      {!current ? (
        <PageLoading />
      ) : current.error ? (
        <ActionNotification
          kind="error"
          title="Unable to Load Usage"
          subtitle={current.error}
          actionButtonLabel="Retry"
          onActionButtonClick={() => setRetry(value => value + 1)}
          inline
        />
      ) : current.rows.length ? (
        <div
          role="group"
          aria-label="Recorded Usage"
          className="grid min-w-0 grid-cols-[repeat(auto-fill,min(100%,16rem))] gap-4"
        >
          {current.rows.map(row => {
            const quantity = formatUsageTotal(row);
            return (
              <MetricCard
                key={JSON.stringify([row.usagetype, row.unit])}
                label={usageTypeLabels[row.usagetype] || row.usagetype}
                description="Recorded processing time across this organization's projects for the selected period."
                value={quantity.value}
                unit={quantity.unit}
              >
                <Text as="p" variant="label-01" className="mt-2 text-muted">
                  {row.eventcount.toLocaleString()} recorded{' '}
                  {row.eventcount === 1 ? 'event' : 'events'}
                </Text>
              </MetricCard>
            );
          })}
        </div>
      ) : (
        <EmptyState
          title="No Usage Recorded"
          subtitle={`No usage was recorded in ${monthLabel}.`}
        />
      )}
    </section>
  );
}
