import React from 'react';
import { act, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { PageHeader } from '../page-header';

let intersectionCallback: IntersectionObserverCallback;

describe('PageHeader', () => {
  beforeAll(() => {
    window.IntersectionObserver = class IntersectionObserver {
      readonly root = null;
      readonly rootMargin = '';
      readonly thresholds = [];

      constructor(callback: IntersectionObserverCallback) {
        intersectionCallback = callback;
      }

      observe() {}
      unobserve() {}
      disconnect() {}
      takeRecords() {
        return [];
      }
    };
  });

  it('renders the page context and actions', () => {
    render(
      <PageHeader
        title="Projects"
        description="Manage workspace projects."
        pageActions={<button type="button">Create project</button>}
      />,
    );

    expect(
      screen.getByRole('heading', { level: 1, name: 'Projects' }),
    ).toHaveClass('text-[1.25rem]', 'leading-[1.75rem]', 'font-[500]');
    expect(screen.getByText('Manage workspace projects.')).toHaveClass(
      'text-helper',
      'mt-2',
    );
    expect(
      screen.getByRole('button', { name: 'Create project' }),
    ).toBeInTheDocument();
  });

  it('applies an opt-in content boundary to regular and sticky content', () => {
    const { container } = render(
      <PageHeader
        title="Dashboard"
        contentClassName="mx-auto max-w-[1200px]"
      />,
    );

    expect(container.querySelector('[data-page-header-content]')).toHaveClass(
      'mx-auto',
      'max-w-[1200px]',
    );
    expect(
      container.querySelector('[data-page-header-sticky-container]'),
    ).toHaveClass('mx-auto', 'max-w-[1200px]');
  });

  it('allows the regular header divider to be overridden through className', () => {
    const { container } = render(
      <PageHeader title="Dashboard" className="border-b-0" />,
    );

    expect(
      screen.getByRole('heading', { level: 1, name: 'Dashboard' }),
    ).toHaveClass('text-[1.25rem]', 'leading-[1.75rem]');
    expect(container.querySelector('[data-page-header]')).not.toHaveClass(
      'border-b',
    );
    expect(container.querySelector('[data-page-header]')).toHaveClass(
      'border-b-0',
    );
  });

  it('keeps a collapsed title visible on small screens when there are no actions', () => {
    const { container } = render(<PageHeader title="Providers and Models" />);

    act(() => {
      intersectionCallback(
        [{ isIntersecting: false } as IntersectionObserverEntry],
        {} as IntersectionObserver,
      );
    });

    const stickyHeader = container.querySelector(
      '[data-page-header-sticky-content]',
    );
    const stickyTitle = stickyHeader?.querySelector('.text-foreground');

    expect(stickyHeader).toHaveClass('visible', 'opacity-100');
    expect(stickyTitle).toHaveClass('flex');
    expect(stickyTitle).not.toHaveClass('hidden');
    expect(stickyTitle).toHaveTextContent('Providers and Models');
  });

  it('keeps a single action group when collapsing and restoring the header', () => {
    render(
      <PageHeader
        title="Projects"
        pageActions={({ isCollapsed }) => (
          <button type="button">
            {isCollapsed ? 'Create' : 'Create project'}
          </button>
        )}
      />,
    );

    expect(screen.getAllByRole('button')).toHaveLength(1);
    expect(
      screen.getByRole('button', { name: 'Create project' }),
    ).toBeVisible();

    act(() => {
      intersectionCallback(
        [{ isIntersecting: false } as IntersectionObserverEntry],
        {} as IntersectionObserver,
      );
    });

    expect(screen.getAllByRole('button')).toHaveLength(1);
    expect(screen.getByRole('button', { name: 'Create' })).toBeVisible();

    act(() => {
      intersectionCallback(
        [{ isIntersecting: true } as IntersectionObserverEntry],
        {} as IntersectionObserver,
      );
    });

    expect(screen.getAllByRole('button')).toHaveLength(1);
    expect(
      screen.getByRole('button', { name: 'Create project' }),
    ).toBeVisible();
  });
});
