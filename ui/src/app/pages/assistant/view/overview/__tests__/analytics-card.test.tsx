import React from 'react';
import { render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';

import { AnalyticsCard } from '../analytics-card';

describe('AnalyticsCard', () => {
  it('owns the standard dashboard header and body spacing', () => {
    render(
      <AnalyticsCard title="Session details" contentClassName="flex flex-col">
        <p>Card content</p>
      </AnalyticsCard>,
    );

    const heading = screen.getByRole('heading', {
      level: 2,
      name: 'Session details',
    });
    const header = heading.parentElement;
    const card = screen.getByRole('article', { name: 'Session details' });
    const body = card?.children[1];

    expect(heading).toHaveClass(
      'font-sans',
      'text-[0.875rem]',
      'font-[600]',
      'text-foreground',
    );
    expect(header).toHaveClass('h-10', 'shrink-0');
    expect(card).toHaveAttribute('data-metric-card');
    expect(card).toHaveClass('app-page-card', 'flex', 'flex-col');
    expect(card).not.toHaveClass('!rounded-none', '!bg-surface');
    expect(card.querySelector('[data-metric-card-value]')).toBeNull();
    expect(screen.getByText('Card content')).toBeInTheDocument();
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
    expect(body).toHaveClass('min-h-0', 'flex-1', 'p-6');
    expect(body?.firstElementChild).toHaveClass('h-full', 'flex', 'flex-col');
  });

  it('owns compact spacing and renders an optional action', () => {
    render(
      <AnalyticsCard
        title="Sessions"
        density="compact"
        action={<button type="button">Open sessions</button>}
      >
        Card content
      </AnalyticsCard>,
    );

    const heading = screen.getByRole('heading', {
      level: 2,
      name: 'Sessions',
    });
    const body = screen.getByRole('article', { name: 'Sessions' }).children[1];

    expect(heading.parentElement).toHaveClass('h-10');
    expect(body).toHaveClass('p-4');
    expect(
      screen.getByRole('button', { name: 'Open sessions' }),
    ).toBeInTheDocument();
  });
});
