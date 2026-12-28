import { Checkmark } from '@carbon/icons-react';
import { Tag } from '@/app/components/ui/primitives/tag';
import {
  BaseCard,
  PrimaryButton,
  TertiaryButton,
  Text,
} from '@/app/components/ui/primitives';
import { EmptyState } from '@/app/components/ui/feedback';
import type { BillingPlan } from '@/clients/billing.client';
import {
  billingPlanPrice,
  formatPackageAllowance,
  salesBookingUrl,
} from './billing';

export function Packages({
  plans,
  selected,
  canManage,
  canCheckout,
  canUpdateSubscription,
  onSelect,
}: {
  plans: BillingPlan[];
  selected?: string;
  canManage: boolean;
  canCheckout: boolean;
  canUpdateSubscription: boolean;
  onSelect: (plan: BillingPlan) => void;
}) {
  const packages = plans.filter(
    plan =>
      plan.isactive &&
      ['launch', 'scale', 'grow', 'enterprise'].includes(plan.slug),
  );
  return (
    <section aria-labelledby="packages-heading" className="min-w-0 space-y-4">
      <div>
        <Text as="h2" id="packages-heading" variant="heading-02">
          Packages
        </Text>
        <Text as="p" variant="body-01" className="mt-2 text-muted">
          Published plans and allowances for your organization.
        </Text>
      </div>
      {!packages.length && (
        <EmptyState
          title="No Packages Available"
          subtitle="The billing catalog has no plans to display."
        />
      )}
      <div className="grid min-w-0 grid-cols-[repeat(auto-fill,min(100%,16rem))] gap-4">
        {packages.map(item => {
          const isCurrent = item.id === selected;
          const sales = item.slug === 'grow' || item.slug === 'enterprise';
          const canSelect =
            canManage &&
            item.isactive &&
            !isCurrent &&
            item.slug === 'scale' &&
            (canCheckout || canUpdateSubscription);
          const PackageAction =
            item.slug === 'scale' && !isCurrent
              ? PrimaryButton
              : TertiaryButton;
          return (
            <BaseCard
              key={item.id}
              className="min-w-0"
              role="region"
              aria-label={`${item.name} Package`}
            >
              <div className="flex flex-col items-start gap-2">
                <Text as="h3" variant="heading-03">
                  {item.name}
                </Text>
                <Tag type={isCurrent ? 'blue' : 'gray'}>
                  {isCurrent
                    ? 'Current Package'
                    : item.isdefault
                      ? 'Default Package'
                      : item.isactive
                        ? 'Available Plan'
                        : 'Inactive Plan'}
                </Tag>
              </div>
              <div className="mt-4">
                <Text as="p" variant="heading-04">
                  {billingPlanPrice(item)}
                </Text>
                <Text as="p" variant="label-01" className="mt-1 text-muted">
                  {item.slug === 'enterprise'
                    ? 'Commercial terms by agreement'
                    : 'per month'}
                </Text>
              </div>
              <Text
                as="p"
                variant="body-01"
                className="my-4 min-h-20 text-muted"
              >
                {item.description}
              </Text>
              <div>
                {sales && !isCurrent ? (
                  <TertiaryButton
                    size="md"
                    className="w-full! max-w-none!"
                    href={
                      canManage && item.isactive ? salesBookingUrl : undefined
                    }
                    target="_blank"
                    rel="noopener noreferrer"
                    disabled={!canManage || !item.isactive}
                  >
                    {item.slug === 'grow' ? 'Book a Demo' : 'Contact Sales'}
                  </TertiaryButton>
                ) : (
                  <PackageAction
                    size="md"
                    className="w-full! max-w-none!"
                    disabled={!canSelect}
                    onClick={() => onSelect(item)}
                  >
                    {isCurrent
                      ? 'Current Package'
                      : canUpdateSubscription && item.slug === 'scale'
                        ? 'Manage Subscription'
                        : item.slug === 'scale'
                          ? `Upgrade to ${item.name}`
                          : item.isdefault
                            ? 'Default Package'
                            : 'Unavailable'}
                  </PackageAction>
                )}
              </div>
              <ul className="mt-4 space-y-2">
                {item.quotasList.map(quota => (
                  <li
                    key={quota.id || quota.resourcetype}
                    className="flex items-start gap-2"
                  >
                    <Checkmark
                      size={16}
                      aria-hidden="true"
                      className="mt-0.5 shrink-0 text-primary"
                    />
                    <Text variant="body-01" className="text-muted">
                      {quota.resourcetype.replaceAll('_', ' ')}:{' '}
                      {formatPackageAllowance(quota)}
                      {quota.allowancekind === 'LIMITED' &&
                      quota.unit &&
                      quota.unit !== 'count'
                        ? ` ${quota.unit}`
                        : ''}
                    </Text>
                  </li>
                ))}
              </ul>
            </BaseCard>
          );
        })}
      </div>
    </section>
  );
}
