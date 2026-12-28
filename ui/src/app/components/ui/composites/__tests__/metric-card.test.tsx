import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import '@testing-library/jest-dom';
import { MetricCard } from '../metric-card';

describe('MetricCard', () => {
  it('renders detailed content without an empty value or information action', () => {
    render(
      <MetricCard
        label="Sources"
        contentClassName="p-6"
        className="xl:col-span-2"
      >
        <table aria-label="Sources">
          <tbody>
            <tr>
              <td>Web</td>
              <td>8 sessions</td>
            </tr>
          </tbody>
        </table>
      </MetricCard>,
    );
    const card = screen.getByRole('article', { name: 'Sources' });
    expect(
      within(card).getByRole('table', { name: 'Sources' }),
    ).toBeInTheDocument();
    expect(card).toHaveClass('xl:col-span-2');
    expect(card.querySelector('[data-metric-card-body]')).toHaveClass('p-6');
    expect(card.querySelector('[data-metric-card-value]')).toBeNull();
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });

  it('renders a named metric with its unit, caption, and information', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    render(
      <MetricCard
        label="Latency"
        description="Average response time."
        value="150"
        unit="ms"
      >
        <p>Over the selected period</p>
      </MetricCard>,
    );

    const card = screen.getByRole('article', { name: 'Latency' });
    expect(within(card).getByText('150')).toBeInTheDocument();
    expect(within(card).getByText('ms')).toBeInTheDocument();
    expect(
      within(card).getByText('Over the selected period'),
    ).toBeInTheDocument();
    const information = within(card).getByRole('button', {
      name: 'Latency information',
    });
    await user.click(information);
    expect(information).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText('Average response time.')).toBeInTheDocument();
  });

  it('preserves a custom action while loading and reveals values when ready', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    const onOpenSessions = jest.fn();
    const props = {
      label: 'Sessions',
      description: 'Sessions for this assistant.',
      valueLabel: 'Total sessions',
      value: '100',
      action: <button onClick={onOpenSessions}>Open sessions</button>,
      children: <p>3 active, 77 completed</p>,
    };
    const { rerender } = render(<MetricCard {...props} isLoading />);
    const card = screen.getByRole('article', { name: 'Sessions' });

    expect(card).toHaveAttribute('aria-busy', 'true');
    expect(screen.queryByText('100')).not.toBeInTheDocument();
    expect(screen.queryByText('Total sessions')).not.toBeInTheDocument();
    expect(
      screen.queryByText('3 active, 77 completed'),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Sessions information' }),
    ).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Open sessions' }));
    expect(onOpenSessions).toHaveBeenCalledTimes(1);

    rerender(<MetricCard {...props} isLoading={false} />);
    expect(card).not.toHaveAttribute('aria-busy', 'true');
    expect(within(card).getByText('Total sessions')).toBeInTheDocument();
    expect(within(card).getByText('100')).toBeInTheDocument();
    expect(
      within(card).getByText('3 active, 77 completed'),
    ).toBeInTheDocument();
  });
});
