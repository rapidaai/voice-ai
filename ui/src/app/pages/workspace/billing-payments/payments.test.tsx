import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Payments } from './payments';
import { billingOverview, scalePlan } from './billing.test-fixtures';

const defaults = {
  overview: billingOverview,
  canUpdateMethod: false,
  canManageBilling: false,
  onUpdateMethod: jest.fn(),
  onManageBilling: jest.fn(),
  children: <section aria-label="Usage This Period">Usage cards</section>,
};

describe('Billing overview', () => {
  it('preserves section order and uses the server payment, contact, plan and invoice', async () => {
    const user = userEvent.setup();
    const onUpdateMethod = jest.fn();
    render(
      <Payments
        {...defaults}
        canUpdateMethod
        onUpdateMethod={onUpdateMethod}
        overview={{
          ...billingOverview,
          subscription: {
            ...billingOverview.subscription!,
            billingplanid: scalePlan.id,
            plan: scalePlan,
            subscriptionstate: 'ACTIVE',
            currentperiodend: { seconds: 1735689600, nanos: 0 },
          },
          defaultpaymentmethod: {
            type: 'CARD',
            brand: 'Visa',
            last4: '1234',
            expmonth: 8,
            expyear: 2028,
            displaylabel: '',
          },
          upcominginvoice: {
            subtotal: { amountminor: 50000, currency: 'usd' },
            tax: { amountminor: 0, currency: 'usd' },
            total: { amountminor: 50000, currency: 'usd' },
            taxstatus: 'CALCULATED',
            linesList: [],
          },
        }}
      />,
    );
    expect(
      screen
        .getAllByRole('region')
        .map(item => item.getAttribute('aria-label')),
    ).toEqual([
      'Usage This Period',
      'Payment Method',
      'Current Plan',
      'Upcoming Invoice',
    ]);
    expect(
      screen.getByRole('region', { name: 'Current Plan' }),
    ).toHaveTextContent('Scale');
    expect(
      within(screen.getByRole('region', { name: 'Current Plan' })).getByText(
        'Active',
        { exact: true },
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('region', { name: 'Current Plan' }),
    ).toHaveTextContent('Current period ends Jan 1, 2025');
    expect(
      screen.getByRole('region', { name: 'Payment Method' }),
    ).toHaveTextContent('Visa ending in 1234');
    expect(
      screen.getByRole('region', { name: 'Payment Method' }),
    ).toHaveTextContent('Finance Team');
    expect(
      screen.getByRole('region', { name: 'Payment Method' }),
    ).toHaveTextContent('finance@example.com');
    const tax = within(
      screen.getByRole('region', { name: 'Upcoming Invoice' }),
    ).getByText('Tax').parentElement;
    expect(tax).toHaveTextContent('USD 0.00');
    await user.click(
      screen.getByRole('button', { name: 'Update Payment Method' }),
    );
    expect(onUpdateMethod).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('region', { name: 'Payment Method' })).toHaveClass(
      'max-w-[48rem]',
    );
  });

  it('keeps unknown details unavailable and hosted actions disabled', () => {
    render(<Payments {...defaults} />);
    expect(
      screen.getByRole('region', { name: 'Payment Method' }),
    ).toHaveTextContent('Payment method unavailable');
    expect(
      screen.getByRole('region', { name: 'Current Plan' }),
    ).toHaveTextContent('Renewal date unavailable.');
    expect(
      screen.getByRole('region', { name: 'Current Plan' }),
    ).toHaveTextContent('Current Package');
    expect(
      screen.queryByText('Unlinked', { exact: true }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole('region', { name: 'Upcoming Invoice' }),
    ).toHaveTextContent('Upcoming invoice unavailable');
    expect(
      screen.getByRole('region', { name: 'Upcoming Invoice' }),
    ).not.toHaveTextContent('USD 0.00');
    expect(
      screen.getByRole('button', { name: 'Update Payment Method' }),
    ).toBeDisabled();
    expect(
      screen.getByRole('button', { name: 'Manage Billing' }),
    ).toBeDisabled();
    expect(
      screen.queryByText(/4242|2027|Calculated at issue/),
    ).not.toBeInTheDocument();
  });

  it('shows masked non-card details without invented card fields', () => {
    render(
      <Payments
        {...defaults}
        overview={{
          ...billingOverview,
          defaultpaymentmethod: {
            type: 'UPI',
            displaylabel: 'm***@bank',
            brand: '',
            last4: '',
            expmonth: 0,
            expyear: 0,
          },
        }}
      />,
    );
    const method = screen.getByRole('region', { name: 'Payment Method' });
    expect(method).toHaveTextContent('m***@bank');
    expect(method).not.toHaveTextContent(/Expires|ending in/);
  });
});
