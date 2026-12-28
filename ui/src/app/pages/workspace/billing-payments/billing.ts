import type { BillingMoney, BillingPlan } from '@/clients/billing.client';
import type { UsageTotal } from '@/clients/product-usage.client';

export const usageTypeLabels: Record<string, string> = {
  llm_duration: 'LLM Processing',
  stt_duration: 'Speech Recognition',
  tts_duration: 'Speech Synthesis',
  vad_duration: 'Voice Activity Detection',
  eos_duration: 'End of Speech Detection',
  denoise_duration: 'Noise Reduction',
};

export const formatUsageTotal = (usage: Pick<UsageTotal, 'total' | 'unit'>) => {
  const quantity =
    usage.unit === 'nanosecond' ? usage.total / 1e9 : usage.total;
  return {
    value:
      quantity > 0 && quantity < 0.001
        ? '<0.001'
        : quantity.toLocaleString('en-US', { maximumFractionDigits: 3 }),
    unit: usage.unit === 'nanosecond' ? 'seconds' : usage.unit,
  };
};

export const salesBookingUrl =
  'https://cal.com/prashant-srivastav-u8duzh/30min';

export const formatBillingAmount = (money?: BillingMoney) => {
  if (
    !money ||
    !Number.isSafeInteger(money.amountminor) ||
    !/^[a-z]{3}$/i.test(money.currency)
  )
    return 'Unavailable';
  try {
    const format = new Intl.NumberFormat('en-US', {
      style: 'currency',
      currency: money.currency.toUpperCase(),
      currencyDisplay: 'code',
    });
    const decimals = format.resolvedOptions().maximumFractionDigits ?? 2;
    return format.format(money.amountminor / 10 ** decimals);
  } catch {
    return 'Unavailable';
  }
};

export const formatBillingDate = (timestamp?: {
  seconds: number;
  nanos: number;
}) => {
  if (
    !timestamp ||
    !Number.isFinite(timestamp.seconds) ||
    timestamp.seconds <= 0
  )
    return 'Unavailable';
  const date = new Date(timestamp.seconds * 1000);
  return Number.isNaN(date.getTime())
    ? 'Unavailable'
    : date.toLocaleDateString('en-US', {
        month: 'short',
        day: 'numeric',
        year: 'numeric',
        timeZone: 'UTC',
      });
};

export const formatBillingPeriod = (
  start?: { seconds: number; nanos: number },
  end?: { seconds: number; nanos: number },
) =>
  start && end
    ? `${formatBillingDate(start)} to ${formatBillingDate(end)}`
    : 'Unavailable';

export const formatPackageAllowance = (
  quota?: BillingPlan['quotasList'][number],
) => {
  if (!quota) return 'Unavailable';
  switch (quota.allowancekind) {
    case 'UNLIMITED':
      return 'Unlimited';
    case 'CUSTOM':
      return 'Custom';
    case 'STARTER':
      return 'Starter';
    case 'LIMITED':
      return Number.isSafeInteger(quota.quotalimit) && quota.quotalimit >= 0
        ? quota.quotalimit.toLocaleString('en-US')
        : 'Unavailable';
    default:
      return 'Unavailable';
  }
};

export const billingPlanPrice = (plan?: BillingPlan, interval = 'monthly') => {
  if (!plan) return 'Unavailable';
  if (plan.slug === 'enterprise') return 'Contact Sales';
  return formatBillingAmount({
    amountminor: interval === 'yearly' ? plan.priceyearly : plan.pricemonthly,
    currency: plan.currency,
  });
};

export const billingStatusLabel = (status?: string) =>
  status
    ? status
        .toLowerCase()
        .replaceAll('_', ' ')
        .replace(/^./, value => value.toUpperCase())
    : 'Unavailable';
