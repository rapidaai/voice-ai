import '@/test-utils/carbon-layout';
import { render, screen, within } from '@testing-library/react';
import { CarbonFeatureFlags } from '@/app/components/app-shell/carbon-feature-flags';
import { Packages } from './packages';
import { launchPlan, scalePlan } from './billing.test-fixtures';

const defaults = {
  canManage: true,
  canCheckout: false,
  canUpdateSubscription: false,
  onSelect: jest.fn(),
};

it('uses the same card grid for every published package without the retired Free offer', () => {
  render(
    <Packages
      {...defaults}
      selected="old-free"
      plans={[
        {
          ...launchPlan,
          id: 'old-free',
          slug: 'free',
          name: 'Free',
          isdefault: false,
        },
        launchPlan,
        scalePlan,
        { ...scalePlan, id: '300', slug: 'grow', name: 'Grow' },
        { ...scalePlan, id: '400', slug: 'enterprise', name: 'Enterprise' },
      ]}
    />,
    { wrapper: CarbonFeatureFlags },
  );
  expect(
    screen.queryByRole('region', { name: 'Free Package' }),
  ).not.toBeInTheDocument();
  expect(screen.getAllByRole('region', { name: / Package$/ })).toHaveLength(4);
  const enterprise = screen.getByRole('region', { name: 'Enterprise Package' });
  expect(enterprise.parentElement).toBe(
    screen.getByRole('region', { name: 'Launch Package' }).parentElement,
  );
  expect(
    within(enterprise).getByRole('link', { name: 'Contact Sales' }),
  ).toBeInTheDocument();
  expect(
    within(enterprise).getByText('Commercial terms by agreement'),
  ).toBeInTheDocument();
  expect(screen.queryByText('Current Package')).not.toBeInTheDocument();
});

it('does not publish inactive or retired plans as purchasable packages', () => {
  render(
    <Packages
      {...defaults}
      plans={[
        { ...launchPlan, slug: 'free', isdefault: false },
        { ...scalePlan, isactive: false },
      ]}
    />,
    { wrapper: CarbonFeatureFlags },
  );
  expect(screen.getByText('No Packages Available')).toBeInTheDocument();
  expect(
    screen.queryByRole('button', { name: /Upgrade/ }),
  ).not.toBeInTheDocument();
});

it('keeps the current Enterprise package selected and its action disabled', () => {
  render(
    <Packages
      {...defaults}
      selected="400"
      plans={[
        { ...scalePlan, id: '400', slug: 'enterprise', name: 'Enterprise' },
      ]}
    />,
    { wrapper: CarbonFeatureFlags },
  );
  const enterprise = screen.getByRole('region', { name: 'Enterprise Package' });
  expect(
    within(enterprise).getByRole('button', { name: 'Current Package' }),
  ).toBeDisabled();
  expect(
    within(enterprise).queryByRole('link', { name: 'Contact Sales' }),
  ).not.toBeInTheDocument();
});

it('requires billing management access for the Enterprise contact action', () => {
  render(
    <Packages
      {...defaults}
      canManage={false}
      plans={[
        { ...scalePlan, id: '400', slug: 'enterprise', name: 'Enterprise' },
      ]}
    />,
    { wrapper: CarbonFeatureFlags },
  );
  expect(screen.getByRole('button', { name: 'Contact Sales' })).toBeDisabled();
  expect(
    screen.queryByRole('link', { name: 'Contact Sales' }),
  ).not.toBeInTheDocument();
});
