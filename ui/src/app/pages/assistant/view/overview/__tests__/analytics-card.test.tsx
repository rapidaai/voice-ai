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
      level: 3,
      name: 'Session details',
    });
    const header = heading.parentElement?.parentElement;
    const card = header?.parentElement;
    const body = card?.children[1];

    expect(heading).toHaveClass(
      'font-sans',
      'text-[0.875rem]',
      'font-[600]',
      'text-foreground',
    );
    expect(header).toHaveClass('h-12', 'shrink-0');
    expect(card).toHaveClass('!flex', 'flex-col', '!rounded-none');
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
      level: 3,
      name: 'Sessions',
    });
    const body =
      heading.parentElement?.parentElement?.parentElement?.children[1];

    expect(heading.parentElement?.parentElement).toHaveClass('h-10');
    expect(body).toHaveClass('p-4');
    expect(
      screen.getByRole('button', { name: 'Open sessions' }),
    ).toBeInTheDocument();
  });
});
